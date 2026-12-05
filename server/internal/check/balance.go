package check

import (
	"fmt"

	"github.com/aquele-dinho/bingedeck/server/internal/deck"
	"github.com/aquele-dinho/bingedeck/server/internal/engine"
	"github.com/aquele-dinho/bingedeck/server/internal/sim"
)

// Thresholds são os limites do portão de equilíbrio, calibrados no baralho dos Anéis de Poder
// (~68 rodadas, 3% no limite) e no rascunho de Star Wars (~65 rodadas, ≤3,5%). Ver skill guide-deck.
type Thresholds struct {
	MinRounds    float64 // média de rodadas por partida
	MaxRounds    float64
	MaxCapShare  float64 // fração de partidas que acabam no limite de rodadas
	MaxTopRatio  float64 // vitórias de rodada da carta nº 1 sobre as da nº 5
	MaxSeatShare float64 // 2 jogadores: maior fração de vitórias de um assento
	MinCards     int     // abaixo disto o portão não se aplica (baralho de esqueleto)
}

func DefaultThresholds() Thresholds {
	return Thresholds{MinRounds: 45, MaxRounds: 90, MaxCapShare: 0.05, MaxTopRatio: 1.5, MaxSeatShare: 0.53, MinCards: 20}
}

type BalanceOptions struct {
	Games   int
	Seed    uint64
	Players []int
	T       Thresholds
}

func DefaultBalanceOptions() BalanceOptions {
	return BalanceOptions{Games: 5000, Seed: 42, Players: []int{2, 3, 4}, T: DefaultThresholds()}
}

// Balance joga partidas com semente fixa para 2, 3 e 4 jogadores e confere os limites.
func Balance(b *Bundle, opt BalanceOptions) *Report {
	r := newReport("check-balance", b.ID)
	d, err := deck.Parse(b.DeckRaw, deck.Options{ArtHosts: []string{"aquele-dinho.github.io"}})
	if err != nil {
		r.errorf("deck", b.DeckPath, "baralho inválido: %v", err)
		return r.finish()
	}
	if len(d.Cards) < opt.T.MinCards {
		r.warnf("balance", b.DeckPath, "só %d carta(s): o portão de equilíbrio vale a partir de %d, nada foi simulado", len(d.Cards), opt.T.MinCards)
		return r.finish()
	}
	metrics := map[string]any{}
	for _, n := range opt.Players {
		where := fmt.Sprintf("%d jogadores", n)
		res, err := sim.Run(d, sim.Options{Players: n, Games: opt.Games, Seed: opt.Seed, Strategy: sim.StrategySmart})
		if err != nil {
			r.errorf("balance", where, "%v", err)
			continue
		}
		cap := float64(res.ByLimit) / float64(res.Games)
		m := map[string]any{"games": res.Games, "seed": res.Seed, "avgRounds": round2(res.AvgRounds), "capShare": round2(cap), "draws": res.Draws, "seatWins": res.SeatWins, "topCards": res.TopCards[:min(5, len(res.TopCards))]}
		if res.AvgRounds < opt.T.MinRounds || res.AvgRounds > opt.T.MaxRounds {
			r.errorf("rounds", where, "média de %.1f rodadas, esperado entre %.0f e %.0f (ajuste os atributos para partidas mais curtas ou mais longas)", res.AvgRounds, opt.T.MinRounds, opt.T.MaxRounds)
		}
		if cap > opt.T.MaxCapShare {
			r.errorf("cap", where, "%.1f%% das partidas acabam no limite de %d rodadas (máximo %.0f%%)", cap*100, engine.DefaultMaxRounds, opt.T.MaxCapShare*100)
		}
		if len(res.TopCards) >= 5 && res.TopCards[4].N > 0 {
			ratio := float64(res.TopCards[0].N) / float64(res.TopCards[4].N)
			m["topRatio"] = round2(ratio)
			if ratio > opt.T.MaxTopRatio {
				r.errorf("dominant", where, "a carta %s vence %.2f× mais rodadas que a 5ª colocada (máximo %.1f×): baixe alguns pontos dela ou suba os das mais fracas", res.TopCards[0].ID, ratio, opt.T.MaxTopRatio)
			}
		}
		if n == 2 {
			decided := res.SeatWins[0] + res.SeatWins[1]
			if decided > 0 {
				share := float64(max(res.SeatWins[0], res.SeatWins[1])) / float64(decided)
				m["seatShare"] = round2(share)
				if share > opt.T.MaxSeatShare {
					r.errorf("seat", where, "um assento vence %.1f%% das partidas decididas (máximo %.0f%%)", share*100, opt.T.MaxSeatShare*100)
				}
			}
		}
		metrics[fmt.Sprintf("players%d", n)] = m
	}
	r.Metrics = metrics
	return r.finish()
}

func round2(f float64) float64 { return float64(int(f*100+0.5)) / 100 }
