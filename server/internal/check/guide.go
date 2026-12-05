package check

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/aquele-dinho/bingedeck/server/internal/deck"
)

// Mapa do navegador (validateData() em site/<guia>/index.html) usa esta área.
const (
	MapWidth  = 1100
	MapHeight = 640
)

var (
	slugRe    = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	keyRe     = regexp.MustCompile(`^[a-z0-9_]+$`)
	semverRe  = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	todoRe    = regexp.MustCompile(`\b(TODO|TBD|FIXME)\b|(?i:lorem ipsum)`)
	pageIDRes = []*regexp.Regexp{
		regexp.MustCompile(`const\s+RESUME_ID\s*=\s*['"]([^'"]*)['"]`),
		regexp.MustCompile(`const\s+GAME_GUIDE_ID\s*=\s*['"]([^'"]*)['"]`),
	}
)

// Campos que não são texto traduzível.
var structural = map[string]bool{
	"id": true, "hubId": true, "color": true, "season": true, "location": true, "eraCol": true, "order": true,
	"x": true, "y": true, "col": true, "w": true, "characters": true, "nextEvents": true, "sigil": true,
	"scene": true, "faction": true, "code": true, "art": true, "stats": true, "xray": true, "films": true,
	"release": true,
}

// Campos de texto de cartas que têm tradução em i18n.<lang>.cards.
var cardText = []string{"epithet", "race", "realm", "artifact", "bio", "t2Bio", "t3Bio"}

