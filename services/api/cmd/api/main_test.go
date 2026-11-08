package main

import (
	"testing"
	"time"
)

func TestAppBaseURLUsesHTTPEnvVars(t *testing.T) {
	t.Setenv("HTTP_SCHEMA", "https")
	t.Setenv("HTTP_DOMAIN", "api.example.com")
	t.Setenv("HTTP_PORT", "443")
	t.Setenv("HTTP_PREFIX", "/api/v1")

	got, err := appBaseURL()
	if err != nil {
		t.Fatalf("appBaseURL() error = %v", err)
	}
	want := "https://api.example.com:443/api/v1"
	if got != want {
		t.Fatalf("appBaseURL() = %q, want %q", got, want)
	}
}

func TestAppBaseURLDefaults(t *testing.T) {
	for _, key := range []string{"HTTP_SCHEMA", "HTTP_DOMAIN", "HTTP_PORT", "HTTP_PREFIX"} {
		t.Setenv(key, "")
	}

	got, err := appBaseURL()
	if err != nil {
		t.Fatalf("appBaseURL() error = %v", err)
	}
	want := "http://localhost:8080"
	if got != want {
		t.Fatalf("appBaseURL() = %q, want %q", got, want)
	}
}

func TestAppBaseURLRejectsPrefixWithoutLeadingSlash(t *testing.T) {
	t.Setenv("HTTP_PREFIX", "api/v1")

	if _, err := appBaseURL(); err == nil {
		t.Fatal("appBaseURL() error = nil, want error")
	}
}

func TestAppBaseURLRejectsInvalidSchema(t *testing.T) {
	t.Setenv("HTTP_SCHEMA", "ftp")

	if _, err := appBaseURL(); err == nil {
		t.Fatal("appBaseURL() error = nil, want error")
	}
}

func TestDatabaseURLUsesDBEnvVars(t *testing.T) {
	t.Setenv("DATABASE_DEFAULT_HOST", "db.example")
	t.Setenv("DATABASE_DEFAULT_PORT", "6543")
	t.Setenv("DATABASE_DEFAULT_DATABASE", "bussola")
	t.Setenv("DATABASE_DEFAULT_USERNAME", "user")
	t.Setenv("DATABASE_DEFAULT_PASSWORD", "p@ss word")

	got := databaseURL()
	want := "postgres://user:p%40ss%20word@db.example:6543/bussola?sslmode=disable"
	if got != want {
		t.Fatalf("databaseURL() = %q, want %q", got, want)
	}
}

func TestDatabaseURLDefaults(t *testing.T) {
	for _, key := range []string{
		"DATABASE_DEFAULT_HOST", "DATABASE_DEFAULT_PORT", "DATABASE_DEFAULT_DATABASE",
		"DATABASE_DEFAULT_USERNAME", "DATABASE_DEFAULT_PASSWORD",
	} {
		t.Setenv(key, "")
	}

	got := databaseURL()
	want := "postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable"
	if got != want {
		t.Fatalf("databaseURL() = %q, want %q", got, want)
	}
}

func TestDurationEnv(t *testing.T) {
	t.Setenv("AUTH_SESSION_TTL", "90m")

	got, err := durationEnv("AUTH_SESSION_TTL", time.Hour)
	if err != nil {
		t.Fatalf("durationEnv() error = %v", err)
	}
	if got != 90*time.Minute {
		t.Fatalf("durationEnv() = %s, want 90m", got)
	}
}

func TestDurationEnvFallsBackWhenEmpty(t *testing.T) {
	t.Setenv("AUTH_SESSION_TTL", "")

	got, err := durationEnv("AUTH_SESSION_TTL", time.Hour)
	if err != nil {
		t.Fatalf("durationEnv() error = %v", err)
	}
	if got != time.Hour {
		t.Fatalf("durationEnv() = %s, want 1h", got)
	}
}

func TestDurationEnvRejectsInvalidOrNonPositive(t *testing.T) {
	t.Setenv("AUTH_SESSION_TTL", "not-a-duration")
	if _, err := durationEnv("AUTH_SESSION_TTL", time.Hour); err == nil {
		t.Fatal("durationEnv() error = nil, want error")
	}

	t.Setenv("AUTH_SESSION_TTL", "0s")
	if _, err := durationEnv("AUTH_SESSION_TTL", time.Hour); err == nil {
		t.Fatal("durationEnv() error = nil, want error for zero duration")
	}
}

func TestUint32Env(t *testing.T) {
	t.Setenv("AUTH_PASSWORD_ARGON2_MEMORY", "131072")

	got, err := uint32Env("AUTH_PASSWORD_ARGON2_MEMORY", 65536)
	if err != nil {
		t.Fatalf("uint32Env() error = %v", err)
	}
	if got != 131072 {
		t.Fatalf("uint32Env() = %d, want 131072", got)
	}

	t.Setenv("AUTH_PASSWORD_ARGON2_MEMORY", "")
	got, err = uint32Env("AUTH_PASSWORD_ARGON2_MEMORY", 65536)
	if err != nil {
		t.Fatalf("uint32Env() error = %v", err)
	}
	if got != 65536 {
		t.Fatalf("uint32Env() = %d, want fallback 65536", got)
	}
}

func TestUint32EnvRejectsInvalidOrZero(t *testing.T) {
	t.Setenv("AUTH_PASSWORD_ARGON2_MEMORY", "abc")
	if _, err := uint32Env("AUTH_PASSWORD_ARGON2_MEMORY", 65536); err == nil {
		t.Fatal("uint32Env() error = nil, want error")
	}

	t.Setenv("AUTH_PASSWORD_ARGON2_MEMORY", "0")
	if _, err := uint32Env("AUTH_PASSWORD_ARGON2_MEMORY", 65536); err == nil {
		t.Fatal("uint32Env() error = nil, want error for zero")
	}
}

func TestUint8EnvRejectsOverflow(t *testing.T) {
	t.Setenv("AUTH_PASSWORD_ARGON2_THREADS", "256")

	if _, err := uint8Env("AUTH_PASSWORD_ARGON2_THREADS", 4); err == nil {
		t.Fatal("uint8Env() error = nil, want overflow error")
	}
}
