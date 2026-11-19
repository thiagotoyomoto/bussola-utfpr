package main

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	z "github.com/Oudwins/zog"
	"github.com/Oudwins/zog/zenv"

	"br.edu.utfpr.bussola/api/internal/auth/hash"
)

// APIConfig reúne as variáveis de ambiente lidas pelo binário da API.
// As configs dos módulos (search, lattes, graphwriter) ficam em cada pacote;
// aqui ficam HTTP, banco, auth e o consumer do registry.
type APIConfig struct {
	HTTPSchema string `env:"HTTP_SCHEMA"`
	HTTPDomain string `env:"HTTP_DOMAIN"`
	HTTPPort   string `env:"HTTP_PORT"`
	HTTPPrefix string `env:"HTTP_PREFIX"`

	DBHost     string `env:"DATABASE_DEFAULT_HOST"`
	DBPort     string `env:"DATABASE_DEFAULT_PORT"`
	DBDatabase string `env:"DATABASE_DEFAULT_DATABASE"`
	DBUsername string `env:"DATABASE_DEFAULT_USERNAME"`
	DBPassword string `env:"DATABASE_DEFAULT_PASSWORD"`

	GoogleClientID     string `env:"AUTH_PROVIDER_GOOGLE_CLIENT_ID"`
	GoogleClientSecret string `env:"AUTH_PROVIDER_GOOGLE_CLIENT_SECRET"`

	SessionTTL          time.Duration `env:"AUTH_SESSION_TTL"`
	SessionIdleTimeout  time.Duration `env:"AUTH_SESSION_IDLE_TIMEOUT"`
	SessionCookieName   string        `env:"AUTH_SESSION_COOKIE_NAME"`
	SessionCookieSecure bool          `env:"AUTH_SESSION_COOKIE_SECURE"`

	PasswordEnabled bool `env:"AUTH_PASSWORD_ENABLED"`
	Argon2Memory    int  `env:"AUTH_PASSWORD_ARGON2_MEMORY"`
	Argon2Time      int  `env:"AUTH_PASSWORD_ARGON2_TIME"`
	Argon2Threads   int  `env:"AUTH_PASSWORD_ARGON2_THREADS"`

	AdminEmails string `env:"AUTH_ADMIN_EMAILS"`

	RegistryKnowledgeAreaEnabled bool   `env:"REGISTRY_KNOWLEDGE_AREA_ENABLED"`
	RegistryKnowledgeAreaQueue   string `env:"REGISTRY_KNOWLEDGE_AREA_QUEUE"`
}

// DefaultAPIConfig retorna os defaults históricos do binário da API.
func DefaultAPIConfig() APIConfig {
	return APIConfig{
		HTTPSchema: "http",
		HTTPDomain: "localhost",
		HTTPPort:   "8080",
		HTTPPrefix: "",

		DBHost:     "localhost",
		DBPort:     "5432",
		DBDatabase: "postgres",
		DBUsername: "postgres",
		DBPassword: "postgres",

		SessionTTL:          8 * time.Hour,
		SessionIdleTimeout:  8 * time.Hour,
		SessionCookieName:   "bussola_session",
		SessionCookieSecure: false,

		PasswordEnabled: true,
		Argon2Memory:    int(hash.DefaultMemoryKiB),
		Argon2Time:      int(hash.DefaultIterations),
		Argon2Threads:   int(hash.DefaultParallelism),

		RegistryKnowledgeAreaEnabled: true,
		RegistryKnowledgeAreaQueue:   "bussola.registry.lattes.knowledge_area",
	}
}

var apiEnvSchema = z.Struct(z.Shape{
	"HTTPSchema": z.String().Trim().OneOf([]string{"http", "https"}, z.Message("HTTP_SCHEMA deve ser http ou https")),
	"HTTPDomain": z.String().Trim().Min(1, z.Message("HTTP_DOMAIN é obrigatório")),
	"HTTPPort":   z.String().Trim().TestFunc(isPort, z.Message("HTTP_PORT deve ser uma porta TCP 1-65535")),
	"HTTPPrefix": z.String().Trim().TestFunc(isHTTPPrefix, z.Message("HTTP_PREFIX deve começar com '/'")),

	"DBHost":     z.String().Trim().Min(1, z.Message("DATABASE_DEFAULT_HOST é obrigatório")),
	"DBPort":     z.String().Trim().TestFunc(isPort, z.Message("DATABASE_DEFAULT_PORT deve ser uma porta TCP 1-65535")),
	"DBDatabase": z.String().Trim().Min(1, z.Message("DATABASE_DEFAULT_DATABASE é obrigatório")),
	"DBUsername": z.String().Trim().Min(1, z.Message("DATABASE_DEFAULT_USERNAME é obrigatório")),
	"DBPassword": z.String().Trim(),

	"GoogleClientID":     z.String().Trim().Required(z.Message("AUTH_PROVIDER_GOOGLE_CLIENT_ID é obrigatório")).Min(1),
	"GoogleClientSecret": z.String().Trim().Required(z.Message("AUTH_PROVIDER_GOOGLE_CLIENT_SECRET é obrigatório")).Min(1),

	"SessionTTL":          durationSchema("AUTH_SESSION_TTL deve ser maior que zero"),
	"SessionIdleTimeout":  durationSchema("AUTH_SESSION_IDLE_TIMEOUT deve ser maior que zero"),
	"SessionCookieName":   z.String().Trim().Min(1, z.Message("AUTH_SESSION_COOKIE_NAME é obrigatório")),
	"SessionCookieSecure": z.Bool(),

	"PasswordEnabled": z.Bool(),
	"Argon2Memory":    z.Int().GTE(1).LTE(2 * 1024 * 1024),
	"Argon2Time":      z.Int().GTE(1).LTE(64),
	"Argon2Threads":   z.Int().GTE(1).LTE(64),

	"AdminEmails": z.String().Trim(),

	"RegistryKnowledgeAreaEnabled": z.Bool(),
	"RegistryKnowledgeAreaQueue":   z.String().Trim().Min(1, z.Message("REGISTRY_KNOWLEDGE_AREA_QUEUE é obrigatória")),
})

