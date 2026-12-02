package engine

import (
	"math/rand/v2"
	"os"
	"reflect"
	"testing"

	"github.com/aquele-dinho/bingedeck/server/internal/deck"
)

// miniDeck: atributo "forca" (maior vence) e "peso" (menor vence).
// "st" é o Super Trunfo e perde para cartas com a letra A.
func miniDeck(cards ...deck.Card) *deck.Deck {
	return &deck.Deck{
		Format: deck.Format, ID: "teste", Version: "1.0.0", DefaultLanguage: "pt",
		Title: map[string]string{"pt": "Teste"},
		Attributes: []deck.Attribute{
			{Key: "forca", Label: "Força", Short: "F", HigherWins: true},
			{Key: "peso", Label: "Peso", Short: "P", HigherWins: false},
		},
		Rules: deck.Rules{Tie: "pot", Special: []deck.SpecialRule{{Type: "super-trunfo", Card: "st", LosesToLetter: "A"}}},
		Cards: cards,
	}
}

func c(id, code string, forca, peso int) deck.Card {
	return deck.Card{ID: id, Code: code, Name: id, Stats: map[string]int{"forca": forca, "peso": peso}}
}

// fixed monta uma partida com montes definidos à mão (sem embaralhar).
func fixed(d *deck.Deck, chooser int, piles ...[]string) *Game {
	cards := map[string]deck.Card{}
	for _, k := range d.Cards {
		cards[k.ID] = k
	}
	return &Game{deck: d, cards: cards, piles: piles, chooser: chooser, maxRounds: DefaultMaxRounds}
}

func TestAttributeHigherAndLowerWins(t *testing.T) {
	d := miniDeck(c("a", "1B", 50, 10), c("b", "1C", 40, 5), c("x", "2B", 1, 1), c("y", "2C", 1, 1))
	g := fixed(d, 0, []string{"a", "x"}, []string{"b", "y"})
	r, err := g.Choose(0, "forca")
	if err != nil || r.Winner != 0 || r.Outcome != OutcomeAttribute {
		t.Fatalf("forca: %+v %v", r, err)
	}
	// "a" ganhou e foi para baixo do monte 0, seguida de "b": monte 0 = x, a, b
	if !reflect.DeepEqual(g.piles[0], []string{"x", "a", "b"}) {
		t.Fatalf("monte 0 = %v", g.piles[0])
	}

	g = fixed(d, 1, []string{"a"}, []string{"b"})
	r, _ = g.Choose(1, "peso")
	if r.Winner != 1 {
		t.Fatalf("peso (menor vence): vencedor %d", r.Winner)
	}
	if !g.Over() || !reflect.DeepEqual(g.Winners(), []int{1}) {
		t.Fatalf("fim: over=%v winners=%v", g.Over(), g.Winners())
	}
}

func TestSuperTrunfoBeatsAllButLetter(t *testing.T) {
	d := miniDeck(c("st", "3A", 1, 99), c("forte", "1B", 99, 1), c("letraA", "2A", 0, 99))

	g := fixed(d, 1, []string{"st"}, []string{"forte"})
	r, _ := g.Choose(1, "forca")
	if r.Outcome != OutcomeSuperTrunfo || r.Winner != 0 {
		t.Fatalf("super trunfo deveria vencer: %+v", r)
	}

	g = fixed(d, 0, []string{"st"}, []string{"letraA"})
	r, _ = g.Choose(0, "forca")
	if r.Outcome != OutcomeLetterBeats || r.Winner != 1 {
		t.Fatalf("carta A deveria vencer o super trunfo: %+v", r)
	}

	// Com 3 jogadores: só a carta A disputa; a carta forte (1B) não.
	g = fixed(d, 0, []string{"st"}, []string{"letraA"}, []string{"forte"})
	r, _ = g.Choose(0, "forca")
	if r.Winner != 1 {
		t.Fatalf("com A na mesa, só cartas A disputam: %+v", r)
	}
}

