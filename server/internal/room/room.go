package room

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	mrand "math/rand/v2"
	"strings"
	"time"
	"unicode"

	"github.com/aquele-dinho/bingedeck/server/internal/deck"
	"github.com/aquele-dinho/bingedeck/server/internal/engine"
)

const (
	PhaseLobby   = "lobby"
	PhasePlaying = "playing"
	PhaseOver    = "over"

	MaxNameRunes = 24
)

// Timeouts controla prazos da sala. Zero usa o padrão.
type Timeouts struct {
	Turn         time.Duration // prazo para escolher o atributo (padrão 30 s)
	Disconnected time.Duration // prazo quando quem tem a vez está desconectado (padrão 10 s)
	Empty        time.Duration // sala sem ninguém conectado é fechada (padrão 5 min)
	Idle         time.Duration // sala sem nenhuma ação é fechada (padrão 30 min)
}

func (t Timeouts) withDefaults() Timeouts {
	if t.Turn <= 0 {
		t.Turn = 30 * time.Second
	}
	if t.Disconnected <= 0 {
		t.Disconnected = 10 * time.Second
	}
	if t.Empty <= 0 {
		t.Empty = 5 * time.Minute
	}
	if t.Idle <= 0 {
		t.Idle = 30 * time.Minute
	}
	return t
}

// CodedError carrega um código de protocolo (ErrFull, ErrUnauthorized...).
type CodedError struct {
	Code string
	Msg  string
}

func (e *CodedError) Error() string { return e.Code + ": " + e.Msg }

func coded(code, format string, a ...any) error {
	return &CodedError{Code: code, Msg: fmt.Sprintf(format, a...)}
}

// CodeOf extrai o código de protocolo de um erro.
func CodeOf(err error) string {
	var ce *CodedError
	if errors.As(err, &ce) {
		return ce.Code
	}
	return ErrBadRequest
}

type seat struct {
	taken     bool
	name      string
	tokenHash [32]byte
	peer      Peer
}

// Room é uma sala. Os métodos exportados podem ser chamados de qualquer
// goroutine: eles enviam o pedido ao laço da sala e esperam a resposta.
type Room struct {
	ID         string
	Code       string // código curto de convite, válido só no saguão
	Guide      string
	Deck       *deck.Loaded
	secretHash [32]byte

	cmds   chan func()
	closed chan struct{}
	onEnd  func(*Room)
	log    *slog.Logger
	to     Timeouts
	now    func() time.Time

	// Daqui para baixo, só o laço da sala mexe.
	seats        []seat
	phase        string
	game         *engine.Game
	rng          *mrand.Rand
	deadline     time.Time
	turnTimer    *time.Timer
	rematch      map[int]bool
	lastActivity time.Time
	emptySince   time.Time
}

