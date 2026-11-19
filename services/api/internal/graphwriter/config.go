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
	DefaultRabbitMQURL = "amqp://guest:guest@localhost:5672/"

	DefaultPrefetch = 1

	DefaultMaxAttempts = 10

	DefaultFusekiUpdateURL = "http://localhost:3030/bussola/update"
	DefaultFusekiUsername  = "service"
	DefaultFusekiTimeout   = 10 * time.Second
	DefaultGraph           = "urn:bussola:search"
	DefaultHTTPPort        = "8082"

	DefaultReconcileEnabled  = false
	DefaultReconcileInterval = 24 * time.Hour
	DefaultReconcileRepair   = true
	DefaultReconcileTimeout  = 10 * time.Minute

	graphIRIPrefix = "urn:bussola:"
)

var DefaultConsumerQueues = []string{
	"bussola.graph-writer.registry.organization",
	"bussola.graph-writer.registry.organizational_unit",
	"bussola.graph-writer.registry.organizational_unit_type",
	"bussola.graph-writer.registry.academic_term",
	"bussola.graph-writer.registry.professor",
	"bussola.graph-writer.registry.professor_availability",
	"bussola.graph-writer.registry.tcc_theme",
	"bussola.graph-writer.lattes.professor_lattes_identity",
	"bussola.graph-writer.lattes.professor_lattes_curriculum",
}

type Config struct {
	DatabaseURL string

	FusekiUpdateURL string
	FusekiUsername  string
	FusekiPassword  string
	FusekiTimeout   time.Duration
	Graph           string

	RabbitMQURL string
	Queues      []string
	Prefetch    int
	MaxAttempts int

	HTTPPort string

	ReconcileEnabled  bool
	ReconcileInterval time.Duration
	ReconcileRepair   bool
	ReconcileGraph    string
	ReconcileTimeout  time.Duration
}

func DefaultConfig() Config {
	return Config{
		FusekiUpdateURL:   DefaultFusekiUpdateURL,
		FusekiUsername:    DefaultFusekiUsername,
		FusekiTimeout:     DefaultFusekiTimeout,
		Graph:             DefaultGraph,
		RabbitMQURL:       DefaultRabbitMQURL,
		Queues:            append([]string(nil), DefaultConsumerQueues...),
		Prefetch:          DefaultPrefetch,
		MaxAttempts:       DefaultMaxAttempts,
		HTTPPort:          DefaultHTTPPort,
		ReconcileEnabled:  DefaultReconcileEnabled,
		ReconcileInterval: DefaultReconcileInterval,
		ReconcileRepair:   DefaultReconcileRepair,
		ReconcileTimeout:  DefaultReconcileTimeout,
		ReconcileGraph:    "",
	}
}

func ConfigFromEnv() (Config, error) {
	cfg := DefaultConfig()

	cfg.DatabaseURL = databaseURL()
	cfg.FusekiUpdateURL = env("FUSEKI_UPDATE_URL", cfg.FusekiUpdateURL)
	cfg.FusekiUsername = env("FUSEKI_USERNAME", cfg.FusekiUsername)
	cfg.FusekiPassword = strings.TrimSpace(os.Getenv("FUSEKI_SERVICE_PASSWORD"))
	cfg.Graph = env("SEARCH_GRAPH", cfg.Graph)
	cfg.HTTPPort = env("GRAPH_WRITER_HTTP_PORT", cfg.HTTPPort)
	cfg.RabbitMQURL = env("RABBITMQ_URL", cfg.RabbitMQURL)
	cfg.Queues = envStringSlice("GRAPH_WRITER_QUEUES", cfg.Queues)

	var err error
	if cfg.FusekiTimeout, err = envDuration("FUSEKI_UPDATE_TIMEOUT", cfg.FusekiTimeout); err != nil {
		return Config{}, err
	}
	if cfg.Prefetch, err = envInt("GRAPH_WRITER_PREFETCH", cfg.Prefetch); err != nil {
		return Config{}, err
	}
	if cfg.MaxAttempts, err = envInt("GRAPH_WRITER_MAX_ATTEMPTS", cfg.MaxAttempts); err != nil {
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
	if err := validateAMQPURL(c.RabbitMQURL); err != nil {
		return fmt.Errorf("RABBITMQ_URL inválida: %w", err)
	}
	if len(c.Queues) == 0 {
		return errors.New("GRAPH_WRITER_QUEUES deve ter ao menos uma fila")
	}
	if c.Prefetch < 1 {
		return errors.New("GRAPH_WRITER_PREFETCH deve ser maior ou igual a 1")
	}
	if c.MaxAttempts < 1 {
		return errors.New("GRAPH_WRITER_MAX_ATTEMPTS deve ser maior ou igual a 1")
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

func (c Config) ReconcileGraphResolved() string {
	if strings.TrimSpace(c.ReconcileGraph) != "" {
		return c.ReconcileGraph
	}
	return c.Graph
}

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

func envStringSlice(key string, fallback []string) []string {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	values := make([]string, 0)
	for _, part := range strings.Split(raw, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			values = append(values, trimmed)
		}
	}
	if len(values) == 0 {
		return fallback
	}
	return values
}

func validateAMQPURL(raw string) error {
	if strings.TrimSpace(raw) == "" {
		return errors.New("é obrigatória")
	}
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return err
	}
	if parsed.Scheme != "amqp" && parsed.Scheme != "amqps" {
		return errors.New("deve usar amqp ou amqps")
	}
	if parsed.Host == "" {
		return errors.New("deve conter host")
	}
	return nil
}
