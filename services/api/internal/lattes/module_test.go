package lattes

import (
	"strings"
	"testing"
)

func TestConfigFromEnvDefaults(t *testing.T) {
	for _, key := range []string{
		"LATTES_ENABLED", "LATTES_HEADLESS", "LATTES_INCLUDE_MASTERS",
		"LATTES_CHROMIUM_PATH", "BUSSOLA_LATTES_CHROMIUM_PATH",
		"LATTES_SEARCH_PAGE_URL", "LATTES_PREVIEW_URL_TEMPLATE",
		"LATTES_PROFILE_URL_TEMPLATE", "LATTES_RABBITMQ_URL",
		"LATTES_IDENTITY_QUEUE", "LATTES_CURRICULUM_QUEUE",
		"LATTES_PREFETCH", "LATTES_MAX_ATTEMPTS",
		"LATTES_PAGE_TIMEOUT", "LATTES_PAGE_SETTLE",
		"LATTES_MAX_HITS",
	} {
		t.Setenv(key, "")
	}

	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv() error = %v", err)
	}
	if !cfg.Enabled || !cfg.Headless || !cfg.IncludeMasters {
		t.Fatalf("defaults de flags inesperados: %+v", cfg)
	}
	if cfg.IdentityQueue != "bussola.lattes.search.identity" || cfg.CurriculumQueue != "bussola.lattes.search.curriculum" {
		t.Fatalf("filas padrão inesperadas: %+v", cfg)
	}
	if cfg.Prefetch != 1 || cfg.MaxAttempts != 10 {
		t.Fatalf("prefetch/max attempts = %d/%d", cfg.Prefetch, cfg.MaxAttempts)
	}
	if cfg.MaxHits != 30 {
		t.Fatalf("MaxHits = %d, quer 30", cfg.MaxHits)
	}
}

func TestConfigFromEnvOverrides(t *testing.T) {
	t.Setenv("LATTES_ENABLED", "false")
	t.Setenv("LATTES_HEADLESS", "false")
	t.Setenv("LATTES_INCLUDE_MASTERS", "false")
	t.Setenv("LATTES_CHROMIUM_PATH", "/usr/bin/chromium")
	t.Setenv("LATTES_RABBITMQ_URL", "amqp://u:p@mq:5672/")
	t.Setenv("LATTES_IDENTITY_QUEUE", "q-identity")
	t.Setenv("LATTES_CURRICULUM_QUEUE", "q-curriculum")
	t.Setenv("LATTES_PREFETCH", "5")
	t.Setenv("LATTES_MAX_ATTEMPTS", "3")
	t.Setenv("LATTES_PAGE_TIMEOUT", "30s")
	t.Setenv("LATTES_PAGE_SETTLE", "1s")
	t.Setenv("LATTES_MAX_HITS", "10")

	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv() error = %v", err)
	}
	if cfg.Enabled || cfg.Headless || cfg.IncludeMasters {
		t.Fatalf("flags não foram sobrescritas: %+v", cfg)
	}
	if cfg.ChromiumPath != "/usr/bin/chromium" {
		t.Fatalf("ChromiumPath = %q", cfg.ChromiumPath)
	}
	if cfg.RabbitMQURL != "amqp://u:p@mq:5672/" {
		t.Fatalf("RabbitMQURL = %q", cfg.RabbitMQURL)
	}
	if cfg.IdentityQueue != "q-identity" || cfg.CurriculumQueue != "q-curriculum" {
		t.Fatalf("filas = %q/%q", cfg.IdentityQueue, cfg.CurriculumQueue)
	}
	if cfg.Prefetch != 5 || cfg.MaxAttempts != 3 {
		t.Fatalf("prefetch/max attempts = %d/%d", cfg.Prefetch, cfg.MaxAttempts)
	}
	if cfg.MaxHits != 10 {
		t.Fatalf("MaxHits = %d", cfg.MaxHits)
	}
}

func TestConfigFromEnvFallsBackToBussolaChromium(t *testing.T) {
	t.Setenv("LATTES_CHROMIUM_PATH", "")
	t.Setenv("BUSSOLA_LATTES_CHROMIUM_PATH", "/nix/store/chromium")

	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv() error = %v", err)
	}
	if cfg.ChromiumPath != "/nix/store/chromium" {
		t.Fatalf("ChromiumPath = %q", cfg.ChromiumPath)
	}
}

func TestConfigFromEnvRejectsInvalidValues(t *testing.T) {
	t.Setenv("LATTES_RABBITMQ_URL", "http://nao-amqp")
	if _, err := ConfigFromEnv(); err == nil || !strings.Contains(err.Error(), "LATTES_RABBITMQ_URL") {
		t.Fatalf("ConfigFromEnv() error = %v", err)
	}

	t.Setenv("LATTES_RABBITMQ_URL", "")
	t.Setenv("LATTES_MAX_HITS", "0")
	if _, err := ConfigFromEnv(); err == nil {
		t.Fatal("ConfigFromEnv() error = nil, quer erro para max hits 0")
	}
}

func TestConfigValidateRequiresPlaceholders(t *testing.T) {
	cfg := DefaultConfig()
	cfg.PreviewURLTemplate = "http://example.com/preview"
	if err := cfg.Validate(); err == nil {
		t.Fatal("Validate() error = nil, quer erro sem {lattesId}")
	}

	cfg = DefaultConfig()
	cfg.ProfileURLTemplate = "http://example.com/perfil"
	if err := cfg.Validate(); err == nil {
		t.Fatal("Validate() error = nil, quer erro sem {lattesId}")
	}
}

func TestNewRequiresPool(t *testing.T) {
	if _, err := New(nil, DefaultConfig()); err == nil {
		t.Fatal("New(nil) error = nil, quer erro")
	}
}
