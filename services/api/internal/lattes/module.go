// Package lattes é a raiz de composição do módulo de busca no Lattes.
//
// O módulo mantém uma fila em "lattes.lattes_request": qualquer outro módulo
// enfileira uma busca de identidade (nome + instituição) ou de currículo
// (IDs Lattes). Ao concluir uma identidade, o próprio módulo enfileira o
// currículo correspondente com os IDs resolvidos. Um único worker por processo
// dispara um claim a cada intervalo e processa cada requisição em uma goroutine,
// sempre pela única instância de Playwright do processo.
package lattes

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/lattes/app"
	"br.edu.utfpr.bussola/api/internal/lattes/domain"
	"br.edu.utfpr.bussola/api/internal/lattes/scraper"
	"br.edu.utfpr.bussola/api/internal/lattes/store"
)

const (
	defaultSearchPageURL = "https://buscatextual.cnpq.br/buscatextual/busca.do?metodo=apresentar"
	defaultPreviewURL    = "http://buscatextual.cnpq.br/buscatextual/preview.do?metodo=apresentar&id={lattesId}"
	defaultProfileURL    = "http://lattes.cnpq.br/{lattesId}"
)

// Config reúne os parâmetros do módulo e do browser.
type Config struct {
	Enabled            bool
	PollInterval       time.Duration
	LeaseDuration      time.Duration
	Headless           bool
	ChromiumPath       string
	PageTimeout        time.Duration
	PageSettle         time.Duration
	SearchPageURL      string
	PreviewURLTemplate string
	ProfileURLTemplate string
	MaxHits            int
	IncludeMasters     bool
}

// DefaultConfig devolve os defaults usados quando a variável não existe.
func DefaultConfig() Config {
	return Config{
		Enabled:            true,
		PollInterval:       10 * time.Second,
		LeaseDuration:      10 * time.Minute,
		Headless:           true,
		PageTimeout:        60 * time.Second,
		PageSettle:         4 * time.Second,
		SearchPageURL:      defaultSearchPageURL,
		PreviewURLTemplate: defaultPreviewURL,
		ProfileURLTemplate: defaultProfileURL,
		MaxHits:            30,
		IncludeMasters:     true,
	}
}

