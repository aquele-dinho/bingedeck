package server

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/aquele-dinho/bingedeck/server/internal/deck"
	"github.com/aquele-dinho/bingedeck/server/internal/room"
)

func newTestServer(t *testing.T, to room.Timeouts) (*httptest.Server, *room.Manager) {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cache := &deck.Cache{Source: deck.DirSource{Root: "../../../site"}, TTL: time.Minute}
	mgr := &room.Manager{Decks: cache, MaxRooms: 50, Timeouts: to, Log: log}
	srv := New(Config{AllowedOrigins: []string{"aquele-dinho.github.io"}, MsgPerSecond: 1000}, mgr, log)
	ts := httptest.NewServer(mustHandler(t, srv))
	t.Cleanup(func() { mgr.Shutdown(); ts.Close() })
	return ts, mgr
}

type player struct {
	t    *testing.T
	conn *websocket.Conn
	ctx  context.Context
}

func dial(t *testing.T, ts *httptest.Server) *player {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	url := "ws" + strings.TrimPrefix(ts.URL, "http") + "/v1/ws"
	c, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {"https://aquele-dinho.github.io"}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.CloseNow() })
	return &player{t: t, conn: c, ctx: ctx}
}

func (p *player) send(m map[string]any) {
	p.t.Helper()
	b, _ := json.Marshal(m)
	if err := p.conn.Write(p.ctx, websocket.MessageText, b); err != nil {
		p.t.Fatal(err)
	}
}

// next lê a próxima mensagem; falha se ela não for do tipo esperado.
func (p *player) next(want string) map[string]any {
	p.t.Helper()
	_, b, err := p.conn.Read(p.ctx)
	if err != nil {
		p.t.Fatalf("esperando %q: %v", want, err)
	}
	var m map[string]any
	json.Unmarshal(b, &m)
	if m["t"] != want {
		p.t.Fatalf("esperado %q, veio %s", want, b)
	}
	return m
}

// until lê mensagens até uma satisfazer f.
func (p *player) until(f func(map[string]any) bool) map[string]any {
	p.t.Helper()
	for {
		_, b, err := p.conn.Read(p.ctx)
		if err != nil {
			p.t.Fatal(err)
		}
		var m map[string]any
		json.Unmarshal(b, &m)
		if f(m) {
			return m
		}
	}
}

func phase(m map[string]any) string {
	if m["t"] != "state" {
		return ""
	}
	return m["room"].(map[string]any)["phase"].(string)
}

func game(m map[string]any) map[string]any {
	g, _ := m["game"].(map[string]any)
	return g
}

func createAndJoin(t *testing.T, ts *httptest.Server, players int) ([]*player, map[string]any) {
	host := dial(t, ts)
	host.send(map[string]any{"t": "create", "v": 1, "guide": "aneis-de-poder", "players": players, "name": "Ana"})
	joined := host.next("joined")
	ps := []*player{host}
	for i := 1; i < players; i++ {
		p := dial(t, ts)
		p.send(map[string]any{"t": "join", "v": 1, "room": joined["room"], "secret": joined["secret"], "name": "Bia\x00 <b>"})
		j := p.next("joined")
		if int(j["seat"].(float64)) != i {
			t.Fatalf("assento %v, esperado %d", j["seat"], i)
		}
		ps = append(ps, p)
	}
	return ps, joined
}

func TestFullGameOverWebSocket(t *testing.T) {
	ts, _ := newTestServer(t, room.Timeouts{})
	ps, _ := createAndJoin(t, ts, 2)

	// Todos recebem o estado "playing"; os nomes chegam limpos.
	var st []map[string]any
	for _, p := range ps {
		s := p.until(func(m map[string]any) bool { return phase(m) == "playing" })
		st = append(st, s)
	}
	seats := st[0]["room"].(map[string]any)["seats"].([]any)
	if name := seats[1].(map[string]any)["name"]; name != "Bia <b>" {
		t.Fatalf("nome não foi limpo: %q", name)
	}
	if game(st[0])["topCard"] == game(st[1])["topCard"] {
		t.Fatal("os dois jogadores veem a mesma carta")
	}

	// Joga até o fim: quem tem a vez escolhe "poder".
	last := st
	for rounds := 0; ; rounds++ {
		if rounds > 400 {
			t.Fatal("partida não terminou")
		}
		g := game(last[0])
		if g["over"] == true {
			break
		}
		chooser := int(g["chooser"].(float64))
		ps[chooser].send(map[string]any{"t": "choose", "attr": "poder"})
		want := g["round"].(float64) + 1
		for i, p := range ps {
			last[i] = p.until(func(m map[string]any) bool {
				return m["t"] == "state" && game(m) != nil && game(m)["round"].(float64) == want
			})
		}
	}
	if phase(last[0]) != "over" {
		t.Fatalf("fase final %q", phase(last[0]))
	}
	if last[0]["reason"] != room.EndFinished {
		t.Fatalf("motivo %v", last[0]["reason"])
	}

	// Revanche: quando os dois pedem, uma nova partida começa.
	for _, p := range ps {
		p.send(map[string]any{"t": "rematch"})
	}
	ps[0].until(func(m map[string]any) bool { return phase(m) == "playing" && game(m)["round"].(float64) == 0 })
}

