package main

import (
	"testing"
	"time"
)

var apiEnvKeys = []string{
	"HTTP_SCHEMA", "HTTP_DOMAIN", "HTTP_PORT", "HTTP_PREFIX", "HTTP_CORS_ALLOWED_ORIGINS",
	"DATABASE_DEFAULT_HOST", "DATABASE_DEFAULT_PORT", "DATABASE_DEFAULT_DATABASE",
	"DATABASE_DEFAULT_USERNAME", "DATABASE_DEFAULT_PASSWORD",
	"AUTH_PROVIDER_GOOGLE_CLIENT_ID", "AUTH_PROVIDER_GOOGLE_CLIENT_SECRET",
	"AUTH_POST_LOGIN_URL", "AUTH_POST_ERROR_URL",
	"AUTH_SESSION_TTL", "AUTH_SESSION_IDLE_TIMEOUT", "AUTH_SESSION_COOKIE_NAME",
	"AUTH_SESSION_COOKIE_SECURE", "AUTH_PASSWORD_ENABLED",
	"AUTH_PASSWORD_ARGON2_MEMORY", "AUTH_PASSWORD_ARGON2_TIME",
	"AUTH_PASSWORD_ARGON2_THREADS", "AUTH_ADMIN_EMAILS",
	"DEFAULT_USERS_CREATION_ENABLED",
	"REGISTRY_KNOWLEDGE_AREA_ENABLED", "REGISTRY_KNOWLEDGE_AREA_QUEUE",
	"REGISTRY_API_URL",
}

func clearAPIEnv(t *testing.T) {
	t.Helper()
	for _, key := range apiEnvKeys {
		t.Setenv(key, "")
	}
}

func validAPIEnv(t *testing.T) {
	t.Helper()
	clearAPIEnv(t)
	t.Setenv("AUTH_PROVIDER_GOOGLE_CLIENT_ID", "test-client-id")
	t.Setenv("AUTH_PROVIDER_GOOGLE_CLIENT_SECRET", "test-secret")
}

func TestConfigFromEnvDefaults(t *testing.T) {
	validAPIEnv(t)

	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv() erro = %v", err)
	}
	if got := cfg.BaseURL(); got != "http://localhost:8080" {
		t.Fatalf("BaseURL() = %q, esperado %q", got, "http://localhost:8080")
	}
	if got := cfg.ResolvedDatabaseURL(); got != "postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" {
		t.Fatalf("ResolvedDatabaseURL() = %q", got)
	}
	if cfg.SessionTTL != 8*time.Hour {
		t.Fatalf("SessionTTL = %s, esperado 8h", cfg.SessionTTL)
	}
	if cfg.SessionIdleTimeout != 8*time.Hour {
		t.Fatalf("SessionIdleTimeout = %s, esperado herdar 8h", cfg.SessionIdleTimeout)
	}
	if cfg.SessionCookieName != "bussola_session" || cfg.SessionCookieSecure {
		t.Fatalf("cookie = %q/%v", cfg.SessionCookieName, cfg.SessionCookieSecure)
	}
	if !cfg.PasswordEnabled {
		t.Fatal("PasswordEnabled = false, esperado true")
	}
	if cfg.DefaultUsersCreationEnabled {
		t.Fatal("DefaultUsersCreationEnabled = true, esperado false por padrão")
	}
	if cfg.Argon2Memory != 65536 || cfg.Argon2Time != 3 || cfg.Argon2Threads != 4 {
		t.Fatalf("argon2 = %d/%d/%d", cfg.Argon2Memory, cfg.Argon2Time, cfg.Argon2Threads)
	}
	if !cfg.RegistryKnowledgeAreaEnabled || cfg.RegistryKnowledgeAreaQueue != "bussola.registry.lattes.knowledge_area" {
		t.Fatalf("registry = %v/%q", cfg.RegistryKnowledgeAreaEnabled, cfg.RegistryKnowledgeAreaQueue)
	}
	if len(cfg.CORSAllowedOrigins) != 1 || cfg.CORSAllowedOrigins[0] != "http://localhost:5173" {
		t.Fatalf("CORS = %v, esperado [http://localhost:5173]", cfg.CORSAllowedOrigins)
	}
	if cfg.PostLoginURL != "/" || cfg.PostErrorURL != "/login" {
		t.Fatalf("post login/erro = %q/%q, esperado \"/\"\n\"/login\"", cfg.PostLoginURL, cfg.PostErrorURL)
	}
}

