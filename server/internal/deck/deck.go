// Package deck lê e valida baralhos no formato bingedeck-deck/v1.
//
// O servidor só depende do núcleo do baralho (atributos, regras e, em cada
// carta, id, code, name, faction e stats). Os demais campos das cartas são de
// apresentação, específicos de cada guia, e são ignorados aqui. A exceção é o
// bloco opcional "xray" (detalhes da carta), que só é conferido, nunca usado no jogo.
package deck

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

const Format = "bingedeck-deck/v1"

// Limites de segurança para baralhos vindos de fora.
const (
	MaxAttributes = 12
	MaxCards      = 200
	MinCards      = 2
	MaxStat       = 999
	MaxSpecial    = 4
)

var (
	slugRe    = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	keyRe     = regexp.MustCompile(`^[a-z0-9_]+$`)
	semverRe  = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	langRe    = regexp.MustCompile(`^[a-z]{2}$`)
	codeRe    = regexp.MustCompile(`^([0-9]{1,2})([A-Z])$`)
	letterRe  = regexp.MustCompile(`^[A-Z]$`)
	relPathRe = regexp.MustCompile(`^[a-zA-Z0-9_./-]+$`)
)

type Deck struct {
	Format          string              `json:"format"`
	ID              string              `json:"id"`
	Version         string              `json:"version"`
	DefaultLanguage string              `json:"defaultLanguage"`
	Title           map[string]string   `json:"title"`
	Attributes      []Attribute         `json:"attributes"`
	Rules           Rules               `json:"rules"`
	Groups          []Group             `json:"groups"`
	Cards           []Card              `json:"cards"`
	I18n            map[string]DeckI18n `json:"i18n"`
}

type Attribute struct {
	Key        string `json:"key"`
	Label      string `json:"label"`
	Short      string `json:"short"`
	HigherWins bool   `json:"higherWins"`
}

type Rules struct {
	Tie     string        `json:"tie"`
	Special []SpecialRule `json:"special"`
}

type SpecialRule struct {
	Type          string `json:"type"`
	Card          string `json:"card"`
	LosesToLetter string `json:"losesToLetter"`
}

// Card traz só os campos que o jogo usa. Campos de apresentação são ignorados,
// exceto art, que é conferido para não apontar para domínios não permitidos.
type Card struct {
	ID      string         `json:"id"`
	Code    string         `json:"code"`
	Name    string         `json:"name"`
	Faction string         `json:"faction"`
	Stats   map[string]int `json:"stats"`
	Tags    []string       `json:"tags"`
	Art     string         `json:"art"`
	XRay    *XRay          `json:"xray,omitempty"`
}

// XRay são os detalhes de uma carta (papel, elenco, curiosidades), mostrados no
// modal "Detalhes". Cada item tem seu próprio ponto de liberação de spoiler:
// "min" (guias de unidade linear, como o episódio da T3) ou "films" (guias em
// que o leitor escolhe o que já viu). Nada disto trafega no jogo.
type XRay struct {
	Role  []XRayItem `json:"role"`
	Cast  []XRayItem `json:"cast"`
	Facts []XRayItem `json:"facts"`
}

type XRayItem struct {
	Min   *int              `json:"min"`
	Films []string          `json:"films"`
	Text  map[string]string `json:"text"`
	Src   []string          `json:"src"`
}

// MaxXRayMin é o maior valor aceito em "min".
const MaxXRayMin = 99

type DeckI18n struct {
	Attributes map[string]struct {
		Label string `json:"label"`
		Short string `json:"short"`
	} `json:"attributes"`
	Cards map[string]map[string]string `json:"cards"`
}

// Group e Letter separam o código da carta (ex.: "3A" → 3, 'A').
func (c Card) Group() int {
	m := codeRe.FindStringSubmatch(c.Code)
	if m == nil {
		return 0
	}
	n := 0
	for _, r := range m[1] {
		n = n*10 + int(r-'0')
	}
	return n
}

func (c Card) Letter() string {
	m := codeRe.FindStringSubmatch(c.Code)
	if m == nil {
		return ""
	}
	return m[2]
}

// SuperTrunfo devolve a regra super-trunfo do baralho, se houver.
func (d *Deck) SuperTrunfo() (SpecialRule, bool) {
	for _, r := range d.Rules.Special {
		if r.Type == "super-trunfo" {
			return r, true
		}
	}
	return SpecialRule{}, false
}

func (d *Deck) Attribute(key string) (Attribute, bool) {
	for _, a := range d.Attributes {
		if a.Key == key {
			return a, true
		}
	}
	return Attribute{}, false
}