func randomString(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand não falha em sistemas suportados
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func hash(s string) [32]byte { return sha256.Sum256([]byte(s)) }

func newRoom(id, code, secret string, d *deck.Loaded, players int, to Timeouts, log *slog.Logger, onEnd func(*Room)) *Room {
	var seed [16]byte
	rand.Read(seed[:])
	r := &Room{
		ID:         id,
		Code:       code,
		Guide:      d.GuideID,
		Deck:       d,
		secretHash: hash(secret),
		cmds:       make(chan func(), 64),
		closed:     make(chan struct{}),
		onEnd:      onEnd,
		log:        log.With("room", id, "guide", d.GuideID),
		to:         to.withDefaults(),
		now:        time.Now,
		seats:      make([]seat, players),
		phase:      PhaseLobby,
		rng:        mrand.New(mrand.NewPCG(binary.LittleEndian.Uint64(seed[:8]), binary.LittleEndian.Uint64(seed[8:]))),
	}
	r.lastActivity = r.now()
	r.emptySince = r.now()
	go r.loop()
	return r
}

func (r *Room) loop() {
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	for {
		select {
		case f := <-r.cmds:
			f()
		case <-tick.C:
			r.checkExpiry()
		case <-r.closed:
			return
		}
		select {
		case <-r.closed:
			return
		default:
		}
	}
}

// do executa f no laço da sala e espera terminar.
func (r *Room) do(f func()) error {
	done := make(chan struct{})
	select {
	case r.cmds <- func() { f(); close(done) }:
	case <-r.closed:
		return coded(ErrClosed, "sala encerrada")
	}
	select {
	case <-done:
		return nil
	case <-r.closed:
		return coded(ErrClosed, "sala encerrada")
	}
}

// Closed fecha quando a sala termina.
func (r *Room) Closed() <-chan struct{} { return r.closed }

func (r *Room) shutdown(reason string) {
	select {
	case <-r.closed:
		return
	default:
	}
	if r.turnTimer != nil {
		r.turnTimer.Stop()
	}
	for i := range r.seats {
		if p := r.seats[i].peer; p != nil {
			p.Send(NewError(ErrClosed, reason))
			p.Close(reason)
			r.seats[i].peer = nil
		}
	}
	close(r.closed)
	r.log.Info("sala encerrada", "motivo", reason)
	if r.onEnd != nil {
		r.onEnd(r)
	}
}

func (r *Room) connected() int {
	n := 0
	for _, s := range r.seats {
		if s.peer != nil {
			n++
		}
	}
	return n
}

func (r *Room) checkExpiry() {
	now := r.now()
	if r.connected() == 0 && now.Sub(r.emptySince) >= r.to.Empty {
		r.shutdown("sala vazia")
		return
	}
	if now.Sub(r.lastActivity) >= r.to.Idle {
		r.shutdown("sala inativa")
	}
}

// SanitizeName limpa o nome exibido: sem caracteres de controle, espaços
// normalizados e no máximo MaxNameRunes caracteres.
func SanitizeName(s string) string {
	var b strings.Builder
	n := 0
	space := false
	for _, r := range strings.TrimSpace(s) {
		// Espaços (inclusive \n e \t) viram um espaço simples; outros
		// caracteres de controle, espaço de largura zero e BOM somem.
		if !unicode.IsSpace(r) && (unicode.IsControl(r) || r == 0x200b || r == 0xfeff) {
			continue
		}
		if unicode.IsSpace(r) {
			if space {
				continue
			}
			space = true
			r = ' '
		} else {
			space = false
		}
		if n == MaxNameRunes {
			break
		}
		b.WriteRune(r)
		n++
	}
	return strings.TrimSpace(b.String())
}

// Join senta um jogador num lugar livre, conferindo o segredo do convite.
func (r *Room) Join(secret, name string, p Peer) (Joined, error) {
	h := hash(secret)
	return r.join(name, p, secret, func() error {
		if subtle.ConstantTimeCompare(h[:], r.secretHash[:]) != 1 {
			return coded(ErrUnauthorized, "convite inválido")
		}
		return nil
	})
}

// JoinByCode senta um jogador usando o código curto. O código só vale no
// saguão: depois que a partida começa, a sala responde como se não existisse.
func (r *Room) JoinByCode(name string, p Peer) (Joined, error) {
	return r.join(name, p, "", func() error {
		if !r.openForCode() {
			return coded(ErrNotFound, "convite não encontrado")
		}
		return nil
	})
}

// openForCode diz se o código curto ainda vale: saguão com lugar livre.
// Só deve ser chamado no laço da sala.
func (r *Room) openForCode() bool { return r.phase == PhaseLobby && !r.allTaken() }

// AcceptsCode diz, de fora da sala, se o código curto ainda leva a ela. Usado
// pelo link curto para não confirmar a existência de partidas já começadas.
func (r *Room) AcceptsCode() bool {
	ok := false
	if err := r.do(func() { ok = r.openForCode() }); err != nil {
		return false
	}
	return ok
}

func (r *Room) join(name string, p Peer, secret string, check func() error) (Joined, error) {
	var out Joined
	var err error
	callErr := r.do(func() {
		if err = check(); err != nil {
			return
		}
		if r.phase != PhaseLobby {
			err = coded(ErrFull, "a partida já começou")
			return
		}
		free := -1
		for i, s := range r.seats {
			if !s.taken {
				free = i
				break
			}
		}
		if free < 0 {
			err = coded(ErrFull, "sala cheia")
			return
		}
		name = SanitizeName(name)
		if name == "" {
			name = fmt.Sprintf("Jogador %d", free+1)
		}
		token := randomString(18)
		r.seats[free] = seat{taken: true, name: name, tokenHash: hash(token), peer: p}
		r.lastActivity = r.now()
		out = Joined{T: "joined", Room: r.ID, Secret: secret, Code: r.Code, Seat: free, Token: token, Guide: r.Guide,
			Deck: DeckInfo{ID: r.Deck.Deck.ID, Version: r.Deck.Version, SHA256: r.Deck.SHA256}}
		r.log.Info("jogador entrou", "assento", free)
		p.Send(out)
		if r.allTaken() {
			r.startGame()
		}
		r.broadcast()
	})
	if callErr != nil {
		return out, callErr
	}
	return out, err
}

// Resume reconecta um jogador ao seu lugar usando o token recebido em Joined.
// A conexão anterior desse lugar, se houver, é encerrada.
func (r *Room) Resume(token string, p Peer) (int, error) {
	seatNo := -1
	var err error
	h := hash(token)
	callErr := r.do(func() {
		for i, s := range r.seats {
			if s.taken && subtle.ConstantTimeCompare(h[:], s.tokenHash[:]) == 1 {
				seatNo = i
				break
			}
		}
		if seatNo < 0 {
			err = coded(ErrUnauthorized, "token inválido")
			return
		}
		if old := r.seats[seatNo].peer; old != nil && old != p {
			old.Send(NewError(ErrClosed, "conectado em outro lugar"))
			old.Close("substituído")
		}
		r.seats[seatNo].peer = p
		r.log.Info("jogador voltou", "assento", seatNo)
		p.Send(Joined{T: "joined", Room: r.ID, Code: r.Code, Seat: seatNo, Token: token, Guide: r.Guide,
			Deck: DeckInfo{ID: r.Deck.Deck.ID, Version: r.Deck.Version, SHA256: r.Deck.SHA256}})
		r.rescheduleTurn()
		r.broadcast()
	})
	if callErr != nil {
		return -1, callErr
	}
	return seatNo, err
}

// Disconnect marca o lugar como desconectado (se p ainda for a conexão dele).
func (r *Room) Disconnect(seatNo int, p Peer) {
	_ = r.do(func() {
		if seatNo < 0 || seatNo >= len(r.seats) || r.seats[seatNo].peer != p {
			return
		}
		r.seats[seatNo].peer = nil
		if r.connected() == 0 {
			r.emptySince = r.now()
		}
		r.rescheduleTurn()
		r.broadcast()
	})
}

// Leave libera o lugar no saguão; durante a partida equivale a desconectar.
func (r *Room) Leave(seatNo int, p Peer) {
	_ = r.do(func() {
		if seatNo < 0 || seatNo >= len(r.seats) || r.seats[seatNo].peer != p {
			return
		}
		if r.phase == PhaseLobby {
			r.seats[seatNo] = seat{}
		} else {
			r.seats[seatNo].peer = nil
		}
		if r.connected() == 0 {
			r.emptySince = r.now()
		}
		r.rescheduleTurn()
		r.broadcast()
	})
}

// Choose joga a rodada com o atributo escolhido.
func (r *Room) Choose(seatNo int, attr string) error {
	var err error
	callErr := r.do(func() {
		if r.phase != PhasePlaying {
			err = coded(ErrWrongPhase, "não há partida em andamento")
			return
		}
		err = r.play(seatNo, attr)
	})
	if callErr != nil {
		return callErr
	}
	return err
}

// Rematch registra o pedido de revanche; quando todos os conectados pedem,
// uma nova partida começa com os mesmos lugares.
func (r *Room) Rematch(seatNo int) error {
	var err error
	callErr := r.do(func() {
		if r.phase != PhaseOver {
			err = coded(ErrWrongPhase, "a partida não terminou")
			return
		}
		r.rematch[seatNo] = true
		r.lastActivity = r.now()
		all := true
		for i, s := range r.seats {
			if s.taken && s.peer != nil && !r.rematch[i] {
				all = false
			}
		}
		if all && r.connected() >= engine.MinPlayers {
			r.startGame()
		}
		r.broadcast()
	})
	if callErr != nil {
		return callErr
	}
	return err
}

func (r *Room) allTaken() bool {
	for _, s := range r.seats {
		if !s.taken {
			return false
		}
	}
	return true
}

func (r *Room) startGame() {
	g, err := engine.New(r.Deck.Deck, engine.Options{Players: len(r.seats), Seed: r.rng.Uint64()})
	if err != nil {
		r.log.Error("não foi possível iniciar a partida", "erro", err)
		r.shutdown("erro ao iniciar a partida")
		return
	}
	r.game = g
	r.phase = PhasePlaying
	r.rematch = map[int]bool{}
	r.lastActivity = r.now()
	r.log.Info("partida iniciada", "jogadores", len(r.seats), "deck", r.Deck.Version)
	r.rescheduleTurn()
}

func (r *Room) play(seatNo int, attr string) error {
	_, err := r.game.Choose(seatNo, attr)
	switch {
	case errors.Is(err, engine.ErrNotYourTurn):
		return coded(ErrNotYourTurn, "não é a sua vez")
	case errors.Is(err, engine.ErrGameOver):
		return coded(ErrGameOver, "a partida terminou")
	case err != nil:
		return coded(ErrBadRequest, "%v", err)
	}
	r.lastActivity = r.now()
	r.deadline = time.Time{} // nova rodada, prazo novo
	if r.game.Over() {
		r.phase = PhaseOver
		r.deadline = time.Time{}
		if r.turnTimer != nil {
			r.turnTimer.Stop()
		}
		r.log.Info("partida terminou", "rodadas", r.game.Round(), "vencedores", r.game.Winners())
	} else {
		r.rescheduleTurn()
	}
	r.broadcast()
	return nil
}

// rescheduleTurn define o prazo de quem tem a vez. Se o prazo passa, o
// servidor escolhe um atributo ao acaso para a partida não travar.
func (r *Room) rescheduleTurn() {
	if r.turnTimer != nil {
		r.turnTimer.Stop()
		r.turnTimer = nil
	}
	if r.phase != PhasePlaying || r.game == nil || r.game.Over() {
		r.deadline = time.Time{}
		return
	}
	limit := r.to.Turn
	if r.seats[r.game.Chooser()].peer == nil && r.to.Disconnected < limit {
		limit = r.to.Disconnected
	}
	// Ao reconectar, não encurta um prazo que já estava correndo.
	newDeadline := r.now().Add(limit)
	if !r.deadline.IsZero() && r.deadline.After(r.now()) && r.seats[r.game.Chooser()].peer != nil && r.deadline.Before(newDeadline) {
		newDeadline = r.deadline
	}
	r.deadline = newDeadline
	round := r.game.Round()
	r.turnTimer = time.AfterFunc(time.Until(r.deadline), func() {
		select {
		case r.cmds <- func() { r.autoChoose(round) }:
		case <-r.closed:
		}
	})
}

func (r *Room) autoChoose(round int) {
	if r.phase != PhasePlaying || r.game == nil || r.game.Round() != round {
		return // alguém já jogou
	}
	attrs := r.Deck.Deck.Attributes
	attr := attrs[r.rng.IntN(len(attrs))].Key
	r.log.Info("prazo esgotado, atributo sorteado", "assento", r.game.Chooser(), "atributo", attr)
	_ = r.play(r.game.Chooser(), attr)
}

func (r *Room) broadcast() {
	info := RoomInfo{ID: r.ID, Guide: r.Guide, Players: len(r.seats), Phase: r.phase, TurnMs: r.to.Turn.Milliseconds()}
	if !r.deadline.IsZero() {
		info.DeadlineMs = r.deadline.UnixMilli()
	}
	for _, s := range r.seats {
		info.Seats = append(info.Seats, SeatInfo{Taken: s.taken, Name: s.name, Connected: s.peer != nil})
	}
	var rematch []int
	for i := range r.seats {
		if r.rematch[i] {
			rematch = append(rematch, i)
		}
	}
	for i, s := range r.seats {
		if s.peer == nil {
			continue
		}
		st := State{T: "state", You: i, Room: info, Rematch: rematch}
		if r.game != nil {
			v, _ := r.game.View(i)
			st.Game = &v
		}
		s.peer.Send(st)
	}
}
