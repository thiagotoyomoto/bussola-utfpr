package search

import (
	"testing"
	"time"
)

func TestConfigFromEnvDefaults(t *testing.T) {
	t.Setenv("SEARCH_FUSEKI_QUERY_URL", "")
	t.Setenv("SEARCH_FUSEKI_USERNAME", "")
	t.Setenv("FUSEKI_SERVICE_PASSWORD", "secret")
	t.Setenv("SEARCH_GRAPH", "")
	t.Setenv("SEARCH_TIMEOUT", "")
	t.Setenv("SEARCH_PAGE_SIZE_DEFAULT", "")
	t.Setenv("SEARCH_PAGE_SIZE_MAX", "")
	t.Setenv("SEARCH_PUBLICATION_TITLE_TIMEOUT", "")
	t.Setenv("SEARCH_PUBLICATION_TITLE_MAX_MATCHES", "")
	t.Setenv("SEARCH_ACADEMIC_TERM", "")

	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv() erro = %v", err)
	}

	if cfg.FusekiQueryURL != defaultFusekiQueryURL {
		t.Errorf("FusekiQueryURL = %q", cfg.FusekiQueryURL)
	}
	if cfg.FusekiUsername != defaultFusekiUsername {
		t.Errorf("FusekiUsername = %q", cfg.FusekiUsername)
	}
	if cfg.Graph != defaultGraphIRI {
		t.Errorf("Graph = %q", cfg.Graph)
	}
	if cfg.Timeout != defaultTimeout {
		t.Errorf("Timeout = %s", cfg.Timeout)
	}
	if cfg.PageSizeDefault != defaultPageSize {
		t.Errorf("PageSizeDefault = %d", cfg.PageSizeDefault)
	}
	if cfg.PageSizeMax != defaultPageSizeMax {
		t.Errorf("PageSizeMax = %d", cfg.PageSizeMax)
	}
	if cfg.PublicationTitleTimeout != defaultPublicationTitleTimeout {
		t.Errorf("PublicationTitleTimeout = %s", cfg.PublicationTitleTimeout)
	}
	if cfg.PublicationTitleMaxMatches != defaultPublicationTitleMaxMatches {
		t.Errorf("PublicationTitleMaxMatches = %d", cfg.PublicationTitleMaxMatches)
	}
	if cfg.AcademicTerm != nil {
		t.Errorf("AcademicTerm = %v, esperado nil", cfg.AcademicTerm)
	}
}

func TestConfigFromEnvAcademicTerm(t *testing.T) {
	setValidConfigEnv(t)
	t.Setenv("SEARCH_ACADEMIC_TERM", "018f4f2a-3c1b-7d2e-9a4f-333333333333")

	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv() erro = %v", err)
	}
	if cfg.AcademicTerm == nil {
		t.Fatal("AcademicTerm = nil")
	}
	if got := cfg.AcademicTerm.String(); got != "018f4f2a-3c1b-7d2e-9a4f-333333333333" {
		t.Errorf("AcademicTerm = %q", got)
	}
}

func TestConfigFromEnvRejectsInvalidValues(t *testing.T) {
	tests := []struct {
		name  string
		key   string
		value string
	}{
		{name: "URL inválida", key: "SEARCH_FUSEKI_QUERY_URL", value: "ftp://localhost/query"},
		{name: "timeout zero", key: "SEARCH_TIMEOUT", value: "0s"},
		{name: "página padrão acima do máximo", key: "SEARCH_PAGE_SIZE_DEFAULT", value: "101"},
		{name: "página máxima zero", key: "SEARCH_PAGE_SIZE_MAX", value: "0"},
		{name: "timeout de publicação zero", key: "SEARCH_PUBLICATION_TITLE_TIMEOUT", value: "0s"},
		{name: "limite de matches de publicação zero", key: "SEARCH_PUBLICATION_TITLE_MAX_MATCHES", value: "0"},
		{name: "grafo fora do prefixo", key: "SEARCH_GRAPH", value: "urn:outra:search"},
		{name: "grafo com espaço", key: "SEARCH_GRAPH", value: "urn:bussola:search teste"},
		{name: "período inválido", key: "SEARCH_ACADEMIC_TERM", value: "2026/2"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			setValidConfigEnv(t)
			t.Setenv(test.key, test.value)

			if _, err := ConfigFromEnv(); err == nil {
				t.Fatal("ConfigFromEnv() sem erro, esperado falha")
			}
		})
	}
}

func TestConfigFromEnvRequiresPassword(t *testing.T) {
	setValidConfigEnv(t)
	t.Setenv("FUSEKI_SERVICE_PASSWORD", "")

	if _, err := ConfigFromEnv(); err == nil {
		t.Fatal("ConfigFromEnv() sem erro, esperado falha por senha ausente")
	}
}

func TestConfigValidateAllowsEmptyUsernameWithoutPassword(t *testing.T) {
	cfg := DefaultConfig()
	cfg.FusekiUsername = ""
	cfg.FusekiPassword = ""

	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() erro = %v", err)
	}
}

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()

	if cfg.Timeout != 5*time.Second {
		t.Errorf("Timeout = %s", cfg.Timeout)
	}
	if cfg.PageSizeDefault != 20 || cfg.PageSizeMax != 100 {
		t.Errorf("paginação = %d/%d", cfg.PageSizeDefault, cfg.PageSizeMax)
	}
	if cfg.PublicationTitleTimeout != 3*time.Second {
		t.Errorf("PublicationTitleTimeout = %s", cfg.PublicationTitleTimeout)
	}
	if cfg.PublicationTitleMaxMatches != 200 {
		t.Errorf("PublicationTitleMaxMatches = %d", cfg.PublicationTitleMaxMatches)
	}
}

func setValidConfigEnv(t *testing.T) {
	t.Helper()
	t.Setenv("SEARCH_FUSEKI_QUERY_URL", "http://localhost:3030/bussola/query")
	t.Setenv("SEARCH_FUSEKI_USERNAME", "service")
	t.Setenv("FUSEKI_SERVICE_PASSWORD", "secret")
	t.Setenv("SEARCH_GRAPH", "urn:bussola:search")
	t.Setenv("SEARCH_TIMEOUT", "5s")
	t.Setenv("SEARCH_PAGE_SIZE_DEFAULT", "20")
	t.Setenv("SEARCH_PAGE_SIZE_MAX", "100")
	t.Setenv("SEARCH_PUBLICATION_TITLE_TIMEOUT", "3s")
	t.Setenv("SEARCH_PUBLICATION_TITLE_MAX_MATCHES", "200")
	t.Setenv("SEARCH_ACADEMIC_TERM", "")
}
