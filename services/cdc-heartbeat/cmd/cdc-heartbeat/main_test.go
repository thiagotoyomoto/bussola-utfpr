package main

import (
	"testing"
	"time"
)

func clearHeartbeatEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"DATABASE_URL",
		"DATABASE_DEFAULT_HOST",
		"DATABASE_DEFAULT_PORT",
		"DATABASE_DEFAULT_DATABASE",
		"DATABASE_DEFAULT_USERNAME",
		"DATABASE_DEFAULT_PASSWORD",
		"HEARTBEAT_INTERVAL",
		"HEARTBEAT_HTTP_PORT",
	} {
		t.Setenv(key, "")
	}
}

func TestConfigFromEnvDefaults(t *testing.T) {
	clearHeartbeatEnv(t)

	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv: %v", err)
	}
	if cfg.Interval != 30*time.Second {
		t.Fatalf("Interval = %s, esperava 30s", cfg.Interval)
	}
	if cfg.HTTPPort != "8083" {
		t.Fatalf("HTTPPort = %q, esperava 8083", cfg.HTTPPort)
	}
	if cfg.DatabaseURL == "" {
		t.Fatal("DatabaseURL vazio")
	}
}

func TestConfigFromEnvOverrides(t *testing.T) {
	clearHeartbeatEnv(t)
	t.Setenv("HEARTBEAT_INTERVAL", "10s")
	t.Setenv("HEARTBEAT_HTTP_PORT", "18083")
	t.Setenv("DATABASE_URL", "postgres://user:pass@db:5432/bussola")

	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv: %v", err)
	}
	if cfg.Interval != 10*time.Second {
		t.Fatalf("Interval = %s, esperava 10s", cfg.Interval)
	}
	if cfg.HTTPPort != "18083" {
		t.Fatalf("HTTPPort = %q, esperava 18083", cfg.HTTPPort)
	}
}

func TestConfigValidate(t *testing.T) {
	clearHeartbeatEnv(t)
	valid, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*Config)
	}{
		{name: "sem database", mutate: func(c *Config) { c.DatabaseURL = "" }},
		{name: "intervalo zero", mutate: func(c *Config) { c.Interval = 0 }},
		{name: "porta invalida", mutate: func(c *Config) { c.HTTPPort = "abc" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := valid
			tc.mutate(&cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatal("Validate aceitou config invalida")
			}
		})
	}
}
