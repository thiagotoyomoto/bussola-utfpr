// Comando cdc-heartbeat mantem o replication slot do CDC avancando no idle.
//
// A cada HEARTBEAT_INTERVAL, executa `UPDATE conduit.heartbeat SET ts=now()`.
// Esse UPDATE vira um record no slot logico, o Conduit o consome e confirma,
// e o restart_lsn avanca — reciclando WAL que ficaria preso sem trafego.
// O filtro drop-heartbeat da pipeline (docker/conduit/pipelines/registry-outbox.yaml)
// descarta esses records antes do RabbitMQ.
//
// Propositalmente burro: um ticker, um UPDATE, /healthz e /metrics. Nao ha
// retry esperto nem eleicao de lider; se instanciar mais de uma replica, os
// UPDATEs redundantes sao inofensivos (mesma linha).
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultInterval = 30 * time.Second
	defaultHTTPPort = "8083"

	beatTimeout = 10 * time.Second
)

// Config e a configuracao do processo, lida do ambiente.
type Config struct {
	DatabaseURL string
	Interval    time.Duration
	HTTPPort    string
}

// ConfigFromEnv le e valida a configuracao do processo.
func ConfigFromEnv() (Config, error) {
	cfg := Config{
		DatabaseURL: databaseURL(),
		Interval:    defaultInterval,
		HTTPPort:    strings.TrimSpace(os.Getenv("HEARTBEAT_HTTP_PORT")),
	}
	if cfg.HTTPPort == "" {
		cfg.HTTPPort = defaultHTTPPort
	}

	var err error
	if cfg.Interval, err = envDuration("HEARTBEAT_INTERVAL", defaultInterval); err != nil {
		return Config{}, err
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate confere a configuracao estrutural, sem contactar o Postgres.
func (c Config) Validate() error {
	if err := validateDatabaseURL(c.DatabaseURL); err != nil {
		return fmt.Errorf("DATABASE_URL invalida: %w", err)
	}
	if c.Interval <= 0 {
		return errors.New("HEARTBEAT_INTERVAL deve ser maior que zero")
	}
	port, err := strconv.Atoi(c.HTTPPort)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("HEARTBEAT_HTTP_PORT invalida: %q", c.HTTPPort)
	}
	return nil
}

// Stats carrega os contadores operacionais do servico.
type Stats struct {
	BeatsTotal   uint64
	BeatErrors   uint64
	LastBeatUnix int64
	LastError    string
	StartedAt    time.Time
}

func main() {
	log.SetFlags(log.LstdFlags | log.LUTC)
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg, err := ConfigFromEnv()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	pingCtx, cancelPing := context.WithTimeout(ctx, beatTimeout)
	err = pool.Ping(pingCtx)
	cancelPing()
	if err != nil {
		return err
	}

	beater := &Beater{pool: pool}
	beater.startedAt = time.Now()

	server := &http.Server{
		Addr:              ":" + cfg.HTTPPort,
		Handler:           beater.Handler(cfg.Interval),
		ReadHeaderTimeout: 5 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		serverErr <- server.ListenAndServe()
	}()

	ticker := time.NewTicker(cfg.Interval)
	defer ticker.Stop()

	beatDone := make(chan struct{})
	go func() {
		defer close(beatDone)
		// Primeira batida imediata: move o slot sem esperar o intervalo.
		beater.Beat(ctx)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				beater.Beat(ctx)
			}
		}
	}()

	log.Printf("cdc-heartbeat: ativo (interval=%s, health=:%s)", cfg.Interval, cfg.HTTPPort)

	select {
	case <-ctx.Done():
		log.Printf("cdc-heartbeat: sinal recebido, encerrando")
	case err := <-serverErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			stop()
			return err
		}
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	_ = server.Shutdown(shutdownCtx)
	<-beatDone
	return nil
}

// Beater executa o UPDATE periodico e expoe saude e metricas.
type Beater struct {
	pool *pgxpool.Pool

	startedAt  time.Time
	beatsTotal atomic.Uint64
	beatErrors atomic.Uint64
	lastBeat   atomic.Int64
	lastErr    atomic.Value // string
}

