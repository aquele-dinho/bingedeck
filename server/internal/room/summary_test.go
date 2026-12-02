package room

import (
	"reflect"
	"testing"
	"time"

	"github.com/aquele-dinho/bingedeck/server/internal/deck"
	"github.com/aquele-dinho/bingedeck/server/internal/engine"
)

func statsDeck() *deck.Deck {
	return &deck.Deck{
		Attributes: []deck.Attribute{{Key: "forca"}, {Key: "peso"}},
		Rules:      deck.Rules{Special: []deck.SpecialRule{{Type: "super-trunfo", Card: "st", LosesToLetter: "A"}}},
	}
}

func round(n, chooser, winner int, attr string, outcome engine.Outcome, pot int, played ...string) engine.RoundResult {
	r := engine.RoundResult{Round: n, Chooser: chooser, Winner: winner, Attribute: attr, Outcome: outcome, PotAfter: pot}
	for seat, card := range played {
		r.Played = append(r.Played, engine.Played{Seat: seat, Card: card})
	}
	return r
}

func TestGameStatsSummary(t *testing.T) {
	t0 := time.Unix(1000, 0)
	s := newGameStats(statsDeck(), 2, t0)
	s.add(round(1, 0, 0, "forca", engine.OutcomeAttribute, 0, "a", "b"), false)
	s.add(round(2, 0, 0, "peso", engine.OutcomeAttribute, 0, "c", "d"), false)
	s.add(round(3, 0, -1, "peso", engine.OutcomeTie, 2, "e", "f"), false)
	s.add(round(4, 0, -1, "forca", engine.OutcomeTie, 4, "g", "h"), true) // automática: não conta no favorito
	s.add(round(5, 0, 1, "peso", engine.OutcomeLetterBeats, 0, "st", "b"), false)
	s.add(round(6, 1, 1, "forca", engine.OutcomeAttribute, 0, "a", "b"), false)
	s.add(round(7, 1, 0, "forca", engine.OutcomeSuperTrunfo, 0, "st", "x"), false)
	s.add(round(8, 0, 0, "forca", engine.OutcomeAttribute, 0, "a", "y"), true)

	got := s.summary(SummaryRoundLimit, []int{0}, []int{20, 12}, t0.Add(95*time.Second))
	want := &Summary{
		End: SummaryRoundLimit, Rounds: 8, DurationMs: 95000, Winners: []int{0}, Ties: 2, BiggestPot: 4,
		Players: []PlayerStats{
			// Assento 0: venceu 1, 2, 7, 8 (sequência 2); escolheu forca 2× e peso 3× (a 4 e a 8 foram automáticas).
			{Seat: 0, Cards: 20, RoundsWon: 4, BestStreak: 2, FavoriteAttr: "peso", FavoriteTimes: 3},
			// Assento 1: venceu 5 e 6; escolheu forca 2× (rodadas 6 e 7).
			{Seat: 1, Cards: 12, RoundsWon: 2, BestStreak: 2, FavoriteAttr: "forca", FavoriteTimes: 2},
		},
		// "b" e "a" venceram 2 vezes cada; "b" chegou a 2 na rodada 6, "a" só na 8.
		MVP:   &CardStats{Card: "b", Wins: 2},
		Super: &SuperTrunfoSt{Card: "st", Played: 2, Wins: 1, Losses: 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("resumo:\n got %+v\nwant %+v", got, want)
	}
}

func TestGameStatsFavoriteTieUsesDeckOrder(t *testing.T) {
	s := newGameStats(statsDeck(), 2, time.Unix(0, 0))
	s.add(round(1, 0, 0, "peso", engine.OutcomeAttribute, 0, "a", "b"), false)
	s.add(round(2, 0, 0, "forca", engine.OutcomeAttribute, 0, "a", "b"), false)
	sum := s.summary(SummaryFinished, []int{0}, []int{2, 0}, time.Unix(0, 0))
	if p := sum.Players[0]; p.FavoriteAttr != "forca" || p.FavoriteTimes != 1 {
		t.Fatalf("favorito %q ×%d, esperado forca (primeiro do baralho)", p.FavoriteAttr, p.FavoriteTimes)
	}
	if p := sum.Players[1]; p.FavoriteAttr != "" || p.RoundsWon != 0 || p.BestStreak != 0 {
		t.Fatalf("assento 1 sem escolhas nem vitórias: %+v", p)
	}
}

func TestGameStatsNoWinnerNoTrophy(t *testing.T) {
	s := newGameStats(&deck.Deck{}, 3, time.Unix(0, 0))
	sum := s.summary(SummaryAbandoned, nil, []int{5, 5, 5}, time.Unix(0, 0))
	if sum.Winners == nil || len(sum.Winners) != 0 {
		t.Fatalf("sem vencedor deve ser lista vazia (não null): %#v", sum.Winners)
	}
	if sum.MVP != nil || sum.Super != nil {
		t.Fatalf("sem rodadas nem Super Trunfo no baralho: %+v", sum)
	}
}

// Partida inteira pela sala: o resumo chega a todos, igual, e fecha as contas.
func TestSummaryAfterFullGame(t *testing.T) {
	r, ps := startRoom(t, 3, Timeouts{})
	for i := 0; i < engine.DefaultMaxRounds+1; i++ {
		st := ps[0].state()
		if st.Room.Phase == PhaseOver {
			break
		}
		if err := r.Choose(st.Game.Chooser, r.Deck.Deck.Attributes[i%len(r.Deck.Deck.Attributes)].Key); err != nil {
			t.Fatal(err)
		}
	}
	st := waitOver(t, ps[0], time.Second)
	sum := st.Summary
	if sum == nil {
		t.Fatal("state final sem summary")
	}
	for _, p := range ps[1:] {
		if !reflect.DeepEqual(p.state().Summary, sum) {
			t.Fatalf("resumos diferentes entre jogadores")
		}
	}
	if sum.Rounds != st.Game.Round || !reflect.DeepEqual(sum.Winners, append([]int{}, st.Game.Winners...)) {
		t.Fatalf("rodadas %d/%d, vencedores %v/%v", sum.Rounds, st.Game.Round, sum.Winners, st.Game.Winners)
	}
	withCards := 0
	for _, n := range st.Game.Counts {
		if n > 0 {
			withCards++
		}
	}
	wantEnd := SummaryFinished
	if withCards > 1 {
		wantEnd = SummaryRoundLimit
	}
	if sum.End != wantEnd {
		t.Fatalf("fim %q, esperado %q", sum.End, wantEnd)
	}
	won, cards := sum.Ties, st.Game.Pot
	for i, p := range sum.Players {
		won += p.RoundsWon
		cards += p.Cards
		if p.Seat != i || p.Cards != st.Game.Counts[i] {
			t.Fatalf("assento %d: %+v (contagem %d)", i, p, st.Game.Counts[i])
		}
	}
	if won != sum.Rounds || cards != len(r.Deck.Deck.Cards) {
		t.Fatalf("vitórias+empates %d ≠ rodadas %d, ou cartas %d ≠ %d", won, sum.Rounds, cards, len(r.Deck.Deck.Cards))
	}
	if sum.MVP == nil || sum.MVP.Wins < 1 || sum.Super == nil {
		t.Fatalf("MVP %+v, Super Trunfo %+v", sum.MVP, sum.Super)
	}

	// Revanche: o resumo some durante a partida nova.
	for i := range ps {
		_ = r.Rematch(i)
	}
	if s := inspect(t, r, func() *Summary { return r.summary }); s != nil {
		t.Fatal("resumo antigo durante a revanche")
	}
	if st := ps[0].state(); st.Summary != nil || st.Room.Phase != PhasePlaying {
		t.Fatalf("revanche: fase %q, resumo %v", st.Room.Phase, st.Summary)
	}
}

func TestSummaryOnForfeit(t *testing.T) {
	r, ps := startRoom(t, 2, Timeouts{})
	st := ps[0].state()
	if err := r.Choose(st.Game.Chooser, r.Deck.Deck.Attributes[0].Key); err != nil {
		t.Fatal(err)
	}
	r.Leave(1, ps[1])
	st = waitOver(t, ps[0], time.Second)
	if st.Summary == nil || st.Summary.End != SummaryForfeit || st.Summary.Rounds != 1 || !reflect.DeepEqual(st.Summary.Winners, []int{0}) {
		t.Fatalf("resumo %+v", st.Summary)
	}
}
