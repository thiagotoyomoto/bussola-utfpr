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
	HTTPSchema         string   `env:"HTTP_SCHEMA"`
	HTTPDomain         string   `env:"HTTP_DOMAIN"`
	HTTPPort           string   `env:"HTTP_PORT"`
	HTTPPrefix         string   `env:"HTTP_PREFIX"`
	CORSAllowedOrigins []string `env:"HTTP_CORS_ALLOWED_ORIGINS"`

	DBHost     string `env:"DATABASE_DEFAULT_HOST"`
	DBPort     string `env:"DATABASE_DEFAULT_PORT"`
	DBDatabase string `env:"DATABASE_DEFAULT_DATABASE"`
	DBUsername string `env:"DATABASE_DEFAULT_USERNAME"`
	DBPassword string `env:"DATABASE_DEFAULT_PASSWORD"`

	GoogleClientID     string `env:"AUTH_PROVIDER_GOOGLE_CLIENT_ID"`
	GoogleClientSecret string `env:"AUTH_PROVIDER_GOOGLE_CLIENT_SECRET"`

	// Para onde o callback OIDC manda o navegador após o login Google.
	// Em prod mesma-origem (Traefik) o default "/" e "/login" resolve para o
	// front. Em dev cross-origin (Vite :5173 x API :8080) aponte para o front,
	// ex.: AUTH_POST_LOGIN_URL=http://localhost:5173/
	//       AUTH_POST_ERROR_URL=http://localhost:5173/login
	// Aceita caminho relativo ("/...") ou URL absoluta http(s).
	PostLoginURL string `env:"AUTH_POST_LOGIN_URL"`
	PostErrorURL string `env:"AUTH_POST_ERROR_URL"`

	SessionTTL          time.Duration `env:"AUTH_SESSION_TTL"`
	SessionIdleTimeout  time.Duration `env:"AUTH_SESSION_IDLE_TIMEOUT"`
	SessionCookieName   string        `env:"AUTH_SESSION_COOKIE_NAME"`
	SessionCookieSecure bool          `env:"AUTH_SESSION_COOKIE_SECURE"`

	PasswordEnabled bool `env:"AUTH_PASSWORD_ENABLED"`
	Argon2Memory    int  `env:"AUTH_PASSWORD_ARGON2_MEMORY"`
	Argon2Time      int  `env:"AUTH_PASSWORD_ARGON2_TIME"`
	Argon2Threads   int  `env:"AUTH_PASSWORD_ARGON2_THREADS"`

	AdminEmails string `env:"AUTH_ADMIN_EMAILS"`

	DefaultUsersCreationEnabled bool `env:"DEFAULT_USERS_CREATION_ENABLED"`

	RegistryKnowledgeAreaEnabled bool   `env:"REGISTRY_KNOWLEDGE_AREA_ENABLED"`
	RegistryKnowledgeAreaQueue   string `env:"REGISTRY_KNOWLEDGE_AREA_QUEUE"`
	// URL interna da API do registry para o contrato ProfessorLookup do auth.
	// Vazio usa http://127.0.0.1:<HTTPPort>.
	RegistryAPIURL string `env:"REGISTRY_API_URL"`
}

// DefaultAPIConfig retorna os defaults históricos do binário da API.
func DefaultAPIConfig() APIConfig {
	return APIConfig{
		HTTPSchema:         "http",
		HTTPDomain:         "localhost",
		HTTPPort:           "8080",
		HTTPPrefix:         "",
		CORSAllowedOrigins: []string{"http://localhost:5173"},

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

		PostLoginURL: "/",
		PostErrorURL: "/login",
	}
}

