package search

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestModuleServesEmptySearch(t *testing.T) {
	cfg := DefaultConfig()
	cfg.FusekiPassword = "secret"

	module, err := New(cfg)
	if err != nil {
		t.Fatalf("New() erro = %v", err)
	}

	mux := http.NewServeMux()
	module.Register(mux)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/search", nil)
	mux.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, esperado 200", recorder.Code)
	}
	if body := recorder.Body.String(); !strings.Contains(body, `"data":[]`) {
		t.Fatalf("corpo = %s, esperado data vazio", body)
	}
}
