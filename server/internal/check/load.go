package check

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/aquele-dinho/bingedeck/server/internal/deck"
)

// Bundle é um guia lido do disco: os dois JSON em forma genérica (as verificações
// olham também os campos de apresentação, que variam de guia para guia).
type Bundle struct {
	Dir       string
	ID        string
	GuidePath string
	DeckPath  string
	GuideRaw  []byte
	DeckRaw   []byte
	Guide     map[string]any
	Deck      map[string]any
}

// Load lê site/<id>/ (manifest.json diz onde ficam os dados; sem ele, data/guide.json e data/deck.json).
func Load(dir string) (*Bundle, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	b := &Bundle{Dir: abs, ID: filepath.Base(abs), GuidePath: "data/guide.json", DeckPath: "data/deck.json"}
	if mb, err := os.ReadFile(filepath.Join(abs, "manifest.json")); err == nil {
		var m deck.Manifest
		if json.Unmarshal(mb, &m) == nil {
			if m.Files.Guide.Path != "" {
				b.GuidePath = m.Files.Guide.Path
			}
			if m.Files.Deck.Path != "" {
				b.DeckPath = m.Files.Deck.Path
			}
		}
	}
	if b.GuideRaw, b.Guide, err = readJSON(filepath.Join(abs, filepath.FromSlash(b.GuidePath))); err != nil {
		return nil, err
	}
	if b.DeckRaw, b.Deck, err = readJSON(filepath.Join(abs, filepath.FromSlash(b.DeckPath))); err != nil {
		return nil, err
	}
	return b, nil
}

func readJSON(path string) ([]byte, map[string]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	var m map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&m); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}
	return raw, m, nil
}

// RepoRoot é a pasta acima de site/ (onde ficam harness/ e docs/), se o guia está num site/<id>/.
func (b *Bundle) RepoRoot() string { return filepath.Dir(filepath.Dir(b.Dir)) }

// RunDir é a pasta da execução do harness deste guia.
func (b *Bundle) RunDir() string { return filepath.Join(b.RepoRoot(), "harness", "runs", b.ID) }

// --- acesso a JSON genérico ---

func asMap(v any) map[string]any { m, _ := v.(map[string]any); return m }

func list(m map[string]any, key string) []map[string]any {
	arr, _ := m[key].([]any)
	out := make([]map[string]any, 0, len(arr))
	for _, v := range arr {
		if o, ok := v.(map[string]any); ok {
			out = append(out, o)
		}
	}
	return out
}

func str(m map[string]any, key string) string { s, _ := m[key].(string); return s }

func strList(m map[string]any, key string) []string {
	arr, _ := m[key].([]any)
	var out []string
	for _, v := range arr {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func intOf(v any) (int, bool) {
	f, ok := v.(float64)
	if !ok || f != float64(int(f)) {
		return 0, false
	}
	return int(f), true
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
