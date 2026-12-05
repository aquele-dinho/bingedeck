// Package server expõe as salas por HTTP e WebSocket e, opcionalmente, o site.
//
//	GET /healthz      → {"ok":true,"rooms":N}
//	GET /v1/ws        → WebSocket do jogo (protocolo em docs/protocolo.md)
//	GET /j/{código}   → link curto do convite: redireciona para o guia da sala
//	GET /qr/{código}  → QR code (SVG) do link curto
//	GET /…            → arquivos do site, se StaticDir estiver definido
package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/aquele-dinho/bingedeck/server/internal/room"
)

type Config struct {
	// AllowedOrigins são padrões de host aceitos no cabeçalho Origin do
	// WebSocket, ex.: "aquele-dinho.github.io", "localhost:*".
	AllowedOrigins []string
	// TrustProxy usa X-Real-IP / X-Forwarded-For como IP do cliente quando a
	// conexão vem de um endereço privado (o proxy na frente do servidor).
	TrustProxy bool
	// MaxConnsPerIP limita conexões simultâneas por IP (0 = 16).
	MaxConnsPerIP int
	// CreatesPerMinute limita salas criadas por IP (0 = 10).
	CreatesPerMinute int
	// MsgPerSecond limita mensagens por conexão (0 = 5, com rajada de 10).
	MsgPerSecond float64
	// CodeFailures limita tentativas com código de convite inexistente, por IP,
	// a cada 10 minutos (0 = 20). Protege os códigos curtos de adivinhação.
	CodeFailures int
	// SiteURL é o site público com os guias (destino do link curto). Com
	// StaticDir, o padrão é "/" (o próprio servidor).
	SiteURL string
	// StaticDir, se definido, é a pasta do site servida na raiz.
	StaticDir string
	// PublicURL é o endereço público deste servidor (conteúdo do QR code).
	// Vazio: deduzido da requisição.
	PublicURL string
	// Metrics, se definido, recebe as contagens do servidor (veja NewMetrics).
	// O endpoint /metrics não fica nesta rota pública: veja metrics.Handler.
	Metrics *Metrics
}

type Server struct {
	cfg   Config
	rooms *room.Manager
	log   *slog.Logger
	m     *Metrics

	mu        sync.Mutex
	perIP     map[string]int
	creates   map[string]*bucket
	codeFails map[string]*bucket
	wg        sync.WaitGroup
}

func New(cfg Config, rooms *room.Manager, log *slog.Logger) *Server {
	if cfg.MaxConnsPerIP <= 0 {
		cfg.MaxConnsPerIP = 16
	}
	if cfg.CreatesPerMinute <= 0 {
		cfg.CreatesPerMinute = 10
	}
	if cfg.MsgPerSecond <= 0 {
		cfg.MsgPerSecond = 5
	}
	if cfg.CodeFailures <= 0 {
		cfg.CodeFailures = 20
	}
	if cfg.SiteURL == "" && cfg.StaticDir != "" {
		cfg.SiteURL = "/"
	}
	if cfg.SiteURL == "" {
		cfg.SiteURL = "https://aquele-dinho.github.io/bingedeck/"
	}
	if !strings.HasSuffix(cfg.SiteURL, "/") {
		cfg.SiteURL += "/"
	}
	return &Server{cfg: cfg, rooms: rooms, log: log, m: cfg.Metrics, perIP: map[string]int{},
		creates: map[string]*bucket{}, codeFails: map[string]*bucket{}}
}

// Handler monta as rotas. Erro só se a pasta do site não puder ser aberta.
func (s *Server) Handler() (http.Handler, error) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "rooms": s.rooms.Count()})
	})
	mux.HandleFunc("GET /v1/ws", s.handleWS)
	// O QR code usa o link em maiúsculas (modo alfanumérico, desenho menor).
	mux.HandleFunc("GET /j/{code}", s.handleShortLink)
	mux.HandleFunc("GET /J/{code}", s.handleShortLink)
	mux.HandleFunc("GET /qr/{code}", s.handleQR)
	if s.cfg.StaticDir != "" {
		site, err := newStaticSite(s.cfg.StaticDir)
		if err != nil {
			return nil, err
		}
		mux.Handle("GET /", site)
	} else {
		mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, s.cfg.SiteURL, http.StatusFound)
		})
	}
	return securityHeaders(mux), nil
}

