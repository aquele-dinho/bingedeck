package metrics

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExposition(t *testing.T) {
	r := NewRegistry()
	c := r.Counter("x_total", "Coisas.", "kind")
	c.Inc("a")
	c.Add(2, "a")
	c.Add(0, `b"\`)
	r.Gauge("open", "Abertas.", func() float64 { return 3 })
	h := r.Histogram("lat_seconds", "Latência.", []float64{0.1, 1})
	h.Observe(0.05)
	h.Observe(0.5)
	h.Observe(5)

	var b strings.Builder
	r.WriteTo(&b)
	want := `# HELP x_total Coisas.
# TYPE x_total counter
x_total{kind="a"} 3
x_total{kind="b\"\\"} 0
# HELP open Abertas.
# TYPE open gauge
open 3
# HELP lat_seconds Latência.
# TYPE lat_seconds histogram
lat_seconds_bucket{le="0.1"} 1
lat_seconds_bucket{le="1"} 2
lat_seconds_bucket{le="+Inf"} 3
lat_seconds_sum 5.55
lat_seconds_count 3
`
	if b.String() != want {
		t.Errorf("saída:\n%s\nesperado:\n%s", b.String(), want)
	}
}

func TestNilSafe(t *testing.T) {
	var c *Counter
	c.Inc("x")
	var h *Histogram
	h.Observe(1)
}

func TestHandlerToken(t *testing.T) {
	r := NewRegistry()
	r.Counter("x_total", "x").Inc()
	h := Handler(r, "s3cr3t")
	for _, tc := range []struct {
		auth string
		code int
	}{{"", 401}, {"Bearer errado", 401}, {"Bearer s3cr3t", 200}} {
		req := httptest.NewRequest("GET", "/metrics", nil)
		if tc.auth != "" {
			req.Header.Set("Authorization", tc.auth)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.code {
			t.Errorf("auth %q: %d, esperado %d", tc.auth, rec.Code, tc.code)
		}
	}
	rec := httptest.NewRecorder()
	Handler(r, "").ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "x_total 1") {
		t.Errorf("sem token: %d %q", rec.Code, rec.Body.String())
	}
}
