// Package metrics é um registro mínimo de métricas no formato de texto do
// Prometheus (contadores, medidores e histogramas), sem dependências.
//
// Só guarda contagens e distribuições agregadas: nada de IPs, nomes, códigos
// de convite ou tokens nos rótulos.
package metrics

import (
	"bufio"
	"crypto/subtle"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Registry junta as métricas na ordem em que foram registradas.
type Registry struct {
	mu    sync.Mutex
	items []collector
}

type collector interface {
	write(w *bufio.Writer)
}

func NewRegistry() *Registry { return &Registry{} }

func (r *Registry) add(c collector) {
	r.mu.Lock()
	r.items = append(r.items, c)
	r.mu.Unlock()
}

// WriteTo escreve todas as métricas no formato de texto do Prometheus.
func (r *Registry) WriteTo(w io.Writer) (int64, error) {
	r.mu.Lock()
	items := append([]collector(nil), r.items...)
	r.mu.Unlock()
	cw := &countWriter{w: w}
	bw := bufio.NewWriter(cw)
	for _, c := range items {
		c.write(bw)
	}
	err := bw.Flush()
	return cw.n, err
}

type countWriter struct {
	w io.Writer
	n int64
}

func (c *countWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// Handler serve as métricas. Com token não vazio, exige
// "Authorization: Bearer <token>".
func Handler(r *Registry, token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if token != "" {
			got := strings.TrimPrefix(req.Header.Get("Authorization"), "Bearer ")
			if subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
				w.Header().Set("WWW-Authenticate", "Bearer")
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		r.WriteTo(w)
	})
}

type meta struct {
	name, help, kind string
	labels           []string
}

func (m meta) header(w *bufio.Writer) {
	fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s %s\n", m.name, escapeHelp(m.help), m.name, m.kind)
}

// series guarda os valores de rótulos de uma série, com chave estável.
type series struct {
	key    string
	values []string
}

func (m meta) series(values []string) series {
	if len(values) != len(m.labels) {
		panic(fmt.Sprintf("metrics: %s espera %d rótulos, recebeu %d", m.name, len(m.labels), len(values)))
	}
	return series{key: strings.Join(values, "\xff"), values: values}
}

// labelString monta {a="x",b="y"}, com extras (ex.: le) no fim.
func labelString(names, values []string, extra ...string) string {
	if len(names) == 0 && len(extra) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteByte('{')
	for i, n := range names {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(n)
		b.WriteString(`="`)
		b.WriteString(escapeLabel(values[i]))
		b.WriteByte('"')
	}
	for i := 0; i+1 < len(extra); i += 2 {
		if b.Len() > 1 {
			b.WriteByte(',')
		}
		b.WriteString(extra[i])
		b.WriteString(`="`)
		b.WriteString(escapeLabel(extra[i+1]))
		b.WriteByte('"')
	}
	b.WriteByte('}')
	return b.String()
}

var labelEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)
var helpEscaper = strings.NewReplacer(`\`, `\\`, "\n", `\n`)

func escapeLabel(s string) string { return labelEscaper.Replace(s) }
func escapeHelp(s string) string  { return helpEscaper.Replace(s) }

func formatFloat(v float64) string {
	switch {
	case math.IsInf(v, 1):
		return "+Inf"
	case math.IsInf(v, -1):
		return "-Inf"
	case math.IsNaN(v):
		return "NaN"
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}

// Counter é um contador, com ou sem rótulos.
type Counter struct {
	meta
	mu   sync.Mutex
	vals map[string]*counterVal
}

type counterVal struct {
	series
	n float64
}

// Counter registra um contador. Nomes terminam em _total por convenção.
func (r *Registry) Counter(name, help string, labels ...string) *Counter {
	c := &Counter{meta: meta{name: name, help: help, kind: "counter", labels: labels}, vals: map[string]*counterVal{}}
	r.add(c)
	return c
}

// Inc soma 1 à série com estes valores de rótulos.
func (c *Counter) Inc(values ...string) { c.Add(1, values...) }

// Add soma n (>= 0). Add(0, ...) faz a série aparecer zerada.
func (c *Counter) Add(n float64, values ...string) {
	if c == nil || n < 0 {
		return
	}
	s := c.series(values)
	c.mu.Lock()
	v, ok := c.vals[s.key]
	if !ok {
		v = &counterVal{series: s}
		c.vals[s.key] = v
	}
	v.n += n
	c.mu.Unlock()
}

// Value devolve o valor atual da série (para testes).
func (c *Counter) Value(values ...string) float64 {
	s := c.series(values)
	c.mu.Lock()
	defer c.mu.Unlock()
	if v, ok := c.vals[s.key]; ok {
		return v.n
	}
	return 0
}

func (c *Counter) write(w *bufio.Writer) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.header(w)
	for _, k := range sortedKeys(c.vals) {
		v := c.vals[k]
		fmt.Fprintf(w, "%s%s %s\n", c.name, labelString(c.labels, v.values), formatFloat(v.n))
	}
}

// Gauge registra um medidor lido na hora da coleta.
func (r *Registry) Gauge(name, help string, f func() float64) {
	r.add(&gauge{meta: meta{name: name, help: help, kind: "gauge"}, f: f})
}

type gauge struct {
	meta
	f func() float64
}

func (g *gauge) write(w *bufio.Writer) {
	g.header(w)
	fmt.Fprintf(w, "%s %s\n", g.name, formatFloat(g.f()))
}

// Histogram conta observações em faixas cumulativas (le).
type Histogram struct {
	meta
	buckets []float64
	mu      sync.Mutex
	vals    map[string]*histVal
}

type histVal struct {
	series
	counts []uint64 // por faixa, não cumulativo
	sum    float64
	count  uint64
}

// Histogram registra um histograma com as faixas dadas (em ordem crescente).
func (r *Registry) Histogram(name, help string, buckets []float64, labels ...string) *Histogram {
	b := append([]float64(nil), buckets...)
	sort.Float64s(b)
	h := &Histogram{meta: meta{name: name, help: help, kind: "histogram", labels: labels}, buckets: b, vals: map[string]*histVal{}}
	r.add(h)
	return h
}

// Observe registra um valor.
func (h *Histogram) Observe(v float64, values ...string) {
	if h == nil {
		return
	}
	s := h.series(values)
	h.mu.Lock()
	defer h.mu.Unlock()
	hv, ok := h.vals[s.key]
	if !ok {
		hv = &histVal{series: s, counts: make([]uint64, len(h.buckets))}
		h.vals[s.key] = hv
	}
	for i, b := range h.buckets {
		if v <= b {
			hv.counts[i]++
			break
		}
	}
	hv.sum += v
	hv.count++
}

// Count devolve quantas observações a série tem (para testes).
func (h *Histogram) Count(values ...string) uint64 {
	s := h.series(values)
	h.mu.Lock()
	defer h.mu.Unlock()
	if hv, ok := h.vals[s.key]; ok {
		return hv.count
	}
	return 0
}

func (h *Histogram) write(w *bufio.Writer) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.header(w)
	for _, k := range sortedKeys(h.vals) {
		hv := h.vals[k]
		var cum uint64
		for i, b := range h.buckets {
			cum += hv.counts[i]
			fmt.Fprintf(w, "%s_bucket%s %d\n", h.name, labelString(h.labels, hv.values, "le", formatFloat(b)), cum)
		}
		fmt.Fprintf(w, "%s_bucket%s %d\n", h.name, labelString(h.labels, hv.values, "le", "+Inf"), hv.count)
		fmt.Fprintf(w, "%s_sum%s %s\n", h.name, labelString(h.labels, hv.values), formatFloat(hv.sum))
		fmt.Fprintf(w, "%s_count%s %d\n", h.name, labelString(h.labels, hv.values), hv.count)
	}
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
