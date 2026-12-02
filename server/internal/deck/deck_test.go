package deck

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// siteDir aponta para a pasta site/ do repositório.
const siteDir = "../../../site"

func realDeckBytes(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(siteDir, "aneis-de-poder/data/deck.json"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestRealDeckIsValid(t *testing.T) {
	d, err := Parse(realDeckBytes(t), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := len(d.Cards); got != 28 {
		t.Errorf("cartas = %d, esperado 28", got)
	}
	if got := len(d.Attributes); got != 5 {
		t.Errorf("atributos = %d, esperado 5", got)
	}
	st, ok := d.SuperTrunfo()
	if !ok || st.Card != "tc_sauron" || st.LosesToLetter != "A" {
		t.Errorf("super trunfo = %+v", st)
	}
}

// mutate aplica uma alteração no JSON do baralho real e devolve os bytes.
func mutate(t *testing.T, f func(m map[string]any)) []byte {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(realDeckBytes(t), &m); err != nil {
		t.Fatal(err)
	}
	f(m)
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func cardsOf(m map[string]any) []any { return m["cards"].([]any) }
func card(m map[string]any, i int) map[string]any {
	return cardsOf(m)[i].(map[string]any)
}

func TestInvalidDecks(t *testing.T) {
	cases := []struct {
		name string
		f    func(m map[string]any)
		want string
	}{
		{"formato", func(m map[string]any) { m["format"] = "outro/v9" }, "format"},
		{"id com caminho", func(m map[string]any) { m["id"] = "../etc" }, "id"},
		{"versão", func(m map[string]any) { m["version"] = "1.0" }, "version"},
		{"id de carta repetido", func(m map[string]any) { card(m, 1)["id"] = card(m, 0)["id"] }, "id repetido"},
		{"código repetido", func(m map[string]any) { card(m, 1)["code"] = card(m, 0)["code"] }, "repetido"},
		{"código fora do padrão", func(m map[string]any) { card(m, 0)["code"] = "A1" }, "fora do padrão"},
		{"atributo faltando", func(m map[string]any) { delete(card(m, 0)["stats"].(map[string]any), "poder") }, "falta o atributo"},
		{"atributo desconhecido", func(m map[string]any) { card(m, 0)["stats"].(map[string]any)["sorte"] = 10.0 }, "desconhecido"},
		{"valor fora da faixa", func(m map[string]any) { card(m, 0)["stats"].(map[string]any)["poder"] = 5000.0 }, "fora da faixa"},
		{"super trunfo inexistente", func(m map[string]any) {
			m["rules"].(map[string]any)["special"].([]any)[0].(map[string]any)["card"] = "tc_ninguem"
		}, "não existe"},
		{"regra desconhecida", func(m map[string]any) {
			m["rules"].(map[string]any)["special"] = []any{map[string]any{"type": "coringa", "card": "tc_sauron", "losesToLetter": "A"}}
		}, "desconhecido"},
		{"empate não suportado", func(m map[string]any) { m["rules"].(map[string]any)["tie"] = "replay" }, "rules.tie"},
		{"arte em http", func(m map[string]any) { card(m, 0)["art"] = "http://aquele-dinho.github.io/x.webp" }, "https"},
		{"arte em domínio de terceiros", func(m map[string]any) { card(m, 0)["art"] = "https://rastreador.example/x.webp" }, "não permitido"},
		{"tradução de carta inexistente", func(m map[string]any) {
			m["i18n"].(map[string]any)["en"].(map[string]any)["cards"].(map[string]any)["tc_x"] = map[string]any{"name": "X"}
		}, "carta desconhecida"},
		{"poucas cartas", func(m map[string]any) { m["cards"] = cardsOf(m)[:1] }, "carta(s)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(mutate(t, tc.f), Options{ArtHosts: []string{"aquele-dinho.github.io"}})
			if err == nil {
				t.Fatal("esperado erro, baralho aceito")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("erro não menciona %q:\n%v", tc.want, err)
			}
		})
	}
}

func TestArtAllowed(t *testing.T) {
	ok := []string{"https://aquele-dinho.github.io/bingedeck/art/g.webp", "art/g.webp", "data:image/webp;base64,AAAA"}
	for _, a := range ok {
		b := mutate(t, func(m map[string]any) { card(m, 0)["art"] = a })
		if _, err := Parse(b, Options{ArtHosts: []string{"aquele-dinho.github.io"}}); err != nil {
			t.Errorf("%s: %v", a, err)
		}
	}
	b := mutate(t, func(m map[string]any) { card(m, 0)["art"] = "../../segredo" })
	if _, err := Parse(b, Options{}); err == nil {
		t.Error("caminho com .. aceito")
	}
}

func TestLoadFromSiteDir(t *testing.T) {
	l, err := Load(context.Background(), DirSource{Root: siteDir}, "aneis-de-poder", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if l.Deck.ID != "aneis-de-poder" || len(l.SHA256) != 64 {
		t.Fatalf("carregado: %+v", l)
	}
}