var apiEnvSchema = z.Struct(z.Shape{
	"HTTPSchema":         z.String().Trim().OneOf([]string{"http", "https"}, z.Message("HTTP_SCHEMA deve ser http ou https")),
	"HTTPDomain":         z.String().Trim().Min(1, z.Message("HTTP_DOMAIN é obrigatório")),
	"HTTPPort":           z.String().Trim().TestFunc(isPort, z.Message("HTTP_PORT deve ser uma porta TCP 1-65535")),
	"HTTPPrefix":         z.String().Trim().TestFunc(isHTTPPrefix, z.Message("HTTP_PREFIX deve começar com '/'")),
	"CORSAllowedOrigins": z.Slice(z.String().Trim().Min(1).TestFunc(isHTTPOrigin, z.Message("HTTP_CORS_ALLOWED_ORIGINS deve conter origens http/https válidas")), z.WithCoercer(csvCoercer)).Min(1, z.Message("HTTP_CORS_ALLOWED_ORIGINS deve ter ao menos uma origem")),

	"DBHost":     z.String().Trim().Min(1, z.Message("DATABASE_DEFAULT_HOST é obrigatório")),
	"DBPort":     z.String().Trim().TestFunc(isPort, z.Message("DATABASE_DEFAULT_PORT deve ser uma porta TCP 1-65535")),
	"DBDatabase": z.String().Trim().Min(1, z.Message("DATABASE_DEFAULT_DATABASE é obrigatório")),
	"DBUsername": z.String().Trim().Min(1, z.Message("DATABASE_DEFAULT_USERNAME é obrigatório")),
	"DBPassword": z.String().Trim(),

	"GoogleClientID":     z.String().Trim().Required(z.Message("AUTH_PROVIDER_GOOGLE_CLIENT_ID é obrigatório")).Min(1),
	"GoogleClientSecret": z.String().Trim().Required(z.Message("AUTH_PROVIDER_GOOGLE_CLIENT_SECRET é obrigatório")).Min(1),

	"PostLoginURL": z.String().Trim().TestFunc(isRedirectTarget, z.Message("AUTH_POST_LOGIN_URL deve ser um caminho '/...' ou URL http(s) absoluta")),
	"PostErrorURL": z.String().Trim().TestFunc(isRedirectTarget, z.Message("AUTH_POST_ERROR_URL deve ser um caminho '/...' ou URL http(s) absoluta")),

	"SessionTTL":          durationSchema("AUTH_SESSION_TTL deve ser maior que zero"),
	"SessionIdleTimeout":  durationSchema("AUTH_SESSION_IDLE_TIMEOUT deve ser maior que zero"),
	"SessionCookieName":   z.String().Trim().Min(1, z.Message("AUTH_SESSION_COOKIE_NAME é obrigatório")),
	"SessionCookieSecure": z.Bool(),

	"PasswordEnabled": z.Bool(),
	"Argon2Memory":    z.Int().GTE(1).LTE(2 * 1024 * 1024),
	"Argon2Time":      z.Int().GTE(1).LTE(64),
	"Argon2Threads":   z.Int().GTE(1).LTE(64),

	"AdminEmails": z.String().Trim(),

	"DefaultUsersCreationEnabled": z.Bool(),

	"RegistryKnowledgeAreaEnabled": z.Bool(),
	"RegistryKnowledgeAreaQueue":   z.String().Trim().Min(1, z.Message("REGISTRY_KNOWLEDGE_AREA_QUEUE é obrigatória")),
	"RegistryAPIURL":               z.String().Trim(),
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
	if !isRedirectTargetValue(c.PostLoginURL) {
		return errors.New("AUTH_POST_LOGIN_URL deve ser um caminho '/...' ou URL http(s) absoluta")
	}
	if !isRedirectTargetValue(c.PostErrorURL) {
		return errors.New("AUTH_POST_ERROR_URL deve ser um caminho '/...' ou URL http(s) absoluta")
	}
	if port, err := strconv.Atoi(strings.TrimSpace(c.HTTPPort)); err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("HTTP_PORT inválida: %q", c.HTTPPort)
	}
	if len(c.CORSAllowedOrigins) == 0 {
		return errors.New("HTTP_CORS_ALLOWED_ORIGINS deve ter ao menos uma origem")
	}
	for _, origin := range c.CORSAllowedOrigins {
		if err := validateOrigin(origin); err != nil {
			return fmt.Errorf("HTTP_CORS_ALLOWED_ORIGINS inválida %q: %w", origin, err)
		}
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

// isRedirectTarget aceita vazio (mantém o default), caminho relativo "/..."
// ou URL absoluta http(s) — destinos do redirect pós-login/erro do Google.
func isRedirectTarget(val *string, _ z.Ctx) bool {
	return isRedirectTargetValue(strings.TrimSpace(*val))
}

func isRedirectTargetValue(raw string) bool {
	if raw == "" || strings.HasPrefix(raw, "/") {
		return true
	}
	return validateOrigin(raw) == nil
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

func validateOrigin(raw string) error {
	parsed, err := url.Parse(strings.TrimSpace(raw))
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

func isHTTPOrigin(val *string, _ z.Ctx) bool {
	return validateOrigin(strings.TrimSpace(*val)) == nil
}
