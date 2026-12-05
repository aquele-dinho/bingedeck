package sim

import (
	"context"
	"reflect"
	"testing"

	"github.com/aquele-dinho/bingedeck/server/internal/deck"
)

func load(t *testing.T) *deck.Deck {
	t.Helper()
	l, err := deck.Load(context.Background(), deck.DirSource{Root: "../../../site"}, "aneis-de-poder", deck.Options{ArtHosts: []string{"aquele-dinho.github.io"}})
	if err != nil {
		t.Fatal(err)
	}
	return l.Deck
}

func TestRunIsDeterministic(t *testing.T) {
	d := load(t)
	opt := Options{Players: 3, Games: 50, Seed: 7, Strategy: StrategySmart}
	a, err := Run(d, opt)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Run(d, opt)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("mesma semente deveria dar o mesmo resultado")
	}
	if len(a.TopCards) != len(d.Cards) || a.TopCards[0].N < a.TopCards[len(a.TopCards)-1].N {
		t.Errorf("TopCards fora de ordem ou incompleto: %v", a.TopCards[:3])
	}
	won := 0
	for _, n := range a.SeatWins {
		won += n
	}
	if won+a.Draws != a.Games {
		t.Errorf("vitórias %d + empates %d != partidas %d", won, a.Draws, a.Games)
	}
}

func TestRunRejectsUnknownStrategy(t *testing.T) {
	if _, err := Run(load(t), Options{Players: 2, Games: 1, Strategy: "x"}); err == nil {
		t.Fatal("estratégia inválida deveria falhar")
	}
}