func TestConfigFromEnvOverrides(t *testing.T) {
	validAPIEnv(t)
	t.Setenv("HTTP_SCHEMA", "https")
	t.Setenv("HTTP_DOMAIN", "api.example.com")
	t.Setenv("HTTP_PORT", "443")
	t.Setenv("HTTP_PREFIX", "/api/v1")
	t.Setenv("DATABASE_DEFAULT_HOST", "db.example")
	t.Setenv("DATABASE_DEFAULT_PORT", "6543")
	t.Setenv("DATABASE_DEFAULT_DATABASE", "bussola")
	t.Setenv("DATABASE_DEFAULT_USERNAME", "user")
	t.Setenv("DATABASE_DEFAULT_PASSWORD", "p@ss word")
	t.Setenv("AUTH_SESSION_TTL", "90m")
	t.Setenv("AUTH_PASSWORD_ARGON2_MEMORY", "131072")
	t.Setenv("DEFAULT_USERS_CREATION_ENABLED", "true")

	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv() erro = %v", err)
	}
	if got := cfg.BaseURL(); got != "https://api.example.com:443/api/v1" {
		t.Fatalf("BaseURL() = %q", got)
	}
	if got := cfg.ResolvedDatabaseURL(); got != "postgres://user:p%40ss%20word@db.example:6543/bussola?sslmode=disable" {
		t.Fatalf("ResolvedDatabaseURL() = %q", got)
	}
	if cfg.SessionTTL != 90*time.Minute {
		t.Fatalf("SessionTTL = %s, esperado 90m", cfg.SessionTTL)
	}
	// Idle herda o TTL quando ausente.
	if cfg.SessionIdleTimeout != 90*time.Minute {
		t.Fatalf("SessionIdleTimeout = %s, esperado 90m", cfg.SessionIdleTimeout)
	}
	if cfg.Argon2Memory != 131072 {
		t.Fatalf("Argon2Memory = %d", cfg.Argon2Memory)
	}
	if !cfg.DefaultUsersCreationEnabled {
		t.Fatal("DefaultUsersCreationEnabled = false, esperado true")
	}
}

func TestConfigFromEnvPostLoginOverrides(t *testing.T) {
	validAPIEnv(t)
	t.Setenv("AUTH_POST_LOGIN_URL", "http://localhost:5173/")
	t.Setenv("AUTH_POST_ERROR_URL", "http://localhost:5173/login")

	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv() erro = %v", err)
	}
	if cfg.PostLoginURL != "http://localhost:5173/" || cfg.PostErrorURL != "http://localhost:5173/login" {
		t.Fatalf("post login/erro = %q/%q", cfg.PostLoginURL, cfg.PostErrorURL)
	}
}

func TestConfigFromEnvIdleTimeoutIndependent(t *testing.T) {
	validAPIEnv(t)
	t.Setenv("AUTH_SESSION_TTL", "2h")
	t.Setenv("AUTH_SESSION_IDLE_TIMEOUT", "30m")

	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv() erro = %v", err)
	}
	if cfg.SessionTTL != 2*time.Hour || cfg.SessionIdleTimeout != 30*time.Minute {
		t.Fatalf("sessão = %s/%s", cfg.SessionTTL, cfg.SessionIdleTimeout)
	}
}

func TestConfigFromEnvRejectsInvalidValues(t *testing.T) {
	tests := []struct {
		name  string
		key   string
		value string
	}{
		{"schema", "HTTP_SCHEMA", "ftp"},
		{"prefixo", "HTTP_PREFIX", "api/v1"},
		{"porta", "HTTP_PORT", "99999"},
		{"ttl zero", "AUTH_SESSION_TTL", "0s"},
		{"ttl texto", "AUTH_SESSION_TTL", "not-a-duration"},
		{"argon memória zero", "AUTH_PASSWORD_ARGON2_MEMORY", "0"},
		{"argon memória texto", "AUTH_PASSWORD_ARGON2_MEMORY", "abc"},
		{"argon threads overflow", "AUTH_PASSWORD_ARGON2_THREADS", "256"},
		{"post login relativo sem barra", "AUTH_POST_LOGIN_URL", "app"},
		{"post login esquema inválido", "AUTH_POST_LOGIN_URL", "ftp://example.com/"},
		{"post erro relativo sem barra", "AUTH_POST_ERROR_URL", "login"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			validAPIEnv(t)
			t.Setenv(test.key, test.value)
			if _, err := ConfigFromEnv(); err == nil {
				t.Fatalf("ConfigFromEnv() com %s=%q sem erro, esperado falha", test.key, test.value)
			}
		})
	}
}

func TestConfigFromEnvRequiresGoogleCredentials(t *testing.T) {
	clearAPIEnv(t)
	if _, err := ConfigFromEnv(); err == nil {
		t.Fatal("ConfigFromEnv() sem credenciais sem erro, esperado falha")
	}
}

func TestPasswordHasher(t *testing.T) {
	validAPIEnv(t)

	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv() erro = %v", err)
	}
	hasher, err := cfg.PasswordHasher()
	if err != nil {
		t.Fatalf("PasswordHasher() erro = %v", err)
	}
	const password = "senha-segura-123"
	encoded, err := hasher.Hash(password)
	if err != nil {
		t.Fatalf("Hash() erro = %v", err)
	}
	if err := hasher.Verify(encoded, password); err != nil {
		t.Fatalf("Verify() erro = %v", err)
	}
}
