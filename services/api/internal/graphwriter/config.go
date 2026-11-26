package graphwriter

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	z "github.com/Oudwins/zog"
	"github.com/Oudwins/zog/zenv"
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
	"bussola.graph-writer.lattes.professor_lattes_curriculum",
	"bussola.graph-writer.lattes.professor_publication",
}

type Config struct {
	DatabaseURL string `env:"DATABASE_URL"`

	FusekiUpdateURL string        `env:"FUSEKI_UPDATE_URL"`
	FusekiUsername  string        `env:"FUSEKI_USERNAME"`
	FusekiPassword  string        `env:"FUSEKI_SERVICE_PASSWORD"`
	FusekiTimeout   time.Duration `env:"FUSEKI_UPDATE_TIMEOUT"`
	Graph           string        `env:"SEARCH_GRAPH"`

	RabbitMQURL string   `env:"RABBITMQ_URL"`
	Queues      []string `env:"GRAPH_WRITER_QUEUES"`
	Prefetch    int      `env:"GRAPH_WRITER_PREFETCH"`
	MaxAttempts int      `env:"GRAPH_WRITER_MAX_ATTEMPTS"`

	HTTPPort string `env:"GRAPH_WRITER_HTTP_PORT"`

	ReconcileEnabled  bool          `env:"RECONCILE_ENABLED"`
	ReconcileInterval time.Duration `env:"RECONCILE_INTERVAL"`
	ReconcileRepair   bool          `env:"RECONCILE_REPAIR"`
	ReconcileGraph    string        `env:"RECONCILE_GRAPH"`
	ReconcileTimeout  time.Duration `env:"RECONCILE_TIMEOUT"`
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

var envSchema = z.Struct(z.Shape{
	"DatabaseURL":       z.String().Trim(),
	"FusekiUpdateURL":   z.String().Trim().Min(1).URL().TestFunc(isHTTPScheme, z.Message("FUSEKI_UPDATE_URL deve usar http ou https")),
	"FusekiUsername":    z.String().Trim(),
	"FusekiPassword":    z.String().Trim(),
	"FusekiTimeout":     durationSchema("FUSEKI_UPDATE_TIMEOUT deve ser maior que zero"),
	"Graph":             z.String().Trim().Min(1).TestFunc(isGraphIRI, z.Message("SEARCH_GRAPH deve ser um IRI iniciado por \"urn:bussola:\"")),
	"RabbitMQURL":       z.String().Trim().Min(1).URL().TestFunc(isAMQPScheme, z.Message("RABBITMQ_URL deve usar amqp ou amqps")),
	"Queues":            z.Slice(z.String().Trim().Min(1), z.WithCoercer(csvCoercer)).Min(1, z.Message("GRAPH_WRITER_QUEUES deve ter ao menos uma fila")),
	"Prefetch":          z.Int().GTE(1, z.Message("GRAPH_WRITER_PREFETCH deve ser maior ou igual a 1")),
	"MaxAttempts":       z.Int().GTE(1, z.Message("GRAPH_WRITER_MAX_ATTEMPTS deve ser maior ou igual a 1")),
	"HTTPPort":          z.String().Trim().TestFunc(isPort, z.Message("GRAPH_WRITER_HTTP_PORT deve ser uma porta TCP 1-65535")),
	"ReconcileEnabled":  z.Bool(),
	"ReconcileInterval": durationSchema("RECONCILE_INTERVAL deve ser maior que zero"),
	"ReconcileRepair":   z.Bool(),
	"ReconcileGraph":    z.String().Trim().TestFunc(isOptionalGraphIRI, z.Message("RECONCILE_GRAPH deve ser um IRI iniciado por \"urn:bussola:\"")),
	"ReconcileTimeout":  durationSchema("RECONCILE_TIMEOUT deve ser maior que zero"),
})

func ConfigFromEnv() (Config, error) {
	cfg := DefaultConfig()

	if errs := envSchema.Parse(zenv.NewDataProvider(), &cfg); len(errs) > 0 {
		return Config{}, issuesError(errs)
	}

	databaseURL, err := resolveDatabaseURL(cfg.DatabaseURL)
	if err != nil {
		return Config{}, err
	}
	cfg.DatabaseURL = databaseURL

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

func resolveDatabaseURL(explicit string) (string, error) {
	if value := strings.TrimSpace(explicit); value != "" {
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

func issuesError(issues z.ZogIssueList) error {
	parts := make([]string, 0, len(issues))
	for _, issue := range issues {
		if issue == nil {
			continue
		}
		parts = append(parts, strings.Join(issue.Path, ".")+": "+issue.Message)
	}
	return errors.New("graphwriter: variáveis de ambiente inválidas: " + strings.Join(parts, "; "))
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

func csvCoercer(data any) (any, error) {
	raw, ok := data.(string)
	if !ok {
		return nil, fmt.Errorf("lista esperava string separada por vírgula, recebeu %T", data)
	}
	parts := strings.Split(raw, ",")
	out := make([]any, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("lista não pode ser vazia")
	}
	return out, nil
}

func isPort(val *string, _ z.Ctx) bool {
	port, err := strconv.Atoi(strings.TrimSpace(*val))
	return err == nil && port >= 1 && port <= 65535
}

func isHTTPScheme(val *string, _ z.Ctx) bool {
	parsed, err := url.Parse(strings.TrimSpace(*val))
	if err != nil {
		return false
	}
	return (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
}

func isAMQPScheme(val *string, _ z.Ctx) bool {
	parsed, err := url.Parse(strings.TrimSpace(*val))
	if err != nil {
		return false
	}
	return (parsed.Scheme == "amqp" || parsed.Scheme == "amqps") && parsed.Host != ""
}

func isGraphIRI(val *string, _ z.Ctx) bool {
	return validateGraphIRI(strings.TrimSpace(*val)) == nil
}

func isOptionalGraphIRI(val *string, _ z.Ctx) bool {
	raw := strings.TrimSpace(*val)
	return raw == "" || validateGraphIRI(raw) == nil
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
