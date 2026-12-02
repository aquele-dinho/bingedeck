package deck

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	CatalogFormat  = "bingedeck-catalog/v1"
	ManifestFormat = "bingedeck-manifest/v1"
	GuideFormat    = "bingedeck-guide/v1"

	// MaxFileBytes limita qualquer arquivo lido de uma fonte.
	MaxFileBytes = 2 << 20
)

var (
	guidePathRe    = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*/$`)
	manifestPathRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*/manifest\.json$`)
	dataPathRe     = regexp.MustCompile(`^[a-z0-9_-]+(/[a-z0-9_-]+)*\.json$`)
	sha256Re       = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// Catalog é o guides.json na raiz do site.
type Catalog struct {
	Format string         `json:"format"`
	Guides []CatalogEntry `json:"guides"`
}

type CatalogEntry struct {
	ID       string            `json:"id"`
	Path     string            `json:"path"`
	Manifest string            `json:"manifest"`
	Playable bool              `json:"playable"`
	Title    map[string]string `json:"title"`
}

// Manifest é o manifest.json de cada guia.
type Manifest struct {
	Schema    string            `json:"$schema,omitempty"`
	Format    string            `json:"format"`
	ID        string            `json:"id"`
	Version   string            `json:"version"`
	Title     map[string]string `json:"title"`
	Languages []string          `json:"languages"`
	Files     struct {
		Guide FileRef `json:"guide"`
		Deck  FileRef `json:"deck"`
	} `json:"files"`
}

type FileRef struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int    `json:"bytes"`
}

// Source lê arquivos do site a partir de caminhos relativos à raiz.
type Source interface {
	Read(ctx context.Context, rel string) ([]byte, error)
	String() string
}

// DirSource lê de uma pasta local (ex.: site/ no repositório ou um volume).
type DirSource struct{ Root string }

func (s DirSource) String() string { return s.Root }

func (s DirSource) Read(_ context.Context, rel string) ([]byte, error) {
	if err := checkRel(rel); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(s.Root) // impede escapar da pasta, inclusive por symlink
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.Open(filepath.FromSlash(rel))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%s: não encontrado", rel)
		}
		return nil, err
	}
	defer f.Close()
	return readLimited(f, rel)
}

// HTTPSource lê do site publicado (ex.: https://aquele-dinho.github.io/bingedeck/).
type HTTPSource struct {
	Base   *url.URL
	Client *http.Client
}

// NewHTTPSource exige https, exceto para localhost (desenvolvimento).
func NewHTTPSource(base string) (*HTTPSource, error) {
	u, err := url.Parse(base)
	if err != nil {
		return nil, fmt.Errorf("endereço base inválido: %w", err)
	}
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return nil, fmt.Errorf("endereço base precisa ser https: %s", base)
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("endereço base não pode ter usuário, query ou fragmento: %s", base)
	}
	if !strings.HasSuffix(u.Path, "/") {
		u.Path += "/"
	}
	host := u.Host
	client := &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Host != host {
				return fmt.Errorf("redirecionamento para outro domínio recusado: %s", req.URL.Host)
			}
			if len(via) >= 3 {
				return errors.New("redirecionamentos demais")
			}
			return nil
		},
	}
	return &HTTPSource{Base: u, Client: client}, nil
}

func (s *HTTPSource) String() string { return s.Base.String() }

func (s *HTTPSource) Read(ctx context.Context, rel string) ([]byte, error) {
	if err := checkRel(rel); err != nil {
		return nil, err
	}
	u := s.Base.JoinPath(rel)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "bingedeck-server")
	res, err := s.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", u, res.StatusCode)
	}
	return readLimited(res.Body, rel)
}

func checkRel(rel string) error {
	if rel == "" || strings.HasPrefix(rel, "/") || strings.Contains(rel, "\\") || path.Clean(rel) != rel || strings.HasPrefix(rel, "..") || strings.Contains(rel, "/../") {
		return fmt.Errorf("caminho %q recusado", rel)
	}
	return nil
}

func readLimited(r io.Reader, name string) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, MaxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > MaxFileBytes {
		return nil, fmt.Errorf("%s: maior que %d bytes", name, MaxFileBytes)
	}
	return b, nil
}