// Options controla a validação.
type Options struct {
	// ArtHosts são os domínios permitidos para imagens https das cartas.
	// Caminhos relativos são sempre aceitos.
	ArtHosts []string
}

// ValidationError reúne todos os problemas encontrados, não só o primeiro.
type ValidationError struct{ Problems []string }

func (e *ValidationError) Error() string {
	return fmt.Sprintf("baralho inválido (%d problema(s)):\n  - %s", len(e.Problems), strings.Join(e.Problems, "\n  - "))
}

// Parse decodifica e valida um baralho.
func Parse(data []byte, opt Options) (*Deck, error) {
	var d Deck
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&d); err != nil {
		return nil, fmt.Errorf("JSON do baralho: %w", err)
	}
	if dec.More() {
		return nil, errors.New("JSON do baralho: conteúdo extra após o objeto")
	}
	if err := d.Validate(opt); err != nil {
		return nil, err
	}
	return &d, nil
}

// Validate confere a coerência do baralho. Devolve *ValidationError.
func (d *Deck) Validate(opt Options) error {
	var p []string
	add := func(format string, a ...any) { p = append(p, fmt.Sprintf(format, a...)) }

	if d.Format != Format {
		add("format %q, esperado %q", d.Format, Format)
	}
	if !slugRe.MatchString(d.ID) || len(d.ID) > 64 {
		add("id %q inválido (use letras minúsculas, números e hífen)", d.ID)
	}
	if !semverRe.MatchString(d.Version) {
		add("version %q inválida (use X.Y.Z)", d.Version)
	}
	if !langRe.MatchString(d.DefaultLanguage) {
		add("defaultLanguage %q inválido", d.DefaultLanguage)
	}
	if len(d.Title) == 0 {
		add("title vazio")
	}
	for lang, s := range d.Title {
		if !langRe.MatchString(lang) || strings.TrimSpace(s) == "" {
			add("title[%q] inválido", lang)
		}
	}

	// Atributos
	if n := len(d.Attributes); n < 1 || n > MaxAttributes {
		add("attributes: %d atributo(s), permitido de 1 a %d", n, MaxAttributes)
	}
	attrs := map[string]bool{}
	for i, a := range d.Attributes {
		if !keyRe.MatchString(a.Key) {
			add("attributes[%d]: key %q inválida", i, a.Key)
		}
		if attrs[a.Key] {
			add("attributes[%d]: key %q repetida", i, a.Key)
		}
		attrs[a.Key] = true
		if strings.TrimSpace(a.Label) == "" || strings.TrimSpace(a.Short) == "" {
			add("attributes[%d] (%s): label e short são obrigatórios", i, a.Key)
		}
	}

	// Cartas
	if n := len(d.Cards); n < MinCards || n > MaxCards {
		add("cards: %d carta(s), permitido de %d a %d", n, MinCards, MaxCards)
	}
	ids := map[string]bool{}
	codes := map[string]string{}
	for i, c := range d.Cards {
		where := fmt.Sprintf("cards[%d] (%s)", i, c.ID)
		if !keyRe.MatchString(c.ID) {
			add("%s: id inválido", where)
		}
		if ids[c.ID] {
			add("%s: id repetido", where)
		}
		ids[c.ID] = true
		if !codeRe.MatchString(c.Code) {
			add("%s: code %q fora do padrão (ex.: 1A)", where, c.Code)
		} else if other, dup := codes[c.Code]; dup {
			add("%s: code %q repetido (também em %s)", where, c.Code, other)
		} else {
			codes[c.Code] = c.ID
		}
		if strings.TrimSpace(c.Name) == "" {
			add("%s: name vazio", where)
		}
		for _, a := range d.Attributes {
			v, ok := c.Stats[a.Key]
			if !ok {
				add("%s: falta o atributo %q", where, a.Key)
			} else if v < 0 || v > MaxStat {
				add("%s: %s=%d fora da faixa 0–%d", where, a.Key, v, MaxStat)
			}
		}
		for k := range c.Stats {
			if !attrs[k] {
				add("%s: atributo desconhecido %q", where, k)
			}
		}
		if c.Art != "" {
			if err := checkArt(c.Art, opt.ArtHosts); err != nil {
				add("%s: art: %v", where, err)
			}
		}
		if c.XRay != nil {
			for _, m := range d.checkXRay(c.XRay) {
				add("%s: xray: %s", where, m)
			}
		}
	}

	d.checkGroups(add)

	// Regras
	if d.Rules.Tie != "pot" {
		add("rules.tie %q não suportado (use \"pot\")", d.Rules.Tie)
	}
	if len(d.Rules.Special) > MaxSpecial {
		add("rules.special: no máximo %d regras", MaxSpecial)
	}
	supers := 0
	for i, r := range d.Rules.Special {
		switch r.Type {
		case "super-trunfo":
			supers++
			if !ids[r.Card] {
				add("rules.special[%d]: carta %q não existe", i, r.Card)
			}
			if !letterRe.MatchString(r.LosesToLetter) {
				add("rules.special[%d]: losesToLetter %q inválido (uma letra A–Z)", i, r.LosesToLetter)
			} else {
				hasLoser := false
				for _, c := range d.Cards {
					if c.ID != r.Card && c.Letter() == r.LosesToLetter {
						hasLoser = true
						break
					}
				}
				if !hasLoser {
					add("rules.special[%d]: nenhuma carta com a letra %q para vencer o Super Trunfo", i, r.LosesToLetter)
				}
			}
		default:
			add("rules.special[%d]: tipo %q desconhecido", i, r.Type)
		}
	}
	if supers > 1 {
		add("rules.special: mais de uma regra super-trunfo")
	}

	// Traduções: só chaves que existem
	for lang, tr := range d.I18n {
		if !langRe.MatchString(lang) {
			add("i18n: idioma %q inválido", lang)
		}
		for k := range tr.Attributes {
			if !attrs[k] {
				add("i18n.%s.attributes: atributo desconhecido %q", lang, k)
			}
		}
		for k := range tr.Cards {
			if !ids[k] {
				add("i18n.%s.cards: carta desconhecida %q", lang, k)
			}
		}
		if lang != d.DefaultLanguage {
			for k := range attrs {
				if _, ok := tr.Attributes[k]; !ok {
					add("i18n.%s.attributes: falta a tradução de %q", lang, k)
				}
			}
		}
	}

	if len(p) > 0 {
		return &ValidationError{Problems: p}
	}
	return nil
}