func TestTieGoesToPotAndChooserRepeats(t *testing.T) {
	d := miniDeck(c("a", "1B", 50, 1), c("b", "1C", 50, 2), c("c", "1D", 10, 3), c("e", "2B", 90, 4))
	g := fixed(d, 0, []string{"a", "c"}, []string{"b", "e"})
	r, _ := g.Choose(0, "forca")
	if r.Outcome != OutcomeTie || r.Winner != -1 || g.Pot() != 2 || g.Chooser() != 0 {
		t.Fatalf("empate: %+v pot=%d chooser=%d", r, g.Pot(), g.Chooser())
	}
	r, _ = g.Choose(0, "forca")
	if r.Winner != 1 || g.Pot() != 0 {
		t.Fatalf("vencedor leva o monte: %+v pot=%d", r, g.Pot())
	}
	if !g.Over() || g.Count(1) != 4 {
		t.Fatalf("jogador 1 deveria ter as 4 cartas: %d", g.Count(1))
	}
}

func TestAllEmptyAfterTieIsDraw(t *testing.T) {
	d := miniDeck(c("a", "1B", 50, 1), c("b", "1C", 50, 2))
	g := fixed(d, 0, []string{"a"}, []string{"b"})
	g.Choose(0, "forca")
	if !g.Over() || len(g.Winners()) != 0 {
		t.Fatalf("esperado empate geral: over=%v winners=%v", g.Over(), g.Winners())
	}
}

func TestChooserEliminatedPassesTurn(t *testing.T) {
	d := miniDeck(c("a", "1B", 50, 1), c("b", "1C", 50, 2), c("x", "1D", 1, 1), c("y", "2B", 2, 2), c("z", "2C", 3, 3))
	// Jogador 0 tem uma carta, empata com o 1 e sai; o 2 tem carta mais fraca.
	g := fixed(d, 0, []string{"a"}, []string{"b", "y"}, []string{"x", "z"})
	r, _ := g.Choose(0, "forca")
	if r.Outcome != OutcomeTie || g.Count(0) != 0 || g.Chooser() != 1 {
		t.Fatalf("vez deveria passar ao 1: %+v chooser=%d", r, g.Chooser())
	}
	if !reflect.DeepEqual(r.Eliminated, []int{0}) {
		t.Fatalf("eliminados = %v", r.Eliminated)
	}
}

func TestMaxRounds(t *testing.T) {
	d := miniDeck(c("a", "1B", 50, 1), c("b", "1C", 40, 2), c("x", "1D", 1, 1), c("y", "2B", 60, 2))
	g := fixed(d, 0, []string{"a", "x"}, []string{"b", "y"})
	g.maxRounds = 1
	g.Choose(0, "forca")
	if !g.Over() || !reflect.DeepEqual(g.Winners(), []int{0}) || !g.ReachedRoundLimit() {
		t.Fatalf("limite de rodadas: over=%v winners=%v limite=%v", g.Over(), g.Winners(), g.ReachedRoundLimit())
	}

	// Fim normal (um jogador com todas as cartas) não é limite de rodadas.
	g = fixed(d, 0, []string{"a"}, []string{"b"})
	g.Choose(0, "forca")
	if !g.Over() || g.ReachedRoundLimit() {
		t.Fatalf("fim normal: over=%v limite=%v", g.Over(), g.ReachedRoundLimit())
	}
}

func TestErrors(t *testing.T) {
	d := miniDeck(c("a", "1B", 50, 1), c("b", "1C", 40, 2))
	g := fixed(d, 0, []string{"a"}, []string{"b"})
	if _, err := g.Choose(1, "forca"); err != ErrNotYourTurn {
		t.Errorf("vez errada: %v", err)
	}
	if _, err := g.Choose(0, "sorte"); err == nil {
		t.Error("atributo desconhecido aceito")
	}
	if _, err := g.Choose(7, "forca"); err != ErrBadSeat {
		t.Errorf("assento inválido: %v", err)
	}
	g.Choose(0, "forca")
	if _, err := g.Choose(0, "forca"); err != ErrGameOver {
		t.Errorf("partida encerrada: %v", err)
	}
}