// ConfigFromEnv lê a configuração das variáveis de ambiente.
func ConfigFromEnv() (Config, error) {
	cfg := DefaultConfig()

	cfg.Enabled = envBool("LATTES_ENABLED", cfg.Enabled)
	cfg.Headless = envBool("LATTES_HEADLESS", cfg.Headless)
	cfg.IncludeMasters = envBool("LATTES_INCLUDE_MASTERS", cfg.IncludeMasters)
	cfg.ChromiumPath = strings.TrimSpace(os.Getenv("LATTES_CHROMIUM_PATH"))
	if cfg.ChromiumPath == "" {
		cfg.ChromiumPath = strings.TrimSpace(os.Getenv("BUSSOLA_LATTES_CHROMIUM_PATH"))
	}
	cfg.SearchPageURL = env("LATTES_SEARCH_PAGE_URL", cfg.SearchPageURL)
	cfg.PreviewURLTemplate = env("LATTES_PREVIEW_URL_TEMPLATE", cfg.PreviewURLTemplate)
	cfg.ProfileURLTemplate = env("LATTES_PROFILE_URL_TEMPLATE", cfg.ProfileURLTemplate)

	var err error
	if cfg.PollInterval, err = envDuration("LATTES_POLL_INTERVAL", cfg.PollInterval); err != nil {
		return Config{}, err
	}
	if cfg.LeaseDuration, err = envDuration("LATTES_LEASE_DURATION", cfg.LeaseDuration); err != nil {
		return Config{}, err
	}
	if cfg.PageTimeout, err = envDuration("LATTES_PAGE_TIMEOUT", cfg.PageTimeout); err != nil {
		return Config{}, err
	}
	if cfg.PageSettle, err = envDuration("LATTES_PAGE_SETTLE", cfg.PageSettle); err != nil {
		return Config{}, err
	}
	if cfg.MaxHits, err = envInt("LATTES_MAX_HITS", cfg.MaxHits); err != nil {
		return Config{}, err
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate confere os limites da configuração.
func (c Config) Validate() error {
	if c.PollInterval <= 0 {
		return errors.New("LATTES_POLL_INTERVAL deve ser maior que zero")
	}
	if c.LeaseDuration <= 0 {
		return errors.New("LATTES_LEASE_DURATION deve ser maior que zero")
	}
	if c.PageTimeout <= 0 {
		return errors.New("LATTES_PAGE_TIMEOUT deve ser maior que zero")
	}
	if c.PageSettle < 0 {
		return errors.New("LATTES_PAGE_SETTLE deve ser maior ou igual a zero")
	}
	if c.MaxHits < 1 {
		return errors.New("LATTES_MAX_HITS deve ser maior ou igual a 1")
	}
	if strings.TrimSpace(c.SearchPageURL) == "" {
		return errors.New("LATTES_SEARCH_PAGE_URL é obrigatória")
	}
	if !strings.Contains(c.PreviewURLTemplate, "{lattesId}") {
		return errors.New("LATTES_PREVIEW_URL_TEMPLATE deve conter {lattesId}")
	}
	if !strings.Contains(c.ProfileURLTemplate, "{lattesId}") {
		return errors.New("LATTES_PROFILE_URL_TEMPLATE deve conter {lattesId}")
	}
	return nil
}

// Module é a raiz de composição do módulo.
type Module struct {
	store   domain.Store
	worker  *app.Worker
	browser *scraper.Browser

	mu      sync.Mutex
	cancel  context.CancelFunc
	running bool
	done    chan struct{}
}

// New monta o módulo. O browser ainda não é iniciado.
func New(pool *pgxpool.Pool, cfg Config) (*Module, error) {
	if pool == nil {
		return nil, errors.New("lattes: pool Postgres é obrigatório")
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("lattes: configuração inválida: %w", err)
	}

	browserConfig := scraper.Config{
		Headless:           cfg.Headless,
		ChromiumPath:       cfg.ChromiumPath,
		PageTimeout:        cfg.PageTimeout,
		PageSettle:         cfg.PageSettle,
		SearchPageURL:      cfg.SearchPageURL,
		PreviewURLTemplate: cfg.PreviewURLTemplate,
		ProfileURLTemplate: cfg.ProfileURLTemplate,
		MaxHits:            cfg.MaxHits,
		IncludeMasters:     cfg.IncludeMasters,
	}
	browser := scraper.NewBrowser(browserConfig)
	cnpq := scraper.New(browser, browserConfig)
	parser := scraper.NewCurriculumParser()
	repository := store.NewPostgres(pool, nil, cfg.LeaseDuration)

	return &Module{
		store:   repository,
		worker:  app.NewWorker(repository, cnpq, parser, cfg.PollInterval, nil),
		browser: browser,
	}, nil
}

// Start inicia o worker em background. É idempotente.
func (m *Module) Start(parent context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.running {
		return nil
	}
	if parent == nil {
		parent = context.Background()
	}

	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	m.cancel = cancel
	m.done = done
	m.running = true

	go func() {
		defer close(done)
		m.worker.Run(ctx)
	}()
	return nil
}

// Stop encerra o worker e o browser.
func (m *Module) Stop(ctx context.Context) error {
	m.mu.Lock()
	if m.running {
		m.cancel()
		m.running = false
	}
	done := m.done
	m.mu.Unlock()

	if done != nil {
		select {
		case <-done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return m.browser.Close()
}

// EnqueueIdentity pede a resolução de nome + instituição para os IDs Lattes.
func (m *Module) EnqueueIdentity(ctx context.Context, request domain.IdentityRequest) (uuid.UUID, error) {
	if err := request.Validate(); err != nil {
		return uuid.Nil, err
	}
	return m.store.Enqueue(ctx, domain.RequestIdentity, request)
}

// EnqueueCurriculum pede o download e a extração do currículo completo.
func (m *Module) EnqueueCurriculum(ctx context.Context, request domain.CurriculumRequest) (uuid.UUID, error) {
	if err := request.Validate(); err != nil {
		return uuid.Nil, err
	}
	return m.store.Enqueue(ctx, domain.RequestCurriculum, request)
}

func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return fallback
	}
	return value
}

func envInt(key string, fallback int) (int, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s inválido: %w", key, err)
	}
	if value < 1 {
		return 0, fmt.Errorf("%s deve ser maior ou igual a 1", key)
	}
	return value, nil
}

func envDuration(key string, fallback time.Duration) (time.Duration, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	value, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("%s inválido: %w", key, err)
	}
	if value < 0 {
		return 0, fmt.Errorf("%s deve ser maior ou igual a zero", key)
	}
	return value, nil
}
