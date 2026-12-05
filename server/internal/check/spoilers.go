package check

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
)

// RevealsFormat identifica o arquivo harness/runs/<id>/reveals.json.
const RevealsFormat = "bingedeck-reveals/v1"

// Reveals diz quando cada coisa pode aparecer e quais termos são revelações.
//
//	units    — a régua de liberação, em ordem: a posição na lista é o "posto" (rank) da unidade.
//	release  — por coleção (events, characters, locations, cards, xray), onde ler a unidade de cada item
//	           (fields), qual é a padrão quando o item não diz (default) e campos de texto que só
//	           liberam mais tarde (text), como o status do fim da temporada.
//	terms    — revelações: cada uma com seus termos por idioma e a unidade que a libera.
type Reveals struct {
	Format  string                 `json:"format"`
	Guide   string                 `json:"guide"`
	Units   []Unit                 `json:"units"`
	Release map[string]ReleaseSpec `json:"release"`
	Terms   []Term                 `json:"terms"`
}

type Unit struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type ReleaseSpec struct {
	Fields  []string          `json:"fields"`
	Default string            `json:"default"`
	Text    map[string]string `json:"text"`
}

type Term struct {
	ID      string              `json:"id"`
	Terms   map[string][]string `json:"terms"`
	Release string              `json:"release"`
	Note    string              `json:"note"`
}

// LoadReveals lê e confere o reveals.json (leitura estrita: campo desconhecido é erro).
func LoadReveals(path string) (*Reveals, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var rv Reveals
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&rv); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if rv.Format != RevealsFormat {
		return nil, fmt.Errorf("%s: format %q, esperado %q", path, rv.Format, RevealsFormat)
	}
	if len(rv.Units) == 0 {
		return nil, fmt.Errorf("%s: units vazio", path)
	}
	return &rv, nil
}

type unitIndex map[string]int

func (rv *Reveals) index() (unitIndex, []string) {
	idx := unitIndex{}
	var problems []string
	for i, u := range rv.Units {
		if _, dup := idx[u.ID]; dup || u.ID == "" {
			problems = append(problems, fmt.Sprintf("units[%d]: id %q vazio ou repetido", i, u.ID))
		}
		idx[u.ID] = i
	}
	return idx, problems
}

// rankOf resolve o valor de um campo de liberação (texto, número ou lista) para o posto.
// Lista = o maior posto (o item só aparece quando todas as unidades foram vistas).
func (idx unitIndex) rankOf(v any) (int, error) {
	switch t := v.(type) {
	case string:
		if r, ok := idx[t]; ok {
			return r, nil
		}
		return 0, fmt.Errorf("unidade %q não existe em units", t)
	case float64:
		return idx.rankOf(strconv.FormatFloat(t, 'f', -1, 64))
	case []any:
		max := -1
		for _, e := range t {
			r, err := idx.rankOf(e)
			if err != nil {
				return 0, err
			}
			if r > max {
				max = r
			}
		}
		if max < 0 {
			return 0, errors.New("lista de unidades vazia")
		}
		return max, nil
	}
	return 0, fmt.Errorf("valor de liberação inválido (%v)", v)
}

// itemRank lê o posto de liberação de um item pela configuração da coleção.
func (rv *Reveals) itemRank(idx unitIndex, coll string, item map[string]any) (rank int, explicit bool, err error) {
	spec := rv.Release[coll]
	fields := append([]string{"release"}, spec.Fields...)
	for _, f := range fields {
		if v, ok := item[f]; ok {
			r, err := idx.rankOf(v)
			return r, true, err
		}
	}
	if spec.Default != "" {
		r, err := idx.rankOf(spec.Default)
		return r, false, err
	}
	return 0, false, fmt.Errorf("sem ponto de liberação (campos aceitos: %s) e a coleção não define \"default\"", strings.Join(fields, ", "))
}

type matcher struct {
	term string // como está no arquivo
	norm string // normalizado
	id   string
	rank int
	unit string
}

