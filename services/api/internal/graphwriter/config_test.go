package graphwriter

import (
	"testing"
	"time"
)

func clearConfigEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"DATABASE_URL",
		"DATABASE_DEFAULT_HOST",
		"DATABASE_DEFAULT_PORT",
		"DATABASE_DEFAULT_DATABASE",
		"DATABASE_DEFAULT_USERNAME",
		"DATABASE_DEFAULT_PASSWORD",
		"RABBITMQ_URL",
		"GRAPH_WRITER_QUEUES",
		"GRAPH_WRITER_PREFETCH",
		"GRAPH_WRITER_MAX_ATTEMPTS",
		"FUSEKI_UPDATE_URL",
		"FUSEKI_USERNAME",
		"FUSEKI_SERVICE_PASSWORD",
		"FUSEKI_UPDATE_TIMEOUT",
		"SEARCH_GRAPH",
		"GRAPH_WRITER_HTTP_PORT",
		"RECONCILE_ENABLED",
		"RECONCILE_INTERVAL",
		"RECONCILE_REPAIR",
		"RECONCILE_GRAPH",
		"RECONCILE_TIMEOUT",
	} {
		t.Setenv(key, "")
	}
}

func validConfig() Config {
	return Config{
		DatabaseURL:     "postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable",
		FusekiUpdateURL: "http://localhost:3030/bussola/update",
		FusekiUsername:  "service",
		FusekiPassword:  "secret",
		FusekiTimeout:   10 * time.Second,
		Graph:           "urn:bussola:search",
		RabbitMQURL:     "amqp://graph-writer:secret@rabbitmq:5672/",
		Queues:          []string{"bussola.graph-writer.registry.organization", "bussola.graph-writer.registry.organizational_unit", "bussola.graph-writer.registry.organizational_unit_type", "bussola.graph-writer.registry.academic_term", "bussola.graph-writer.registry.professor", "bussola.graph-writer.registry.professor_availability", "bussola.graph-writer.registry.tcc_theme", "bussola.graph-writer.lattes.professor_lattes_curriculum", "bussola.graph-writer.lattes.professor_publication"},
		Prefetch:        1,
		MaxAttempts:     10,
		HTTPPort:        "8082",
	}
}

func TestDefaultConsumerQueuesIncludeProfessorPublication(t *testing.T) {
	const queue = "bussola.graph-writer.lattes.professor_publication"
	for _, candidate := range DefaultConsumerQueues {
		if candidate == queue {
			return
		}
	}
	t.Fatalf("DefaultConsumerQueues sem %q: %v", queue, DefaultConsumerQueues)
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
	if cfg.RabbitMQURL != DefaultRabbitMQURL {
		t.Fatalf("rabbitmq url = %q", cfg.RabbitMQURL)
	}
	if len(cfg.Queues) != len(DefaultConsumerQueues) {
		t.Fatalf("queues = %v", cfg.Queues)
	}
	if cfg.Prefetch != DefaultPrefetch {
		t.Fatalf("prefetch = %d", cfg.Prefetch)
	}
	if cfg.MaxAttempts != DefaultMaxAttempts {
		t.Fatalf("max attempts = %d", cfg.MaxAttempts)
	}
	if cfg.HTTPPort != DefaultHTTPPort {
		t.Fatalf("http port = %q", cfg.HTTPPort)
	}
}

func TestConfigFromEnvOverrides(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("FUSEKI_SERVICE_PASSWORD", "secret")
	t.Setenv("DATABASE_URL", "postgres://user:pass@db:5432/bussola")
	t.Setenv("RABBITMQ_URL", "amqp://u:p@mq:5672/")
	t.Setenv("GRAPH_WRITER_QUEUES", "bussola.graph-writer.registry.organization, bussola.graph-writer.registry.professor")
	t.Setenv("GRAPH_WRITER_PREFETCH", "1")
	t.Setenv("GRAPH_WRITER_MAX_ATTEMPTS", "3")
	t.Setenv("FUSEKI_UPDATE_TIMEOUT", "15s")

	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv: %v", err)
	}
	if cfg.DatabaseURL != "postgres://user:pass@db:5432/bussola" {
		t.Fatalf("database url = %q", cfg.DatabaseURL)
	}
	if cfg.RabbitMQURL != "amqp://u:p@mq:5672/" {
		t.Fatalf("rabbitmq url = %q", cfg.RabbitMQURL)
	}
	if len(cfg.Queues) != 2 || cfg.Queues[0] != "bussola.graph-writer.registry.organization" || cfg.Queues[1] != "bussola.graph-writer.registry.professor" {
		t.Fatalf("queues = %v", cfg.Queues)
	}
	if cfg.Prefetch != 1 || cfg.MaxAttempts != 3 {
		t.Fatalf("prefetch/max = %d/%d", cfg.Prefetch, cfg.MaxAttempts)
	}
}

func TestConfigValidate(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("FUSEKI_SERVICE_PASSWORD", "secret")
	valid, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*Config)
	}{
		{name: "sem database", mutate: func(c *Config) { c.DatabaseURL = "" }},
		{name: "sem rabbitmq", mutate: func(c *Config) { c.RabbitMQURL = "" }},
		{name: "rabbitmq sem scheme", mutate: func(c *Config) { c.RabbitMQURL = "rabbitmq:5672/" }},
		{name: "sem filas", mutate: func(c *Config) { c.Queues = nil }},
		{name: "prefetch zero", mutate: func(c *Config) { c.Prefetch = 0 }},
		{name: "max attempts zero", mutate: func(c *Config) { c.MaxAttempts = 0 }},
		{name: "porta inválida", mutate: func(c *Config) { c.HTTPPort = "abc" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := valid
			tc.mutate(&cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatal("Validate aceitou config inválida")
			}
		})
	}
}