func securityHeaders(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		h.ServeHTTP(w, r)
	})
}

// Wait espera as conexões abertas terminarem (desligamento).
func (s *Server) Wait() { s.wg.Wait() }

// clientIP devolve o IP do cliente, confiando no proxy só se configurado e se
// a conexão vier de um endereço privado.
func (s *Server) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if s.cfg.TrustProxy {
		if addr, err := netip.ParseAddr(host); err == nil && (addr.IsPrivate() || addr.IsLoopback()) {
			if v := strings.TrimSpace(r.Header.Get("X-Real-IP")); v != "" {
				if _, err := netip.ParseAddr(v); err == nil {
					return v
				}
			}
		}
	}
	return host
}

func (s *Server) acquireIP(ip string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.perIP[ip] >= s.cfg.MaxConnsPerIP {
		return false
	}
	s.perIP[ip]++
	return true
}

func (s *Server) releaseIP(ip string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.perIP[ip]--; s.perIP[ip] <= 0 {
		delete(s.perIP, ip)
	}
}

// limiterFor devolve o limitador de um IP num dos mapas (criado sob demanda).
func (s *Server) limiterFor(m map[string]*bucket, ip string, perSec, burst float64) *bucket {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := m[ip]
	if !ok {
		b = newBucket(perSec, burst)
		m[ip] = b
	}
	// Limpeza simples para o mapa não crescer sem fim.
	if len(m) > 10000 {
		for k, v := range m {
			if v.full() {
				delete(m, k)
			}
		}
	}
	return b
}

func (s *Server) allowCreate(ip string) bool {
	n := float64(s.cfg.CreatesPerMinute)
	return s.limiterFor(s.creates, ip, n/60, n).take()
}

func (s *Server) codeLimiter(ip string) *bucket {
	n := float64(s.cfg.CodeFailures)
	return s.limiterFor(s.codeFails, ip, n/600, n)
}

// findByCode procura a sala do código, contando tentativas erradas por IP.
func (s *Server) findByCode(ip, raw string) (*room.Room, error) {
	lim := s.codeLimiter(ip)
	if !lim.has() {
		s.m.limited(limitCode)
		return nil, &room.CodedError{Code: room.ErrRateLimited, Msg: "muitas tentativas com códigos inválidos; espere alguns minutos"}
	}
	code := room.NormalizeCode(raw)
	rm, ok := s.rooms.ByCode(code)
	if code == "" || !ok {
		lim.take()
		s.m.codeFailure()
		return nil, &room.CodedError{Code: room.ErrNotFound, Msg: "convite não encontrado"}
	}
	return rm, nil
}

const (
	readLimit     = 4 << 10
	helloTimeout  = 15 * time.Second
	pingEvery     = 25 * time.Second // abaixo dos 60 s do nginx e dos 100 s da Cloudflare
	writeTimeout  = 10 * time.Second
	sendQueueSize = 32
)

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	if !s.acquireIP(ip) {
		s.m.limited(limitConns)
		http.Error(w, "conexões demais", http.StatusTooManyRequests)
		return
	}
	defer s.releaseIP(ip)

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: s.cfg.AllowedOrigins})
	if err != nil {
		s.log.Info("websocket recusado", "origin", truncate(r.Header.Get("Origin"), 100), "erro", err)
		return
	}
	conn.SetReadLimit(readLimit)
	s.wg.Add(1)
	defer s.wg.Done()
	s.m.wsOpened()
	defer s.m.wsClosed()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	c := &client{conn: conn, send: make(chan any, sendQueueSize), cancel: cancel, log: s.log, m: s.m,
		quit: make(chan struct{}), done: make(chan struct{})}
	go c.writeLoop(ctx)
	s.serveClient(ctx, c, ip)
	// Deixa sair o que ainda está na fila (ex.: a mensagem de erro) antes de fechar.
	close(c.quit)
	select {
	case <-c.done:
	case <-time.After(2 * time.Second):
	}
	cancel()
	conn.Close(websocket.StatusNormalClosure, "")
}