// fold deixa o texto em minúsculas e sem acentos, para achar "Nazgûl" também como "nazgul".
func fold(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if f, ok := foldMap[r]; ok {
			b.WriteString(f)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

var foldMap = func() map[rune]string {
	m := map[rune]string{'’': "'", '‘': "'", 'ß': "ss", 'æ': "ae", 'œ': "oe", 'ø': "o"}
	for plain, accented := range map[string]string{
		"a": "àáâãäåā", "e": "èéêëē", "i": "ìíîïī", "o": "òóôõöō", "u": "ùúûüū", "c": "ç", "n": "ñ", "y": "ýÿ",
	} {
		for _, r := range accented {
			m[r] = plain
		}
	}
	return m
}()

// contains procura term (já normalizado) em text (já normalizado) como palavra inteira.
func contains(text, term string) bool {
	if term == "" {
		return false
	}
	for from := 0; ; {
		i := strings.Index(text[from:], term)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(term)
		before, after := true, true
		if start > 0 {
			r := []rune(text[:start])
			before = !isWordRune(r[len(r)-1])
		}
		if end < len(text) {
			r := []rune(text[end:])
			after = !isWordRune(r[0])
		}
		if before && after {
			return true
		}
		from = start + 1
		for from < len(text) && !isRuneStart(text[from]) {
			from++
		}
	}
}

func isRuneStart(b byte) bool { return b&0xC0 != 0x80 }
func isWordRune(r rune) bool  { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' }

// Spoilers confere que nenhum texto menciona uma revelação antes da unidade que a libera
// e que todo item que pode revelar algo tem ponto de liberação.
// revealsPath vazio usa harness/runs/<id>/reveals.json.
func Spoilers(b *Bundle, revealsPath string) *Report {
	r := newReport("check-spoilers", b.ID)
	explicit := revealsPath != ""
	if revealsPath == "" {
		revealsPath = filepath.Join(b.RunDir(), "reveals.json")
	}
	rv, err := LoadReveals(revealsPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) && !explicit {
			r.warnf("reveals", revealsPath, "reveals.json não existe: nada foi conferido (o pesquisador o escreve no G1)")
		} else {
			r.errorf("reveals", revealsPath, "%v", err)
		}
		return r.finish()
	}
	if rv.Guide != "" && rv.Guide != b.ID {
		r.errorf("reveals", revealsPath, "guide %q, esperado %q", rv.Guide, b.ID)
	}
	idx, problems := rv.index()
	for _, p := range problems {
		r.errorf("reveals", revealsPath, "%s", p)
	}

	var ms []matcher
	seen := map[string]bool{}
	for _, t := range rv.Terms {
		rank, err := idx.rankOf(t.Release)
		if err != nil {
			r.errorf("reveals", "terms."+t.ID, "%v", err)
			continue
		}
		n := 0
		for _, lang := range sortedKeys(t.Terms) {
			for _, term := range t.Terms[lang] {
				if strings.TrimSpace(term) == "" {
					r.errorf("reveals", "terms."+t.ID, "termo vazio em %q", lang)
					continue
				}
				n++
				norm := fold(term)
				if seen[t.ID+"\x00"+norm] {
					continue // o mesmo termo em PT e EN: um achado só
				}
				seen[t.ID+"\x00"+norm] = true
				ms = append(ms, matcher{term: term, norm: norm, id: t.ID, rank: rank, unit: t.Release})
			}
		}
		if n == 0 {
			r.errorf("reveals", "terms."+t.ID, "sem nenhum termo")
		}
	}

	scanned := 0
	// scan olha cada campo de texto da entrada contra os termos que só liberam depois dele.
	scan := func(where string, text string, rank int) {
		scanned++
		norm := fold(text)
		for _, m := range ms {
			if m.rank > rank && contains(norm, m.norm) {
				r.errorf("spoiler", where, "o termo %q (revelação %q, libera em %q) aparece num texto liberado em %q", m.term, m.id, m.unit, rv.Units[rank].ID)
			}
		}
	}
	// entry confere uma entrada (e o espelho dela em cada idioma) e devolve o posto do item.
	entry := func(coll string, o map[string]any, trs []map[string]any, key string) {
		spec := rv.Release[coll]
		rank, _, err := rv.itemRank(idx, coll, o)
		if err != nil {
			r.errorf("release", fmt.Sprintf("%s %s", coll, key), "%v", err)
			return
		}
		sources := append([]map[string]any{o}, trs...)
		for i, src := range sources {
			lang := "pt"
			if i > 0 {
				lang = "tr"
			}
			for _, f := range textFields(src) {
				fr := rank
				if u, ok := spec.Text[f]; ok {
					tr, err := idx.rankOf(u)
					if err != nil {
						r.errorf("reveals", "release."+coll+".text."+f, "%v", err)
						continue
					}
					if tr > fr {
						fr = tr
					}
				}
				where := fmt.Sprintf("%s %s.%s", coll, key, f)
				if lang == "tr" {
					where += " (tradução)"
				}
				if s, _ := src[f].(string); s != "" {
					scan(where, s, fr)
				}
			}
		}
	}
	// translations devolve as entradas traduzidas de todos os idiomas para um id.
	i18n := asMap(b.Guide["i18n"])
	tr := func(coll, key string) []map[string]any {
		var out []map[string]any
		for _, lang := range sortedKeys(i18n) {
			if t := asMap(asMap(asMap(i18n[lang])[coll])[key]); t != nil {
				out = append(out, t)
			}
		}
		return out
	}
	for _, e := range list(b.Guide, "events") {
		entry("events", e, tr("events", str(e, "id")), str(e, "id"))
	}
	for _, c := range list(b.Guide, "characters") {
		entry("characters", c, tr("characters", str(c, "id")), str(c, "id"))
	}
	for _, l := range list(b.Guide, "locations") {
		entry("locations", l, tr("locations", str(l, "id")), str(l, "id"))
	}
	dtr := asMap(b.Deck["i18n"])
	for _, c := range list(b.Deck, "cards") {
		id := str(c, "id")
		var trs []map[string]any
		for _, lang := range sortedKeys(dtr) {
			if t := asMap(asMap(asMap(dtr[lang])["cards"])[id]); t != nil {
				trs = append(trs, t)
			}
		}
		entry("cards", c, trs, id)
		cardRank, _, _ := rv.itemRank(idx, "cards", c)

		// X-Ray: cada item tem o próprio ponto de liberação, que nunca pode ser anterior ao da carta.
		x := asMap(c["xray"])
		for _, sec := range []string{"role", "cast", "facts"} {
			items, _ := x[sec].([]any)
			for n, it := range items {
				item := asMap(it)
				where := fmt.Sprintf("xray %s.%s[%d]", id, sec, n)
				rank, _, err := rv.itemRank(idx, "xray", item)
				if err != nil {
					r.errorf("release", where, "%v", err)
					continue
				}
				if rank < cardRank {
					r.errorf("release", where, "libera em %q, antes da própria carta (%q): revelaria que a carta existe", rv.Units[rank].ID, rv.Units[cardRank].ID)
				}
				for lang, txt := range asMap(item["text"]) {
					if s, ok := txt.(string); ok {
						scan(where+"."+lang, s, rank)
					}
				}
			}
		}
	}

	r.Metrics = map[string]any{"units": len(rv.Units), "terms": len(ms), "textsScanned": scanned}
	return r.finish()
}