// ConfigFromEnv carrega a configuração do binário da API a partir do ambiente.
func ConfigFromEnv() (APIConfig, error) {
	cfg := DefaultAPIConfig()

	if errs := apiEnvSchema.Parse(zenv.NewDataProvider(), &cfg); len(errs) > 0 {
		return APIConfig{}, issuesError(errs)
	}
	// AUTH_SESSION_IDLE_TIMEOUT herda o TTL quando ausente.
	if strings.TrimSpace(os.Getenv("AUTH_SESSION_IDLE_TIMEOUT")) == "" {
		cfg.SessionIdleTimeout = cfg.SessionTTL
	}
	if err := cfg.Validate(); err != nil {
		return APIConfig{}, err
	}
	return cfg, nil
}

// Validate verifica as regras que dependem de valores já convertidos.
func (c APIConfig) Validate() error {
	if strings.TrimSpace(c.GoogleClientID) == "" || strings.TrimSpace(c.GoogleClientSecret) == "" {
		return errors.New("AUTH_PROVIDER_GOOGLE_CLIENT_ID e AUTH_PROVIDER_GOOGLE_CLIENT_SECRET são obrigatórios")
	}
	if c.HTTPSchema != "http" && c.HTTPSchema != "https" {
		return errors.New("HTTP_SCHEMA deve ser http ou https")
	}
	if c.HTTPPrefix != "" && !strings.HasPrefix(c.HTTPPrefix, "/") {
		return errors.New("HTTP_PREFIX deve começar com '/'")
	}
	if port, err := strconv.Atoi(strings.TrimSpace(c.HTTPPort)); err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("HTTP_PORT inválida: %q", c.HTTPPort)
	}
	if _, err := hash.NewArgon2id(hash.Config{
		Memory:      uint32(c.Argon2Memory),
		Iterations:  uint32(c.Argon2Time),
		Parallelism: uint8(c.Argon2Threads),
	}); err != nil {
		return err
	}
	return nil
}

// BaseURL monta schema://domain:port+prefix a partir das partes HTTP.
func (c APIConfig) BaseURL() string {
	return strings.ToLower(strings.TrimSpace(c.HTTPSchema)) + "://" +
		strings.TrimSpace(c.HTTPDomain) + ":" + strings.TrimSpace(c.HTTPPort) +
		c.HTTPPrefix
}

// ResolvedDatabaseURL monta a URL a partir das partes DATABASE_DEFAULT_*.
func (c APIConfig) ResolvedDatabaseURL() string {
	u := &url.URL{
		Scheme: "postgres",
		User: url.UserPassword(
			strings.TrimSpace(c.DBUsername),
			c.DBPassword,
		),
		Host: net.JoinHostPort(
			strings.TrimSpace(c.DBHost),
			strings.TrimSpace(c.DBPort),
		),
		Path: "/" + strings.TrimSpace(c.DBDatabase),
	}
	query := u.Query()
	query.Set("sslmode", "disable")
	u.RawQuery = query.Encode()
	return u.String()
}

// PasswordHasher constrói o hasher Argon2id a partir dos parâmetros de ambiente.
func (c APIConfig) PasswordHasher() (*hash.Argon2id, error) {
	return hash.NewArgon2id(hash.Config{
		Memory:      uint32(c.Argon2Memory),
		Iterations:  uint32(c.Argon2Time),
		Parallelism: uint8(c.Argon2Threads),
	})
}

func issuesError(issues z.ZogIssueList) error {
	parts := make([]string, 0, len(issues))
	for _, issue := range issues {
		if issue == nil {
			continue
		}
		parts = append(parts, strings.Join(issue.Path, ".")+": "+issue.Message)
	}
	return errors.New("api: variáveis de ambiente inválidas: " + strings.Join(parts, "; "))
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

func isPort(val *string, _ z.Ctx) bool {
	port, err := strconv.Atoi(strings.TrimSpace(*val))
	return err == nil && port >= 1 && port <= 65535
}

func isHTTPPrefix(val *string, _ z.Ctx) bool {
	prefix := strings.TrimSpace(*val)
	return prefix == "" || strings.HasPrefix(prefix, "/")
}
