package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/aquele-dinho/bingedeck/server/internal/deck"
	"github.com/aquele-dinho/bingedeck/server/internal/metrics"
	"github.com/aquele-dinho/bingedeck/server/internal/room"
	"github.com/aquele-dinho/bingedeck/server/internal/server"
)

// Configuração só por variáveis de ambiente, para a mesma imagem servir em
// qualquer lugar (casa, Cloudflare, AWS, GCP).
//
//	BINGEDECK_ADDR             endereço de escuta              (padrão :8080)
//	BINGEDECK_SITE_URL         site com guides.json            (padrão https://aquele-dinho.github.io/bingedeck/)
//	BINGEDECK_SITE_DIR         pasta local do site, em vez da URL (desenvolvimento)
//	BINGEDECK_ALLOWED_ORIGINS  hosts aceitos no Origin, separados por vírgula
//	                           (padrão aquele-dinho.github.io,localhost:*,127.0.0.1:*)
//	BINGEDECK_TRUST_PROXY      true atrás de um proxy (nginx-proxy) que envia X-Real-IP
//	BINGEDECK_SERVE_SITE       true: serve também a pasta BINGEDECK_SITE_DIR na raiz
//	                           (site e jogo no mesmo endereço)
//	BINGEDECK_PUBLIC_SITE_URL  site para onde o link curto leva
//	                           (padrão "/" com BINGEDECK_SERVE_SITE, senão BINGEDECK_SITE_URL)
//	BINGEDECK_PUBLIC_URL       endereço público deste servidor, usado no QR code
//	                           (padrão: deduzido da requisição)
//	BINGEDECK_ART_HOSTS        domínios permitidos para imagens das cartas (padrão aquele-dinho.github.io)
//	BINGEDECK_DECK_TTL         validade do baralho em cache    (padrão 5m)
//	BINGEDECK_MAX_ROOMS        salas simultâneas               (padrão 500)
//	BINGEDECK_TURN             prazo para escolher o atributo  (padrão 30s)
//	BINGEDECK_GRACE            tolerância para quem caiu durante a partida antes de
//	                           deixar de contar como participante (padrão 60s)
//	BINGEDECK_AUTO_PICKS       jogadas automáticas seguidas que tornam um jogador
//	                           conectado inativo (padrão 3)
//	BINGEDECK_LOG_LEVEL        debug | info | warn             (padrão info)
//	BINGEDECK_METRICS_ADDR     endereço de escuta só para GET /metrics (Prometheus),
//	                           separado do público, ex.: :9090 (padrão vazio: desligado)
//	BINGEDECK_METRICS_TOKEN    se definido, /metrics exige "Authorization: Bearer <token>"
func cmdServe(args []string) error {
	if len(args) > 0 {
		return errors.New("serve não aceita argumentos; use variáveis de ambiente (veja bingedeck help)")
	}
	level := slog.LevelInfo
	switch strings.ToLower(env("BINGEDECK_LOG_LEVEL", "info")) {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))

	var src deck.Source
	if dir := os.Getenv("BINGEDECK_SITE_DIR"); dir != "" {
		src = deck.DirSource{Root: dir}
	} else {
		hs, err := deck.NewHTTPSource(env("BINGEDECK_SITE_URL", "https://aquele-dinho.github.io/bingedeck/"))
		if err != nil {
			return err
		}
		src = hs
	}
	ttl, err := time.ParseDuration(env("BINGEDECK_DECK_TTL", "5m"))
	if err != nil {
		return fmt.Errorf("BINGEDECK_DECK_TTL: %w", err)
	}
	turn, err := time.ParseDuration(env("BINGEDECK_TURN", "30s"))
	if err != nil || turn < 5*time.Second || turn > 5*time.Minute {
		return fmt.Errorf("BINGEDECK_TURN deve estar entre 5s e 5m")
	}
	grace, err := time.ParseDuration(env("BINGEDECK_GRACE", "60s"))
	if err != nil || grace < 10*time.Second || grace > 30*time.Minute {
		return fmt.Errorf("BINGEDECK_GRACE deve estar entre 10s e 30m")
	}
	autoPicks, err := strconv.Atoi(env("BINGEDECK_AUTO_PICKS", "3"))
	if err != nil || autoPicks < 1 || autoPicks > 100 {
		return fmt.Errorf("BINGEDECK_AUTO_PICKS deve estar entre 1 e 100")
	}
	maxRooms, err := strconv.Atoi(env("BINGEDECK_MAX_ROOMS", "500"))
	if err != nil || maxRooms < 1 {
		return fmt.Errorf("BINGEDECK_MAX_ROOMS inválido")
	}

	cache := &deck.Cache{Source: src, TTL: ttl, Options: deck.Options{ArtHosts: list(env("BINGEDECK_ART_HOSTS", defaultArtHost))}}
	rooms := &room.Manager{Decks: cache, MaxRooms: maxRooms, Timeouts: room.Timeouts{Turn: turn, Grace: grace, AutoPicks: autoPicks}, Log: log}

	// Métricas: sempre contadas (custo desprezível), mas só expostas num
	// endereço separado, que não passa pelo proxy público.
	reg := metrics.NewRegistry()
	met := server.NewMetrics(reg, rooms)
	cache.Observe = met.DeckCache
	rooms.Observer = met
	metricsAddr := os.Getenv("BINGEDECK_METRICS_ADDR")
	siteURL := env("BINGEDECK_SITE_URL", "https://aquele-dinho.github.io/bingedeck/")
	staticDir := ""
	if env("BINGEDECK_SERVE_SITE", "false") == "true" {
		staticDir = os.Getenv("BINGEDECK_SITE_DIR")
		if staticDir == "" {
			return errors.New("BINGEDECK_SERVE_SITE=true exige BINGEDECK_SITE_DIR")
		}
		siteURL = "/"
	}
	srv := server.New(server.Config{
		AllowedOrigins: list(env("BINGEDECK_ALLOWED_ORIGINS", "aquele-dinho.github.io,localhost:*,127.0.0.1:*")),
		TrustProxy:     env("BINGEDECK_TRUST_PROXY", "false") == "true",
		SiteURL:        env("BINGEDECK_PUBLIC_SITE_URL", siteURL),
		StaticDir:      staticDir,
		PublicURL:      os.Getenv("BINGEDECK_PUBLIC_URL"),
		Metrics:        met,
	}, rooms, log)

	handler, err := srv.Handler()
	if err != nil {
		return fmt.Errorf("site: %w", err)
	}
	httpSrv := &http.Server{
		Addr:              env("BINGEDECK_ADDR", ":8080"),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errc := make(chan error, 2)
	go func() {
		log.Info("servidor no ar", "addr", httpSrv.Addr, "fonte", src.String())
		errc <- httpSrv.ListenAndServe()
	}()
	var metricsSrv *http.Server
	if metricsAddr != "" {
		mux := http.NewServeMux()
		mux.Handle("GET /metrics", metrics.Handler(reg, os.Getenv("BINGEDECK_METRICS_TOKEN")))
		metricsSrv = &http.Server{Addr: metricsAddr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
		go func() {
			log.Info("métricas no ar", "addr", metricsAddr, "token", os.Getenv("BINGEDECK_METRICS_TOKEN") != "")
			if err := metricsSrv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
				errc <- fmt.Errorf("métricas: %w", err)
			}
		}()
	}
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Info("desligando")
	rooms.Shutdown()
	sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err = httpSrv.Shutdown(sctx)
	if metricsSrv != nil {
		metricsSrv.Shutdown(sctx)
	}
	srv.Wait()
	return err
}

// cmdHealthcheck é usado pelo HEALTHCHECK da imagem (que não tem curl).
func cmdHealthcheck(args []string) error {
	addr := env("BINGEDECK_ADDR", ":8080")
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	c := &http.Client{Timeout: 3 * time.Second}
	res, err := c.Get("http://" + addr + "/healthz")
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("healthz: HTTP %d", res.StatusCode)
	}
	return nil
}

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func list(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
