package room

import (
	"time"

	"github.com/aquele-dinho/bingedeck/server/internal/deck"
	"github.com/aquele-dinho/bingedeck/server/internal/engine"
)

// Como a partida terminou, em Summary.End. Mais detalhado que State.Reason:
// separa o fim pelo limite de rodadas do fim normal.
const (
	SummaryFinished   = "finished"    // um jogador ficou com todas as cartas (ou ninguém ficou com cartas)
	SummaryRoundLimit = "round-limit" // limite de rodadas: vence quem tem mais cartas
	SummaryForfeit    = EndForfeit
	SummaryAbandoned  = EndAbandoned
)

// Summary é o resumo da partida, enviado no state da fase "over". Todos os
// jogadores recebem os mesmos números. Vive só na memória da sala.
type Summary struct {
	End        string `json:"end"`
	Rounds     int    `json:"rounds"`
	DurationMs int64  `json:"durationMs"`
	// Winners recebem o troféu: um assento, vários num empate, nenhum se a
	// partida terminou sem vencedor.
	Winners    []int          `json:"winners"`
	Ties       int            `json:"ties"`       // rodadas empatadas
	BiggestPot int            `json:"biggestPot"` // maior monte de empate acumulado
	Players    []PlayerStats  `json:"players"`    // um por assento, na ordem dos assentos
	MVP        *CardStats     `json:"mvp,omitempty"`
	Super      *SuperTrunfoSt `json:"superTrunfo,omitempty"`
}

type PlayerStats struct {
	Seat       int `json:"seat"`
	Cards      int `json:"cards"`      // cartas no fim
	RoundsWon  int `json:"roundsWon"`  // rodadas vencidas
	BestStreak int `json:"bestStreak"` // maior sequência de rodadas vencidas
	// FavoriteAttr é o atributo que o jogador mais escolheu (sem contar as
	// escolhas automáticas do servidor); vazio se nunca escolheu.
	FavoriteAttr  string `json:"favoriteAttr,omitempty"`
	FavoriteTimes int    `json:"favoriteTimes,omitempty"`
}

// CardStats: a carta que mais venceu rodadas.
type CardStats struct {
	Card string `json:"card"`
	Wins int    `json:"wins"`
}

// SuperTrunfoSt: como o Super Trunfo se saiu.
type SuperTrunfoSt struct {
	Card   string `json:"card"`
	Played int    `json:"played"` // rodadas em que foi para a mesa
	Wins   int    `json:"wins"`   // venceu sem disputa
	Losses int    `json:"losses"` // perdeu para uma carta com a letra (ex.: A)
}

// gameStats acumula as rodadas de uma partida.
type gameStats struct {
	start      time.Time
	rounds     int
	ties       int
	biggestPot int
	won        []int
	streak     []int
	best       []int
	picks      []map[string]int
	attrOrder  []string // ordem dos atributos no baralho (desempate do favorito)
	cardWins   map[string]int
	cardReach  map[string]int // rodada em que a carta chegou ao número atual de vitórias
	superCard  string
	super      SuperTrunfoSt
}

func newGameStats(d *deck.Deck, players int, start time.Time) *gameStats {
	s := &gameStats{
		start:     start,
		won:       make([]int, players),
		streak:    make([]int, players),
		best:      make([]int, players),
		picks:     make([]map[string]int, players),
		cardWins:  map[string]int{},
		cardReach: map[string]int{},
	}
	for i := range s.picks {
		s.picks[i] = map[string]int{}
	}
	for _, a := range d.Attributes {
		s.attrOrder = append(s.attrOrder, a.Key)
	}
	if st, ok := d.SuperTrunfo(); ok {
		s.superCard = st.Card
		s.super.Card = st.Card
	}
	return s
}

// add registra uma rodada. auto indica que o servidor escolheu o atributo.
func (s *gameStats) add(res engine.RoundResult, auto bool) {
	s.rounds++
	if !auto && res.Chooser >= 0 && res.Chooser < len(s.picks) {
		s.picks[res.Chooser][res.Attribute]++
	}
	if res.Outcome == engine.OutcomeTie {
		s.ties++
	}
	if res.PotAfter > s.biggestPot {
		s.biggestPot = res.PotAfter
	}
	for seat := range s.streak {
		if seat == res.Winner {
			s.won[seat]++
			s.streak[seat]++
			if s.streak[seat] > s.best[seat] {
				s.best[seat] = s.streak[seat]
			}
		} else {
			s.streak[seat] = 0
		}
	}
	for _, p := range res.Played {
		if p.Seat == res.Winner {
			s.cardWins[p.Card]++
			s.cardReach[p.Card] = res.Round
		}
		if s.superCard != "" && p.Card == s.superCard {
			s.super.Played++
			switch res.Outcome {
			case engine.OutcomeSuperTrunfo:
				s.super.Wins++
			case engine.OutcomeLetterBeats:
				s.super.Losses++
			}
		}
	}
}

// summary monta o resumo final. counts são as cartas de cada assento no fim.
func (s *gameStats) summary(end string, winners, counts []int, now time.Time) *Summary {
	sum := &Summary{
		End:        end,
		Rounds:     s.rounds,
		DurationMs: now.Sub(s.start).Milliseconds(),
		Winners:    append([]int{}, winners...),
		Ties:       s.ties,
		BiggestPot: s.biggestPot,
	}
	for seat := range s.won {
		ps := PlayerStats{Seat: seat, RoundsWon: s.won[seat], BestStreak: s.best[seat]}
		if seat < len(counts) {
			ps.Cards = counts[seat]
		}
		for _, a := range s.attrOrder {
			if n := s.picks[seat][a]; n > ps.FavoriteTimes {
				ps.FavoriteAttr, ps.FavoriteTimes = a, n
			}
		}
		sum.Players = append(sum.Players, ps)
	}
	// MVP: mais vitórias; no empate, quem chegou primeiro a esse número.
	for card, wins := range s.cardWins {
		m := sum.MVP
		if m == nil || wins > m.Wins || (wins == m.Wins && s.cardReach[card] < s.cardReach[m.Card]) {
			sum.MVP = &CardStats{Card: card, Wins: wins}
		}
	}
	if s.superCard != "" {
		st := s.super
		sum.Super = &st
	}
	return sum
}
