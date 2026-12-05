package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"
	"time"

	"github.com/aquele-dinho/bingedeck/server/internal/check"
	"github.com/aquele-dinho/bingedeck/server/internal/deck"
)

//go:embed scaffold/*.tmpl
var scaffoldFS embed.FS

var scaffoldStages = []string{"research", "data", "spoilers", "map", "deck", "art", "i18n", "publish", "audit"}

type scaffoldData struct {
	ID, TitlePT, TitleEN string
	Four                 []int
	Letters              []string
	Stats                [][]int
}

// cmdScaffold cria a pasta do guia (site/<id>) e a da execução (harness/runs/<id>) a partir do guia
// de referência. O resultado já passa em `bingedeck check` (só avisa dos TODO).
func cmdScaffold(args []string) error {
	fs := flag.NewFlagSet("scaffold", flag.ExitOnError)
	site := fs.String("site", "site", "pasta do site")
	from := fs.String("from", "aneis-de-poder", "guia de referência cujo index.html é copiado")
	titlePT := fs.String("title-pt", "", "título em PT (padrão: o id)")
	titleEN := fs.String("title-en", "", "título em EN (padrão: o id)")
	only := fs.String("only", "all", "all, site ou run (run: só harness/runs/<id>, usado no G0)")
	fs.Parse(args)
	if fs.NArg() != 1 {
		return errors.New("uso: bingedeck scaffold [flags] ID")
	}
	id := fs.Arg(0)
	if !regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`).MatchString(id) || len(id) > 64 {
		return fmt.Errorf("id %q inválido (minúsculas, números e hífen; ex.: duna-filmes)", id)
	}
	if *only != "all" && *only != "site" && *only != "run" {
		return fmt.Errorf("-only %q: use all, site ou run", *only)
	}
	if *titlePT == "" {
		*titlePT = id
	}
	if *titleEN == "" {
		*titleEN = id
	}
	root := filepath.Dir(filepath.Clean(*site))
	siteDir := filepath.Join(*site, id)
	runDir := filepath.Join(root, "harness", "runs", id)
	data := scaffoldData{
		ID: id, TitlePT: *titlePT, TitleEN: *titleEN,
		Four: []int{1, 2, 3, 4}, Letters: []string{"A", "B", "C", "D"},
		Stats: [][]int{{70, 40, 55}, {50, 70, 40}, {40, 55, 70}, {55, 45, 50}},
	}

	if *only != "run" {
		if _, err := os.Stat(siteDir); err == nil {
			return fmt.Errorf("%s já existe; scaffold não sobrescreve guias", siteDir)
		}
		if err := scaffoldSite(siteDir, filepath.Join(*site, *from), *from, data); err != nil {
			return err
		}
		fmt.Printf("criado %s (index.html copiado de %s, dados em esqueleto)\n", siteDir, *from)
		if n := residualMarkers(filepath.Join(siteDir, "index.html")); n > 0 {
			fmt.Printf("atenção: %d linha(s) do index.html ainda falam do guia de referência (nomes, temporadas, regiões do mapa); o agente de arte e o de mapa as adaptam.\n", n)
		}
	}
	if *only != "site" {
		created, err := scaffoldRun(runDir, root, data)
		if err != nil {
			return err
		}
		fmt.Printf("%s: %s\n", runDir, strings.Join(created, ", "))
	}
	if *only == "run" {
		return nil
	}

	b, err := check.Load(siteDir)
	if err != nil {
		return err
	}
	opt := check.DefaultOptions()
	opt.SkipBalance = true
	opt.RevealsPath = filepath.Join(runDir, "reveals.json")
	bad := false
	for _, r := range check.All(b, opt) {
		if r.Errors > 0 {
			r.Print(os.Stdout)
			bad = true
		}
	}
	if bad {
		return errors.New("o esqueleto não passou nas verificações (bug do scaffold)")
	}
	fmt.Printf("\npróximo passo: preencher os TODO. `bingedeck check -strict %s` só passa quando não sobrar nenhum.\n", id)
	return nil
}

func renderTmpl(name string, data scaffoldData) ([]byte, error) {
	raw, err := scaffoldFS.ReadFile("scaffold/" + name)
	if err != nil {
		return nil, err
	}
	t, err := template.New(name).Funcs(template.FuncMap{"q": func(s string) (string, error) {
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		err := enc.Encode(s)
		return strings.TrimSpace(b.String()), err
	}}).Parse(string(raw))
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := t.Execute(&out, data); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func scaffoldSite(dir, refDir, refID string, data scaffoldData) error {
	html, err := os.ReadFile(filepath.Join(refDir, "index.html"))
	if err != nil {
		return fmt.Errorf("guia de referência: %w", err)
	}
	var refManifest deck.Manifest
	if mb, err := os.ReadFile(filepath.Join(refDir, "manifest.json")); err == nil {
		_ = json.Unmarshal(mb, &refManifest)
	}
	page := strings.ReplaceAll(string(html), refID, data.ID)
	for lang, repl := range map[string]string{"pt": data.TitlePT, "en": data.TitleEN} {
		if old := refManifest.Title[lang]; old != "" {
			page = strings.ReplaceAll(page, old, repl)
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "data"), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(page), 0o644); err != nil {
		return err
	}
	for name, out := range map[string]string{"guide.json.tmpl": "data/guide.json", "deck.json.tmpl": "data/deck.json"} {
		b, err := renderTmpl(name, data)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, out), b, 0o644); err != nil {
			return err
		}
	}
	m := deck.Manifest{
		Schema: "https://aquele-dinho.github.io/bingedeck/schemas/manifest.v1.json", Format: "bingedeck-manifest/v1",
		ID: data.ID, Version: "0.1.0", Title: map[string]string{"en": data.TitleEN, "pt": data.TitlePT}, Languages: []string{"pt", "en"},
	}
	m.Files.Guide = deck.FileRef{Path: "data/guide.json"}
	m.Files.Deck = deck.FileRef{Path: "data/deck.json"}
	for _, f := range []*deck.FileRef{&m.Files.Guide, &m.Files.Deck} {
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(f.Path)))
		if err != nil {
			return err
		}
		f.Bytes, f.SHA256 = len(b), deck.SHA256(b)
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(m); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "manifest.json"), out.Bytes(), 0o644)
}

// scaffoldRun cria os arquivos que faltam em harness/runs/<id>/ e devolve os nomes dos criados.
func scaffoldRun(dir, root string, data scaffoldData) ([]string, error) {
	if err := os.MkdirAll(filepath.Join(dir, "reports"), 0o755); err != nil {
		return nil, err
	}
	var created []string
	write := func(name string, b []byte) error {
		p := filepath.Join(dir, name)
		if _, err := os.Stat(p); err == nil {
			return nil
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			return err
		}
		created = append(created, name)
		return nil
	}
	brief := "# Brief do guia — " + data.ID + "\n\n(preencha a partir de harness/brief.template.md)\n"
	if tb, err := os.ReadFile(filepath.Join(root, "harness", "brief.template.md")); err == nil {
		brief = strings.ReplaceAll(string(tb), "<id>", data.ID)
	}
	if err := write("brief.md", []byte(brief)); err != nil {
		return nil, err
	}
	stages := map[string]any{}
	for _, s := range scaffoldStages {
		stages[s] = map[string]any{"state": "todo", "attempts": 0}
	}
	st, _ := json.MarshalIndent(map[string]any{
		"guide": data.ID, "stages": stages, "gate": map[string]any{"id": "G0", "answered": false},
		"updated": time.Now().UTC().Format(time.RFC3339),
	}, "", "  ")
	if err := write("status.json", append(st, '\n')); err != nil {
		return nil, err
	}
	rv, err := renderTmpl("reveals.json.tmpl", data)
	if err != nil {
		return nil, err
	}
	if err := write("reveals.json", rv); err != nil {
		return nil, err
	}
	if err := write("decisions.md", []byte("# Decisões — "+data.ID+"\n\nUma linha por escolha que o plano deixou aberta: data, quem decidiu, o quê e por quê.\n")); err != nil {
		return nil, err
	}
	if err := write("log.md", []byte("# Log — "+data.ID+"\n\n- "+time.Now().UTC().Format("2006-01-02")+" · scaffold · pasta da execução criada\n")); err != nil {
		return nil, err
	}
	return created, nil
}

var residualRe = regexp.MustCompile(`Anéis|Rings of Power|Terra-média|Middle-earth|Tolkien|Prime Video`)

// residualMarkers conta linhas do index.html copiado que ainda citam o guia de referência.
func residualMarkers(path string) int {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	n := 0
	for _, line := range strings.Split(string(b), "\n") {
		if residualRe.MatchString(line) {
			n++
		}
	}
	return n
}
