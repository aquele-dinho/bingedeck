package room

import (
	"context"
	crand "crypto/rand"
	"errors"
	"log/slog"
	"math/big"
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
	// Observer recebe eventos para métricas (opcional).
	Observer Observer

	mu    sync.Mutex
	rooms map[string]*Room
	codes map[string]*Room
}

// Count devolve o número de salas abertas.
func (m *Manager) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.rooms)
}

// Create abre uma sala com o baralho inteiro do guia.
func (m *Manager) Create(ctx context.Context, guideID string, players int) (*Room, string, error) {
	return m.CreateThemed(ctx, guideID, players, nil)
}

// CreateThemed abre uma sala para o guia e devolve a sala e o segredo do convite.
// Com groups (não nulo), a partida usa só as cartas desses grupos do baralho
// (ver deck.Deck.Subset); a escolha vale para a vida toda da sala.
func (m *Manager) CreateThemed(ctx context.Context, guideID string, players int, groups []string) (*Room, string, error) {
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
		// guideID vem do navegador: entra no log, mas curto.
		m.Log.Warn("baralho indisponível", "guide", clip(guideID, 64), "erro", clip(err.Error(), 300))
		return nil, "", coded(ErrDeck, "baralho %q indisponível", guideID)
	}
	var theme *ThemeInfo
	if groups != nil {
		t, err := d.Deck.Subset(groups)
		if err != nil {
			var te *deck.ThemeError
			if errors.As(err, &te) && te.TooSmall {
				return nil, "", coded(ErrDeckTooSmall, "%s", te.Msg)
			}
			return nil, "", coded(ErrBadRequest, "tema inválido: %v", err)
		}
		// A sala usa o baralho reduzido; versão e hash continuam os do baralho
		// publicado, que é o que o navegador confere.
		sub := *d
		sub.Deck = t.Deck
		d = &sub
		theme = &ThemeInfo{Groups: t.Groups, Cards: len(t.Deck.Cards), SpecialDropped: t.SpecialDropped}
	}
	if len(d.Deck.Cards) < players {
		return nil, "", coded(ErrBadRequest, "baralho pequeno demais para %d jogadores", players)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.rooms == nil {
		m.rooms = map[string]*Room{}
		m.codes = map[string]*Room{}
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
	var code string
	for {
		code = newCode()
		if _, taken := m.codes[code]; !taken {
			break
		}
	}
	secret := randomString(16)
	obs := m.Observer
	if obs == nil {
		obs = nopObserver{}
	}
	r := newRoom(id, code, secret, d, theme, players, m.Timeouts, m.Log, obs, m.remove)
	m.rooms[id] = r
	m.codes[code] = r
	m.Log.Info("sala criada", "room", id, "guide", guideID, "jogadores", players, "deck", d.Version, "cartas", len(d.Deck.Cards), "tema", theme != nil)
	obs.RoomCreated(guideID, d.Version, players)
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
	if m.codes[r.Code] == r {
		delete(m.codes, r.Code)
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

// ByCode encontra uma sala pelo código curto (já normalizado).
func (m *Manager) ByCode(code string) (*Room, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.codes[code]
	return r, ok
}

// Códigos de convite: 8 caracteres, maiúsculos, sem os ambíguos 0 O 1 I L.
// Exibidos como XXXX-XXXX; ao digitar, hífen, espaços e caixa não importam.
const codeAlphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"
const CodeLen = 8

func newCode() string {
	// crypto/rand: o código é a credencial do convite.
	b := make([]byte, CodeLen)
	for i := range b {
		n, err := crand.Int(crand.Reader, big.NewInt(int64(len(codeAlphabet))))
		if err != nil {
			panic(err)
		}
		b[i] = codeAlphabet[n.Int64()]
	}
	return string(b)
}

// NormalizeCode aceita "k7p3-xq9m", " K7P3 XQ9M " etc. e devolve "K7P3XQ9M",
// ou "" se não for um código válido.
func NormalizeCode(s string) string {
	s = strings.ToUpper(strings.NewReplacer("-", "", " ", "", "_", "", ".", "").Replace(s))
	if len(s) != CodeLen {
		return ""
	}
	for i := 0; i < len(s); i++ {
		if !strings.ContainsRune(codeAlphabet, rune(s[i])) {
			return ""
		}
	}
	return s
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

// clip corta textos vindos do cliente antes de irem para o log.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
