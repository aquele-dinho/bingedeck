// Package room mantém as salas de jogo: quem está sentado onde, a partida em
// andamento e o que cada jogador recebe. Cada sala roda numa goroutine própria
// (modelo de ator): todo acesso ao estado passa pelo laço da sala, sem travas.
//
// O protocolo está documentado em docs/protocolo.md.
package room

import "github.com/aquele-dinho/bingedeck/server/internal/engine"

const ProtocolVersion = 1

// ClientMsg é qualquer mensagem enviada pelo navegador. O campo T diz o tipo.
type ClientMsg struct {
	T       string `json:"t"`
	V       int    `json:"v,omitempty"`
	Guide   string `json:"guide,omitempty"`
	Players int    `json:"players,omitempty"`
	Name    string `json:"name,omitempty"`
	Room    string `json:"room,omitempty"`
	Secret  string `json:"secret,omitempty"`
	Code    string `json:"code,omitempty"` // código curto de convite (join)
	Token   string `json:"token,omitempty"`
	Attr    string `json:"attr,omitempty"`
	// Filter (só em create) limita o baralho a alguns grupos de cartas. Nulo:
	// baralho inteiro, como nas versões anteriores.
	Filter *FilterMsg `json:"filter,omitempty"`
}

// FilterMsg é a escolha de tema do anfitrião: ids de grupo do baralho.
type FilterMsg struct {
	Groups []string `json:"groups"`
}

// ThemeInfo diz a todos na sala qual tema está sendo jogado.
type ThemeInfo struct {
	Groups []string `json:"groups"`
	Cards  int      `json:"cards"`
	// SpecialDropped: o Super Trunfo ficou de fora do tema ou sem carta que o
	// vença, então a regra especial não vale nesta partida.
	SpecialDropped bool `json:"specialDropped,omitempty"`
}

// Tipos de mensagem do cliente.
const (
	MsgCreate  = "create"
	MsgJoin    = "join"
	MsgResume  = "resume"
	MsgChoose  = "choose"
	MsgRematch = "rematch"
	MsgLeave   = "leave"
)

// Joined confirma a entrada (ou retorno) de um jogador na sala.
type Joined struct {
	T      string   `json:"t"` // "joined"
	Room   string   `json:"room"`
	Secret string   `json:"secret"` // para montar o link de convite longo
	Code   string   `json:"code"`   // código curto de convite (ex.: K7P3XQ9M)
	Seat   int      `json:"seat"`
	Token  string   `json:"token"` // para voltar à sala se a conexão cair
	Guide  string   `json:"guide"`
	Deck   DeckInfo `json:"deck"`
}

type DeckInfo struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

// State é o retrato da sala do ponto de vista de um assento.
type State struct {
	T       string       `json:"t"` // "state"
	You     int          `json:"you"`
	Room    RoomInfo     `json:"room"`
	Game    *engine.View `json:"game,omitempty"`
	Rematch []int        `json:"rematch,omitempty"`
	// Reason diz por que a partida terminou (só na fase "over"):
	// EndFinished, EndForfeit ou EndAbandoned.
	Reason string `json:"reason,omitempty"`
	// Summary é o resumo da partida com o troféu (só na fase "over").
	Summary *Summary `json:"summary,omitempty"`
}

type RoomInfo struct {
	ID      string     `json:"id"`
	Guide   string     `json:"guide"`
	Players int        `json:"players"`
	Phase   string     `json:"phase"` // lobby | playing | over
	Seats   []SeatInfo `json:"seats"`
	// DeadlineMs é o instante (Unix, ms) em que o servidor escolhe um
	// atributo sozinho se quem tem a vez não escolher.
	DeadlineMs int64 `json:"deadlineMs,omitempty"`
	TurnMs     int64 `json:"turnMs"`
	// Theme só existe em salas criadas com tema.
	Theme *ThemeInfo `json:"theme,omitempty"`
}

type SeatInfo struct {
	Taken     bool   `json:"taken"`
	Name      string `json:"name,omitempty"`
	Connected bool   `json:"connected"`
}

// Error informa um problema. Code é estável; Message é só para depuração.
type Error struct {
	T       string `json:"t"` // "error"
	Code    string `json:"code"`
	Message string `json:"message,omitempty"`
}

const (
	ErrBadRequest     = "bad_request"
	ErrNotFound       = "not_found"
	ErrFull           = "full"
	ErrUnauthorized   = "unauthorized"
	ErrRateLimited    = "rate_limited"
	ErrServerFull     = "server_full"
	ErrDeck           = "deck_unavailable"
	ErrDeckTooSmall   = "deck_too_small" // tema com menos cartas que o mínimo
	ErrNotYourTurn    = "not_your_turn"
	ErrGameOver       = "game_over"
	ErrWrongPhase     = "wrong_phase"
	ErrUnsupportedVer = "unsupported_version"
	ErrClosed         = "room_closed"
)

func NewError(code, msg string) Error { return Error{T: "error", Code: code, Message: msg} }

// Peer é a conexão de um jogador, vista pela sala. Send nunca bloqueia: se a
// conexão não dá conta, ela é encerrada pelo lado da rede.
type Peer interface {
	Send(msg any)
	Close(reason string)
}