// Guide confere as referências cruzadas do guia e do baralho (mesmas regras de validateData()
// no navegador, mais as que só fazem sentido fora dele) e a integração da página.
func Guide(b *Bundle) *Report {
	r := newReport("check-guide", b.ID)
	g := b.Guide

	// Cabeçalho
	if str(g, "format") != deck.GuideFormat {
		r.errorf("header", "guide.json", "format %q, esperado %q", str(g, "format"), deck.GuideFormat)
	}
	if str(g, "id") != b.ID {
		r.errorf("header", "guide.json", "id %q, mas a pasta se chama %q", str(g, "id"), b.ID)
	}
	if !slugRe.MatchString(b.ID) {
		r.errorf("header", "guide.json", "id %q inválido (minúsculas, números e hífen)", b.ID)
	}
	if !semverRe.MatchString(str(g, "version")) {
		r.errorf("header", "guide.json", "version %q inválida (use X.Y.Z)", str(g, "version"))
	}
	defLang := str(g, "defaultLanguage")
	if len(defLang) != 2 {
		r.errorf("header", "guide.json", "defaultLanguage %q inválido", defLang)
	}

	seasons := list(g, "seasons")
	eras := list(g, "eras")
	chars := list(g, "characters")
	locs := list(g, "locations")
	events := list(g, "events")
	for name, n := range map[string]int{"seasons": len(seasons), "eras": len(eras), "characters": len(chars), "locations": len(locs), "events": len(events)} {
		if n == 0 {
			r.errorf("empty", name, "lista vazia")
		}
	}

	nonEmpty := func(where string, o map[string]any, keys ...string) {
		for _, k := range keys {
			if strings.TrimSpace(str(o, k)) == "" {
				r.errorf("empty", where, "campo %q vazio ou ausente", k)
			}
		}
	}

	// Temporadas e colunas
	seasonIDs := map[string]bool{}
	for i, s := range seasons {
		where := fmt.Sprintf("seasons[%d] %s", i, str(s, "id"))
		if seasonIDs[str(s, "id")] {
			r.errorf("duplicate", where, "id duplicado")
		}
		seasonIDs[str(s, "id")] = true
		nonEmpty(where, s, "id", "label")
	}
	eraByCol := map[int]map[string]any{}
	for i, e := range eras {
		col, ok := intOf(e["col"])
		where := fmt.Sprintf("eras[%d]", i)
		if !ok || col < 0 {
			r.errorf("era", where, "col inválido (%v)", e["col"])
			continue
		}
		if _, dup := eraByCol[col]; dup {
			r.errorf("duplicate", where, "col %d repetido", col)
		}
		eraByCol[col] = e
		if !seasonIDs[str(e, "season")] {
			r.errorf("ref", where, "temporada %q não existe em seasons", str(e, "season"))
		}
		if w, _ := e["w"].(float64); !(w > 0) {
			r.errorf("era", where, "largura w inválida (%v); o navegador exige w > 0", e["w"])
		}
		nonEmpty(where, e, "label")
	}
	for c := 0; c < len(eraByCol); c++ {
		if _, ok := eraByCol[c]; !ok {
			r.errorf("era", "eras", "col deve ser consecutivo a partir de 0; falta %d", c)
			break
		}
	}

	// Personagens
	charIDs := map[string]bool{}
	for i, c := range chars {
		id := str(c, "id")
		where := fmt.Sprintf("characters[%d] %s", i, id)
		if !keyRe.MatchString(id) {
			r.errorf("id", where, "id inválido %q (a-z, 0-9 e _)", id)
		}
		if charIDs[id] {
			r.errorf("duplicate", where, "id duplicado")
		}
		charIDs[id] = true
		for k, v := range c {
			if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
				r.errorf("empty", where, "campo %q vazio", k)
			}
		}
		nonEmpty(where, c, "name")
	}

	// Locais
	locIDs := map[string]bool{}
	for i, l := range locs {
		id := str(l, "id")
		where := fmt.Sprintf("locations[%d] %s", i, id)
		if !keyRe.MatchString(id) {
			r.errorf("id", where, "id inválido %q", id)
		}
		if locIDs[id] {
			r.errorf("duplicate", where, "id duplicado")
		}
		locIDs[id] = true
		nonEmpty(where, l, "name")
		x, okx := l["x"].(float64)
		y, oky := l["y"].(float64)
		if !okx || !oky || x < 0 || x > MapWidth || y < 0 || y > MapHeight {
			r.errorf("map", where, "coordenadas fora do mapa %d×%d (x=%v, y=%v)", MapWidth, MapHeight, l["x"], l["y"])
		}
		if d, ok := l["desc"].(string); ok && strings.TrimSpace(d) == "" {
			r.errorf("empty", where, "desc vazio")
		}
	}

	// Eventos
	eventByID := map[string]map[string]any{}
	orders := map[int]string{}
	usedChars, usedLocs := map[string]bool{}, map[string]bool{}
	for i, ev := range events {
		id := str(ev, "id")
		where := fmt.Sprintf("events[%d] %s", i, id)
		if !keyRe.MatchString(id) {
			r.errorf("id", where, "id inválido %q", id)
		}
		if eventByID[id] != nil {
			r.errorf("duplicate", where, "id duplicado")
		}
		eventByID[id] = ev
		if o, ok := intOf(ev["order"]); !ok || o < 1 {
			r.errorf("order", where, "order inválido (%v); use inteiro a partir de 1", ev["order"])
		} else if other, dup := orders[o]; dup {
			r.errorf("order", where, "order %d repetido (também em %s)", o, other)
		} else {
			orders[o] = id
		}
		if !seasonIDs[str(ev, "season")] {
			r.errorf("ref", where, "temporada %q não existe em seasons", str(ev, "season"))
		}
		if col, ok := intOf(ev["eraCol"]); !ok {
			r.errorf("ref", where, "eraCol inválido (%v)", ev["eraCol"])
		} else if era := eraByCol[col]; era == nil {
			r.errorf("ref", where, "eraCol %d não existe em eras", col)
		} else if str(era, "season") != str(ev, "season") {
			r.errorf("ref", where, "eraCol %d é da temporada %q, mas o evento é da %q", col, str(era, "season"), str(ev, "season"))
		}
		if !locIDs[str(ev, "location")] {
			r.errorf("ref", where, "local %q não existe em locations", str(ev, "location"))
		}
		usedLocs[str(ev, "location")] = true
		evChars := strList(ev, "characters")
		if len(evChars) == 0 {
			r.errorf("ref", where, "nenhum personagem em characters")
		}
		for _, c := range evChars {
			usedChars[c] = true
			if !charIDs[c] {
				r.errorf("ref", where, "personagem %q não existe em characters", c)
			}
		}
		nonEmpty(where, ev, "title", "summary")
		for k, v := range ev {
			if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
				r.errorf("empty", where, "campo %q vazio", k)
			}
		}
	}
	// order consecutivo 1..N
	for o := 1; o <= len(orders); o++ {
		if _, ok := orders[o]; !ok {
			r.errorf("order", "events", "order deve ser consecutivo (1..N); falta %d", o)
			break
		}
	}

	// nextEvents: existem, sem laços, sem ciclos, em ordem crescente
	graph := map[string][]string{}
	for _, ev := range events {
		id := str(ev, "id")
		for _, n := range strList(ev, "nextEvents") {
			next := eventByID[n]
			switch {
			case next == nil:
				r.errorf("ref", "events "+id, "nextEvents aponta para %q, que não existe", n)
			case n == id:
				r.errorf("cycle", "events "+id, "nextEvents aponta para o próprio evento")
			default:
				graph[id] = append(graph[id], n)
				a, _ := intOf(ev["order"])
				bo, _ := intOf(next["order"])
				if bo <= a {
					r.warnf("order", "events "+id, "nextEvents %q (#%d) vem antes na cronologia (#%d)", n, bo, a)
				}
			}
		}
	}
	if cyc := findCycle(graph); len(cyc) > 0 {
		r.errorf("cycle", "events", "nextEvents forma um ciclo: %s", strings.Join(cyc, " → "))
	}

	// Cobertura
	for _, c := range chars {
		if !usedChars[str(c, "id")] {
			r.errorf("coverage", "characters "+str(c, "id"), "não aparece em nenhum evento")
		}
	}
	for _, l := range locs {
		if !usedLocs[str(l, "id")] {
			r.warnf("coverage", "locations "+str(l, "id"), "nenhum evento acontece aqui")
		}
	}

	// Rotas
	routes := asMap(g["routes"])
	for _, cid := range sortedKeys(routes) {
		if !charIDs[cid] {
			r.errorf("ref", "routes."+cid, "personagem não existe em characters")
		}
		steps, _ := routes[cid].([]any)
		for _, s := range steps {
			if id, _ := s.(string); !locIDs[id] {
				r.errorf("ref", "routes."+cid, "local %q não existe em locations", id)
			}
		}
	}
	for _, c := range chars {
		if _, ok := routes[str(c, "id")]; !ok {
			r.warnf("coverage", "routes", "sem rota para %q", str(c, "id"))
		}
	}

	checkI18n(r, g, defLang, map[string][]map[string]any{"seasons": seasons, "eras": eras, "characters": chars, "locations": locs, "events": events})
	checkPlaceholders(r, "guide.json", g)
	checkDeck(r, b, charIDs)
	checkPage(r, b)
	return r.finish()
}

