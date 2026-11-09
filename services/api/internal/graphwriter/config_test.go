package graphwriter

import (
	"strings"
	"testing"
	"time"
)

func clearConfigEnv(t *testing.T) {
	t.Helper()
	keys := []string{
		"DATABASE_URL",
		"DATABASE_DEFAULT_HOST",
		"DATABASE_DEFAULT_PORT",
		"DATABASE_DEFAULT_DATABASE",
		"DATABASE_DEFAULT_USERNAME",
		"DATABASE_DEFAULT_PASSWORD",
		"FUSEKI_UPDATE_URL",
		"FUSEKI_USERNAME",
		"FUSEKI_SERVICE_PASSWORD",
		"FUSEKI_UPDATE_TIMEOUT",
		"SEARCH_GRAPH",
		"GRAPH_EVENTS_POLL_INTERVAL",
		"GRAPH_EVENTS_BATCH_SIZE",
		"GRAPH_EVENTS_LEASE",
		"GRAPH_EVENTS_MAX_ATTEMPTS",
		"GRAPH_WRITER_HTTP_PORT",
	}
	for _, key := range keys {
		t.Setenv(key, "")
	}
}

func validConfig() Config {
	cfg := DefaultConfig()
	cfg.DatabaseURL = "postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable"
	cfg.FusekiPassword = "secret"
	return cfg
}

func TestConfigFromEnvDefaults(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("FUSEKI_SERVICE_PASSWORD", "secret")

	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv: %v", err)
	}
	if cfg.DatabaseURL != "postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" {
		t.Fatalf("database url = %q", cfg.DatabaseURL)
	}
	if cfg.PollInterval != DefaultPollInterval {
		t.Fatalf("poll interval = %s", cfg.PollInterval)
	}
	if cfg.BatchSize != DefaultBatchSize {
		t.Fatalf("batch size = %d", cfg.BatchSize)
	}
	if cfg.Lease != DefaultLease {
		t.Fatalf("lease = %s", cfg.Lease)
	}
	if cfg.MaxAttempts != DefaultMaxAttempts {
		t.Fatalf("max attempts = %d", cfg.MaxAttempts)
	}
	if cfg.FusekiUpdateURL != DefaultFusekiUpdateURL {
		t.Fatalf("fuseki update url = %q", cfg.FusekiUpdateURL)
	}
	if cfg.Graph != DefaultGraph {
		t.Fatalf("graph = %q", cfg.Graph)
	}
	if cfg.HTTPPort != DefaultHTTPPort {
		t.Fatalf("http port = %q", cfg.HTTPPort)
	}
}

func TestConfigFromEnvOverrides(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("DATABASE_URL", "postgres://user:pass@db:5432/bussola")
	t.Setenv("FUSEKI_UPDATE_URL", "http://fuseki:3030/bussola/update")
	t.Setenv("FUSEKI_USERNAME", "service")
	t.Setenv("FUSEKI_SERVICE_PASSWORD", "secret")
	t.Setenv("FUSEKI_UPDATE_TIMEOUT", "3s")
	t.Setenv("SEARCH_GRAPH", "urn:bussola:test-search")
	t.Setenv("GRAPH_EVENTS_POLL_INTERVAL", "500ms")
	t.Setenv("GRAPH_EVENTS_BATCH_SIZE", "10")
	t.Setenv("GRAPH_EVENTS_LEASE", "15s")
	t.Setenv("GRAPH_EVENTS_MAX_ATTEMPTS", "3")
	t.Setenv("GRAPH_WRITER_HTTP_PORT", "9090")

	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv: %v", err)
	}
	if cfg.DatabaseURL != "postgres://user:pass@db:5432/bussola" {
		t.Fatalf("database url = %q", cfg.DatabaseURL)
	}
	if cfg.FusekiUpdateURL != "http://fuseki:3030/bussola/update" {
		t.Fatalf("fuseki update url = %q", cfg.FusekiUpdateURL)
	}
	if cfg.FusekiTimeout != 3*time.Second {
		t.Fatalf("fuseki timeout = %s", cfg.FusekiTimeout)
	}
	if cfg.Graph != "urn:bussola:test-search" {
		t.Fatalf("graph = %q", cfg.Graph)
	}
	if cfg.PollInterval != 500*time.Millisecond {
		t.Fatalf("poll interval = %s", cfg.PollInterval)
	}
	if cfg.BatchSize != 10 || cfg.MaxAttempts != 3 {
		t.Fatalf("batch/max = %d/%d", cfg.BatchSize, cfg.MaxAttempts)
	}
	if cfg.Lease != 15*time.Second {
		t.Fatalf("lease = %s", cfg.Lease)
	}
	if cfg.HTTPPort != "9090" {
		t.Fatalf("http port = %q", cfg.HTTPPort)
	}
}

