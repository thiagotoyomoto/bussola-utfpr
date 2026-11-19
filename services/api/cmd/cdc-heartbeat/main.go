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

	z "github.com/Oudwins/zog"
	"github.com/Oudwins/zog/zenv"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultInterval = 30 * time.Second
	defaultHTTPPort = "8083"

	beatTimeout = 10 * time.Second
)

type Config struct {
	DatabaseURL string        `env:"DATABASE_URL"`
	Interval    time.Duration `env:"HEARTBEAT_INTERVAL"`
	HTTPPort    string        `env:"HEARTBEAT_HTTP_PORT"`
}

func defaultConfig() Config {
	return Config{
		Interval: defaultInterval,
		HTTPPort: defaultHTTPPort,
	}
}

var envSchema = z.Struct(z.Shape{
	"DatabaseURL": z.String().Trim(),
	"Interval":    z.IntLike[time.Duration](z.WithCoercer(durationCoercer)).GTE(time.Duration(1), z.Message("HEARTBEAT_INTERVAL deve ser maior que zero")),
	"HTTPPort":    z.String().Trim().TestFunc(isPort, z.Message("HEARTBEAT_HTTP_PORT deve ser uma porta TCP 1-65535")),
})

func ConfigFromEnv() (Config, error) {
	cfg := defaultConfig()

	if errs := envSchema.Parse(zenv.NewDataProvider(), &cfg); len(errs) > 0 {
		return Config{}, issuesError(errs)
	}
	if strings.TrimSpace(cfg.DatabaseURL) == "" {
		databaseURL, err := databaseURL()
		if err != nil {
			return Config{}, err
		}
		cfg.DatabaseURL = databaseURL
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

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

type Beater struct {
	pool *pgxpool.Pool

	startedAt  time.Time
	beatsTotal atomic.Uint64
	beatErrors atomic.Uint64
	lastBeat   atomic.Int64
	lastErr    atomic.Value
}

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

func (b *Beater) Handler(interval time.Duration) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		stats := b.snapshot()
		deadline := time.Now().Add(-2 * interval)
		if stats.LastBeatUnix == 0 {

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

// databaseParts espelha as variáveis DATABASE_DEFAULT_* usadas para montar a
// URL quando DATABASE_URL está vazia.
type databaseParts struct {
	Host     string `env:"DATABASE_DEFAULT_HOST"`
	Port     string `env:"DATABASE_DEFAULT_PORT"`
	Database string `env:"DATABASE_DEFAULT_DATABASE"`
	Username string `env:"DATABASE_DEFAULT_USERNAME"`
	Password string `env:"DATABASE_DEFAULT_PASSWORD"`
}

func defaultDatabaseParts() databaseParts {
	return databaseParts{
		Host:     "localhost",
		Port:     "5432",
		Database: "postgres",
		Username: "postgres",
		Password: "postgres",
	}
}

var databasePartsSchema = z.Struct(z.Shape{
	"Host":     z.String().Trim().Min(1, z.Message("DATABASE_DEFAULT_HOST é obrigatório")),
	"Port":     z.String().Trim().TestFunc(isPort, z.Message("DATABASE_DEFAULT_PORT deve ser uma porta TCP 1-65535")),
	"Database": z.String().Trim().Min(1, z.Message("DATABASE_DEFAULT_DATABASE é obrigatório")),
	"Username": z.String().Trim().Min(1, z.Message("DATABASE_DEFAULT_USERNAME é obrigatório")),
	"Password": z.String().Trim(),
})

func databaseURL() (string, error) {
	if value := strings.TrimSpace(os.Getenv("DATABASE_URL")); value != "" {
		return value, nil
	}

	parts := defaultDatabaseParts()
	if errs := databasePartsSchema.Parse(zenv.NewDataProvider(), &parts); len(errs) > 0 {
		return "", issuesError(errs)
	}

	u := &url.URL{
		Scheme: "postgres",
		User: url.UserPassword(
			strings.TrimSpace(parts.Username),
			parts.Password,
		),
		Host: net.JoinHostPort(
			strings.TrimSpace(parts.Host),
			strings.TrimSpace(parts.Port),
		),
		Path: "/" + strings.TrimSpace(parts.Database),
	}
	query := u.Query()
	query.Set("sslmode", "disable")
	u.RawQuery = query.Encode()
	return u.String(), nil
}

func issuesError(issues z.ZogIssueList) error {
	parts := make([]string, 0, len(issues))
	for _, issue := range issues {
		if issue == nil {
			continue
		}
		parts = append(parts, strings.Join(issue.Path, ".")+": "+issue.Message)
	}
	return errors.New("cdc-heartbeat: variáveis de ambiente inválidas: " + strings.Join(parts, "; "))
}

func durationCoercer(data any) (any, error) {
	raw, ok := data.(string)
	if !ok {
		return nil, fmt.Errorf("duração esperava string, recebeu %T", data)
	}
	duration, err := time.ParseDuration(strings.TrimSpace(raw))
	if err != nil {
		return nil, err
	}
	return duration, nil
}

func isPort(val *string, _ z.Ctx) bool {
	port, err := strconv.Atoi(strings.TrimSpace(*val))
	return err == nil && port >= 1 && port <= 65535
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