func TestWrongTurnAndBadInput(t *testing.T) {
	ts, _ := newTestServer(t, room.Timeouts{})
	ps, _ := createAndJoin(t, ts, 2)
	s := ps[0].until(func(m map[string]any) bool { return phase(m) == "playing" })
	other := 1 - int(game(s)["chooser"].(float64))
	ps[other].send(map[string]any{"t": "choose", "attr": "poder"})
	e := ps[other].until(func(m map[string]any) bool { return m["t"] == "error" })
	if e["code"] != room.ErrNotYourTurn {
		t.Fatalf("código %v", e["code"])
	}
	ps[other].send(map[string]any{"t": "dance"})
	e = ps[other].until(func(m map[string]any) bool { return m["t"] == "error" })
	if e["code"] != room.ErrBadRequest {
		t.Fatalf("código %v", e["code"])
	}
}

func TestJoinWithWrongSecret(t *testing.T) {
	ts, _ := newTestServer(t, room.Timeouts{})
	host := dial(t, ts)
	host.send(map[string]any{"t": "create", "v": 1, "guide": "aneis-de-poder", "players": 2, "name": "Ana"})
	j := host.next("joined")
	p := dial(t, ts)
	p.send(map[string]any{"t": "join", "v": 1, "room": j["room"], "secret": "chute", "name": "X"})
	if e := p.next("error"); e["code"] != room.ErrUnauthorized {
		t.Fatalf("código %v", e["code"])
	}
}

func TestUnknownRoomGuideAndVersion(t *testing.T) {
	ts, _ := newTestServer(t, room.Timeouts{})
	cases := []struct {
		msg  map[string]any
		code string
	}{
		{map[string]any{"t": "join", "v": 1, "room": "aaaaaaaaaa", "secret": "x"}, room.ErrNotFound},
		{map[string]any{"t": "join", "v": 1, "room": "../etc", "secret": "x"}, room.ErrNotFound},
		{map[string]any{"t": "create", "v": 1, "guide": "nao-existe", "players": 2}, room.ErrDeck},
		{map[string]any{"t": "create", "v": 1, "guide": "aneis-de-poder", "players": 9}, room.ErrBadRequest},
		{map[string]any{"t": "create", "v": 99, "guide": "aneis-de-poder", "players": 2}, room.ErrUnsupportedVer},
		{map[string]any{"t": "choose", "v": 1, "attr": "poder"}, room.ErrBadRequest},
	}
	for _, c := range cases {
		p := dial(t, ts)
		p.send(c.msg)
		if e := p.next("error"); e["code"] != c.code {
			t.Errorf("%v: código %v, esperado %s", c.msg, e["code"], c.code)
		}
	}
}

func TestResumeAfterDisconnect(t *testing.T) {
	ts, _ := newTestServer(t, room.Timeouts{})
	host := dial(t, ts)
	host.send(map[string]any{"t": "create", "v": 1, "guide": "aneis-de-poder", "players": 2, "name": "Ana"})
	hj := host.next("joined")
	guest := dial(t, ts)
	guest.send(map[string]any{"t": "join", "v": 1, "room": hj["room"], "secret": hj["secret"], "name": "Bia"})
	gj := guest.next("joined")
	guest.conn.Close(websocket.StatusNormalClosure, "")

	// O anfitrião vê a Bia desconectada.
	host.until(func(m map[string]any) bool {
		if m["t"] != "state" {
			return false
		}
		s := m["room"].(map[string]any)["seats"].([]any)[1].(map[string]any)
		return s["taken"] == true && s["connected"] == false
	})

	// Ela volta com o token e recebe o próprio assento.
	back := dial(t, ts)
	back.send(map[string]any{"t": "resume", "v": 1, "room": hj["room"], "token": gj["token"]})
	if j := back.next("joined"); int(j["seat"].(float64)) != 1 {
		t.Fatalf("voltou no assento %v", j["seat"])
	}
	// Token errado é recusado.
	bad := dial(t, ts)
	bad.send(map[string]any{"t": "resume", "v": 1, "room": hj["room"], "token": "x"})
	if e := bad.next("error"); e["code"] != room.ErrUnauthorized {
		t.Fatalf("código %v", e["code"])
	}
}

