package lattes

import (
	"strings"
	"testing"
	"time"
)

func TestConfigFromEnvDefaults(t *testing.T) {
	for _, key := range []string{
		"LATTES_ENABLED", "LATTES_HEADLESS", "LATTES_INCLUDE_MASTERS",
		"LATTES_CHROMIUM_PATH", "BUSSOLA_LATTES_CHROMIUM_PATH",
		"LATTES_SEARCH_PAGE_URL", "LATTES_PREVIEW_URL_TEMPLATE",
		"LATTES_PROFILE_URL_TEMPLATE", "LATTES_POLL_INTERVAL",
		"LATTES_LEASE_DURATION", "LATTES_PAGE_TIMEOUT", "LATTES_PAGE_SETTLE",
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
	if cfg.PollInterval != 10*time.Second || cfg.LeaseDuration != 10*time.Minute {
		t.Fatalf("defaults de intervalo/lease inesperados: %+v", cfg)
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
	t.Setenv("LATTES_POLL_INTERVAL", "5s")
	t.Setenv("LATTES_LEASE_DURATION", "2m")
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
	if cfg.PollInterval != 5*time.Second || cfg.LeaseDuration != 2*time.Minute {
		t.Fatalf("intervalos = %s/%s", cfg.PollInterval, cfg.LeaseDuration)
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
	t.Setenv("LATTES_POLL_INTERVAL", "zero")
	if _, err := ConfigFromEnv(); err == nil || !strings.Contains(err.Error(), "LATTES_POLL_INTERVAL") {
		t.Fatalf("ConfigFromEnv() error = %v", err)
	}

	t.Setenv("LATTES_POLL_INTERVAL", "")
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
