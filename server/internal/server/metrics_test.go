package server

import (
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/aquele-dinho/bingedeck/server/internal/deck"
	"github.com/aquele-dinho/bingedeck/server/internal/metrics"
	"github.com/aquele-dinho/bingedeck/server/internal/room"
)

func TestMetricsCountGameAndProtocol(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cache := &deck.Cache{Source: deck.DirSource{Root: "../../../site"}, TTL: time.Minute}
	mgr := &room.Manager{Decks: cache, MaxRooms: 50, Log: log}
	reg := metrics.NewRegistry()
	met := NewMetrics(reg, mgr)
	cache.Observe = met.DeckCache
	mgr.Observer = met
	srv := New(Config{AllowedOrigins: []string{"aquele-dinho.github.io"}, MsgPerSecond: 1000, Metrics: met}, mgr, log)
	ts := httptest.NewServer(mustHandler(t, srv))
	t.Cleanup(func() { mgr.Shutdown(); ts.Close() })

	ps, joined := createAndJoin(t, ts, 2)
	s := ps[0].until(func(m map[string]any) bool { return phase(m) == "playing" })
	chooser := int(game(s)["chooser"].(float64))
	ps[1-chooser].send(map[string]any{"t": "choose", "attr": "poder"}) // not_your_turn
	ps[1-chooser].until(func(m map[string]any) bool { return m["t"] == "error" })
	ps[chooser].send(map[string]any{"t": "dança"}) // tipo desconhecido
	ps[chooser].until(func(m map[string]any) bool { return m["t"] == "error" })
	ps[chooser].send(map[string]any{"t": "choose", "attr": "poder"})
	ps[0].until(func(m map[string]any) bool { return game(m) != nil && game(m)["round"].(float64) == 1 })

	// Convite com código inexistente.
	bad := dial(t, ts)
	bad.send(map[string]any{"t": "join", "v": 1, "code": "ZZZZ-ZZZZ", "name": "X"})
	bad.next("error")

	ps[1].send(map[string]any{"t": "leave"})
	ps[0].until(func(m map[string]any) bool { return phase(m) == "over" })

	rec := httptest.NewRecorder()
	metrics.Handler(reg, "").ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	out := rec.Body.String()
	for _, want := range []string{
		`bingedeck_rooms_open 1`,
		`bingedeck_rooms_created_total{guide="aneis-de-poder",players="2"} 1`,
		`bingedeck_games_started_total{guide="aneis-de-poder",deck_version="`,
		`bingedeck_games_ended_total{guide="aneis-de-poder",reason="forfeit"} 1`,
		`bingedeck_games_ended_total{guide="aneis-de-poder",reason="finished"} 0`,
		`bingedeck_games_ended_total{guide="aneis-de-poder",reason="abandoned"} 0`,
		`bingedeck_game_rounds_count{guide="aneis-de-poder"} 1`,
		`bingedeck_ws_messages_total{type="create"} 1`,
		`bingedeck_ws_messages_total{type="join"} 2`,
		`bingedeck_ws_messages_total{type="choose"} 2`,
		`bingedeck_ws_messages_total{type="unknown"} 1`,
		`bingedeck_ws_messages_total{type="leave"} 1`,
		`bingedeck_protocol_errors_total{code="not_your_turn"} 1`,
		`bingedeck_protocol_errors_total{code="bad_request"} 1`,
		`bingedeck_protocol_errors_total{code="not_found"} 1`,
		`bingedeck_invite_code_failures_total 1`,
		`bingedeck_round_latency_seconds_count 1`,
		`bingedeck_deck_cache_total{result="miss"} 1`,
		`bingedeck_ws_connections_total 3`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("faltou %q em:\n%s", want, out)
		}
	}
	// Nada que identifique sala ou jogador.
	for _, secret := range []string{joined["room"].(string), joined["secret"].(string), joined["code"].(string), joined["token"].(string), "Ana", "ZZZZ"} {
		if strings.Contains(out, secret) {
			t.Errorf("métricas contêm %q", secret)
		}
	}
}

func TestMetricsNilIsSafe(t *testing.T) {
	var m *Metrics
	m.wsOpened()
	m.message("choose")
	m.protocolError("x")
	m.GameEnded("g", room.EndFinished, 3, time.Second)
	m.DeckCache("hit")
}
