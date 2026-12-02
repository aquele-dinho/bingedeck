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

type recObserver struct {
	mu     sync.Mutex
	events []string
}

func (o *recObserver) add(e string) { o.mu.Lock(); o.events = append(o.events, e); o.mu.Unlock() }
func (o *recObserver) get() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string(nil), o.events...)
}
func (o *recObserver) RoomCreated(g, _ string, n int) { o.add("created " + g) }
func (o *recObserver) RoomClosed(g, phase string)     { o.add("closed " + phase) }
func (o *recObserver) GameStarted(g, _ string, rematch bool) {
	if rematch {
		o.add("rematch")
	} else {
		o.add("started")
	}
}
func (o *recObserver) GameEnded(g, reason string, rounds int, d time.Duration) {
	o.add("ended " + reason)
}
func (o *recObserver) AutoPick(string) { o.add("auto") }

func TestObserverSeesAbandonedGame(t *testing.T) {
	obs := &recObserver{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cache := &deck.Cache{Source: deck.DirSource{Root: "../../../site"}, TTL: time.Minute}
	m := &Manager{Decks: cache, Log: log, Observer: obs, Timeouts: Timeouts{Grace: 50 * time.Millisecond}}
	r, secret, err := m.Create(context.Background(), "aneis-de-poder", 2)
	if err != nil {
		t.Fatal(err)
	}
	ps := []*fakePeer{{}, {}}
	for _, p := range ps {
		if _, err := r.Join(secret, "J", p); err != nil {
			t.Fatal(err)
		}
	}
	// Os dois caem e ninguém volta dentro da tolerância.
	r.Disconnect(0, ps[0])
	r.Disconnect(1, ps[1])
	end := time.Now().Add(2 * time.Second)
	for inspect(t, r, func() string { return r.phase }) != PhaseOver {
		if time.Now().After(end) {
			t.Fatal("partida não terminou")
		}
		time.Sleep(10 * time.Millisecond)
	}
	m.Shutdown()
	want := []string{"created aneis-de-poder", "started", "ended abandoned", "closed over"}
	if got := obs.get(); !reflect.DeepEqual(got, want) {
		t.Fatalf("eventos %v, esperado %v", got, want)
	}
}
