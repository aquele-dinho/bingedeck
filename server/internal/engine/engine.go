// Package engine implementa as regras do Super Trunfo (docs/regras.md).
//
// O motor é puro: sem rede, sem relógio e sem aleatoriedade escondida. Toda a
// sorte vem da semente passada em New, então a mesma semente reproduz a mesma
// partida. Cada jogador só enxerga a partida pela View do próprio assento.
package engine

import (
	"errors"
	"fmt"
	"math/rand/v2"

	"github.com/aquele-dinho/bingedeck/server/internal/deck"
)

const (
	MinPlayers       = 2
	MaxPlayers       = 4
	DefaultMaxRounds = 200
)

var (
	ErrGameOver    = errors.New("a partida já terminou")
	ErrNotYourTurn = errors.New("não é a sua vez de escolher")
	ErrUnknownAttr = errors.New("atributo desconhecido")
	ErrBadSeat     = errors.New("assento inválido")
)

type Options struct {
	Players   int
	Seed      uint64
	MaxRounds int // 0 = DefaultMaxRounds
}

// Outcome descreve como uma rodada foi decidida.
type Outcome string

const (
	OutcomeAttribute   Outcome = "attribute"    // maior/menor valor do atributo
	OutcomeSuperTrunfo Outcome = "super-trunfo" // Super Trunfo venceu sem disputa
	OutcomeLetterBeats Outcome = "letter-beats" // cartas com a letra derrotaram o Super Trunfo
	OutcomeTie         Outcome = "tie"          // empate: cartas foram para o monte de empate
)

type Played struct {
	Seat int    `json:"seat"`
	Card string `json:"card"`
	// Value é o valor do atributo escolhido nesta carta.
	Value int `json:"value"`
	// Contender indica se a carta disputou a comparação de atributo.
	Contender bool `json:"contender"`
}

type RoundResult struct {
	Round     int      `json:"round"`
	Chooser   int      `json:"chooser"`
	Attribute string   `json:"attribute"`
	Played    []Played `json:"played"`
	Outcome   Outcome  `json:"outcome"`
	// Winner é -1 em caso de empate.
	Winner     int   `json:"winner"`
	PotAfter   int   `json:"potAfter"`
	Eliminated []int `json:"eliminated,omitempty"`
}

type Game struct {
	deck      *deck.Deck
	cards     map[string]deck.Card
	piles     [][]string // piles[seat][0] é o topo
	pot       []string
	chooser   int
	round     int
	maxRounds int
	over      bool
	winners   []int
	byLimit   bool // terminou pelo limite de rodadas
	last      *RoundResult
}

// New embaralha, distribui e sorteia quem começa.
func New(d *deck.Deck, opt Options) (*Game, error) {
	if opt.Players < MinPlayers || opt.Players > MaxPlayers {
		return nil, fmt.Errorf("número de jogadores %d fora de %d–%d", opt.Players, MinPlayers, MaxPlayers)
	}
	if len(d.Cards) < opt.Players {
		return nil, fmt.Errorf("o baralho tem %d cartas, poucas para %d jogadores", len(d.Cards), opt.Players)
	}
	maxRounds := opt.MaxRounds
	if maxRounds <= 0 {
		maxRounds = DefaultMaxRounds
	}
	rng := rand.New(rand.NewPCG(opt.Seed, opt.Seed^0x9e3779b97f4a7c15))

	order := make([]string, len(d.Cards))
	cards := make(map[string]deck.Card, len(d.Cards))
	for i, c := range d.Cards {
		order[i] = c.ID
		cards[c.ID] = c
	}
	rng.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })

	piles := make([][]string, opt.Players)
	for i, id := range order {
		piles[i%opt.Players] = append(piles[i%opt.Players], id)
	}
	return &Game{
		deck:      d,
		cards:     cards,
		piles:     piles,
		chooser:   rng.IntN(opt.Players),
		maxRounds: maxRounds,
	}, nil
}

