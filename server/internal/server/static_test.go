package server

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aquele-dinho/bingedeck/server/internal/deck"
	"github.com/aquele-dinho/bingedeck/server/internal/room"
)

func mustHandler(t *testing.T, s *Server) http.Handler {
	t.Helper()
	h, err := s.Handler()
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// siteServer serve uma cópia mínima do site, com armadilhas (arquivo oculto,
// pasta sem index, symlink para fora).
func siteServer(t *testing.T) *httptest.Server {
	t.Helper()
	dir := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(dir, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("index.html", "<h1>inicio</h1>")
	write("guides.json", `{"format":"x"}`)
	write("aneis-de-poder/index.html", "<h1>guia</h1>")
	write("assets/app.js", "1")
	write("manifest.webmanifest", `{"name":"x"}`)
	write("sw.js", "self.x=1")
	write(".git/config", "segredo")
	write("semindex/arquivo.txt", "x")
	outside := filepath.Join(t.TempDir(), "fora.txt")
	os.WriteFile(outside, []byte("fora"), 0o644)
	os.Symlink(outside, filepath.Join(dir, "atalho.txt"))

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	mgr := &room.Manager{Decks: &deck.Cache{Source: deck.DirSource{Root: "../../../site"}, TTL: time.Minute}, Log: log}
	ts := httptest.NewServer(mustHandler(t, New(Config{StaticDir: dir, AllowedOrigins: []string{"aquele-dinho.github.io"}}, mgr, log)))
	t.Cleanup(func() { mgr.Shutdown(); ts.Close() })
	return ts
}

func TestStaticSite(t *testing.T) {
	ts := siteServer(t)
	// Segue redirecionamentos: "/../x" é limpo pelo roteador do Go para "/x".
	get := func(path string) (int, string, http.Header) {
		res, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b), res.Header
	}

	cases := []struct {
		path string
		code int
		body string
	}{
		{"/", 200, "inicio"},
		{"/guides.json", 200, "format"},
		{"/aneis-de-poder/", 200, "guia"},
		{"/assets/app.js", 200, "1"},
		{"/.git/config", 404, ""},
		{"/semindex/", 404, ""},  // sem listagem de diretório
		{"/atalho.txt", 404, ""}, // symlink para fora da pasta
		{"/../../etc/passwd", 404, ""},
		{"/nada.html", 404, ""},
	}
	for _, c := range cases {
		code, body, _ := get(c.path)
		if code != c.code || (c.body != "" && !strings.Contains(body, c.body)) {
			t.Errorf("%s: %d %.40q, esperado %d %q", c.path, code, body, c.code, c.body)
		}
	}
	// Rotas do jogo continuam funcionando ao lado do site.
	if code, _, _ := get("/healthz"); code != 200 {
		t.Errorf("/healthz: %d", code)
	}
	// Revalidação: no-cache + Last-Modified.
	_, _, h := get("/guides.json")
	if h.Get("Cache-Control") != "no-cache" || h.Get("Last-Modified") == "" || !strings.HasPrefix(h.Get("Content-Type"), "application/json") {
		t.Errorf("cabeçalhos: %v", h)
	}
}

// O app instalável (PWA) depende do tipo do manifesto e de o service worker ser
// sempre revalidado (nunca servido de cache sem checar).
func TestStaticPWAFiles(t *testing.T) {
	ts := siteServer(t)
	for path, ctype := range map[string]string{
		"/manifest.webmanifest": "application/manifest+json",
		"/sw.js":                "javascript",
	} {
		res, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 200 || !strings.Contains(res.Header.Get("Content-Type"), ctype) || res.Header.Get("Cache-Control") != "no-cache" {
			t.Errorf("%s: %d %v", path, res.StatusCode, res.Header)
		}
	}
}

func TestShortLinkWithLocalSite(t *testing.T) {
	ts := siteServer(t)
	host := dial(t, ts)
	host.send(map[string]any{"t": "create", "v": 1, "guide": "aneis-de-poder", "players": 2, "name": "Ana"})
	code := host.next("joined")["code"].(string)
	// QR usa o caminho em maiúsculas; os dois funcionam.
	for _, p := range []string{"/j/" + code, "/J/" + code} {
		res, err := noRedirect().Get(ts.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if want := "/aneis-de-poder/#convite=" + code; res.StatusCode != http.StatusFound || res.Header.Get("Location") != want {
			t.Fatalf("%s → %d %q, esperado %q", p, res.StatusCode, res.Header.Get("Location"), want)
		}
	}
}