// client implementa room.Peer sobre uma conexão WebSocket.
type client struct {
	conn   *websocket.Conn
	send   chan any
	cancel context.CancelFunc
	log    *slog.Logger
	m      *Metrics
	once   sync.Once
	closed bool
	mu     sync.Mutex
	quit   chan struct{} // fechado quando a leitura termina: esvaziar a fila e sair
	done   chan struct{} // fechado quando writeLoop termina
}

func (c *client) Send(msg any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	if e, ok := msg.(room.Error); ok {
		c.m.protocolError(e.Code)
	}
	select {
	case c.send <- msg:
	default:
		// Cliente lento demais: encerra em vez de travar a sala.
		c.m.sendDrop()
		c.closed = true
		go c.conn.Close(websocket.StatusPolicyViolation, "lento demais")
		c.cancel()
	}
}

func (c *client) Close(reason string) {
	c.once.Do(func() {
		c.mu.Lock()
		c.closed = true
		c.mu.Unlock()
		// Dá tempo de a última mensagem (o motivo) sair antes de fechar.
		go func() {
			time.Sleep(200 * time.Millisecond)
			c.conn.Close(websocket.StatusNormalClosure, truncate(reason, 100))
			c.cancel()
		}()
	})
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func (c *client) write(ctx context.Context, msg any) error {
	b, err := json.Marshal(msg)
	if err != nil {
		c.log.Error("json", "erro", err)
		return nil
	}
	wctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	return c.conn.Write(wctx, websocket.MessageText, b)
}

func (c *client) writeLoop(ctx context.Context) {
	defer close(c.done)
	ping := time.NewTicker(pingEvery)
	defer ping.Stop()
	for {
		select {
		case msg := <-c.send:
			if err := c.write(ctx, msg); err != nil {
				c.cancel()
				return
			}
		case <-c.quit:
			for {
				select {
				case msg := <-c.send:
					if c.write(ctx, msg) != nil {
						return
					}
				default:
					return
				}
			}
		case <-ping.C:
			pctx, cancel := context.WithTimeout(ctx, writeTimeout)
			err := c.conn.Ping(pctx)
			cancel()
			if err != nil {
				c.cancel()
				return
			}
		case <-ctx.Done():
			return
		}
	}
}

func (c *client) read(ctx context.Context) (room.ClientMsg, error) {
	var m room.ClientMsg
	typ, b, err := c.conn.Read(ctx)
	if err != nil {
		return m, err
	}
	if typ != websocket.MessageText {
		return m, errBadMsg
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return m, errBadMsg
	}
	return m, nil
}

var errBadMsg = errors.New("mensagem inválida")

func (s *Server) serveClient(ctx context.Context, c *client, ip string) {
	// 1) Primeira mensagem: create, join ou resume.
	hctx, cancel := context.WithTimeout(ctx, helloTimeout)
	hello, err := c.read(hctx)
	cancel()
	if err != nil {
		if errors.Is(err, errBadMsg) {
			c.Send(room.NewError(room.ErrBadRequest, "mensagem inválida"))
		}
		return
	}
	s.m.message(hello.T)
	if hello.V != room.ProtocolVersion {
		c.Send(room.NewError(room.ErrUnsupportedVer, "versão do protocolo não suportada; recarregue a página"))
		return
	}

	var rm *room.Room
	seat := -1
	switch hello.T {
	case room.MsgCreate:
		if !s.allowCreate(ip) {
			s.m.limited(limitCreate)
			c.Send(room.NewError(room.ErrRateLimited, "muitas salas criadas; espere um pouco"))
			return
		}
		var secret string
		var groups []string
		if hello.Filter != nil {
			groups = hello.Filter.Groups
			if groups == nil {
				groups = []string{}
			}
		}
		rm, secret, err = s.rooms.CreateThemed(ctx, hello.Guide, hello.Players, groups)
		if err == nil {
			var j room.Joined
			j, err = rm.Join(secret, hello.Name, c)
			seat = j.Seat
		}
	case room.MsgJoin:
		var j room.Joined
		if hello.Code != "" {
			rm, err = s.findByCode(ip, hello.Code)
			if err == nil {
				j, err = rm.JoinByCode(hello.Name, c)
				if room.CodeOf(err) == room.ErrNotFound {
					s.codeLimiter(ip).take() // partida já começou: conta como tentativa errada
					s.m.codeFailure()
				}
			}
		} else {
			rm, err = s.lookup(hello.Room)
			if err == nil {
				j, err = rm.Join(hello.Secret, hello.Name, c)
			}
		}
		seat = j.Seat
	case room.MsgResume:
		rm, err = s.lookup(hello.Room)
		if err == nil {
			seat, err = rm.Resume(hello.Token, c)
		}
	default:
		err = &room.CodedError{Code: room.ErrBadRequest, Msg: "a primeira mensagem deve ser create, join ou resume"}
	}
	if err != nil {
		c.Send(room.NewError(room.CodeOf(err), err.Error()))
		return
	}
	defer rm.Disconnect(seat, c)

	// 2) Mensagens da partida, com limite de frequência.
	limiter := newBucket(s.cfg.MsgPerSecond, 2*s.cfg.MsgPerSecond)
	strikes := 0
	for {
		m, err := c.read(ctx)
		if err != nil {
			if errors.Is(err, errBadMsg) {
				c.Send(room.NewError(room.ErrBadRequest, "mensagem inválida"))
				continue
			}
			s.log.Debug("conexão encerrada", "room", rm.ID, "guide", rm.Guide, "assento", seat, "erro", err)
			return
		}
		s.log.Debug("mensagem", "room", rm.ID, "guide", rm.Guide, "assento", seat, "t", m.T)
		s.m.message(m.T)
		if !limiter.take() {
			s.m.limited(limitMessages)
			strikes++
			c.Send(room.NewError(room.ErrRateLimited, "devagar"))
			if strikes > 20 {
				return
			}
			continue
		}
		select {
		case <-rm.Closed():
			return
		default:
		}
		switch m.T {
		case room.MsgChoose:
			start := time.Now()
			if err = rm.Choose(seat, m.Attr); err == nil {
				s.m.round(time.Since(start))
			}
		case room.MsgRematch:
			err = rm.Rematch(seat)
		case room.MsgLeave:
			rm.Leave(seat, c)
			return
		default:
			err = &room.CodedError{Code: room.ErrBadRequest, Msg: "tipo de mensagem desconhecido"}
		}
		if err != nil {
			c.Send(room.NewError(room.CodeOf(err), err.Error()))
		}
	}
}

func (s *Server) lookup(id string) (*room.Room, error) {
	if !room.ValidRoomID(id) {
		return nil, &room.CodedError{Code: room.ErrNotFound, Msg: "sala não encontrada"}
	}
	rm, ok := s.rooms.Get(id)
	if !ok {
		return nil, &room.CodedError{Code: room.ErrNotFound, Msg: "sala não encontrada ou encerrada"}
	}
	return rm, nil
}

// bucket é um limitador de taxa simples (token bucket).
type bucket struct {
	mu     sync.Mutex
	rate   float64
	burst  float64
	tokens float64
	last   time.Time
}

func newBucket(perSecond, burst float64) *bucket {
	return &bucket{rate: perSecond, burst: burst, tokens: burst, last: time.Now()}
}

func (b *bucket) refill() {
	now := time.Now()
	b.tokens += now.Sub(b.last).Seconds() * b.rate
	if b.tokens > b.burst {
		b.tokens = b.burst
	}
	b.last = now
}

func (b *bucket) take() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refill()
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// has diz se há ficha disponível, sem gastar.
func (b *bucket) has() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refill()
	return b.tokens >= 1
}

func (b *bucket) full() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refill()
	return b.tokens >= b.burst
}