func (g *Game) Players() int { return len(g.piles) }
func (g *Game) Over() bool   { return g.over }
func (g *Game) Round() int   { return g.round }
func (g *Game) Chooser() int { return g.chooser }

// Winners devolve os vencedores: um assento, ou vários em caso de empate final,
// ou nenhum se todos ficaram sem cartas.
func (g *Game) Winners() []int { return append([]int(nil), g.winners...) }

// ReachedRoundLimit diz se a partida terminou pelo limite de rodadas (vence
// quem tem mais cartas), e não porque sobrou um só jogador com cartas.
func (g *Game) ReachedRoundLimit() bool { return g.byLimit }

// Count devolve quantas cartas o assento tem no monte.
func (g *Game) Count(seat int) int { return len(g.piles[seat]) }
func (g *Game) Pot() int           { return len(g.pot) }

// TotalCards soma montes e monte de empate (deve ser sempre o tamanho do baralho).
func (g *Game) TotalCards() int {
	n := len(g.pot)
	for _, p := range g.piles {
		n += len(p)
	}
	return n
}

func (g *Game) active() []int {
	var a []int
	for s, p := range g.piles {
		if len(p) > 0 {
			a = append(a, s)
		}
	}
	return a
}

// Choose joga uma rodada: o assento que tem a vez escolhe o atributo.
func (g *Game) Choose(seat int, attr string) (RoundResult, error) {
	if g.over {
		return RoundResult{}, ErrGameOver
	}
	if seat < 0 || seat >= len(g.piles) {
		return RoundResult{}, ErrBadSeat
	}
	if seat != g.chooser {
		return RoundResult{}, ErrNotYourTurn
	}
	a, ok := g.deck.Attribute(attr)
	if !ok {
		return RoundResult{}, fmt.Errorf("%w: %q", ErrUnknownAttr, attr)
	}

	g.round++
	res := RoundResult{Round: g.round, Chooser: seat, Attribute: attr, Winner: -1}

	// Cada jogador ativo põe a carta do topo na mesa, em ordem de assento.
	for _, s := range g.active() {
		id := g.piles[s][0]
		g.piles[s] = g.piles[s][1:]
		res.Played = append(res.Played, Played{Seat: s, Card: id, Value: g.cards[id].Stats[attr]})
	}

	// Quem disputa a comparação de atributo?
	contenders := make([]int, 0, len(res.Played)) // índices em res.Played
	superIdx := -1
	if st, ok := g.deck.SuperTrunfo(); ok {
		for i, p := range res.Played {
			if p.Card == st.Card {
				superIdx = i
			}
		}
		if superIdx >= 0 {
			for i, p := range res.Played {
				if i != superIdx && g.cards[p.Card].Letter() == st.LosesToLetter {
					contenders = append(contenders, i)
				}
			}
			if len(contenders) == 0 {
				res.Outcome = OutcomeSuperTrunfo
				res.Winner = res.Played[superIdx].Seat
			} else {
				res.Outcome = OutcomeLetterBeats
			}
		}
	}
	if superIdx < 0 {
		for i := range res.Played {
			contenders = append(contenders, i)
		}
		res.Outcome = OutcomeAttribute
	}

	if res.Outcome != OutcomeSuperTrunfo {
		best := []int{}
		for _, i := range contenders {
			res.Played[i].Contender = true
			if len(best) == 0 {
				best = []int{i}
				continue
			}
			v, bv := res.Played[i].Value, res.Played[best[0]].Value
			better := v > bv
			if !a.HigherWins {
				better = v < bv
			}
			if better {
				best = []int{i}
			} else if v == bv {
				best = append(best, i)
			}
		}
		if len(best) == 1 {
			res.Winner = res.Played[best[0]].Seat
		} else {
			res.Outcome = OutcomeTie
		}
	} else {
		res.Played[superIdx].Contender = true
	}

	if res.Winner >= 0 {
		// Ordem embaixo do monte: carta do vencedor, as dos outros em ordem de
		// assento a partir do vencedor, depois o monte de empate.
		won := make([]string, 0, len(res.Played)+len(g.pot))
		start := 0
		for i, p := range res.Played {
			if p.Seat == res.Winner {
				start = i
			}
		}
		for k := range res.Played {
			won = append(won, res.Played[(start+k)%len(res.Played)].Card)
		}
		won = append(won, g.pot...)
		g.pot = nil
		g.piles[res.Winner] = append(g.piles[res.Winner], won...)
		g.chooser = res.Winner
	} else {
		for _, p := range res.Played {
			g.pot = append(g.pot, p.Card)
		}
	}
	res.PotAfter = len(g.pot)

	for _, p := range res.Played {
		if len(g.piles[p.Seat]) == 0 {
			res.Eliminated = append(res.Eliminated, p.Seat)
		}
	}

	g.finishIfDone()
	if !g.over && len(g.piles[g.chooser]) == 0 {
		g.chooser = g.nextActive(g.chooser)
	}
	g.last = &res
	return res, nil
}

