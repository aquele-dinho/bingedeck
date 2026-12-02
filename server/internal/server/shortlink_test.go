package server

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/aquele-dinho/bingedeck/server/internal/deck"
	"github.com/aquele-dinho/bingedeck/server/internal/room"
)

func noRedirect() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func TestJoinByCodeAndShortLink(t *testing.T) {
	ts, _ := newTestServer(t, room.Timeouts{})
	host := dial(t, ts)
	host.send(map[string]any{"t": "create", "v": 1, "guide": "aneis-de-poder", "players": 2, "name": "Ana"})
	j := host.next("joined")
	code, _ := j["code"].(string)
	if room.NormalizeCode(code) != code {
		t.Fatalf("código %q fora do formato", code)
	}

	// Link curto: aceita minúsculas e hífen, redireciona para o guia.
	pretty := strings.ToLower(code[:4] + "-" + code[4:])
	res, err := noRedirect().Get(ts.URL + "/j/" + pretty)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	want := "https://aquele-dinho.github.io/bingedeck/aneis-de-poder/#convite=" + code
	if res.StatusCode != http.StatusFound || res.Header.Get("Location") != want {
		t.Fatalf("redirecionamento %d %q, esperado %q", res.StatusCode, res.Header.Get("Location"), want)
	}

	// Entrar pelo código (como foi digitado) inicia a partida.
	guest := dial(t, ts)
	guest.send(map[string]any{"t": "join", "v": 1, "code": pretty, "name": "Bia"})
	gj := guest.next("joined")
	if gj["seat"].(float64) != 1 || gj["secret"] != "" {
		t.Fatalf("joined por código: %v (o segredo longo não deve ir para quem entrou por código)", gj)
	}
	guest.until(func(m map[string]any) bool { return phase(m) == "playing" })

	// Depois que a partida começa, o código não leva a lugar nenhum.
	late := dial(t, ts)
	late.send(map[string]any{"t": "join", "v": 1, "code": code, "name": "Cris"})
	if e := late.next("error"); e["code"] != room.ErrNotFound {
		t.Fatalf("código depois do início: %v", e)
	}
	// O link curto também deixa de levar à sala (não confirma que ela existe).
	res, err = noRedirect().Get(ts.URL + "/j/" + code)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound || res.Header.Get("Location") != "" {
		t.Fatalf("link curto depois do início: %d %q", res.StatusCode, res.Header.Get("Location"))
	}
}

func TestCodeGuessingIsLimited(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cache := &deck.Cache{Source: deck.DirSource{Root: "../../../site"}, TTL: time.Minute}
	mgr := &room.Manager{Decks: cache, Log: log}
	ts := httptest.NewServer(mustHandler(t, New(Config{AllowedOrigins: []string{"aquele-dinho.github.io"}, CodeFailures: 3}, mgr, log)))
	defer ts.Close()
	defer mgr.Shutdown()

	codes := []int{}
	for i := 0; i < 5; i++ {
		res, err := noRedirect().Get(ts.URL + "/j/ZZZZZZZZ")
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		codes = append(codes, res.StatusCode)
	}
	if codes[0] != 404 || codes[4] != 429 {
		t.Fatalf("status = %v, esperado 404… depois 429", codes)
	}
	// O mesmo limite vale pelo WebSocket.
	p := dial(t, ts)
	p.send(map[string]any{"t": "join", "v": 1, "code": "ZZZZZZZZ", "name": "X"})
	if e := p.next("error"); e["code"] != room.ErrRateLimited {
		t.Fatalf("websocket: %v", e)
	}
}

func TestShortLinkInvalidCodes(t *testing.T) {
	ts, _ := newTestServer(t, room.Timeouts{})
	for _, path := range []string{"/j/abc", "/j/OOOOOOOO", "/j/../etc/passwd", "/j/K7P3XQ9M0"} {
		res, err := http.Get(ts.URL + path) // segue a limpeza de "/j/../x"
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusNotFound {
			t.Errorf("%s: status %d", path, res.StatusCode)
		}
	}
	// Raiz leva ao site.
	res, _ := noRedirect().Get(ts.URL + "/")
	res.Body.Close()
	if res.StatusCode != http.StatusFound {
		t.Errorf("raiz: %d", res.StatusCode)
	}
}

func TestQRCode(t *testing.T) {
	ts, _ := newTestServer(t, room.Timeouts{})
	res, err := http.Get(ts.URL + "/qr/k7p3-xq9m.svg")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/svg+xml" || !strings.HasPrefix(string(b), "<svg") {
		t.Fatalf("qr: %d %s %.60s", res.StatusCode, res.Header.Get("Content-Type"), b)
	}
	res, _ = http.Get(ts.URL + "/qr/nao-e-codigo.svg")
	res.Body.Close()
	if res.StatusCode != 404 {
		t.Fatalf("qr inválido: %d", res.StatusCode)
	}
}

func TestNormalizeCode(t *testing.T) {
	ok := map[string]string{"k7p3-xq9m": "K7P3XQ9M", " K7P3 XQ9M ": "K7P3XQ9M", "K7P3XQ9M": "K7P3XQ9M"}
	for in, want := range ok {
		if got := room.NormalizeCode(in); got != want {
			t.Errorf("%q → %q", in, got)
		}
	}
	for _, bad := range []string{"", "K7P3XQ9", "K7P3XQ9MM", "O0I1L000", "K7P3/XQ9"} {
		if got := room.NormalizeCode(bad); got != "" {
			t.Errorf("%q aceito como %q", bad, got)
		}
	}
}
