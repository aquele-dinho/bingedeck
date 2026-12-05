package server

import (
	"testing"

	"github.com/aquele-dinho/bingedeck/server/internal/room"
)

func sum(v any) int {
	n := 0
	for _, x := range v.([]any) {
		n += int(x.(float64))
	}
	return n
}

// A sala criada com tema deal só as cartas dos grupos, todos veem o tema e a
// regra do Super Trunfo é retirada quando Sauron fica de fora.
func TestThemedGameOverWebSocket(t *testing.T) {
	ts, _ := newTestServer(t, room.Timeouts{})
	host := dial(t, ts)
	host.send(map[string]any{"t": "create", "v": 1, "guide": "aneis-de-poder", "players": 2, "name": "Ana",
		"filter": map[string]any{"groups": []string{"faction:Elfos", "faction:Anões"}}})
	j := host.next("joined")
	guest := dial(t, ts)
	guest.send(map[string]any{"t": "join", "v": 1, "room": j["room"], "secret": j["secret"], "name": "Bia"})
	guest.next("joined")

	for i, p := range []*player{host, guest} {
		st := p.until(func(m map[string]any) bool { return phase(m) == "playing" })
		theme, _ := st["room"].(map[string]any)["theme"].(map[string]any)
		if theme == nil || theme["cards"].(float64) != 12 || len(theme["groups"].([]any)) != 2 || theme["specialDropped"] != true {
			t.Fatalf("jogador %d: tema %v", i, theme)
		}
		if got := sum(game(st)["counts"]); got != 12 {
			t.Fatalf("jogador %d: %d cartas na mesa, esperado 12", i, got)
		}
	}
}

func TestThemeErrors(t *testing.T) {
	ts, _ := newTestServer(t, room.Timeouts{})
	cases := []struct {
		name   string
		groups any
		code   string
	}{
		{"pequeno demais", []string{"faction:Anões"}, room.ErrDeckTooSmall},
		{"não combinam", []string{"faction:Anões", "faction:Sombra & Mordor"}, room.ErrBadRequest},
		{"desconhecido", []string{"../../etc"}, room.ErrBadRequest},
		{"vazio", []string{}, room.ErrBadRequest},
		{"nulo", nil, room.ErrBadRequest},
	}
	for _, c := range cases {
		p := dial(t, ts)
		p.send(map[string]any{"t": "create", "v": 1, "guide": "aneis-de-poder", "players": 2,
			"filter": map[string]any{"groups": c.groups}})
		if e := p.next("error"); e["code"] != c.code {
			t.Errorf("%s: código %v, esperado %s", c.name, e["code"], c.code)
		}
	}
}

// Sem filtro, nada muda: baralho inteiro e nenhum tema no estado.
func TestNoFilterKeepsFullDeck(t *testing.T) {
	ts, _ := newTestServer(t, room.Timeouts{})
	ps, _ := createAndJoin(t, ts, 2)
	st := ps[0].until(func(m map[string]any) bool { return phase(m) == "playing" })
	if _, has := st["room"].(map[string]any)["theme"]; has {
		t.Errorf("tema inesperado: %v", st["room"])
	}
	if got := sum(game(st)["counts"]); got != 28 {
		t.Errorf("cartas = %d, esperado 28", got)
	}
}