func checkArt(s string, hosts []string) error {
	if strings.HasPrefix(s, "data:") {
		return nil // imagem embutida no próprio arquivo: não faz requisição
	}
	u, err := url.Parse(s)
	if err != nil {
		return fmt.Errorf("URL inválida")
	}
	if !u.IsAbs() {
		if strings.Contains(s, "..") || !relPathRe.MatchString(s) {
			return fmt.Errorf("caminho relativo inválido %q", s)
		}
		return nil
	}
	if u.Scheme != "https" {
		return fmt.Errorf("só https é permitido (%q)", s)
	}
	for _, h := range hosts {
		if strings.EqualFold(u.Hostname(), h) {
			return nil
		}
	}
	return fmt.Errorf("domínio %q não permitido", u.Hostname())
}

// checkXRay confere os itens de detalhes de uma carta: cada um precisa de ponto
// de liberação, de texto em todos os idiomas do baralho e, se for papel de
// elenco ou curiosidade (fatos do mundo real), de ao menos uma fonte.
func (d *Deck) checkXRay(x *XRay) []string {
	var p []string
	check := func(name string, items []XRayItem, needSrc bool) {
		for i, it := range items {
			at := fmt.Sprintf("%s[%d]", name, i)
			switch {
			case it.Min != nil && (*it.Min < 0 || *it.Min > MaxXRayMin):
				p = append(p, fmt.Sprintf("%s: min %d fora da faixa 0–%d", at, *it.Min, MaxXRayMin))
			case it.Min == nil && len(it.Films) == 0:
				p = append(p, fmt.Sprintf("%s: sem ponto de liberação (min ou films)", at))
			}
			for _, f := range it.Films {
				if !keyRe.MatchString(f) {
					p = append(p, fmt.Sprintf("%s: films %q inválido", at, f))
				}
			}
			for lang := range d.Title {
				if strings.TrimSpace(it.Text[lang]) == "" {
					p = append(p, fmt.Sprintf("%s: falta o texto em %q", at, lang))
				}
			}
			if needSrc && len(it.Src) == 0 {
				p = append(p, fmt.Sprintf("%s: sem fonte (src)", at))
			}
			for _, s := range it.Src {
				if !slugRe.MatchString(s) {
					p = append(p, fmt.Sprintf("%s: src %q inválida", at, s))
				}
			}
		}
	}
	check("role", x.Role, false)
	check("cast", x.Cast, true)
	check("facts", x.Facts, true)
	return p
}
