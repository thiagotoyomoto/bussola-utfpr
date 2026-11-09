// Package graphwriter implementa o consumidor da tabela graph_events.
//
// O serviço faz polling direto no Postgres (sem mensageria e sem endpoint HTTP
// long-polling), reserva lotes com FOR UPDATE SKIP LOCKED + lease_until e
// aplica cada evento no grafo do Fuseki via SPARQL Update. A tradução de
// evento para triplas fica em translator.go (SPARQLTranslator); aqui ficam o
// claim, a marcação done/failed, o healthcheck e as métricas.
package graphwriter

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	// DefaultPollInterval é o intervalo entre rodadas de claim.
	DefaultPollInterval = 2 * time.Second
	// DefaultBatchSize é o número máximo de eventos reservados por rodada.
	DefaultBatchSize = 50
	// DefaultLease é o tempo que um evento fica reservado para uma instância.
	DefaultLease = 60 * time.Second
	// DefaultMaxAttempts é o número de falhas antes do evento ficar retido para
	// DLQ manual (status failed, lease_until nulo).
	DefaultMaxAttempts = 10

	DefaultFusekiUpdateURL = "http://localhost:3030/bussola/update"
	DefaultFusekiUsername  = "service"
	DefaultFusekiTimeout   = 10 * time.Second
	DefaultGraph           = "urn:bussola:search"
	DefaultHTTPPort        = "8082"

	// Defaults do job agendado de reconciliação embutido no graph-writer.
	// Desabilitado por padrão para preservar o comportamento atual; quando
	// habilitado, o scheduler roda junto do Worker na mesma instância única.
	DefaultReconcileEnabled  = false
	DefaultReconcileInterval = 24 * time.Hour
	DefaultReconcileRepair   = true
	DefaultReconcileTimeout  = 10 * time.Minute

	graphIRIPrefix = "urn:bussola:"
)

// Config reúne os parâmetros do graph-writer. DatabaseURL tem prioridade; se
// vazio, o serviço monta a URL a partir das variáveis DATABASE_DEFAULT_*,
// reutilizando o mesmo padrão do cmd/api.
type Config struct {
	DatabaseURL string

	FusekiUpdateURL string
	FusekiUsername  string
	FusekiPassword  string
	FusekiTimeout   time.Duration
	Graph           string

	PollInterval time.Duration
	BatchSize    int
	Lease        time.Duration
	MaxAttempts  int

	HTTPPort string

	// Agendamento embutido da reconciliação (gocron, instância única).
	// Quando Enabled é falso, o graph-writer roda só o Worker contínuo.
	ReconcileEnabled  bool
	ReconcileInterval time.Duration
	ReconcileRepair   bool
	ReconcileGraph    string
	ReconcileTimeout  time.Duration
}

// DefaultConfig devolve os valores usados quando a variável não existe.
func DefaultConfig() Config {
	return Config{
		FusekiUpdateURL:    DefaultFusekiUpdateURL,
		FusekiUsername:     DefaultFusekiUsername,
		FusekiTimeout:      DefaultFusekiTimeout,
		Graph:              DefaultGraph,
		PollInterval:       DefaultPollInterval,
		BatchSize:          DefaultBatchSize,
		Lease:              DefaultLease,
		MaxAttempts:        DefaultMaxAttempts,
		HTTPPort:           DefaultHTTPPort,
		ReconcileEnabled:   DefaultReconcileEnabled,
		ReconcileInterval:  DefaultReconcileInterval,
		ReconcileRepair:    DefaultReconcileRepair,
		ReconcileTimeout:   DefaultReconcileTimeout,
		ReconcileGraph:     "",
	}
}

