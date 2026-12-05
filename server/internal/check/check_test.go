package check

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aquele-dinho/bingedeck/server/internal/deck"
)

const repoRoot = "../../.."

// copyTree copia src para dst (só arquivos regulares).
func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if info.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(filepath.Join(dst, rel))
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// fixture monta um mini repositório com o guia dos Anéis de Poder (o guia de regressão),
// a execução do harness e o arquivo de fontes do X-Ray.
func fixture(t *testing.T) (root, dir string) {
	t.Helper()
	root = t.TempDir()
	dir = filepath.Join(root, "site", "aneis-de-poder")
	copyTree(t, filepath.Join(repoRoot, "site", "aneis-de-poder"), dir)
	copyTree(t, filepath.Join(repoRoot, "harness", "runs", "aneis-de-poder"), filepath.Join(root, "harness", "runs", "aneis-de-poder"))
	if err := os.MkdirAll(filepath.Join(root, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(repoRoot, "docs", "aneis-de-poder-xray-fontes.md"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "docs", "aneis-de-poder-xray-fontes.md"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	return root, dir
}

// mutate edita um JSON do guia e recalcula o manifesto (para o teste não cair no hash).
func mutate(t *testing.T, dir, rel string, fn func(m map[string]any)) {
	t.Helper()
	p := filepath.Join(dir, rel)
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	fn(m)
	out, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, out, 0o644); err != nil {
		t.Fatal(err)
	}
	refreshManifest(t, dir)
}

func refreshManifest(t *testing.T, dir string) {
	t.Helper()
	mp := filepath.Join(dir, "manifest.json")
	raw, _ := os.ReadFile(mp)
	var m deck.Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	for _, f := range []*deck.FileRef{&m.Files.Guide, &m.Files.Deck} {
		b, err := os.ReadFile(filepath.Join(dir, f.Path))
		if err != nil {
			t.Fatal(err)
		}
		f.Bytes, f.SHA256 = len(b), deck.SHA256(b)
	}
	out, _ := json.MarshalIndent(m, "", "  ")
	if err := os.WriteFile(mp, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

func load(t *testing.T, dir string) *Bundle {
	t.Helper()
	b, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func find(m map[string]any, key, id string) map[string]any {
	for _, v := range m[key].([]any) {
		if o := v.(map[string]any); o["id"] == id {
			return o
		}
	}
	return nil
}

func mustFail(t *testing.T, r *Report, rule string) {
	t.Helper()
	if !r.Has(rule) || r.OK {
		var sb strings.Builder
		r.Print(&sb)
		t.Fatalf("esperava reprovar com a regra %q, mas:\n%s", rule, sb.String())
	}
}

// O guia dos Anéis de Poder é a fixture de regressão: passa em tudo, sem avisos.
func TestAneisPassesEverything(t *testing.T) {
	_, dir := fixture(t)
	opt := DefaultOptions()
	opt.Balance.Games = 1500
	for _, r := range All(load(t, dir), opt) {
		if !r.OK || r.Warnings > 0 {
			var sb strings.Builder
			r.Print(&sb)
			t.Errorf("%s", sb.String())
		}
	}
}

func TestGuideRules(t *testing.T) {
	cases := []struct {
		name string
		rule string
		file string
		fn   func(m map[string]any)
	}{
		{"evento cita personagem inexistente", "ref", "data/guide.json", func(m map[string]any) {
			e := find(m, "events", "e01")
			e["characters"] = append(e["characters"].([]any), "fantasma")
		}},
		{"order repetido", "order", "data/guide.json", func(m map[string]any) { find(m, "events", "e02")["order"] = 1.0 }},
		{"ciclo em nextEvents", "cycle", "data/guide.json", func(m map[string]any) {
			find(m, "events", "e01")["nextEvents"] = []any{"e02"}
			find(m, "events", "e02")["nextEvents"] = []any{"e01"}
		}},
		{"rota com local inexistente", "ref", "data/guide.json", func(m map[string]any) {
			r := m["routes"].(map[string]any)
			r["galadriel"] = append(r["galadriel"].([]any), "lugar-nenhum")
		}},
		{"personagem sem evento", "coverage", "data/guide.json", func(m map[string]any) {
			m["characters"] = append(m["characters"].([]any), map[string]any{"id": "sozinho", "name": "Sozinho", "role": "x", "color": "var(--chart-1)", "t2Status": "x", "latestStatus": "x"})
		}},
		{"tradução EN faltando", "i18n", "data/guide.json", func(m map[string]any) {
			en := m["i18n"].(map[string]any)["en"].(map[string]any)
			delete(en["events"].(map[string]any)["e01"].(map[string]any), "summary")
		}},
		{"tradução órfã", "i18n", "data/guide.json", func(m map[string]any) {
			en := m["i18n"].(map[string]any)["en"].(map[string]any)
			en["events"].(map[string]any)["e99"] = map[string]any{"title": "x"}
		}},
		{"título vazio", "empty", "data/guide.json", func(m map[string]any) { find(m, "events", "e03")["title"] = "  " }},
		{"coordenada fora do mapa", "map", "data/guide.json", func(m map[string]any) { find(m, "locations", "numenor")["x"] = 5000.0 }},
		{"hubId desconhecido", "ref", "data/deck.json", func(m map[string]any) { find(m, "cards", "tc_galadriel")["hubId"] = "ninguem" }},
		{"grupo sem letra D", "codes", "data/deck.json", func(m map[string]any) { find(m, "cards", "tc_celebrimbor")["code"] = "9D" }},
		{"fonte do xray fora do arquivo de fontes", "xray-src", "data/deck.json", func(m map[string]any) {
			x := find(m, "cards", "tc_galadriel")["xray"].(map[string]any)
			x["facts"] = []any{map[string]any{"min": 0.0, "text": map[string]any{"pt": "a", "en": "b"}, "src": []any{"fonte-que-nao-existe"}}}
		}},
		{"tradução de carta faltando", "i18n", "data/deck.json", func(m map[string]any) {
			delete(m["i18n"].(map[string]any)["en"].(map[string]any)["cards"].(map[string]any), "tc_adar")
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, dir := fixture(t)
			mutate(t, dir, c.file, c.fn)
			mustFail(t, Guide(load(t, dir)), c.rule)
		})
	}
}

func TestPageUsesOwnID(t *testing.T) {
	_, dir := fixture(t)
	p := filepath.Join(dir, "index.html")
	b, _ := os.ReadFile(p)
	s := strings.Replace(string(b), "const RESUME_ID = 'aneis-de-poder'", "const RESUME_ID = 'outro-guia'", 1)
	if s == string(b) {
		t.Fatal("RESUME_ID não encontrado no index.html")
	}
	os.WriteFile(p, []byte(s), 0o644)
	mustFail(t, Guide(load(t, dir)), "page")
}

func TestManifestStale(t *testing.T) {
	_, dir := fixture(t)
	p := filepath.Join(dir, "data", "guide.json")
	b, _ := os.ReadFile(p)
	os.WriteFile(p, append(b, '\n', ' '), 0o644)
	mustFail(t, Manifest(load(t, dir)), "manifest")
}

func TestSpoilerRules(t *testing.T) {
	t.Run("termo antes da liberação", func(t *testing.T) {
		_, dir := fixture(t)
		mutate(t, dir, "data/guide.json", func(m map[string]any) {
			find(m, "events", "e01")["summary"] = "Antes de tudo, ouvem falar de ILUVATAR."
		})
		r := Spoilers(load(t, dir), "")
		mustFail(t, r, "spoiler")
		if !strings.Contains(r.Findings[0].Where, "events e01.summary") {
			t.Errorf("where = %q", r.Findings[0].Where)
		}
	})
	t.Run("traduções também são conferidas", func(t *testing.T) {
		_, dir := fixture(t)
		mutate(t, dir, "data/guide.json", func(m map[string]any) {
			en := m["i18n"].(map[string]any)["en"].(map[string]any)["events"].(map[string]any)["e01"].(map[string]any)
			en["summary"] = "Someone mentions The Doom of Men."
		})
		mustFail(t, Spoilers(load(t, dir), ""), "spoiler")
	})
	t.Run("campo que libera mais tarde (t3Bio)", func(t *testing.T) {
		_, dir := fixture(t)
		mutate(t, dir, "data/deck.json", func(m map[string]any) {
			find(m, "cards", "tc_galadriel")["t2Bio"] = "Ela já sabe de Ilúvatar."
		})
		mustFail(t, Spoilers(load(t, dir), ""), "spoiler")
	})
	t.Run("depois da liberação pode", func(t *testing.T) {
		_, dir := fixture(t)
		mutate(t, dir, "data/guide.json", func(m map[string]any) {
			find(m, "events", "e28")["summary"] = "Fala de Ilúvatar."
		})
		if r := Spoilers(load(t, dir), ""); !r.OK {
			var sb strings.Builder
			r.Print(&sb)
			t.Fatal(sb.String())
		}
	})
	t.Run("xray liberando antes da carta", func(t *testing.T) {
		_, dir := fixture(t)
		mutate(t, dir, "data/deck.json", func(m map[string]any) {
			x := find(m, "cards", "tc_celeborn")["xray"].(map[string]any)
			x["role"] = []any{map[string]any{"min": 0.0, "text": map[string]any{"pt": "a", "en": "b"}}}
		})
		mustFail(t, Spoilers(load(t, dir), ""), "release")
	})
	t.Run("evento sem ponto de liberação numa coleção sem padrão", func(t *testing.T) {
		root, dir := fixture(t)
		p := filepath.Join(root, "harness", "runs", "aneis-de-poder", "reveals.json")
		b, _ := os.ReadFile(p)
		os.WriteFile(p, []byte(strings.Replace(string(b), `"fields": ["t3Ep"], "default": "0", `, `"fields": ["t3Ep"], `, 1)), 0o644)
		mustFail(t, Spoilers(load(t, dir), ""), "release")
	})
	t.Run("unidade desconhecida", func(t *testing.T) {
		_, dir := fixture(t)
		mutate(t, dir, "data/guide.json", func(m map[string]any) { find(m, "events", "e21")["t3Ep"] = 42.0 })
		mustFail(t, Spoilers(load(t, dir), ""), "release")
	})
	t.Run("sem reveals.json só avisa", func(t *testing.T) {
		root, dir := fixture(t)
		os.Remove(filepath.Join(root, "harness", "runs", "aneis-de-poder", "reveals.json"))
		r := Spoilers(load(t, dir), "")
		if !r.OK || r.Warnings != 1 {
			t.Fatalf("ok=%v avisos=%d", r.OK, r.Warnings)
		}
	})
}

func TestFoldAndContains(t *testing.T) {
	cases := []struct {
		text, term string
		want       bool
	}{
		{"Os Nazgûl cavalgam", "Nazgûl", true},
		{"os nazgul cavalgam", "Nazgûl", true},
		{"Doomsday", "Doom", false},
		{"the Doom of Men", "Doom", true},
		{"Ilúvatar.", "iluvatar", true},
		{"preiluvatar", "iluvatar", false},
		{"Eru’s fire", "eru's", true},
	}
	for _, c := range cases {
		if got := contains(fold(c.text), fold(c.term)); got != c.want {
			t.Errorf("contains(%q, %q) = %v", c.text, c.term, got)
		}
	}
}

func TestRightsRules(t *testing.T) {
	t.Run("arquivo raster", func(t *testing.T) {
		_, dir := fixture(t)
		os.WriteFile(filepath.Join(dir, "poster.png"), []byte("x"), 0o644)
		mustFail(t, Rights(load(t, dir), DefaultRightsOptions()), "raster")
	})
	t.Run("imagem de terceiros nos dados", func(t *testing.T) {
		_, dir := fixture(t)
		mutate(t, dir, "data/deck.json", func(m map[string]any) {
			find(m, "cards", "tc_galadriel")["art"] = "https://exemplo.com/galadriel.webp"
		})
		mustFail(t, Rights(load(t, dir), DefaultRightsOptions()), "external-image")
	})
	t.Run("img externa no html", func(t *testing.T) {
		_, dir := fixture(t)
		p := filepath.Join(dir, "index.html")
		b, _ := os.ReadFile(p)
		os.WriteFile(p, []byte(strings.Replace(string(b), "</body>", `<img src="https://cdn.exemplo.com/still.jpg"></body>`, 1)), 0o644)
		mustFail(t, Rights(load(t, dir), DefaultRightsOptions()), "external-image")
	})
	t.Run("raster embutido", func(t *testing.T) {
		_, dir := fixture(t)
		p := filepath.Join(dir, "index.html")
		b, _ := os.ReadFile(p)
		os.WriteFile(p, []byte(strings.Replace(string(b), "</body>", `<img src="data:image/png;base64,`+strings.Repeat("A", 80)+`"></body>`, 1)), 0o644)
		mustFail(t, Rights(load(t, dir), DefaultRightsOptions()), "raster")
	})
	t.Run("citação longa e símbolo de marca são avisos", func(t *testing.T) {
		_, dir := fixture(t)
		mutate(t, dir, "data/guide.json", func(m map[string]any) {
			find(m, "events", "e01")["summary"] = "Ele diz “" + strings.Repeat("palavra ", 20) + "” e Marca™ aparece."
		})
		r := Rights(load(t, dir), DefaultRightsOptions())
		if !r.OK || !r.Has("quote") || !r.Has("trademark") {
			var sb strings.Builder
			r.Print(&sb)
			t.Fatal(sb.String())
		}
		if !r.Failed(true) {
			t.Error("com -strict, aviso deveria reprovar")
		}
	})
}

func TestBalanceRules(t *testing.T) {
	t.Run("carta dominante", func(t *testing.T) {
		_, dir := fixture(t)
		mutate(t, dir, "data/deck.json", func(m map[string]any) {
			st := find(m, "cards", "tc_arondir")["stats"].(map[string]any)
			for k := range st {
				st[k] = 999.0
			}
		})
		opt := DefaultBalanceOptions()
		opt.Games = 1500
		mustFail(t, Balance(load(t, dir), opt), "dominant")
	})
	t.Run("baralho pequeno não é simulado", func(t *testing.T) {
		_, dir := fixture(t)
		mutate(t, dir, "data/deck.json", func(m map[string]any) {
			cards := m["cards"].([]any)
			m["cards"] = cards[:8]
			keep := map[string]bool{}
			for _, c := range cards[:8] {
				keep[c.(map[string]any)["id"].(string)] = true
			}
			tr := m["i18n"].(map[string]any)["en"].(map[string]any)["cards"].(map[string]any)
			for id := range tr {
				if !keep[id] {
					delete(tr, id)
				}
			}
			m["rules"] = map[string]any{"tie": "pot", "special": []any{map[string]any{"type": "super-trunfo", "card": "tc_galadriel", "losesToLetter": "D"}}}
		})
		r := Balance(load(t, dir), DefaultBalanceOptions())
		if !r.OK || r.Warnings != 1 {
			t.Fatalf("ok=%v avisos=%d", r.OK, r.Warnings)
		}
	})
}

func TestReportJSON(t *testing.T) {
	r := newReport("check-x", "g")
	r.errorf("r", "w", "m %d", 1)
	r.finish()
	p, err := r.WriteJSON(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	var back Report
	if err := json.Unmarshal(b, &back); err != nil || back.Errors != 1 || back.OK || back.Findings[0].Message != "m 1" {
		t.Fatalf("%v %+v", err, back)
	}
}
