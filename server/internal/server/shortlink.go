package server

import (
	"fmt"
	"html"
	"net/http"
	"net/netip"
	"strings"

	"rsc.io/qr"

	"github.com/aquele-dinho/bingedeck/server/internal/room"
)

// handleShortLink atende o link curto (https://bingedeck.tiodati.dev/j/K7P3XQ9M):
// redireciona para o guia da sala com o código no fragmento (#convite=…).
func (s *Server) handleShortLink(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ip := s.clientIP(r)
	rm, err := s.findByCode(ip, r.PathValue("code"))
	if err == nil && !rm.AcceptsCode() {
		// Partida já começou ou sala cheia: responde como código inexistente
		// (e conta como tentativa errada), sem confirmar que a sala existe.
		s.codeLimiter(ip).take()
		err = &room.CodedError{Code: room.ErrNotFound, Msg: "convite não encontrado"}
	}
	if err != nil {
		status := http.StatusNotFound
		if room.CodeOf(err) == room.ErrRateLimited {
			status = http.StatusTooManyRequests
		}
		notFoundPage(w, status, s.cfg.SiteURL)
		return
	}
	http.Redirect(w, r, s.cfg.SiteURL+rm.Guide+"/#convite="+rm.Code, http.StatusFound)
}

func notFoundPage(w http.ResponseWriter, status int, site string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	w.WriteHeader(status)
	msgPT, msgEN := "Convite não encontrado ou partida já iniciada.", "Invite not found or the game has already started."
	if status == http.StatusTooManyRequests {
		msgPT, msgEN = "Muitas tentativas. Espere alguns minutos.", "Too many attempts. Please wait a few minutes."
	}
	fmt.Fprintf(w, `<!doctype html><html lang="pt-BR"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>BingeDeck</title><body style="font:16px/1.5 Georgia,serif;max-width:32rem;margin:15vh auto;padding:0 16px;color:#222;background:#f6f1e7">
<h1 style="font-size:1.4rem">BingeDeck</h1><p>%s<br><span style="color:#666">%s</span></p>
<p><a href="%s">BingeDeck</a></p></body></html>`,
		html.EscapeString(msgPT), html.EscapeString(msgEN), html.EscapeString(site))
}

// handleQR devolve o QR code (SVG) do link curto de um código. Não consulta as
// salas: só desenha o endereço, então não revela se o código existe.
func (s *Server) handleQR(w http.ResponseWriter, r *http.Request) {
	code := room.NormalizeCode(strings.TrimSuffix(r.PathValue("code"), ".svg"))
	if code == "" {
		http.NotFound(w, r)
		return
	}
	// Em maiúsculas o QR usa o modo alfanumérico, que gera um desenho menor.
	// Domínio e esquema não diferenciam caixa; o código é normalizado.
	text := strings.ToUpper(s.publicBase(r) + "j/" + code)
	c, err := qr.Encode(text, qr.M)
	if err != nil {
		http.Error(w, "qr", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	// Imagem pública e sem segredo: qualquer página pode usá-la (e lê-la em canvas).
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Content-Security-Policy", "default-src 'none'")
	w.Write([]byte(qrSVG(c)))
}

// qrSVG desenha o código com margem de 4 módulos, juntando módulos vizinhos de
// cada linha num único retângulo.
func qrSVG(c *qr.Code) string {
	const quiet = 4
	n := c.Size + 2*quiet
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges">`, n, n)
	fmt.Fprintf(&b, `<rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="`, n, n)
	for y := 0; y < c.Size; y++ {
		for x := 0; x < c.Size; {
			if !c.Black(x, y) {
				x++
				continue
			}
			start := x
			for x < c.Size && c.Black(x, y) {
				x++
			}
			fmt.Fprintf(&b, "M%d %dh%dv1h-%dz", start+quiet, y+quiet, x-start, x-start)
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String()
}

// publicBase é o endereço público deste servidor, terminado em "/".
func (s *Server) publicBase(r *http.Request) string {
	if s.cfg.PublicURL != "" {
		if strings.HasSuffix(s.cfg.PublicURL, "/") {
			return s.cfg.PublicURL
		}
		return s.cfg.PublicURL + "/"
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if s.cfg.TrustProxy {
		host := r.RemoteAddr
		if i := strings.LastIndex(host, ":"); i > 0 {
			host = host[:i]
		}
		if addr, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil && (addr.IsPrivate() || addr.IsLoopback()) {
			if p := r.Header.Get("X-Forwarded-Proto"); p == "https" || p == "http" {
				scheme = p
			}
		}
	}
	return scheme + "://" + r.Host + "/"
}

// QRSVG desenha um QR code (correção de erro M) em SVG. Usado também pelo
// comando "bingedeck qr".
func QRSVG(text string) (string, error) {
	c, err := qr.Encode(text, qr.M)
	if err != nil {
		return "", err
	}
	return qrSVG(c), nil
}