// End encerra a partida antes do fim pelas regras (por exemplo, quando os
// outros jogadores abandonam). winners pode ser vazio: partida sem vencedor.
// Não faz nada se a partida já terminou.
func (g *Game) End(winners []int) {
	if g.over {
		return
	}
	g.over = true
	g.winners = nil
	for _, s := range winners {
		if s >= 0 && s < len(g.piles) {
			g.winners = append(g.winners, s)
		}
	}
}

func (g *Game) nextActive(from int) int {
	n := len(g.piles)
	for k := 1; k <= n; k++ {
		s := (from + k) % n
		if len(g.piles[s]) > 0 {
			return s
		}
	}
	return from
}

func (g *Game) finishIfDone() {
	act := g.active()
	switch {
	case len(act) == 0:
		g.over, g.winners = true, nil
	case len(act) == 1:
		s := act[0]
		g.piles[s] = append(g.piles[s], g.pot...)
		g.pot = nil
		g.over, g.winners = true, []int{s}
	case g.round >= g.maxRounds:
		most := -1
		for _, s := range act {
			switch c := len(g.piles[s]); {
			case c > most:
				most, g.winners = c, []int{s}
			case c == most:
				g.winners = append(g.winners, s)
			}
		}
		g.over, g.byLimit = true, true
	}
}

// View é o que um assento pode ver. Nunca inclui a ordem dos montes.
type View struct {
	Seat      int          `json:"seat"`
	Round     int          `json:"round"`
	Chooser   int          `json:"chooser"`
	YourTurn  bool         `json:"yourTurn"`
	TopCard   string       `json:"topCard,omitempty"`
	Counts    []int        `json:"counts"`
	Pot       int          `json:"pot"`
	Over      bool         `json:"over"`
	Winners   []int        `json:"winners,omitempty"`
	LastRound *RoundResult `json:"lastRound,omitempty"`
	DeckID    string       `json:"deckId"`
	DeckVer   string       `json:"deckVersion"`
}

func (g *Game) View(seat int) (View, error) {
	if seat < 0 || seat >= len(g.piles) {
		return View{}, ErrBadSeat
	}
	v := View{
		Seat:     seat,
		Round:    g.round,
		Chooser:  g.chooser,
		YourTurn: !g.over && g.chooser == seat,
		Pot:      len(g.pot),
		Over:     g.over,
		Winners:  g.Winners(),
		DeckID:   g.deck.ID,
		DeckVer:  g.deck.Version,
	}
	if g.last != nil {
		// Cópia: quem recebe a View não consegue alterar o estado da partida.
		lr := *g.last
		lr.Played = append([]Played(nil), g.last.Played...)
		lr.Eliminated = append([]int(nil), g.last.Eliminated...)
		v.LastRound = &lr
	}
	if len(g.piles[seat]) > 0 && !g.over {
		v.TopCard = g.piles[seat][0]
	}
	for _, p := range g.piles {
		v.Counts = append(v.Counts, len(p))
	}
	return v, nil
}
