package room

import (
	"context"
	"log/slog"
	"math/rand/v2" // a semente global de math/rand/v2 já vem de crypto/rand
	"strings"
	"sync"

	"github.com/aquele-dinho/bingedeck/server/internal/deck"
	"github.com/aquele-dinho/bingedeck/server/internal/engine"
)

// DeckProvider entrega o baralho de um guia (normalmente um *deck.Cache).
type DeckProvider interface {
	Get(ctx context.Context, guideID string) (*deck.Loaded, error)
}

// Manager cria, encontra e encerra salas.
type Manager struct {
	Decks    DeckProvider
	MaxRooms int
	Timeouts Timeouts
	Log      *slog.Logger

	mu    sync.Mutex
	rooms map[string]*Room
}

// Count devolve o número de salas abertas.
func (m *Manager) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.rooms)
}

// Create abre uma sala para o guia e devolve a sala e o segredo do convite.
func (m *Manager) Create(ctx context.Context, guideID string, players int) (*Room, string, error) {
	if players < engine.MinPlayers || players > engine.MaxPlayers {
		return nil, "", coded(ErrBadRequest, "jogadores deve ser de %d a %d", engine.MinPlayers, engine.MaxPlayers)
	}
	m.mu.Lock()
	full := m.MaxRooms > 0 && len(m.rooms) >= m.MaxRooms
	m.mu.Unlock()
	if full {
		return nil, "", coded(ErrServerFull, "servidor cheio, tente em alguns minutos")
	}
	d, err := m.Decks.Get(ctx, guideID)
	if err != nil {
		m.Log.Warn("baralho indisponível", "guide", guideID, "erro", err)
		return nil, "", coded(ErrDeck, "baralho %q indisponível", guideID)
	}
	if len(d.Deck.Cards) < players {
		return nil, "", coded(ErrBadRequest, "baralho pequeno demais para %d jogadores", players)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.rooms == nil {
		m.rooms = map[string]*Room{}
	}
	if m.MaxRooms > 0 && len(m.rooms) >= m.MaxRooms {
		return nil, "", coded(ErrServerFull, "servidor cheio, tente em alguns minutos")
	}
	var id string
	for {
		id = newRoomID()
		if _, taken := m.rooms[id]; !taken {
			break
		}
	}
	secret := randomString(16)
	r := newRoom(id, secret, d, players, m.Timeouts, m.Log, m.remove)
	m.rooms[id] = r
	m.Log.Info("sala criada", "room", id, "guide", guideID, "jogadores", players, "deck", d.Version)
	return r, secret, nil
}

// Get encontra uma sala aberta.
func (m *Manager) Get(id string) (*Room, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rooms[id]
	return r, ok
}

func (m *Manager) remove(r *Room) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.rooms[r.ID] == r {
		delete(m.rooms, r.ID)
	}
}

// Shutdown encerra todas as salas (desligamento do servidor).
func (m *Manager) Shutdown() {
	m.mu.Lock()
	rooms := make([]*Room, 0, len(m.rooms))
	for _, r := range m.rooms {
		rooms = append(rooms, r)
	}
	m.mu.Unlock()
	for _, r := range rooms {
		_ = r.do(func() { r.shutdown("servidor reiniciando") })
	}
}

// IDs de sala: 10 caracteres sem letras ambíguas (fáceis de ditar).
const idAlphabet = "23456789abcdefghjkmnpqrstuvwxyz"

func newRoomID() string {
	b := make([]byte, 10)
	for i := range b {
		b[i] = idAlphabet[rand.IntN(len(idAlphabet))]
	}
	return string(b)
}

// ValidRoomID confere o formato de um id de sala vindo do cliente.
func ValidRoomID(id string) bool {
	if len(id) != 10 {
		return false
	}
	for i := 0; i < len(id); i++ {
		if !strings.ContainsRune(idAlphabet, rune(id[i])) {
			return false
		}
	}
	return true
}