func TestViewHidesOtherPiles(t *testing.T) {
	d := miniDeck(c("a", "1B", 50, 1), c("b", "1C", 40, 2), c("x", "1D", 1, 1), c("y", "2B", 60, 2))
	g := fixed(d, 0, []string{"a", "x"}, []string{"b", "y"})
	v, _ := g.View(1)
	if v.TopCard != "b" || v.YourTurn || !reflect.DeepEqual(v.Counts, []int{2, 2}) {
		t.Fatalf("view: %+v", v)
	}
}

func realDeck(t testing.TB) *deck.Deck {
	t.Helper()
	b, err := os.ReadFile("../../../site/aneis-de-poder/data/deck.json")
	if err != nil {
		t.Fatal(err)
	}
	d, err := deck.Parse(b, deck.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// Propriedades em muitas partidas aleatórias com o baralho real:
// as cartas nunca somem nem duplicam, e toda partida termina.
func TestRandomGamesInvariants(t *testing.T) {
	d := realDeck(t)
	n := 3000
	if testing.Short() {
		n = 300
	}
	rng := rand.New(rand.NewPCG(1, 2))
	for i := 0; i < n; i++ {
		players := MinPlayers + i%(MaxPlayers-MinPlayers+1)
		g, err := New(d, Options{Players: players, Seed: rng.Uint64()})
		if err != nil {
			t.Fatal(err)
		}
		for !g.Over() {
			attr := d.Attributes[rng.IntN(len(d.Attributes))].Key
			if _, err := g.Choose(g.Chooser(), attr); err != nil {
				t.Fatalf("partida %d rodada %d: %v", i, g.Round(), err)
			}
			if got := g.TotalCards(); got != len(d.Cards) {
				t.Fatalf("partida %d rodada %d: %d cartas no total", i, g.Round(), got)
			}
			if g.Round() > DefaultMaxRounds {
				t.Fatalf("partida %d passou do limite de rodadas", i)
			}
		}
		seen := map[string]bool{}
		for _, p := range g.piles {
			for _, id := range p {
				if seen[id] {
					t.Fatalf("carta %s duplicada", id)
				}
				seen[id] = true
			}
		}
	}
}

func TestSameSeedSameGame(t *testing.T) {
	d := realDeck(t)
	play := func() []RoundResult {
		g, _ := New(d, Options{Players: 3, Seed: 42})
		var rs []RoundResult
		for !g.Over() {
			r, _ := g.Choose(g.Chooser(), d.Attributes[g.Round()%len(d.Attributes)].Key)
			rs = append(rs, r)
		}
		return rs
	}
	if !reflect.DeepEqual(play(), play()) {
		t.Fatal("mesma semente gerou partidas diferentes")
	}
}

func TestDealIsBalanced(t *testing.T) {
	d := realDeck(t)
	g, _ := New(d, Options{Players: 3, Seed: 7})
	if got := []int{g.Count(0), g.Count(1), g.Count(2)}; !reflect.DeepEqual(got, []int{10, 9, 9}) {
		t.Fatalf("distribuição = %v", got)
	}
}

func TestEndEarly(t *testing.T) {
	d := miniDeck(c("a1", "1A", 10, 1), c("b1", "1B", 5, 1))
	g := fixed(d, 0, []string{"a1"}, []string{"b1"})
	g.End([]int{1, 7})
	if !g.Over() || !reflect.DeepEqual(g.Winners(), []int{1}) {
		t.Fatalf("over=%v winners=%v", g.Over(), g.Winners())
	}
	if _, err := g.Choose(0, "forca"); err != ErrGameOver {
		t.Fatalf("jogada depois do fim: %v", err)
	}
	g.End(nil) // já terminou: não muda nada
	if !reflect.DeepEqual(g.Winners(), []int{1}) {
		t.Fatalf("vencedores mudaram: %v", g.Winners())
	}
	v, _ := g.View(1)
	if !v.Over || v.YourTurn || v.TopCard != "" {
		t.Fatalf("view depois do fim: %+v", v)
	}

	h := fixed(d, 0, []string{"a1"}, []string{"b1"})
	h.End(nil)
	if !h.Over() || len(h.Winners()) != 0 {
		t.Fatalf("sem vencedor: over=%v winners=%v", h.Over(), h.Winners())
	}
}
