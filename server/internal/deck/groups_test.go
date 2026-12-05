package deck

import (
	"errors"
	"strings"
	"testing"
)

func realDeck(t *testing.T) *Deck {
	t.Helper()
	d, err := Parse(realDeckBytes(t), Options{})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func ids(d *Deck) map[string]bool {
	m := map[string]bool{}
	for _, c := range d.Cards {
		m[c.ID] = true
	}
	return m
}

func TestSubsetFactionGroup(t *testing.T) {
	d := realDeck(t)
	// Elfos (7) + Adar, que entra pela tag "faction:Elfos" = 8 cartas.
	th, err := d.Subset([]string{"faction:Elfos"})
	if err != nil {
		t.Fatal(err)
	}
	if got := len(th.Deck.Cards); got != 8 {
		t.Fatalf("cartas = %d, esperado 8", got)
	}
	if !ids(th.Deck)["tc_adar"] || ids(th.Deck)["tc_sauron"] {
		t.Errorf("Adar deveria entrar (tag) e Sauron não: %v", ids(th.Deck))
	}
	// Sauron fora do tema: sem regra especial.
	if _, ok := th.Deck.SuperTrunfo(); ok || !th.SpecialDropped {
		t.Errorf("regra do Super Trunfo deveria ser retirada (dropped=%v)", th.SpecialDropped)
	}
	// O baralho original não muda.
	if len(d.Cards) != 28 {
		t.Errorf("baralho original alterado: %d cartas", len(d.Cards))
	}
}

func TestSubsetKeepsSpecialWhenValid(t *testing.T) {
	d := realDeck(t)
	// Sombra (4) + Númenor (8): Sauron (3A) e cartas com letra A (6A, 7A) presentes.
	th, err := d.Subset([]string{"faction:Sombra & Mordor", "faction:Númenor & Homens"})
	if err != nil {
		t.Fatal(err)
	}
	if got := len(th.Deck.Cards); got != 12 {
		t.Fatalf("cartas = %d, esperado 12", got)
	}
	if _, ok := th.Deck.SuperTrunfo(); !ok || th.SpecialDropped {
		t.Errorf("regra deveria ser mantida")
	}
}

func TestSubsetDropsSpecialWithoutLetterCard(t *testing.T) {
	d := realDeck(t)
	// Sauron presente, mas só com cartas de outras letras: tira as cartas "A" do tema.
	small := *d
	small.Cards = nil
	for _, c := range d.Cards {
		if c.Letter() != "A" || c.ID == "tc_sauron" {
			small.Cards = append(small.Cards, c)
		}
	}
	th, err := small.Subset([]string{"faction:Sombra & Mordor", "faction:Elfos"})
	if err != nil {
		t.Fatal(err)
	}
	if !ids(th.Deck)["tc_sauron"] {
		t.Fatal("Sauron deveria estar no tema")
	}
	if _, ok := th.Deck.SuperTrunfo(); ok || !th.SpecialDropped {
		t.Errorf("sem carta com a letra A a regra deveria ser retirada")
	}
}

func TestSubsetErrors(t *testing.T) {
	d := realDeck(t)
	cases := []struct {
		name     string
		groups   []string
		tooSmall bool
		want     string
	}{
		{"vazio", []string{}, false, "nenhum grupo"},
		{"desconhecido", []string{"faction:Hobbits"}, false, "desconhecido"},
		{"não combinam", []string{"faction:Anões", "faction:Sombra & Mordor"}, false, "não combinam"},
		{"pequeno", []string{"faction:Anões"}, true, "mínimo"},
		{"muitos", []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"}, false, "no máximo"},
	}
	for _, c := range cases {
		_, err := d.Subset(c.groups)
		var te *ThemeError
		if !errors.As(err, &te) {
			t.Errorf("%s: err = %v", c.name, err)
			continue
		}
		if te.TooSmall != c.tooSmall || !strings.Contains(te.Msg, c.want) {
			t.Errorf("%s: %+v", c.name, te)
		}
	}
}

func TestSubsetRelatedIsSymmetricAndDuplicatesCollapse(t *testing.T) {
	d := realDeck(t)
	// Anões declara Elfos; Elfos também declara Anões, e repetir o id não duplica cartas.
	th, err := d.Subset([]string{"faction:Elfos", "faction:Anões", "faction:Elfos"})
	if err != nil {
		t.Fatal(err)
	}
	if len(th.Deck.Cards) != 12 || len(th.Groups) != 2 {
		t.Errorf("cartas=%d grupos=%v", len(th.Deck.Cards), th.Groups)
	}
	// Só um lado declara: vale mesmo assim.
	only := *d
	only.Groups = []Group{{ID: "faction:Anões", Related: []string{"faction:Elfos"}}}
	if _, err := only.Subset([]string{"faction:Elfos", "faction:Anões"}); err != nil {
		t.Errorf("relação deveria valer nos dois sentidos: %v", err)
	}
}

func TestGroupsValidation(t *testing.T) {
	cases := []struct {
		name string
		f    func(m map[string]any)
		want string
	}{
		{"tag sem grupo", func(m map[string]any) { card(m, 0)["tags"] = []any{"elves"} }, "não tem grupo"},
		{"tag inválida", func(m map[string]any) { card(m, 0)["tags"] = []any{"a:b"} }, "inválida"},
		{"related inexistente", func(m map[string]any) {
			m["groups"] = []any{map[string]any{"id": "faction:Elfos", "related": []any{"nada"}}}
		}, "não existe"},
		{"grupo sem carta", func(m map[string]any) {
			m["groups"] = []any{map[string]any{"id": "orfao", "label": map[string]any{"pt": "O", "en": "O"}}}
		}, "nenhuma carta"},
		{"grupo sem rótulo en", func(m map[string]any) {
			card(m, 0)["tags"] = []any{"x"}
			m["groups"] = []any{map[string]any{"id": "x", "label": map[string]any{"pt": "X"}}}
		}, "falta o rótulo"},
		{"facção inexistente", func(m map[string]any) {
			m["groups"] = []any{map[string]any{"id": "faction:Orcs"}}
		}, "facção desconhecida"},
	}
	for _, c := range cases {
		_, err := Parse(mutate(t, c.f), Options{})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v", c.name, err)
		}
	}
	// Um grupo extra bem formado passa.
	ok := mutate(t, func(m map[string]any) {
		card(m, 0)["tags"] = []any{"x"}
		m["groups"] = []any{map[string]any{"id": "x", "label": map[string]any{"pt": "X", "en": "X"}, "related": []any{"faction:Elfos"}}}
	})
	if _, err := Parse(ok, Options{}); err != nil {
		t.Errorf("grupo válido recusado: %v", err)
	}
}
