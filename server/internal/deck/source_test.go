package deck

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// copySite copia site/ para uma pasta temporária, para os testes poderem adulterar arquivos.
func copySite(t *testing.T) string {
	t.Helper()
	dst := t.TempDir()
	err := filepath.Walk(siteDir, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(siteDir, p)
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !strings.HasSuffix(p, ".json") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

func TestTamperedDeckIsRejected(t *testing.T) {
	dir := copySite(t)
	p := filepath.Join(dir, "aneis-de-poder/data/deck.json")
	b, _ := os.ReadFile(p)
	// Mesmo tamanho, conteúdo diferente: só o hash pega.
	b = []byte(strings.Replace(string(b), `"poder": 99`, `"poder": 98`, 1))
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Load(context.Background(), DirSource{Root: dir}, "aneis-de-poder", Options{})
	if err == nil || !strings.Contains(err.Error(), "sha256") {
		t.Fatalf("esperado erro de sha256, veio: %v", err)
	}
}

func TestUnknownAndBadGuideIDs(t *testing.T) {
	src := DirSource{Root: siteDir}
	for _, id := range []string{"nao-existe", "../site", "Aneis", ""} {
		if _, err := Load(context.Background(), src, id, Options{}); err == nil {
			t.Errorf("%q: esperado erro", id)
		}
	}
}

func TestPathTraversalRefused(t *testing.T) {
	src := DirSource{Root: siteDir}
	for _, rel := range []string{"../go.mod", "/etc/passwd", "a/../../x.json", `a\b.json`} {
		if _, err := src.Read(context.Background(), rel); err == nil {
			t.Errorf("%q: leitura permitida", rel)
		}
	}
}

func TestHTTPSource(t *testing.T) {
	srv := httptest.NewServer(http.StripPrefix("/bingedeck/", http.FileServer(http.Dir(siteDir))))
	defer srv.Close()
	src, err := NewHTTPSource(strings.Replace(srv.URL, "127.0.0.1", "localhost", 1) + "/bingedeck")
	if err != nil {
		t.Fatal(err)
	}
	l, err := Load(context.Background(), src, "aneis-de-poder", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Deck.Cards) != 28 {
		t.Fatalf("cartas = %d", len(l.Deck.Cards))
	}
}

func TestHTTPSourceRequiresHTTPS(t *testing.T) {
	for _, base := range []string{"http://example.com/", "ftp://x/", "https://u:p@example.com/", "https://example.com/?a=1"} {
		if _, err := NewHTTPSource(base); err == nil {
			t.Errorf("%s: aceito", base)
		}
	}
	if _, err := NewHTTPSource("https://aquele-dinho.github.io/bingedeck/"); err != nil {
		t.Error(err)
	}
}

func TestHTTPSourceRefusesCrossHostRedirect(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{}`))
	}))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/guides.json", http.StatusFound)
	}))
	defer srv.Close()
	src, err := NewHTTPSource(strings.Replace(srv.URL, "127.0.0.1", "localhost", 1) + "/")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.Read(context.Background(), "guides.json"); err == nil || !strings.Contains(err.Error(), "outro domínio") {
		t.Fatalf("esperado recusa do redirecionamento, veio: %v", err)
	}
}
