// Package check reúne as verificações determinísticas de um guia (issue #30):
// referências cruzadas, spoilers, direitos e equilíbrio do baralho.
// Cada verificação devolve um Report que pessoas leem e agentes usam para corrigir.
package check

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
)

const (
	Error = "error"
	Warn  = "warn"
)

// Finding é um problema achado. Rule é estável (para filtrar e testar); Where diz onde;
// Message diz o que está errado e, quando dá, como corrigir.
type Finding struct {
	Rule     string `json:"rule"`
	Severity string `json:"severity"`
	Where    string `json:"where"`
	Message  string `json:"message"`
}

type Report struct {
	Check    string         `json:"check"`
	Guide    string         `json:"guide"`
	OK       bool           `json:"ok"`
	Errors   int            `json:"errors"`
	Warnings int            `json:"warnings"`
	Findings []Finding      `json:"findings"`
	Metrics  map[string]any `json:"metrics,omitempty"`
}

func newReport(check, guide string) *Report {
	return &Report{Check: check, Guide: guide, Findings: []Finding{}}
}

func (r *Report) add(sev, rule, where, format string, a ...any) {
	r.Findings = append(r.Findings, Finding{Rule: rule, Severity: sev, Where: where, Message: fmt.Sprintf(format, a...)})
}

func (r *Report) errorf(rule, where, format string, a ...any) {
	r.add(Error, rule, where, format, a...)
}
func (r *Report) warnf(rule, where, format string, a ...any) { r.add(Warn, rule, where, format, a...) }

// finish ordena os achados (erros primeiro) e fecha as contagens.
func (r *Report) finish() *Report {
	sort.SliceStable(r.Findings, func(i, j int) bool {
		a, b := r.Findings[i], r.Findings[j]
		if a.Severity != b.Severity {
			return a.Severity == Error
		}
		return false
	})
	r.Errors, r.Warnings = 0, 0
	for _, f := range r.Findings {
		if f.Severity == Error {
			r.Errors++
		} else {
			r.Warnings++
		}
	}
	r.OK = r.Errors == 0
	return r
}

// Failed diz se o relatório reprova; com strict, aviso também reprova.
func (r *Report) Failed(strict bool) bool { return r.Errors > 0 || (strict && r.Warnings > 0) }

// Has diz se há achado da regra (para testes e para o orquestrador).
func (r *Report) Has(rule string) bool {
	for _, f := range r.Findings {
		if f.Rule == rule {
			return true
		}
	}
	return false
}

// Print escreve o relatório para pessoas.
func (r *Report) Print(w io.Writer) {
	mark := "✓"
	if !r.OK {
		mark = "✗"
	}
	fmt.Fprintf(w, "%s %s · %s · %d erro(s), %d aviso(s)\n", mark, r.Check, r.Guide, r.Errors, r.Warnings)
	for _, f := range r.Findings {
		sev := "erro "
		if f.Severity == Warn {
			sev = "aviso"
		}
		fmt.Fprintf(w, "  %s [%s] %s: %s\n", sev, f.Rule, f.Where, f.Message)
	}
}

// WriteJSON grava o relatório em dir/<check>.json.
func (r *Report) WriteJSON(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	p := filepath.Join(dir, r.Check+".json")
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return "", err
	}
	return p, os.WriteFile(p, append(b, '\n'), 0o644)
}