// ConfigFromEnv lê e valida a configuração do processo.
func ConfigFromEnv() (Config, error) {
	cfg := DefaultConfig()

	cfg.DatabaseURL = databaseURL()
	cfg.FusekiUpdateURL = env("FUSEKI_UPDATE_URL", cfg.FusekiUpdateURL)
	cfg.FusekiUsername = env("FUSEKI_USERNAME", cfg.FusekiUsername)
	cfg.FusekiPassword = strings.TrimSpace(os.Getenv("FUSEKI_SERVICE_PASSWORD"))
	cfg.Graph = env("SEARCH_GRAPH", cfg.Graph)
	cfg.HTTPPort = env("GRAPH_WRITER_HTTP_PORT", cfg.HTTPPort)

	var err error
	if cfg.FusekiTimeout, err = envDuration("FUSEKI_UPDATE_TIMEOUT", cfg.FusekiTimeout); err != nil {
		return Config{}, err
	}
	if cfg.PollInterval, err = envDuration("GRAPH_EVENTS_POLL_INTERVAL", cfg.PollInterval); err != nil {
		return Config{}, err
	}
	if cfg.Lease, err = envDuration("GRAPH_EVENTS_LEASE", cfg.Lease); err != nil {
		return Config{}, err
	}
	if cfg.BatchSize, err = envInt("GRAPH_EVENTS_BATCH_SIZE", cfg.BatchSize); err != nil {
		return Config{}, err
	}
	if cfg.MaxAttempts, err = envInt("GRAPH_EVENTS_MAX_ATTEMPTS", cfg.MaxAttempts); err != nil {
		return Config{}, err
	}
	if cfg.ReconcileEnabled, err = envBool("RECONCILE_ENABLED", cfg.ReconcileEnabled); err != nil {
		return Config{}, err
	}
	if cfg.ReconcileInterval, err = envDuration("RECONCILE_INTERVAL", cfg.ReconcileInterval); err != nil {
		return Config{}, err
	}
	if cfg.ReconcileRepair, err = envBool("RECONCILE_REPAIR", cfg.ReconcileRepair); err != nil {
		return Config{}, err
	}
	if cfg.ReconcileTimeout, err = envDuration("RECONCILE_TIMEOUT", cfg.ReconcileTimeout); err != nil {
		return Config{}, err
	}
	cfg.ReconcileGraph = env("RECONCILE_GRAPH", cfg.ReconcileGraph)

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate confere a configuração estrutural. Nem o Postgres nem o Fuseki são
// contactados aqui: indisponibilidade de infraestrutura não impede a
// construção da configuração.
func (c Config) Validate() error {
	if err := validateDatabaseURL(c.DatabaseURL); err != nil {
		return fmt.Errorf("DATABASE_URL inválida: %w", err)
	}
	if err := validateHTTPURL(c.FusekiUpdateURL); err != nil {
		return fmt.Errorf("FUSEKI_UPDATE_URL inválida: %w", err)
	}
	if c.FusekiTimeout <= 0 {
		return errors.New("FUSEKI_UPDATE_TIMEOUT deve ser maior que zero")
	}
	if c.FusekiUsername != "" && c.FusekiPassword == "" {
		return errors.New("FUSEKI_SERVICE_PASSWORD é obrigatória quando FUSEKI_USERNAME está definido")
	}
	if err := validateGraphIRI(c.Graph); err != nil {
		return fmt.Errorf("SEARCH_GRAPH inválido: %w", err)
	}
	if c.PollInterval <= 0 {
		return errors.New("GRAPH_EVENTS_POLL_INTERVAL deve ser maior que zero")
	}
	if c.Lease <= 0 {
		return errors.New("GRAPH_EVENTS_LEASE deve ser maior que zero")
	}
	if c.BatchSize < 1 {
		return errors.New("GRAPH_EVENTS_BATCH_SIZE deve ser maior ou igual a 1")
	}
	if c.MaxAttempts < 1 {
		return errors.New("GRAPH_EVENTS_MAX_ATTEMPTS deve ser maior ou igual a 1")
	}
	port, err := strconv.Atoi(c.HTTPPort)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("GRAPH_WRITER_HTTP_PORT inválida: %q", c.HTTPPort)
	}
	if c.ReconcileEnabled {
		if c.ReconcileInterval <= 0 {
			return errors.New("RECONCILE_INTERVAL deve ser maior que zero")
		}
		if c.ReconcileTimeout <= 0 {
			return errors.New("RECONCILE_TIMEOUT deve ser maior que zero")
		}
		if strings.TrimSpace(c.ReconcileGraph) != "" {
			if err := validateGraphIRI(c.ReconcileGraph); err != nil {
				return fmt.Errorf("RECONCILE_GRAPH inválido: %w", err)
			}
		}
	}
	return nil
}

// WorkerConfig isola os parâmetros usados pelo loop de polling.
func (c Config) WorkerConfig() WorkerConfig {
	return WorkerConfig{
		PollInterval: c.PollInterval,
		BatchSize:    c.BatchSize,
		Lease:        c.Lease,
		MaxAttempts:  c.MaxAttempts,
		Graph:        c.Graph,
	}
}

// ReconcileGraphResolved devolve o grafo alvo da reconciliação: RECONCILE_GRAPH
// quando definido, ou o SEARCH_GRAPH consumido pelo GET /search.
func (c Config) ReconcileGraphResolved() string {
	if strings.TrimSpace(c.ReconcileGraph) != "" {
		return c.ReconcileGraph
	}
	return c.Graph
}

// databaseURL devolve DATABASE_URL ou monta a URL com as variáveis
// DATABASE_DEFAULT_*, seguindo cmd/api.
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
	if strings.TrimSpace(raw) == "" {
		return errors.New("é obrigatória")
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if parsed.Scheme != "postgres" && parsed.Scheme != "postgresql" {
		return errors.New("deve usar postgres ou postgresql")
	}
	if parsed.Host == "" {
		return errors.New("deve conter host")
	}
	return nil
}

func validateHTTPURL(raw string) error {
	if strings.TrimSpace(raw) == "" {
		return errors.New("é obrigatória")
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return errors.New("deve usar http ou https")
	}
	if parsed.Host == "" {
		return errors.New("deve conter host")
	}
	return nil
}

func validateGraphIRI(value string) error {
	if !strings.HasPrefix(value, graphIRIPrefix) || len(value) == len(graphIRIPrefix) {
		return fmt.Errorf("deve ser um IRI iniciado por %q", graphIRIPrefix)
	}
	for _, r := range value {
		if r == '<' || r == '>' || unicode.IsSpace(r) || unicode.IsControl(r) {
			return errors.New("não pode conter espaços, caracteres de controle ou '<'/'>'")
		}
	}
	return nil
}

func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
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

func envBool(key string, fallback bool) (bool, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("%s inválido: %w", key, err)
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
	if value <= 0 {
		return 0, fmt.Errorf("%s deve ser maior que zero", key)
	}
	return value, nil
}
