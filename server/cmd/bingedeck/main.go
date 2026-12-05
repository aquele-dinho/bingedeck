// Comando bingedeck: ferramentas do projeto BingeDeck.
//
//	bingedeck validate [-site DIR | -url URL] [-art-host HOST]...
//	    Confere catálogo, manifestos, hashes e baralhos de todos os guias.
//	bingedeck manifest DIR
//	    Recalcula tamanho e sha256 dos arquivos no manifest.json da pasta do guia.
//	bingedeck simulate [-site DIR] -guide ID [-players N] [-games N] [-seed N]
//	    Joga partidas aleatórias e mostra estatísticas (para checar o equilíbrio).
//	bingedeck check [-site DIR] [-reports DIR] [-strict] [-skip-balance] GUIA|PASTA...
//	    Todas as verificações de um guia: manifesto, referências, spoilers, direitos e equilíbrio.
//	bingedeck check-guide|check-spoilers|check-rights|check-balance PASTA
//	    Uma verificação só (veja docs/verificacoes.md).
//	bingedeck scaffold [-site DIR] [-title-pt T] [-title-en T] ID
//	    Cria site/ID e harness/runs/ID a partir do guia de referência, já passando nas verificações.
//	bingedeck serve
//	    Servidor do jogo (HTTP + WebSocket). Configuração por variáveis de
//	    ambiente: veja serve.go.
//	bingedeck qr URL ARQUIVO.svg|ARQUIVO.png
//	    Gera o QR code de um endereço (ex.: para imprimir o link do site).
//	bingedeck healthcheck
//	    Confere /healthz do servidor local (usado pelo HEALTHCHECK do Docker).
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/aquele-dinho/bingedeck/server/internal/deck"
	"github.com/aquele-dinho/bingedeck/server/internal/engine"
	"github.com/aquele-dinho/bingedeck/server/internal/server"
	"github.com/aquele-dinho/bingedeck/server/internal/sim"
	"rsc.io/qr"
)

const defaultArtHost = "aquele-dinho.github.io"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "validate":
		err = cmdValidate(os.Args[2:])
	case "manifest":
		err = cmdManifest(os.Args[2:])
	case "simulate":
		err = cmdSimulate(os.Args[2:])
	case "check":
		err = cmdCheck(os.Args[2:])
	case "check-guide", "check-spoilers", "check-rights", "check-balance":
		err = cmdCheckOne(os.Args[1], os.Args[2:])
	case "scaffold":
		err = cmdScaffold(os.Args[2:])
	case "serve":
		err = cmdServe(os.Args[2:])
	case "healthcheck":
		err = cmdHealthcheck(os.Args[2:])
	case "qr":
		err = cmdQR(os.Args[2:])
	case "-h", "--help", "help":
		usage()
		return
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `uso:
  bingedeck validate [-site DIR | -url URL] [-art-host HOST]...
  bingedeck manifest DIR
  bingedeck simulate [-site DIR] -guide ID [-players N] [-games N] [-seed N]
  bingedeck check [-site DIR] [-reports DIR] [-strict] [-skip-balance] GUIA|PASTA...
  bingedeck check-guide|check-spoilers|check-rights|check-balance PASTA
  bingedeck scaffold [-site DIR] [-title-pt T] [-title-en T] ID
  bingedeck serve          (configuração por variáveis BINGEDECK_*)
  bingedeck qr URL ARQUIVO.svg|ARQUIVO.png
  bingedeck healthcheck`)
}

type hosts []string

func (h *hosts) String() string     { return strings.Join(*h, ",") }
func (h *hosts) Set(v string) error { *h = append(*h, v); return nil }

func sourceFrom(site, url string) (deck.Source, error) {
	if url != "" {
		return deck.NewHTTPSource(url)
	}
	return deck.DirSource{Root: site}, nil
}

func cmdValidate(args []string) error {
	fs := flag.NewFlagSet("validate", flag.ExitOnError)
	site := fs.String("site", "site", "pasta do site")
	url := fs.String("url", "", "endereço do site publicado (em vez de -site)")
	var art hosts
	fs.Var(&art, "art-host", "domínio permitido para imagens das cartas (repetível)")
	fs.Parse(args)
	if len(art) == 0 {
		art = hosts{defaultArtHost}
	}
	src, err := sourceFrom(*site, *url)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	cat, err := deck.ReadCatalog(ctx, src)
	if err != nil {
		return fmt.Errorf("guides.json: %w", err)
	}
	failed := 0
	for _, g := range cat.Guides {
		if err := validateGuide(ctx, src, g, deck.Options{ArtHosts: art}); err != nil {
			failed++
			fmt.Printf("✗ %s\n  %v\n", g.ID, strings.ReplaceAll(err.Error(), "\n", "\n  "))
			continue
		}
		fmt.Printf("✓ %s\n", g.ID)
	}
	if failed > 0 {
		return fmt.Errorf("%d guia(s) com problema em %s", failed, src)
	}
	fmt.Printf("%d guia(s) válidos em %s\n", len(cat.Guides), src)
	return nil
}