func findCycle(graph map[string][]string) []string {
	const (
		white = iota
		gray
		black
	)
	color := map[string]int{}
	var stack []string
	var found []string
	var visit func(string) bool
	visit = func(n string) bool {
		color[n] = gray
		stack = append(stack, n)
		for _, m := range graph[n] {
			if color[m] == gray {
				i := len(stack) - 1
				for stack[i] != m {
					i--
				}
				found = append(append([]string{}, stack[i:]...), m)
				return true
			}
			if color[m] == white && visit(m) {
				return true
			}
		}
		stack = stack[:len(stack)-1]
		color[n] = black
		return false
	}
	keys := make([]string, 0, len(graph))
	for k := range graph {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if color[k] == white && visit(k) {
			return found
		}
	}
	return nil
}

// textFields devolve os campos de texto traduzíveis de uma entrada.
func textFields(o map[string]any) []string {
	var out []string
	for k, v := range o {
		if _, ok := v.(string); ok && !structural[k] {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func entryKey(coll string, o map[string]any) string {
	if coll == "eras" {
		if c, ok := intOf(o["col"]); ok {
			return strconv.Itoa(c)
		}
		return ""
	}
	return str(o, "id")
}

// checkI18n confere que cada idioma de i18n traduz tudo do idioma padrão, nas mesmas chaves.
func checkI18n(r *Report, g map[string]any, defLang string, colls map[string][]map[string]any) {
	i18n := asMap(g["i18n"])
	langs := map[string]bool{defLang: true}
	for l := range i18n {
		langs[l] = true
	}
	for _, need := range []string{"pt", "en"} {
		if !langs[need] {
			r.errorf("i18n", "i18n", "falta o idioma %q (o site é PT/EN)", need)
		}
	}
	for _, lang := range sortedKeys(i18n) {
		tr := asMap(i18n[lang])
		for _, coll := range []string{"seasons", "eras", "characters", "locations", "events"} {
			trColl := asMap(tr[coll])
			src := map[string]map[string]any{}
			for _, o := range colls[coll] {
				src[entryKey(coll, o)] = o
			}
			for _, key := range sortedKeys(src) {
				o := src[key]
				fields := textFields(o)
				if coll == "characters" {
					fields = without(fields, "name") // nome próprio: tradução opcional
				}
				if len(fields) == 0 {
					continue
				}
				where := fmt.Sprintf("i18n.%s.%s.%s", lang, coll, key)
				t := asMap(trColl[key])
				if t == nil {
					r.errorf("i18n", where, "falta a tradução")
					continue
				}
				for _, f := range fields {
					v, ok := t[f].(string)
					switch {
					case !ok || strings.TrimSpace(v) == "":
						r.errorf("i18n", where, "falta a tradução de %q", f)
					case v == str(o, f) && len([]rune(v)) > 40:
						r.warnf("i18n", where, "%q está igual ao idioma padrão (texto ainda não traduzido?)", f)
					}
				}
			}
			for _, key := range sortedKeys(trColl) {
				if _, ok := src[key]; !ok {
					r.errorf("i18n", fmt.Sprintf("i18n.%s.%s.%s", lang, coll, key), "tradução órfã: %q não existe nos dados", key)
				}
			}
		}
	}
}

func without(s []string, drop string) []string {
	out := s[:0:0]
	for _, v := range s {
		if v != drop {
			out = append(out, v)
		}
	}
	return out
}

// checkPlaceholders avisa (uma vez por arquivo) de texto que ficou como marcador, comum logo após o scaffold.
func checkPlaceholders(r *Report, file string, v any) {
	var hits []string
	var walk func(path string, v any)
	walk = func(path string, v any) {
		switch t := v.(type) {
		case string:
			if todoRe.MatchString(t) {
				hits = append(hits, strings.TrimPrefix(path, "."))
			}
		case map[string]any:
			for _, k := range sortedKeys(t) {
				walk(path+"."+k, t[k])
			}
		case []any:
			for i, x := range t {
				walk(fmt.Sprintf("%s[%d]", path, i), x)
			}
		}
	}
	walk("", v)
	if len(hits) > 0 {
		e := hits
		if len(e) > 3 {
			e = e[:3]
		}
		r.warnf("placeholder", file, "%d texto(s) ainda são marcador (TODO/TBD/FIXME); ex.: %s", len(hits), strings.Join(e, ", "))
	}
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// checkDeck confere o baralho e como ele se liga ao guia.
func checkDeck(r *Report, b *Bundle, charIDs map[string]bool) {
	d, err := deck.Parse(b.DeckRaw, deck.Options{ArtHosts: []string{"aquele-dinho.github.io"}})
	if err != nil {
		if ve, ok := err.(*deck.ValidationError); ok {
			for _, p := range ve.Problems {
				r.errorf("deck", b.DeckPath, "%s", p)
			}
		} else {
			r.errorf("deck", b.DeckPath, "%v", err)
		}
		return
	}
	if d.ID != b.ID {
		r.errorf("deck", b.DeckPath, "id %q, esperado %q", d.ID, b.ID)
	}

	cards := list(b.Deck, "cards")
	factions := asMap(b.Deck["factions"])
	groups := map[int]map[string]bool{}
	for i, c := range cards {
		id := str(c, "id")
		where := fmt.Sprintf("deck cards[%d] %s", i, id)
		if h := str(c, "hubId"); h == "" {
			r.warnf("deck", where, "sem hubId (liga a carta ao personagem do guia)")
		} else if !charIDs[h] {
			r.errorf("ref", where, "hubId %q não existe em characters do guia", h)
		}
		if factions != nil {
			if _, ok := factions[str(c, "faction")]; !ok {
				r.errorf("ref", where, "facção %q não existe em factions", str(c, "faction"))
			}
		}
		for k, v := range c {
			if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
				r.errorf("empty", where, "campo %q vazio", k)
			}
		}
	}
	// Códigos: grupos 1..N, cada um com as letras A–D, sem buracos.
	for _, c := range d.Cards {
		if groups[c.Group()] == nil {
			groups[c.Group()] = map[string]bool{}
		}
		groups[c.Group()][c.Letter()] = true
	}
	for g := 1; g <= len(groups); g++ {
		letters := groups[g]
		if letters == nil {
			r.errorf("codes", "deck", "os grupos devem ser consecutivos a partir de 1; falta o grupo %d", g)
			break
		}
		for _, l := range []string{"A", "B", "C", "D"} {
			if !letters[l] {
				r.errorf("codes", "deck", "grupo %d sem a letra %s (cada grupo tem as letras A–D)", g, l)
			}
		}
		if len(letters) > 4 {
			r.errorf("codes", "deck", "grupo %d tem mais de 4 cartas", g)
		}
	}

	// Traduções das cartas
	dtr := asMap(b.Deck["i18n"])
	for _, lang := range sortedKeys(dtr) {
		cardsTr := asMap(asMap(dtr[lang])["cards"])
		for _, c := range cards {
			id := str(c, "id")
			t := asMap(cardsTr[id])
			var need []string
			for _, f := range cardText {
				if strings.TrimSpace(str(c, f)) != "" {
					need = append(need, f)
				}
			}
			if len(need) == 0 {
				continue
			}
			if t == nil {
				r.errorf("i18n", fmt.Sprintf("deck i18n.%s.cards.%s", lang, id), "falta a tradução da carta")
				continue
			}
			for _, f := range need {
				if strings.TrimSpace(str(t, f)) == "" {
					r.errorf("i18n", fmt.Sprintf("deck i18n.%s.cards.%s", lang, id), "falta a tradução de %q", f)
				}
			}
		}
	}
	if _, ok := dtr["en"]; !ok && d.DefaultLanguage != "en" {
		r.errorf("i18n", "deck i18n", "falta o idioma \"en\"")
	}

	checkXRaySources(r, b, cards)
	checkPlaceholders(r, "deck.json", b.Deck)
}

var srcKeyRe = regexp.MustCompile("`([a-z0-9]+(?:-[a-z0-9]+)*)`")

// checkXRaySources confere que cada src de cast/facts consta do arquivo de fontes do guia
// (docs/<id>-xray-fontes.md, ver docs/xray.md).
func checkXRaySources(r *Report, b *Bundle, cards []map[string]any) {
	used := map[string][]string{}
	for _, c := range cards {
		x := asMap(c["xray"])
		for _, sec := range []string{"cast", "facts", "role"} {
			items, _ := x[sec].([]any)
			for _, it := range items {
				for _, s := range strList(asMap(it), "src") {
					used[s] = append(used[s], str(c, "id"))
				}
			}
		}
	}
	if len(used) == 0 {
		return
	}
	path := filepath.Join(b.RepoRoot(), "docs", b.ID+"-xray-fontes.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		r.errorf("xray-src", "docs/"+b.ID+"-xray-fontes.md", "o guia cita %d fonte(s) em xray, mas o arquivo de fontes não existe", len(used))
		return
	}
	known := map[string]bool{}
	for _, m := range srcKeyRe.FindAllStringSubmatch(string(raw), -1) {
		known[m[1]] = true
	}
	for _, k := range sortedKeys(used) {
		if !known[k] {
			r.errorf("xray-src", "docs/"+b.ID+"-xray-fontes.md", "a fonte %q (usada em %s) não consta do arquivo de fontes", k, strings.Join(used[k], ", "))
		}
	}
}

// checkPage confere o index.html: existe, aponta para o id certo (cópia de outro guia é o erro clássico),
// tem o link de privacidade e o script de métricas.
func checkPage(r *Report, b *Bundle) {
	raw, err := os.ReadFile(filepath.Join(b.Dir, "index.html"))
	if err != nil {
		r.errorf("page", "index.html", "não existe")
		return
	}
	html := string(raw)
	for _, re := range pageIDRes {
		for _, m := range re.FindAllStringSubmatch(html, -1) {
			if m[1] != b.ID {
				r.errorf("page", "index.html", "%s aponta para %q, mas o guia é %q (cópia de outro guia?)", strings.Fields(m[0])[1], m[1], b.ID)
			}
		}
	}
	if !strings.Contains(html, `href="../privacidade/"`) {
		r.errorf("page", "index.html", "falta o link para ../privacidade/")
	}
	if !strings.Contains(html, `../assets/analytics.js`) {
		r.errorf("page", "index.html", "falta o script ../assets/analytics.js")
	}
}
