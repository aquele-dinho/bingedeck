// Package sim joga partidas aleatórias de um baralho para medir o equilíbrio.
// Usado por `bingedeck simulate` (relatório para pessoas) e `bingedeck check-balance` (portão).
package sim

import (
	"fmt"
	"math/rand/v2"
	"sort"

	"github.com/aquele-dinho/bingedeck/server/internal/deck"
	"github.com/aquele-dinho/bingedeck/server/internal/engine"
)

const (
	StrategyRandom = "random"
	StrategySmart  = "smart"
)

type Options struct {
	Players  int
	Games    int
	Seed     uint64
	Strategy string // random ou smart (o melhor atributo da própria carta)
}

type CardWins struct {
	ID string `json:"id"`
	N  int    `json:"n"`
}

type Result struct {
	Players   int        `json:"players"`
	Games     int        `json:"games"`
	Seed      uint64     `json:"seed"`
	Strategy  string     `json:"strategy"`
	Rounds    int        `json:"rounds"` // soma de todas as partidas
	AvgRounds float64    `json:"avgRounds"`
	ByLimit   int        `json:"byLimit"` // partidas encerradas pelo limite de rodadas
	Draws     int        `json:"draws"`
	SeatWins  []int      `json:"seatWins"`
	TopCards  []CardWins `json:"topCards"` // todas as cartas, da que mais vence rodadas para a que menos vence
}

// Run joga opt.Games partidas e devolve as estatísticas.
func Run(d *deck.Deck, opt Options) (*Result, error) {
	if opt.Strategy != StrategyRandom && opt.Strategy != StrategySmart {
		return nil, fmt.Errorf("strategy %q: use random ou smart", opt.Strategy)
	}
	rng := rand.New(rand.NewPCG(opt.Seed, opt.Seed+1))
	byID := map[string]deck.Card{}
	for _, c := range d.Cards {
		byID[c.ID] = c
	}
	// percentile: fração de cartas que esse valor vence no atributo.
	percentile := func(attr deck.Attribute, v int) float64 {
		beats := 0
		for _, c := range d.Cards {
			o := c.Stats[attr.Key]
			if (attr.HigherWins && v > o) || (!attr.HigherWins && v < o) {
				beats++
			}
		}
		return float64(beats) / float64(len(d.Cards))
	}
	choose := func(g *engine.Game) string {
		if opt.Strategy == StrategyRandom {
			return d.Attributes[rng.IntN(len(d.Attributes))].Key
		}
		v, _ := g.View(g.Chooser())
		top := byID[v.TopCard]
		best, bestP := d.Attributes[0].Key, -1.0
		for _, a := range d.Attributes {
			if p := percentile(a, top.Stats[a.Key]); p > bestP {
				best, bestP = a.Key, p
			}
		}
		return best
	}
	res := &Result{Players: opt.Players, Games: opt.Games, Seed: opt.Seed, Strategy: opt.Strategy, SeatWins: make([]int, opt.Players)}
	cardWins := map[string]int{}
	for i := 0; i < opt.Games; i++ {
		g, err := engine.New(d, engine.Options{Players: opt.Players, Seed: rng.Uint64()})
		if err != nil {
			return nil, err
		}
		for !g.Over() {
			r, err := g.Choose(g.Chooser(), choose(g))
			if err != nil {
				return nil, err
			}
			if r.Winner >= 0 {
				for _, p := range r.Played {
					if p.Seat == r.Winner {
						cardWins[p.Card]++
					}
				}
			}
		}
		res.Rounds += g.Round()
		if w := g.Winners(); len(w) != 1 {
			res.Draws++
		} else {
			res.SeatWins[w[0]]++
		}
		if g.Round() >= engine.DefaultMaxRounds {
			res.ByLimit++
		}
	}
	if opt.Games > 0 {
		res.AvgRounds = float64(res.Rounds) / float64(opt.Games)
	}
	for _, c := range d.Cards {
		res.TopCards = append(res.TopCards, CardWins{ID: c.ID, N: cardWins[c.ID]})
	}
	sort.SliceStable(res.TopCards, func(i, j int) bool {
		if res.TopCards[i].N != res.TopCards[j].N {
			return res.TopCards[i].N > res.TopCards[j].N
		}
		return res.TopCards[i].ID < res.TopCards[j].ID
	})
	return res, nil
}
