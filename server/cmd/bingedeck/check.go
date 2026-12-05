package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/aquele-dinho/bingedeck/server/internal/check"
	"github.com/aquele-dinho/bingedeck/server/internal/deck"
)

// guideDir resolve "aneis-de-poder" (id, dentro de -site) ou uma pasta (site/aneis-de-poder).
func guideDir(site, arg string) string {
	if st, err := os.Stat(arg); err == nil && st.IsDir() && strings.ContainsAny(arg, `/\`) {
		return arg
	}
	return filepath.Join(site, arg)
}

func cmdCheck(args []string) error {
	fs := flag.NewFlagSet("check", flag.ExitOnError)
	site := fs.String("site", "site", "pasta do site (para resolver ids de guia)")
	reports := fs.String("reports", "", "pasta onde gravar os relatórios JSON (ex.: harness/runs/<id>/reports)")
	strict := fs.Bool("strict", false, "aviso também reprova (use antes de publicar)")
	skipBalance := fs.Bool("skip-balance", false, "não roda o portão de equilíbrio (lento)")
	all := fs.Bool("all", false, "todos os guias do catálogo (guides.json)")
	games := fs.Int("games", 5000, "partidas por quantidade de jogadores no portão de equilíbrio")
	seed := fs.Uint64("seed", 42, "semente do portão de equilíbrio")
	reveals := fs.String("reveals", "", "reveals.json (padrão: harness/runs/<id>/reveals.json)")
	fs.Parse(args)

	targets := fs.Args()
	if *all {
		cat, err := deck.ReadCatalog(contextBG(), deck.DirSource{Root: *site})
		if err != nil {
			return fmt.Errorf("guides.json: %w", err)
		}
		for _, g := range cat.Guides {
			targets = append(targets, g.ID)
		}
	}
	if len(targets) == 0 {
		return errors.New("uso: bingedeck check [flags] GUIA|PASTA... (ou -all)")
	}
	opt := check.DefaultOptions()
	opt.SkipBalance = *skipBalance
	opt.Balance.Games, opt.Balance.Seed = *games, *seed
	opt.RevealsPath = *reveals

	failed := 0
	for _, t := range targets {
		start := time.Now()
		b, err := check.Load(guideDir(*site, t))
		if err != nil {
			failed++
			fmt.Printf("✗ %s: %v\n", t, err)
			continue
		}
		bad := false
		for _, r := range check.All(b, opt) {
			r.Print(os.Stdout)
			if r.Failed(*strict) {
				bad = true
			}
			if *reports != "" {
				if _, err := r.WriteJSON(*reports); err != nil {
					return err
				}
			}
		}
		if bad {
			failed++
		}
		fmt.Printf("  (%s em %s)\n", b.ID, time.Since(start).Round(time.Millisecond))
	}
	if failed > 0 {
		return fmt.Errorf("%d guia(s) reprovado(s)", failed)
	}
	fmt.Printf("%d guia(s) aprovado(s)\n", len(targets))
	return nil
}

func cmdCheckOne(name string, args []string) error {
	fs := flag.NewFlagSet(name, flag.ExitOnError)
	site := fs.String("site", "site", "pasta do site (para resolver ids de guia)")
	reports := fs.String("reports", "", "pasta onde gravar o relatório JSON")
	strict := fs.Bool("strict", false, "aviso também reprova")
	reveals := fs.String("reveals", "", "check-spoilers: reveals.json (padrão: harness/runs/<id>/reveals.json)")
	games := fs.Int("games", 5000, "check-balance: partidas por quantidade de jogadores")
	seed := fs.Uint64("seed", 42, "check-balance: semente")
	asJSON := fs.Bool("json", false, "escreve o relatório em JSON na saída")
	fs.Parse(args)
	if fs.NArg() != 1 {
		return fmt.Errorf("uso: bingedeck %s [flags] GUIA|PASTA", name)
	}
	b, err := check.Load(guideDir(*site, fs.Arg(0)))
	if err != nil {
		return err
	}
	var r *check.Report
	switch name {
	case "check-guide":
		r = check.Guide(b)
	case "check-spoilers":
		r = check.Spoilers(b, *reveals)
	case "check-rights":
		r = check.Rights(b, check.DefaultRightsOptions())
	case "check-balance":
		opt := check.DefaultBalanceOptions()
		opt.Games, opt.Seed = *games, *seed
		r = check.Balance(b, opt)
	}
	if *asJSON {
		fmt.Println(string(mustJSON(r)))
	} else {
		r.Print(os.Stdout)
	}
	if *reports != "" {
		if _, err := r.WriteJSON(*reports); err != nil {
			return err
		}
	}
	if r.Failed(*strict) {
		return fmt.Errorf("%s reprovou", name)
	}
	return nil
}

func contextBG() context.Context { return context.Background() }

func mustJSON(v any) []byte {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		panic(err)
	}
	return b
}
