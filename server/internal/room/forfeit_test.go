package room

import (
	"context"
	"io"
	"log/slog"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/aquele-dinho/bingedeck/server/internal/deck"
)

// fakePeer guarda o último estado recebido.
type fakePeer struct {
	mu    sync.Mutex
	last  *State
	token string
}

func (p *fakePeer) Send(msg any) {
	if st, ok := msg.(State); ok {
		p.mu.Lock()
		p.last = &st
		p.mu.Unlock()
	}
}

func (p *fakePeer) Close(string) {}

func (p *fakePeer) state() *State {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.last
}

// startRoom cria uma sala com n jogadores conectados e a partida começada.
func startRoom(t *testing.T, n int, to Timeouts) (*Room, []*fakePeer) {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cache := &deck.Cache{Source: deck.DirSource{Root: "../../../site"}, TTL: time.Minute}
	m := &Manager{Decks: cache, Timeouts: to, Log: log}
	t.Cleanup(m.Shutdown)
	r, secret, err := m.Create(context.Background(), "aneis-de-poder", n)
	if err != nil {
		t.Fatal(err)
	}
	var ps []*fakePeer
	for i := 0; i < n; i++ {
		p := &fakePeer{}
		j, err := r.Join(secret, "J", p)
		if err != nil {
			t.Fatal(err)
		}
		p.token = j.Token
		ps = append(ps, p)
	}
	if st := ps[0].state(); st == nil || st.Room.Phase != PhasePlaying {
		t.Fatalf("partida não começou: %+v", st)
	}
	return r, ps
}

