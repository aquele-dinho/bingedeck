package server

import (
	"strconv"
	"sync/atomic"
	"time"

	"github.com/aquele-dinho/bingedeck/server/internal/metrics"
	"github.com/aquele-dinho/bingedeck/server/internal/room"
)

// Metrics reúne as métricas do servidor e das salas. Implementa room.Observer.
// Todos os métodos aceitam receptor nil (métricas desligadas).
//
// Rótulos só com valores de conjuntos pequenos e conhecidos: guia (só depois
// de o baralho carregar), versão do baralho, motivo, fase, tipo de mensagem e
// código de erro do protocolo. Nunca IPs, nomes, códigos de convite ou tokens.
type Metrics struct {
	wsOpen atomic.Int64

	wsAccepted   *metrics.Counter
	wsMessages   *metrics.Counter
	errors       *metrics.Counter
	rateLimited  *metrics.Counter
	codeFailures *metrics.Counter
	sendDrops    *metrics.Counter
	roundLatency *metrics.Histogram
	deckCache    *metrics.Counter

	roomsCreated *metrics.Counter
	roomsClosed  *metrics.Counter
	gamesStarted *metrics.Counter
	gamesEnded   *metrics.Counter
	autoPicks    *metrics.Counter
	gameRounds   *metrics.Histogram
	gameDuration *metrics.Histogram
}

// Limites usados no rótulo de bingedeck_rate_limited_total.
const (
	limitConns    = "connections"
	limitCreate   = "create"
	limitMessages = "messages"
	limitCode     = "invite_code"
)

// NewMetrics registra as métricas em reg. rooms alimenta o medidor de salas abertas.
func NewMetrics(reg *metrics.Registry, rooms *room.Manager) *Metrics {
	m := &Metrics{}
	reg.Gauge("bingedeck_rooms_open", "Salas abertas agora.", func() float64 { return float64(rooms.Count()) })
	reg.Gauge("bingedeck_ws_connections", "Conexões WebSocket abertas agora.", func() float64 { return float64(m.wsOpen.Load()) })
	m.wsAccepted = reg.Counter("bingedeck_ws_connections_total", "Conexões WebSocket aceitas.")
	m.wsMessages = reg.Counter("bingedeck_ws_messages_total", "Mensagens recebidas dos navegadores, por tipo.", "type")
	m.errors = reg.Counter("bingedeck_protocol_errors_total", "Erros enviados aos navegadores, por código do protocolo.", "code")
	m.rateLimited = reg.Counter("bingedeck_rate_limited_total", "Pedidos barrados por limite de frequência, por limite.", "limit")
	m.codeFailures = reg.Counter("bingedeck_invite_code_failures_total", "Tentativas de entrar com código de convite inexistente ou já fechado.")
	m.sendDrops = reg.Counter("bingedeck_send_queue_drops_total", "Conexões encerradas porque a fila de envio encheu (cliente lento).")
	m.roundLatency = reg.Histogram("bingedeck_round_latency_seconds", "Tempo entre receber choose e enfileirar o state da rodada.",
		[]float64{.0005, .001, .0025, .005, .01, .025, .05, .1, .25, .5, 1})
	m.deckCache = reg.Counter("bingedeck_deck_cache_total", "Pedidos de baralho ao cache: hit, miss ou error (falha ao carregar).", "result")

	m.roomsCreated = reg.Counter("bingedeck_rooms_created_total", "Salas criadas, por guia e número de jogadores.", "guide", "players")
	m.roomsClosed = reg.Counter("bingedeck_rooms_closed_total", "Salas fechadas, por guia e fase em que estavam (lobby, playing, over).", "guide", "phase")
	m.gamesStarted = reg.Counter("bingedeck_games_started_total", "Partidas iniciadas, por guia, versão do baralho e se é revanche.", "guide", "deck_version", "rematch")
	m.gamesEnded = reg.Counter("bingedeck_games_ended_total", "Partidas terminadas, por guia e motivo (finished, forfeit, abandoned).", "guide", "reason")
	m.autoPicks = reg.Counter("bingedeck_auto_picks_total", "Jogadas automáticas por prazo esgotado, por guia.", "guide")
	m.gameRounds = reg.Histogram("bingedeck_game_rounds", "Rodadas por partida terminada.",
		[]float64{5, 10, 20, 30, 50, 75, 100, 150, 200}, "guide")
	m.gameDuration = reg.Histogram("bingedeck_game_duration_seconds", "Duração das partidas terminadas.",
		[]float64{60, 120, 300, 600, 900, 1200, 1800, 2700, 3600}, "guide")

	for _, l := range []string{limitConns, limitCreate, limitMessages, limitCode} {
		m.rateLimited.Add(0, l)
	}
	for _, r := range []string{"hit", "miss", "error"} {
		m.deckCache.Add(0, r)
	}
	return m
}

// DeckCache é o gancho de deck.Cache.Observe.
func (m *Metrics) DeckCache(event string) {
	if m != nil {
		m.deckCache.Inc(event)
	}
}

func (m *Metrics) wsOpened() {
	if m != nil {
		m.wsOpen.Add(1)
		m.wsAccepted.Inc()
	}
}

func (m *Metrics) wsClosed() {
	if m != nil {
		m.wsOpen.Add(-1)
	}
}

var knownMsgTypes = map[string]bool{
	room.MsgCreate: true, room.MsgJoin: true, room.MsgResume: true,
	room.MsgChoose: true, room.MsgRematch: true, room.MsgLeave: true,
}

func (m *Metrics) message(t string) {
	if m == nil {
		return
	}
	if !knownMsgTypes[t] {
		t = "unknown" // o tipo vem do cliente: não vira rótulo livre
	}
	m.wsMessages.Inc(t)
}

func (m *Metrics) protocolError(code string) {
	if m != nil {
		m.errors.Inc(code)
	}
}

func (m *Metrics) limited(limit string) {
	if m != nil {
		m.rateLimited.Inc(limit)
	}
}

func (m *Metrics) codeFailure() {
	if m != nil {
		m.codeFailures.Inc()
	}
}

func (m *Metrics) sendDrop() {
	if m != nil {
		m.sendDrops.Inc()
	}
}

func (m *Metrics) round(d time.Duration) {
	if m != nil {
		m.roundLatency.Observe(d.Seconds())
	}
}

// room.Observer

func (m *Metrics) RoomCreated(guide, _ string, players int) {
	if m == nil {
		return
	}
	m.roomsCreated.Inc(guide, strconv.Itoa(players))
	for _, r := range []string{room.EndFinished, room.EndForfeit, room.EndAbandoned} {
		m.gamesEnded.Add(0, guide, r) // séries por motivo aparecem zeradas
	}
}

func (m *Metrics) RoomClosed(guide, phase string) {
	if m != nil {
		m.roomsClosed.Inc(guide, phase)
	}
}

func (m *Metrics) GameStarted(guide, deckVersion string, rematch bool) {
	if m != nil {
		m.gamesStarted.Inc(guide, deckVersion, strconv.FormatBool(rematch))
	}
}

func (m *Metrics) GameEnded(guide, reason string, rounds int, d time.Duration) {
	if m == nil {
		return
	}
	m.gamesEnded.Inc(guide, reason)
	m.gameRounds.Observe(float64(rounds), guide)
	m.gameDuration.Observe(d.Seconds(), guide)
}

func (m *Metrics) AutoPick(guide string) {
	if m != nil {
		m.autoPicks.Inc(guide)
	}
}
