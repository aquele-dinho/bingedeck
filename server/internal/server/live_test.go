package server

import (
	"context"
	"net"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// TestLiveServer joga uma partida inteira contra um servidor de verdade.
// Só roda quando BINGEDECK_E2E_URL está definido, por exemplo:
//
//	BINGEDECK_E2E_URL=wss://bingedeck.tiodati.dev/v1/ws go test -run TestLiveServer ./internal/server/
//
// BINGEDECK_E2E_IP força o IP de conexão (útil enquanto o DNS local não atualiza).
func TestLiveServer(t *testing.T) {
	url := os.Getenv("BINGEDECK_E2E_URL")
	if url == "" {
		t.Skip("defina BINGEDECK_E2E_URL para testar um servidor publicado")
	}
	ip := os.Getenv("BINGEDECK_E2E_IP")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	dialer := &net.Dialer{Timeout: 10 * time.Second}
	client := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if ip != "" {
				_, port, _ := net.SplitHostPort(addr)
				addr = net.JoinHostPort(ip, port)
			}
			return dialer.DialContext(ctx, network, addr)
		},
	}}
	dial := func() *player {
		c, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{
			HTTPClient: client,
			HTTPHeader: http.Header{"Origin": {"https://aquele-dinho.github.io"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.CloseNow() })
		return &player{t: t, conn: c, ctx: ctx}
	}

	start := time.Now()
	host := dial()
	host.send(map[string]any{"t": "create", "v": 1, "guide": "aneis-de-poder", "players": 2, "name": "Teste A"})
	j := host.next("joined")
	guest := dial()
	guest.send(map[string]any{"t": "join", "v": 1, "room": j["room"], "secret": j["secret"], "name": "Teste B"})
	guest.next("joined")
	ps := []*player{host, guest}
	last := []map[string]any{
		host.until(func(m map[string]any) bool { return phase(m) == "playing" }),
		guest.until(func(m map[string]any) bool { return phase(m) == "playing" }),
	}
	t.Logf("sala %v pronta em %v", j["room"], time.Since(start).Round(time.Millisecond))

	var rtt time.Duration
	rounds := 0
	for game(last[0])["over"] != true {
		g := game(last[0])
		chooser := int(g["chooser"].(float64))
		want := g["round"].(float64) + 1
		// Ritmo humano: o servidor limita 5 mensagens por segundo por conexão.
		time.Sleep(250 * time.Millisecond)
		t0 := time.Now()
		ps[chooser].send(map[string]any{"t": "choose", "attr": "poder"})
		for i, p := range ps {
			last[i] = p.until(func(m map[string]any) bool {
				return m["t"] == "state" && game(m) != nil && game(m)["round"].(float64) == want
			})
		}
		rtt += time.Since(t0)
		rounds++
		if rounds > 250 {
			t.Fatal("partida não terminou")
		}
	}
	t.Logf("partida completa: %d rodadas, tempo médio por rodada (ida e volta) %v", rounds, (rtt / time.Duration(rounds)).Round(time.Millisecond))
	host.send(map[string]any{"t": "leave"})
	guest.send(map[string]any{"t": "leave"})
}