// waitOver espera a fase "over" no estado recebido por p.
func waitOver(t *testing.T, p *fakePeer, within time.Duration) *State {
	t.Helper()
	end := time.Now().Add(within)
	for time.Now().Before(end) {
		if st := p.state(); st != nil && st.Room.Phase == PhaseOver {
			return st
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("partida não terminou; último estado %+v", p.state())
	return nil
}

func inspect[T any](t *testing.T, r *Room, f func() T) T {
	t.Helper()
	var v T
	if err := r.do(func() { v = f() }); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestLeaveGivesForfeitWin(t *testing.T) {
	r, ps := startRoom(t, 2, Timeouts{})
	r.Leave(1, ps[1])
	st := waitOver(t, ps[0], time.Second)
	if st.Reason != EndForfeit || !reflect.DeepEqual(st.Game.Winners, []int{0}) {
		t.Fatalf("motivo %q, vencedores %v", st.Reason, st.Game.Winners)
	}
	if st.Room.DeadlineMs != 0 || st.Game.YourTurn {
		t.Fatalf("prazo ou vez depois do fim: %+v", st)
	}
}

func TestThreePlayersOneLeavesGameGoesOn(t *testing.T) {
	r, ps := startRoom(t, 3, Timeouts{})
	r.Leave(2, ps[2])
	if ph := inspect(t, r, func() string { return r.phase }); ph != PhasePlaying {
		t.Fatalf("fase %q com 2 jogadores ativos", ph)
	}
	r.Leave(1, ps[1])
	st := waitOver(t, ps[0], time.Second)
	if st.Reason != EndForfeit || !reflect.DeepEqual(st.Game.Winners, []int{0}) {
		t.Fatalf("motivo %q, vencedores %v", st.Reason, st.Game.Winners)
	}
}

func TestDisconnectPastGraceGivesForfeit(t *testing.T) {
	r, ps := startRoom(t, 2, Timeouts{Grace: 150 * time.Millisecond})
	r.Disconnect(1, ps[1])
	time.Sleep(50 * time.Millisecond)
	if ph := inspect(t, r, func() string { return r.phase }); ph != PhasePlaying {
		t.Fatalf("encerrou antes da tolerância: %q", ph)
	}
	st := waitOver(t, ps[0], 2*time.Second)
	if st.Reason != EndForfeit || !reflect.DeepEqual(st.Game.Winners, []int{0}) {
		t.Fatalf("motivo %q, vencedores %v", st.Reason, st.Game.Winners)
	}
}

func TestReconnectWithinGraceKeepsGame(t *testing.T) {
	r, ps := startRoom(t, 2, Timeouts{Grace: 150 * time.Millisecond})
	r.Disconnect(1, ps[1])
	if _, err := r.Resume(ps[1].token, &fakePeer{}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if ph := inspect(t, r, func() string { return r.phase }); ph != PhasePlaying {
		t.Fatalf("encerrou mesmo com o jogador de volta: %q", ph)
	}
}

func TestNobodyLeftIsAbandoned(t *testing.T) {
	r, ps := startRoom(t, 2, Timeouts{Grace: time.Hour})
	r.Disconnect(1, ps[1]) // ainda dentro da tolerância: conta como ativo
	r.Leave(0, ps[0])      // só sobra quem caiu
	if ph := inspect(t, r, func() string { return r.phase }); ph != PhasePlaying {
		t.Fatalf("fase %q com um jogador ainda dentro da tolerância", ph)
	}
	// Passada a tolerância, ninguém participa: partida abandonada.
	if err := r.do(func() { r.seats[1].goneSince = r.now().Add(-2 * time.Hour) }); err != nil {
		t.Fatal(err)
	}
	reason, winners := "", []int{-1}
	if err := r.do(func() {
		r.checkExpiry()
		reason, winners = r.endReason, r.game.Winners()
	}); err != nil {
		t.Fatal(err)
	}
	if reason != EndAbandoned || len(winners) != 0 {
		t.Fatalf("motivo %q, vencedores %v", reason, winners)
	}
}

func TestLastPlayerWinsWhenBackWithinGrace(t *testing.T) {
	r, ps := startRoom(t, 2, Timeouts{Grace: time.Hour})
	r.Disconnect(1, ps[1]) // recarregando a página
	r.Leave(0, ps[0])      // a outra pessoa sai
	if ph := inspect(t, r, func() string { return r.phase }); ph != PhasePlaying {
		t.Fatalf("fase %q antes de quem caiu voltar", ph)
	}
	back := &fakePeer{}
	if _, err := r.Resume(ps[1].token, back); err != nil {
		t.Fatal(err)
	}
	st := back.state()
	if st.Room.Phase != PhaseOver || st.Reason != EndForfeit || !reflect.DeepEqual(st.Game.Winners, []int{1}) {
		t.Fatalf("fase %q, motivo %q, vencedores %v", st.Room.Phase, st.Reason, st.Game.Winners)
	}
}

func TestAutoPicksMakePlayerInactive(t *testing.T) {
	r, ps := startRoom(t, 2, Timeouts{Turn: 30 * time.Millisecond, Disconnected: 30 * time.Millisecond, AutoPicks: 2})
	before := inspect(t, r, func() time.Time { return r.lastActivity })
	st := waitOver(t, ps[0], 5*time.Second)
	if st.Reason != EndForfeit || len(st.Game.Winners) != 1 {
		t.Fatalf("motivo %q, vencedores %v", st.Reason, st.Game.Winners)
	}
	loser := 1 - st.Game.Winners[0]
	if n := inspect(t, r, func() int { return r.seats[loser].autoStreak }); n < 2 {
		t.Fatalf("perdedor com %d jogadas automáticas", n)
	}
	// Jogadas automáticas não contam como atividade da sala.
	if after := inspect(t, r, func() time.Time { return r.lastActivity }); !after.Equal(before) {
		t.Fatalf("lastActivity mudou com jogadas automáticas: %v → %v", before, after)
	}
}

func TestRealPickResetsAutoStreak(t *testing.T) {
	r, _ := startRoom(t, 2, Timeouts{AutoPicks: 3})
	chooser := inspect(t, r, func() int {
		c := r.game.Chooser()
		r.seats[c].autoStreak = 2
		return c
	})
	if err := r.Choose(chooser, r.Deck.Deck.Attributes[0].Key); err != nil {
		t.Fatal(err)
	}
	if n := inspect(t, r, func() int { return r.seats[chooser].autoStreak }); n != 0 {
		t.Fatalf("sequência não zerou: %d", n)
	}
}

func TestDisconnectedAutoPicksDoNotCount(t *testing.T) {
	// Quem caiu é coberto pela tolerância, não pela sequência de jogadas
	// automáticas: recarregar a página não pode custar a partida.
	r, ps := startRoom(t, 2, Timeouts{Turn: 20 * time.Millisecond, Disconnected: 20 * time.Millisecond, AutoPicks: 1, Grace: time.Hour})
	r.Disconnect(0, ps[0])
	r.Disconnect(1, ps[1])
	time.Sleep(200 * time.Millisecond)
	ph, round := "", 0
	if err := r.do(func() { ph, round = r.phase, r.game.Round() }); err != nil {
		t.Fatal(err)
	}
	if round == 0 {
		t.Fatal("nenhuma jogada automática aconteceu")
	}
	if ph == PhaseOver {
		if reason := inspect(t, r, func() string { return r.endReason }); reason != EndFinished {
			t.Fatalf("encerrada por %q com jogadores dentro da tolerância", reason)
		}
	}
}

func TestRematchClearsReason(t *testing.T) {
	r, ps := startRoom(t, 2, Timeouts{})
	r.Leave(1, ps[1])
	waitOver(t, ps[0], time.Second)
	// Quem saiu volta com o token e os dois pedem revanche.
	if _, err := r.Resume(ps[1].token, ps[1]); err != nil {
		t.Fatal(err)
	}
	if err := r.Rematch(0); err != nil {
		t.Fatal(err)
	}
	if err := r.Rematch(1); err != nil {
		t.Fatal(err)
	}
	st := ps[0].state()
	if st.Room.Phase != PhasePlaying || st.Reason != "" {
		t.Fatalf("revanche: fase %q, motivo %q", st.Room.Phase, st.Reason)
	}
	if left := inspect(t, r, func() bool { return r.seats[1].left }); left {
		t.Fatal("marca de saída sobreviveu à revanche")
	}
}
