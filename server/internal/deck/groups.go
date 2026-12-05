package deck

import (
	"fmt"
	"regexp"
	"strings"
)

// Temas (grupos de cartas). Um grupo escolhe quais cartas entram numa partida.
//
// Cada facção já é um grupo, com id "faction:<nome da facção>", sem precisar
// declarar nada. Grupos extras vêm de "groups" no baralho e de "tags" nas cartas:
// a carta pertence ao grupo cujo id está nas suas tags (uma tag "faction:Elfos"
// põe a carta também no grupo da facção Elfos). "related" diz quais grupos
// combinam entre si; vale nos dois sentidos.
const (
	// MinThemeCards é o mínimo de cartas de uma partida com tema.
	MinThemeCards = 8
	// MaxThemeGroups limita quantos grupos uma escolha pode ter.
	MaxThemeGroups = 8

	factionPrefix = "faction:"
)

func validGroupID(s string) bool {
	return groupIDRe.MatchString(s) && (!strings.Contains(s, ":") || strings.HasPrefix(s, factionPrefix))
}

// groupIDRe aceita ids como "elves", "durin-line" e "faction:Anões".
var groupIDRe = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} &_.-]{0,62}(:[\p{L}\p{N} &_.-]{1,62})?$`)

// Group é um tema declarado no baralho.
type Group struct {
	ID      string            `json:"id"`
	Label   map[string]string `json:"label"`
	Related []string          `json:"related"`
}

// Erros de escolha de tema; o servidor os traduz em códigos do protocolo.
type ThemeError struct {
	TooSmall bool // true: poucas cartas (deck_too_small); false: escolha inválida (bad_request)
	Msg      string
}

func (e *ThemeError) Error() string { return e.Msg }

// Theme é o resultado de aplicar uma escolha de grupos ao baralho.
type Theme struct {
	Groups []string // ids escolhidos, sem repetição, na ordem do baralho
	Deck   *Deck    // baralho reduzido às cartas do tema
	// SpecialDropped diz que a regra do Super Trunfo foi retirada porque a
	// carta ou as cartas da letra que o vencem ficaram de fora.
	SpecialDropped bool
}

// isMember diz se a carta pertence ao grupo.
func (c Card) isMember(group string) bool {
	if strings.HasPrefix(group, factionPrefix) && c.Faction == strings.TrimPrefix(group, factionPrefix) {
		return true
	}
	for _, t := range c.Tags {
		if t == group {
			return true
		}
	}
	return false
}

// GroupIDs devolve todos os grupos que o baralho oferece: as facções (na ordem
// em que aparecem) e depois os grupos declarados que não são de facção.
func (d *Deck) GroupIDs() []string {
	var out []string
	seen := map[string]bool{}
	for _, c := range d.Cards {
		if id := factionPrefix + c.Faction; !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, g := range d.Groups {
		if !seen[g.ID] && !strings.HasPrefix(g.ID, factionPrefix) { // facção sem carta não é grupo
			seen[g.ID] = true
			out = append(out, g.ID)
		}
	}
	return out
}

// related diz se dois grupos combinam, nos dois sentidos.
func (d *Deck) related(a, b string) bool {
	for _, g := range d.Groups {
		if (g.ID == a && contains(g.Related, b)) || (g.ID == b && contains(g.Related, a)) {
			return true
		}
	}
	return false
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Subset aplica uma escolha de grupos: a união das cartas dos grupos, desde que
// todos os grupos combinem dois a dois e o resultado tenha ao menos
// MinThemeCards cartas. Não altera o baralho original.
func (d *Deck) Subset(groups []string) (*Theme, error) {
	if len(groups) == 0 {
		return nil, &ThemeError{Msg: "nenhum grupo escolhido"}
	}
	if len(groups) > MaxThemeGroups {
		return nil, &ThemeError{Msg: fmt.Sprintf("no máximo %d grupos", MaxThemeGroups)}
	}
	known := map[string]bool{}
	for _, id := range d.GroupIDs() {
		known[id] = true
	}
	chosen := map[string]bool{}
	for _, g := range groups {
		if !known[g] {
			return nil, &ThemeError{Msg: fmt.Sprintf("grupo %q desconhecido", clipStr(g, 64))}
		}
		chosen[g] = true
	}
	var ids []string // na ordem do baralho, sem repetição
	for _, id := range d.GroupIDs() {
		if chosen[id] {
			ids = append(ids, id)
		}
	}
	for i := range ids {
		for j := i + 1; j < len(ids); j++ {
			if !d.related(ids[i], ids[j]) {
				return nil, &ThemeError{Msg: fmt.Sprintf("os grupos %q e %q não combinam", ids[i], ids[j])}
			}
		}
	}

	sub := *d
	sub.Cards = nil
	keep := map[string]bool{}
	for _, c := range d.Cards {
		for _, id := range ids {
			if c.isMember(id) {
				sub.Cards = append(sub.Cards, c)
				keep[c.ID] = true
				break
			}
		}
	}
	if len(sub.Cards) < MinThemeCards {
		return nil, &ThemeError{TooSmall: true, Msg: fmt.Sprintf("o tema tem %d carta(s), o mínimo é %d", len(sub.Cards), MinThemeCards)}
	}

	// A regra do Super Trunfo só vale se a carta e alguma carta da letra que o
	// vence continuam no baralho; senão é retirada (e a partida é comum).
	sub.Rules = Rules{Tie: d.Rules.Tie}
	dropped := false
	for _, r := range d.Rules.Special {
		if r.Type == "super-trunfo" {
			hasLoser := false
			for _, c := range sub.Cards {
				if c.ID != r.Card && c.Letter() == r.LosesToLetter {
					hasLoser = true
					break
				}
			}
			if !keep[r.Card] || !hasLoser {
				dropped = true
				continue
			}
		}
		sub.Rules.Special = append(sub.Rules.Special, r)
	}
	return &Theme{Groups: ids, Deck: &sub, SpecialDropped: dropped}, nil
}

func clipStr(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// checkGroups confere "groups" e "tags": ids bem formados, grupos com ao menos
// uma carta e referências existentes.
func (d *Deck) checkGroups(add func(string, ...any)) {
	declared := map[string]bool{}
	for i, g := range d.Groups {
		if !validGroupID(g.ID) {
			add("groups[%d]: id %q inválido", i, g.ID)
			continue
		}
		if declared[g.ID] {
			add("groups[%d]: id %q repetido", i, g.ID)
		}
		declared[g.ID] = true
		if !strings.HasPrefix(g.ID, factionPrefix) {
			for lang := range d.Title {
				if strings.TrimSpace(g.Label[lang]) == "" {
					add("groups[%d] (%s): falta o rótulo em %q", i, g.ID, lang)
				}
			}
		}
	}
	all := map[string]bool{}
	for _, id := range d.GroupIDs() {
		all[id] = true
	}
	for i, g := range d.Groups {
		if strings.HasPrefix(g.ID, factionPrefix) && !all[g.ID] {
			add("groups[%d]: facção desconhecida em %q", i, g.ID)
		}
		for _, r := range g.Related {
			switch {
			case r == g.ID:
				add("groups[%d] (%s): related aponta para si mesmo", i, g.ID)
			case !all[r]:
				add("groups[%d] (%s): related %q não existe", i, g.ID, r)
			}
		}
	}
	used := map[string]bool{}
	for i, c := range d.Cards {
		seen := map[string]bool{}
		for _, t := range c.Tags {
			switch {
			case !validGroupID(t):
				add("cards[%d] (%s): tag %q inválida", i, c.ID, t)
			case seen[t]:
				add("cards[%d] (%s): tag %q repetida", i, c.ID, t)
			case !all[t]:
				add("cards[%d] (%s): tag %q não tem grupo", i, c.ID, t)
			}
			seen[t] = true
			used[t] = true
		}
	}
	for i, g := range d.Groups {
		if strings.HasPrefix(g.ID, factionPrefix) {
			continue
		}
		if !used[g.ID] {
			add("groups[%d] (%s): nenhuma carta usa esse grupo", i, g.ID)
		}
	}
}
