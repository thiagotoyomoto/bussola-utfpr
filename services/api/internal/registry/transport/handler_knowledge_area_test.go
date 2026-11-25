package transport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"br.edu.utfpr.bussola/api/internal/registry/domain"
)

type knowledgeAreaQueryService struct {
	Service

	gotQ string
}

func (s *knowledgeAreaQueryService) ListKnowledgeAreas(_ context.Context, _, _ int, q string) (domain.KnowledgeAreaPage, error) {
	s.gotQ = q
	return domain.KnowledgeAreaPage{Items: []domain.KnowledgeArea{}, Total: 0, Page: 1, PageSize: 20}, nil
}

func TestListKnowledgeAreasQueryParams(t *testing.T) {
	tests := []struct {
		name       string
		target     string
		wantStatus int
	}{
		{"sem q", "/registry/v1/knowledge-area", http.StatusOK},
		{"q simples", "/registry/v1/knowledge-area?q=ciencia", http.StatusOK},
		{"q hierarquico", "/registry/v1/knowledge-area?q=ciencias-exatas%2Fciencia", http.StatusOK},
		{"q vazio", "/registry/v1/knowledge-area?q=", http.StatusOK},
		{"q repetido", "/registry/v1/knowledge-area?q=a&q=b", http.StatusBadRequest},
		{"q longo", "/registry/v1/knowledge-area?q=" + strings.Repeat("a", 101), http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &knowledgeAreaQueryService{Service: &fakeService{}}
			mux := newTestMux(svc)

			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.target, nil))
			if rec.Code != tt.wantStatus {
				t.Fatalf("GET %s status = %d, esperava %d (body=%s)", tt.target, rec.Code, tt.wantStatus, rec.Body.String())
			}
		})
	}
}

func TestListKnowledgeAreasForwardsRawQuery(t *testing.T) {
	svc := &knowledgeAreaQueryService{Service: &fakeService{}}
	mux := newTestMux(svc)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/registry/v1/knowledge-area?q=Engenharia", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, esperava %d (body=%s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	if svc.gotQ != "Engenharia" {
		t.Fatalf("q repassado = %q, esperava %q", svc.gotQ, "Engenharia")
	}

	var body knowledgeAreaListResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Data == nil {
		t.Fatal("data deveria ser lista (mesmo vazia), veio null")
	}
}