func TestConfigValidate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*Config)
		wantErr string
	}{
		{
			name:    "database url vazia",
			mutate:  func(c *Config) { c.DatabaseURL = "" },
			wantErr: "DATABASE_URL",
		},
		{
			name:    "database url sem host",
			mutate:  func(c *Config) { c.DatabaseURL = "postgres:///bussola" },
			wantErr: "DATABASE_URL",
		},
		{
			name:    "fuseki url invalida",
			mutate:  func(c *Config) { c.FusekiUpdateURL = "ftp://fuseki/update" },
			wantErr: "FUSEKI_UPDATE_URL",
		},
		{
			name:    "timeout do fuseki",
			mutate:  func(c *Config) { c.FusekiTimeout = 0 },
			wantErr: "FUSEKI_UPDATE_TIMEOUT",
		},
		{
			name:    "senha do fuseki",
			mutate:  func(c *Config) { c.FusekiPassword = "" },
			wantErr: "FUSEKI_SERVICE_PASSWORD",
		},
		{
			name:    "grafo fora do prefixo",
			mutate:  func(c *Config) { c.Graph = "http://example.com/graph" },
			wantErr: "SEARCH_GRAPH",
		},
		{
			name:    "poll interval",
			mutate:  func(c *Config) { c.PollInterval = 0 },
			wantErr: "GRAPH_EVENTS_POLL_INTERVAL",
		},
		{
			name:    "lease",
			mutate:  func(c *Config) { c.Lease = 0 },
			wantErr: "GRAPH_EVENTS_LEASE",
		},
		{
			name:    "batch",
			mutate:  func(c *Config) { c.BatchSize = 0 },
			wantErr: "GRAPH_EVENTS_BATCH_SIZE",
		},
		{
			name:    "max attempts",
			mutate:  func(c *Config) { c.MaxAttempts = 0 },
			wantErr: "GRAPH_EVENTS_MAX_ATTEMPTS",
		},
		{
			name:    "porta",
			mutate:  func(c *Config) { c.HTTPPort = "99999" },
			wantErr: "GRAPH_WRITER_HTTP_PORT",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := validConfig()
			test.mutate(&cfg)
			err := cfg.Validate()
			if err == nil {
				t.Fatal("esperava erro")
			}
			if !strings.Contains(err.Error(), test.wantErr) {
				t.Fatalf("erro = %q; esperava conter %q", err, test.wantErr)
			}
		})
	}
}

func TestConfigWorkerConfig(t *testing.T) {
	cfg := validConfig()
	cfg.PollInterval = time.Second
	cfg.BatchSize = 7
	cfg.Lease = 30 * time.Second
	cfg.MaxAttempts = 4
	cfg.Graph = "urn:bussola:test"

	worker := cfg.WorkerConfig()
	if worker.PollInterval != cfg.PollInterval ||
		worker.BatchSize != cfg.BatchSize ||
		worker.Lease != cfg.Lease ||
		worker.MaxAttempts != cfg.MaxAttempts ||
		worker.Graph != cfg.Graph {
		t.Fatalf("WorkerConfig divergente: %+v", worker)
	}
}
