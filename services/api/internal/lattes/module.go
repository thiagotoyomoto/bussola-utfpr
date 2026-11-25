package lattes

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	z "github.com/Oudwins/zog"
	"github.com/Oudwins/zog/zenv"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/lattes/domain"
	"br.edu.utfpr.bussola/api/internal/lattes/queue"
	"br.edu.utfpr.bussola/api/internal/lattes/scraper"
	"br.edu.utfpr.bussola/api/internal/lattes/store"
)

const (
	defaultSearchPageURL = "https://buscatextual.cnpq.br/buscatextual/busca.do?metodo=apresentar"
	defaultPreviewURL    = "http://buscatextual.cnpq.br/buscatextual/preview.do?metodo=apresentar&id={lattesId}"
	defaultProfileURL    = "http://lattes.cnpq.br/{lattesId}"
)

type Config struct {
	Enabled            bool          `env:"LATTES_ENABLED"`
	RabbitMQURL        string        `env:"LATTES_RABBITMQ_URL"`
	IdentityQueue      string        `env:"LATTES_IDENTITY_QUEUE"`
	CurriculumQueue    string        `env:"LATTES_CURRICULUM_QUEUE"`
	Prefetch           int           `env:"LATTES_PREFETCH"`
	MaxAttempts        int           `env:"LATTES_MAX_ATTEMPTS"`
	Headless           bool          `env:"LATTES_HEADLESS"`
	ChromiumPath       string        `env:"LATTES_CHROMIUM_PATH"`
	PageTimeout        time.Duration `env:"LATTES_PAGE_TIMEOUT"`
	PageSettle         time.Duration `env:"LATTES_PAGE_SETTLE"`
	SearchPageURL      string        `env:"LATTES_SEARCH_PAGE_URL"`
	PreviewURLTemplate string        `env:"LATTES_PREVIEW_URL_TEMPLATE"`
	ProfileURLTemplate string        `env:"LATTES_PROFILE_URL_TEMPLATE"`
	MaxHits            int           `env:"LATTES_MAX_HITS"`
	IncludeMasters     bool          `env:"LATTES_INCLUDE_MASTERS"`
}