func TestTurnTimeoutPlaysForYou(t *testing.T) {
	ts, _ := newTestServer(t, room.Timeouts{Turn: 300 * time.Millisecond, Disconnected: 300 * time.Millisecond})
	ps, _ := createAndJoin(t, ts, 2)
	ps[0].until(func(m map[string]any) bool { return phase(m) == "playing" })
	// Ninguém escolhe; o servidor sorteia o atributo.
	m := ps[0].until(func(m map[string]any) bool {
		return m["t"] == "state" && game(m) != nil && game(m)["round"].(float64) >= 1
	})
	if game(m)["lastRound"] == nil {
		t.Fatal("rodada automática sem resultado")
	}
}

func TestLeaveMidGameEndsByForfeit(t *testing.T) {
	ts, _ := newTestServer(t, room.Timeouts{})
	ps, _ := createAndJoin(t, ts, 2)
	ps[0].until(func(m map[string]any) bool { return phase(m) == "playing" })
	ps[1].send(map[string]any{"t": "leave"})
	m := ps[0].until(func(m map[string]any) bool { return phase(m) == "over" })
	if m["reason"] != room.EndForfeit {
		t.Fatalf("motivo %v", m["reason"])
	}
	if w := game(m)["winners"].([]any); len(w) != 1 || w[0].(float64) != 0 {
		t.Fatalf("vencedores %v", w)
	}
}

func TestOriginRefused(t *testing.T) {
	ts, _ := newTestServer(t, room.Timeouts{})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	url := "ws" + strings.TrimPrefix(ts.URL, "http") + "/v1/ws"
	_, res, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {"https://site-malicioso.example"}}})
	if err == nil {
		t.Fatal("origem estranha aceita")
	}
	if res == nil || res.StatusCode != http.StatusForbidden {
		t.Fatalf("status %v", res)
	}
}

func TestOversizedMessageClosesConnection(t *testing.T) {
	ts, _ := newTestServer(t, room.Timeouts{})
	p := dial(t, ts)
	big := strings.Repeat("x", 10_000)
	p.send(map[string]any{"t": "create", "v": 1, "guide": big})
	if _, _, err := p.conn.Read(p.ctx); err == nil {
		t.Fatal("mensagem gigante não encerrou a conexão")
	}
}

func TestMessageRateLimit(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cache := &deck.Cache{Source: deck.DirSource{Root: "../../../site"}, TTL: time.Minute}
	mgr := &room.Manager{Decks: cache, Log: log}
	ts := httptest.NewServer(mustHandler(t, New(Config{AllowedOrigins: []string{"aquele-dinho.github.io"}, MsgPerSecond: 1}, mgr, log)))
	defer ts.Close()
	defer mgr.Shutdown()
	ps, _ := createAndJoin(t, ts, 2)
	for i := 0; i < 5; i++ {
		ps[0].send(map[string]any{"t": "rematch"})
	}
	e := ps[0].until(func(m map[string]any) bool { return m["t"] == "error" && m["code"] == room.ErrRateLimited })
	if e == nil {
		t.Fatal("sem limite de mensagens")
	}
}

func TestHealthz(t *testing.T) {
	ts, _ := newTestServer(t, room.Timeouts{})
	res, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var m map[string]any
	json.NewDecoder(res.Body).Decode(&m)
	if res.StatusCode != 200 || m["ok"] != true {
		t.Fatalf("healthz: %d %v", res.StatusCode, m)
	}
	if res.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("cabeçalho de segurança ausente")
	}
}

func TestClientIPTrustsOnlyPrivateProxy(t *testing.T) {
	s := &Server{cfg: Config{TrustProxy: true}}
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("X-Real-IP", "203.0.113.9")
	r.RemoteAddr = "172.18.0.5:5555" // proxy na rede do Docker
	if got := s.clientIP(r); got != "203.0.113.9" {
		t.Fatalf("via proxy: %s", got)
	}
	r.RemoteAddr = "198.51.100.7:5555" // conexão direta da internet
	if got := s.clientIP(r); got != "198.51.100.7" {
		t.Fatalf("direto: %s (cabeçalho forjado aceito)", got)
	}
}