func decodeJSON(data []byte, v any, name string) error {
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// ReadCatalog lê e confere o guides.json.
func ReadCatalog(ctx context.Context, src Source) (*Catalog, error) {
	b, err := src.Read(ctx, "guides.json")
	if err != nil {
		return nil, err
	}
	var c Catalog
	if err := decodeJSON(b, &c, "guides.json"); err != nil {
		return nil, err
	}
	var p []string
	if c.Format != CatalogFormat {
		p = append(p, fmt.Sprintf("format %q, esperado %q", c.Format, CatalogFormat))
	}
	seen := map[string]bool{}
	for i, g := range c.Guides {
		if !slugRe.MatchString(g.ID) {
			p = append(p, fmt.Sprintf("guides[%d]: id %q inválido", i, g.ID))
		}
		if seen[g.ID] {
			p = append(p, fmt.Sprintf("guides[%d]: id %q repetido", i, g.ID))
		}
		seen[g.ID] = true
		if !guidePathRe.MatchString(g.Path) || g.Path != g.ID+"/" {
			p = append(p, fmt.Sprintf("guides[%d] (%s): path %q deve ser %q", i, g.ID, g.Path, g.ID+"/"))
		}
		if !manifestPathRe.MatchString(g.Manifest) || g.Manifest != g.Path+"manifest.json" {
			p = append(p, fmt.Sprintf("guides[%d] (%s): manifest %q deve ser %q", i, g.ID, g.Manifest, g.Path+"manifest.json"))
		}
		if len(g.Title) == 0 {
			p = append(p, fmt.Sprintf("guides[%d] (%s): title vazio", i, g.ID))
		}
	}
	if len(p) > 0 {
		return nil, &ValidationError{Problems: p}
	}
	return &c, nil
}

// Find procura um guia pelo id.
func (c *Catalog) Find(id string) (CatalogEntry, bool) {
	for _, g := range c.Guides {
		if g.ID == id {
			return g, true
		}
	}
	return CatalogEntry{}, false
}

// ReadManifest lê e confere o manifest.json de um guia do catálogo.
func ReadManifest(ctx context.Context, src Source, entry CatalogEntry) (*Manifest, error) {
	b, err := src.Read(ctx, entry.Manifest)
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := decodeJSON(b, &m, entry.Manifest); err != nil {
		return nil, err
	}
	var p []string
	if m.Format != ManifestFormat {
		p = append(p, fmt.Sprintf("format %q, esperado %q", m.Format, ManifestFormat))
	}
	if m.ID != entry.ID {
		p = append(p, fmt.Sprintf("id %q diferente do catálogo (%q)", m.ID, entry.ID))
	}
	if !semverRe.MatchString(m.Version) {
		p = append(p, fmt.Sprintf("version %q inválida", m.Version))
	}
	for name, f := range map[string]FileRef{"guide": m.Files.Guide, "deck": m.Files.Deck} {
		if !dataPathRe.MatchString(f.Path) {
			p = append(p, fmt.Sprintf("files.%s.path %q inválido", name, f.Path))
		}
		if !sha256Re.MatchString(f.SHA256) {
			p = append(p, fmt.Sprintf("files.%s.sha256 inválido", name))
		}
		if f.Bytes < 1 || f.Bytes > MaxFileBytes {
			p = append(p, fmt.Sprintf("files.%s.bytes %d fora do limite", name, f.Bytes))
		}
	}
	if len(p) > 0 {
		return nil, fmt.Errorf("%s: %w", entry.Manifest, &ValidationError{Problems: p})
	}
	return &m, nil
}

// ReadVerified lê um arquivo do guia e confere tamanho e hash contra o manifesto.
func ReadVerified(ctx context.Context, src Source, entry CatalogEntry, f FileRef) ([]byte, error) {
	rel := entry.Path + f.Path
	b, err := src.Read(ctx, rel)
	if err != nil {
		return nil, err
	}
	if len(b) != f.Bytes {
		return nil, fmt.Errorf("%s: tem %d bytes, o manifesto diz %d (rode 'bingedeck manifest')", rel, len(b), f.Bytes)
	}
	if got := SHA256(b); got != f.SHA256 {
		return nil, fmt.Errorf("%s: sha256 %s não confere com o manifesto %s (rode 'bingedeck manifest')", rel, got[:12], f.SHA256[:12])
	}
	return b, nil
}

func SHA256(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// Loaded é um baralho pronto para jogo, preso a uma versão e a um hash.
type Loaded struct {
	Deck    *Deck
	GuideID string
	Version string
	SHA256  string
}

// Load resolve guia → manifesto → deck.json, conferindo hash e regras.
func Load(ctx context.Context, src Source, guideID string, opt Options) (*Loaded, error) {
	if !slugRe.MatchString(guideID) || len(guideID) > 64 {
		return nil, fmt.Errorf("id de guia %q inválido", guideID)
	}
	cat, err := ReadCatalog(ctx, src)
	if err != nil {
		return nil, err
	}
	entry, ok := cat.Find(guideID)
	if !ok {
		return nil, fmt.Errorf("guia %q não está no catálogo", guideID)
	}
	if !entry.Playable {
		return nil, fmt.Errorf("guia %q não é jogável", guideID)
	}
	m, err := ReadManifest(ctx, src, entry)
	if err != nil {
		return nil, err
	}
	b, err := ReadVerified(ctx, src, entry, m.Files.Deck)
	if err != nil {
		return nil, err
	}
	d, err := Parse(b, opt)
	if err != nil {
		return nil, fmt.Errorf("%s%s: %w", entry.Path, m.Files.Deck.Path, err)
	}
	if d.ID != guideID {
		return nil, fmt.Errorf("deck.json tem id %q, esperado %q", d.ID, guideID)
	}
	return &Loaded{Deck: d, GuideID: guideID, Version: d.Version, SHA256: m.Files.Deck.SHA256}, nil
}