// Beat executa um heartbeat. Falha nao derruba o loop: registra e segue,
// para que uma indisponibilidade transitoria do banco nao mate o servico.
func (b *Beater) Beat(ctx context.Context) {
	beatCtx, cancel := context.WithTimeout(ctx, beatTimeout)
	defer cancel()

	tag, err := b.pool.Exec(beatCtx, `UPDATE conduit.heartbeat SET ts = now() WHERE id = 1`)
	if err != nil {
		b.beatErrors.Add(1)
		b.lastErr.Store(err.Error())
		log.Printf("cdc-heartbeat: falha no beat: %v", err)
		return
	}
	if tag.RowsAffected() == 0 {
		b.beatErrors.Add(1)
		b.lastErr.Store("linha id=1 ausente em conduit.heartbeat (migration 0026 aplicada?)")
		log.Printf("cdc-heartbeat: linha id=1 ausente em conduit.heartbeat")
		return
	}
	b.beatsTotal.Add(1)
	b.lastBeat.Store(time.Now().Unix())
	b.lastErr.Store("")
}

// snapshot devolve uma copia consistente dos contadores.
func (b *Beater) snapshot() Stats {
	lastErr, _ := b.lastErr.Load().(string)
	return Stats{
		BeatsTotal:   b.beatsTotal.Load(),
		BeatErrors:   b.beatErrors.Load(),
		LastBeatUnix: b.lastBeat.Load(),
		LastError:    lastErr,
		StartedAt:    b.startedAt,
	}
}

// Handler expoe /healthz (200 quando o ultimo beat e recente) e /metrics
// em formato Prometheus.
func (b *Beater) Handler(interval time.Duration) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		stats := b.snapshot()
		deadline := time.Now().Add(-2 * interval)
		if stats.LastBeatUnix == 0 {
			// Grace period de boot: ainda nao bateu, mas acabou de subir.
			if stats.StartedAt.After(deadline) {
				w.WriteHeader(http.StatusOK)
				_, _ = fmt.Fprintln(w, "starting")
				return
			}
			http.Error(w, "nenhum beat desde o boot", http.StatusServiceUnavailable)
			return
		}
		if time.Unix(stats.LastBeatUnix, 0).Before(deadline) {
			http.Error(w, "ultimo beat vencido: "+stats.LastError, http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintln(w, "ok")
	})
	mux.HandleFunc("/metrics", func(w http.ResponseWriter, _ *http.Request) {
		stats := b.snapshot()
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		_, _ = fmt.Fprintf(w, `cdc_heartbeat_beats_total %d
cdc_heartbeat_errors_total %d
cdc_heartbeat_last_beat_unixtime %d
cdc_heartbeat_uptime_seconds %d
`,
			stats.BeatsTotal,
			stats.BeatErrors,
			stats.LastBeatUnix,
			int64(time.Since(stats.StartedAt).Seconds()),
		)
	})
	return mux
}

func envDuration(key string, def time.Duration) (time.Duration, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return def, nil
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("%s invalido: %w", key, err)
	}
	return parsed, nil
}

func env(key, def string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return def
}

// databaseURL devolve DATABASE_URL ou monta a URL com as variaveis
// DATABASE_DEFAULT_*, seguindo cmd/api e o graph-writer.
func databaseURL() string {
	if value := strings.TrimSpace(os.Getenv("DATABASE_URL")); value != "" {
		return value
	}

	u := &url.URL{
		Scheme: "postgres",
		User: url.UserPassword(
			env("DATABASE_DEFAULT_USERNAME", "postgres"),
			env("DATABASE_DEFAULT_PASSWORD", "postgres"),
		),
		Host: net.JoinHostPort(
			env("DATABASE_DEFAULT_HOST", "localhost"),
			env("DATABASE_DEFAULT_PORT", "5432"),
		),
		Path: "/" + env("DATABASE_DEFAULT_DATABASE", "postgres"),
	}
	query := u.Query()
	query.Set("sslmode", "disable")
	u.RawQuery = query.Encode()
	return u.String()
}

func validateDatabaseURL(raw string) error {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return err
	}
	if parsed.Scheme != "postgres" && parsed.Scheme != "postgresql" {
		return fmt.Errorf("scheme %q nao e postgres", parsed.Scheme)
	}
	if parsed.Host == "" {
		return errors.New("host vazio")
	}
	return nil
}
