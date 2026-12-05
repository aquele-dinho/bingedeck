package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aquele-dinho/bingedeck/server/internal/check"
)

func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScaffoldPassesChecks(t *testing.T) {
	root := t.TempDir()
	repo := "../../.."
	copyFile(t, filepath.Join(repo, "site/aneis-de-poder/index.html"), filepath.Join(root, "site/aneis-de-poder/index.html"))
	copyFile(t, filepath.Join(repo, "site/aneis-de-poder/manifest.json"), filepath.Join(root, "site/aneis-de-poder/manifest.json"))
	copyFile(t, filepath.Join(repo, "harness/brief.template.md"), filepath.Join(root, "harness/brief.template.md"))
	site := filepath.Join(root, "site")

	if err := cmdScaffold([]string{"-site", site, "-title-pt", "Duna (filmes)", "-title-en", "Dune (films)", "duna-filmes"}); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(site, "duna-filmes")
	b, err := check.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	opt := check.DefaultOptions()
	opt.SkipBalance = true
	for _, r := range check.All(b, opt) {
		if !r.OK {
			var sb strings.Builder
			r.Print(&sb)
			t.Errorf("%s", sb.String())
		}
	}
	// -strict reprova enquanto houver TODO
	if r := check.Guide(b); !r.Failed(true) {
		t.Error("o esqueleto deveria reprovar em modo estrito (TODO)")
	}
	html, _ := os.ReadFile(filepath.Join(dir, "index.html"))
	if strings.Contains(string(html), "aneis-de-poder") {
		t.Error("index.html ainda cita o id do guia de referência")
	}
	if !strings.Contains(string(html), "const RESUME_ID = 'duna-filmes'") || !strings.Contains(string(html), "Duna (filmes)") {
		t.Error("index.html não recebeu o id e o título novos")
	}
	for _, f := range []string{"brief.md", "status.json", "reveals.json", "decisions.md", "log.md"} {
		if _, err := os.Stat(filepath.Join(root, "harness/runs/duna-filmes", f)); err != nil {
			t.Errorf("falta %s na pasta da execução", f)
		}
	}
	if err := cmdScaffold([]string{"-site", site, "duna-filmes"}); err == nil {
		t.Error("scaffold não pode sobrescrever um guia existente")
	}
	if err := cmdScaffold([]string{"-site", site, "Duna Filmes"}); err == nil {
		t.Error("id inválido deveria falhar")
	}
	// -only run é idempotente e não toca o site
	if err := cmdScaffold([]string{"-site", site, "-only", "run", "duna-filmes"}); err != nil {
		t.Fatal(err)
	}
	if err := cmdScaffold([]string{"-site", site, "-only", "run", "outro-guia"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(site, "outro-guia")); err == nil {
		t.Error("-only run não deveria criar site/<id>")
	}
}
