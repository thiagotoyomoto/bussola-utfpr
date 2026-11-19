package search

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeFuseki responde ao fluxo de consultas com um grafo vazio: nenhum período
// letivo e nenhum professor. As consultas de contagem devolvem total 0.
func fakeFuseki(t *testing.T) *httptest.Server {
	t.Helper()

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/sparql-results+json")

		if strings.Contains(r.FormValue("query"), "COUNT") {
			_, _ = w.Write([]byte(`{"head":{"vars":["total"]},"results":{"bindings":[{"total":{"type":"literal","value":"0"}}]}}`))
			return
		}
		_, _ = w.Write([]byte(`{"head":{"vars":[]},"results":{"bindings":[]}}`))
	}))
}

func TestModuleServesEmptySearch(t *testing.T) {
	fuseki := fakeFuseki(t)
	defer fuseki.Close()

	cfg := DefaultConfig()
	cfg.FusekiQueryURL = fuseki.URL
	cfg.FusekiPassword = "secret"

	module, err := New(cfg)
	if err != nil {
		t.Fatalf("New() erro = %v", err)
	}

	mux := http.NewServeMux()
	module.Register(mux)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/search/v1", nil)
	mux.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, esperado 200 (corpo: %s)", recorder.Code, recorder.Body.String())
	}
	if body := recorder.Body.String(); !strings.Contains(body, `"data":[]`) {
		t.Fatalf("corpo = %s, esperado data vazio", body)
	}
}

func TestModuleRejectsInvalidConfig(t *testing.T) {
	cfg := DefaultConfig()
	cfg.FusekiPassword = "secret"
	cfg.Graph = "http://example.com/graph"

	if _, err := New(cfg); err == nil {
		t.Fatal("New() erro = nil, esperado configuração inválida")
	}
}