func validateGuide(ctx context.Context, src deck.Source, g deck.CatalogEntry, opt deck.Options) error {
	m, err := deck.ReadManifest(ctx, src, g)
	if err != nil {
		return err
	}
	gb, err := deck.ReadVerified(ctx, src, g, m.Files.Guide)
	if err != nil {
		return err
	}
	var guide struct {
		Format  string `json:"format"`
		ID      string `json:"id"`
		Version string `json:"version"`
	}
	if err := json.Unmarshal(gb, &guide); err != nil {
		return fmt.Errorf("%s: %w", m.Files.Guide.Path, err)
	}
	if guide.Format != deck.GuideFormat || guide.ID != g.ID {
		return fmt.Errorf("%s: format/id %q/%q, esperado %q/%q", m.Files.Guide.Path, guide.Format, guide.ID, deck.GuideFormat, g.ID)
	}
	db, err := deck.ReadVerified(ctx, src, g, m.Files.Deck)
	if err != nil {
		return err
	}
	d, err := deck.Parse(db, opt)
	if err != nil {
		return fmt.Errorf("%s: %w", m.Files.Deck.Path, err)
	}
	if d.ID != g.ID {
		return fmt.Errorf("%s: id %q, esperado %q", m.Files.Deck.Path, d.ID, g.ID)
	}
	if !g.Playable {
		return nil
	}
	// Um guia jogável precisa permitir ao menos uma partida de 2 jogadores.
	if _, err := engine.New(d, engine.Options{Players: 2, Seed: 1}); err != nil {
		return err
	}
	return nil
}

func cmdManifest(args []string) error {
	if len(args) != 1 {
		return errors.New("uso: bingedeck manifest DIR")
	}
	dir := args[0]
	p := filepath.Join(dir, "manifest.json")
	b, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	var m deck.Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return fmt.Errorf("%s: %w", p, err)
	}
	for _, f := range []*deck.FileRef{&m.Files.Guide, &m.Files.Deck} {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(f.Path)))
		if err != nil {
			return err
		}
		f.Bytes = len(data)
		f.SHA256 = deck.SHA256(data)
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(m); err != nil {
		return err
	}
	if bytes.Equal(out.Bytes(), b) {
		fmt.Println("manifest.json já está atualizado")
		return nil
	}
	if err := os.WriteFile(p, out.Bytes(), 0o644); err != nil {
		return err
	}
	fmt.Printf("manifest.json atualizado (guide %s…, deck %s…)\n", m.Files.Guide.SHA256[:12], m.Files.Deck.SHA256[:12])
	return nil
}

func cmdSimulate(args []string) error {
	fs := flag.NewFlagSet("simulate", flag.ExitOnError)
	site := fs.String("site", "site", "pasta do site")
	url := fs.String("url", "", "endereço do site publicado (em vez de -site)")
	guide := fs.String("guide", "", "id do guia")
	players := fs.Int("players", 2, "jogadores (2–4)")
	games := fs.Int("games", 1000, "partidas")
	seed := fs.Uint64("seed", uint64(time.Now().UnixNano()), "semente")
	strategy := fs.String("strategy", "smart", "como escolher o atributo: random ou smart (o melhor da própria carta)")
	fs.Parse(args)
	if *strategy != sim.StrategyRandom && *strategy != sim.StrategySmart {
		return fmt.Errorf("strategy %q: use random ou smart", *strategy)
	}
	src, err := sourceFrom(*site, *url)
	if err != nil {
		return err
	}
	l, err := deck.Load(context.Background(), src, *guide, deck.Options{ArtHosts: []string{defaultArtHost}})
	if err != nil {
		return err
	}
	res, err := sim.Run(l.Deck, sim.Options{Players: *players, Games: *games, Seed: *seed, Strategy: *strategy})
	if err != nil {
		return err
	}
	fmt.Printf("%s@%s (%s…) · %d partidas · %d jogadores · estratégia %s · semente %d\n", l.GuideID, l.Version, l.SHA256[:12], *games, *players, *strategy, *seed)
	fmt.Printf("rodadas por partida (média): %.1f\n", res.AvgRounds)
	fmt.Printf("terminaram pelo limite de %d rodadas: %d · empates: %d\n", engine.DefaultMaxRounds, res.ByLimit, res.Draws)
	fmt.Printf("vitórias por assento: %v\n", res.SeatWins)
	fmt.Print("cartas que mais vencem rodadas:")
	for i := 0; i < len(res.TopCards) && i < 5; i++ {
		fmt.Printf(" %s(%d)", res.TopCards[i].ID, res.TopCards[i].N)
	}
	fmt.Println()
	return nil
}

func cmdQR(args []string) error {
	if len(args) != 2 {
		return errors.New("uso: bingedeck qr URL ARQUIVO.svg|ARQUIVO.png")
	}
	url, out := args[0], args[1]
	switch strings.ToLower(filepath.Ext(out)) {
	case ".svg":
		svg, err := server.QRSVG(url)
		if err != nil {
			return err
		}
		return os.WriteFile(out, []byte(svg), 0o644)
	case ".png":
		c, err := qr.Encode(url, qr.M)
		if err != nil {
			return err
		}
		c.Scale = 12
		return os.WriteFile(out, c.PNG(), 0o644)
	}
	return errors.New("o arquivo precisa terminar em .svg ou .png")
}