func DefaultConfig() Config {
	return Config{
		Enabled:            true,
		RabbitMQURL:        "amqp://guest:guest@localhost:5672/",
		IdentityQueue:      queue.DefaultIdentityQueue,
		CurriculumQueue:    queue.DefaultCurriculumQueue,
		Prefetch:           queue.DefaultPrefetch,
		MaxAttempts:        queue.DefaultMaxAttempts,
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

var envSchema = z.Struct(z.Shape{
	"Enabled":            z.Bool(),
	"RabbitMQURL":        z.String().Trim().Min(1).URL().TestFunc(isAMQPScheme, z.Message("LATTES_RABBITMQ_URL deve usar amqp ou amqps")),
	"IdentityQueue":      z.String().Trim().Min(1, z.Message("LATTES_IDENTITY_QUEUE é obrigatória")),
	"CurriculumQueue":    z.String().Trim().Min(1, z.Message("LATTES_CURRICULUM_QUEUE é obrigatória")),
	"Prefetch":           z.Int().GTE(1, z.Message("LATTES_PREFETCH deve ser maior ou igual a 1")),
	"MaxAttempts":        z.Int().GTE(1, z.Message("LATTES_MAX_ATTEMPTS deve ser maior ou igual a 1")),
	"Headless":           z.Bool(),
	"ChromiumPath":       z.String().Trim(),
	"PageTimeout":        durationSchema("LATTES_PAGE_TIMEOUT deve ser maior que zero"),
	"PageSettle":         z.IntLike[time.Duration](z.WithCoercer(durationCoercer)).GTE(time.Duration(0), z.Message("LATTES_PAGE_SETTLE deve ser maior ou igual a zero")),
	"SearchPageURL":      z.String().Trim().Min(1).URL().TestFunc(isHTTPScheme, z.Message("LATTES_SEARCH_PAGE_URL deve usar http ou https")),
	"PreviewURLTemplate": z.String().Trim().Min(1).Contains("{lattesId}", z.Message("LATTES_PREVIEW_URL_TEMPLATE deve conter {lattesId}")),
	"ProfileURLTemplate": z.String().Trim().Min(1).Contains("{lattesId}", z.Message("LATTES_PROFILE_URL_TEMPLATE deve conter {lattesId}")),
	"MaxHits":            z.Int().GTE(1, z.Message("LATTES_MAX_HITS deve ser maior ou igual a 1")),
	"IncludeMasters":     z.Bool(),
})

func ConfigFromEnv() (Config, error) {
	cfg := DefaultConfig()

	if errs := envSchema.Parse(zenv.NewDataProvider(), &cfg); len(errs) > 0 {
		return Config{}, issuesError(errs)
	}

	cfg.ChromiumPath = strings.TrimSpace(os.Getenv("LATTES_CHROMIUM_PATH"))
	if cfg.ChromiumPath == "" {
		cfg.ChromiumPath = strings.TrimSpace(os.Getenv("BUSSOLA_LATTES_CHROMIUM_PATH"))
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	if err := validateAMQPURL(c.RabbitMQURL); err != nil {
		return fmt.Errorf("LATTES_RABBITMQ_URL inválida: %w", err)
	}
	if strings.TrimSpace(c.IdentityQueue) == "" {
		return errors.New("LATTES_IDENTITY_QUEUE é obrigatória")
	}
	if strings.TrimSpace(c.CurriculumQueue) == "" {
		return errors.New("LATTES_CURRICULUM_QUEUE é obrigatória")
	}
	if c.Prefetch < 1 {
		return errors.New("LATTES_PREFETCH deve ser maior ou igual a 1")
	}
	if c.MaxAttempts < 1 {
		return errors.New("LATTES_MAX_ATTEMPTS deve ser maior ou igual a 1")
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

type Module struct {
	store    domain.Store
	consumer *queue.Consumer
	browser  *scraper.Browser

	mu      sync.Mutex
	cancel  context.CancelFunc
	running bool
	done    chan struct{}
}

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
	repository := store.NewPostgres(pool, nil)

	return &Module{
		store: repository,
		consumer: queue.NewConsumer(
			repository, cnpq, parser, nil,
			queue.Config{
				URL:             cfg.RabbitMQURL,
				IdentityQueue:   cfg.IdentityQueue,
				CurriculumQueue: cfg.CurriculumQueue,
				Prefetch:        cfg.Prefetch,
				MaxAttempts:     cfg.MaxAttempts,
			},
		),
		browser: browser,
	}, nil
}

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
		_ = m.consumer.Run(ctx)
	}()
	return nil
}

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

// EnqueueIdentity registra um pedido manual de busca de identidade no
// registry.outbox. O Conduit publica no exchange `cdc` e o consumer do Lattes
// processa. Retorna o ID da linha do outbox para rastreio.
func (m *Module) EnqueueIdentity(ctx context.Context, request domain.IdentityRequest) (uuid.UUID, error) {
	if err := request.Validate(); err != nil {
		return uuid.Nil, err
	}
	return m.store.EnqueueIdentityRequest(ctx, request)
}

// EnqueueCurriculum registra um pedido manual de busca de currículo no
// lattes.outbox. O Conduit publica no exchange `cdc` e o consumer do Lattes
// processa. Retorna o ID da linha do outbox para rastreio.
func (m *Module) EnqueueCurriculum(ctx context.Context, request domain.CurriculumRequest) (uuid.UUID, error) {
	if err := request.Validate(); err != nil {
		return uuid.Nil, err
	}
	return m.store.EnqueueCurriculumRequest(ctx, request)
}

func issuesError(issues z.ZogIssueList) error {
	parts := make([]string, 0, len(issues))
	for _, issue := range issues {
		if issue == nil {
			continue
		}
		parts = append(parts, strings.Join(issue.Path, ".")+": "+issue.Message)
	}
	return errors.New("lattes: variáveis de ambiente inválidas: " + strings.Join(parts, "; "))
}

func durationSchema(msg string) z.ZogSchema {
	return z.IntLike[time.Duration](z.WithCoercer(durationCoercer)).GTE(time.Duration(1), z.Message(msg))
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

func isHTTPScheme(val *string, _ z.Ctx) bool {
	trimmed := strings.TrimSpace(*val)
	return strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://")
}

func isAMQPScheme(val *string, _ z.Ctx) bool {
	trimmed := strings.TrimSpace(*val)
	return strings.HasPrefix(trimmed, "amqp://") || strings.HasPrefix(trimmed, "amqps://")
}

func validateAMQPURL(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return errors.New("é obrigatória")
	}
	if !strings.HasPrefix(trimmed, "amqp://") && !strings.HasPrefix(trimmed, "amqps://") {
		return errors.New("deve usar amqp ou amqps")
	}
	return nil
}
