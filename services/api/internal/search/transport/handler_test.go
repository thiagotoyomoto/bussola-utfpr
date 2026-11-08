package transport_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"br.edu.utfpr.bussola/api/internal/search/domain"
	"br.edu.utfpr.bussola/api/internal/search/transport"
)

type stubService struct{}

func (stubService) Search(context.Context, domain.Filters, domain.Page) (domain.Result, error) {
	return domain.Result{Items: []domain.Professor{}}, nil
}

func TestSearchReturnsEmptyPage(t *testing.T) {
	handler := transport.NewHandler(stubService{}, 20)
	mux := http.NewServeMux()
	handler.Register(mux)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/search", nil)
	mux.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, esperado 200", recorder.Code)
	}
	if got := recorder.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type = %q", got)
	}

	var body struct {
		Metadata struct {
			Total    int `json:"total"`
			Page     int `json:"page"`
			PageSize int `json:"page_size"`
		} `json:"metadata"`
		Data []json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}

	if body.Metadata.Total != 0 {
		t.Errorf("metadata.total = %d, esperado 0", body.Metadata.Total)
	}
	if body.Metadata.Page != 1 {
		t.Errorf("metadata.page = %d, esperado 1", body.Metadata.Page)
	}
	if body.Metadata.PageSize != 20 {
		t.Errorf("metadata.page_size = %d, esperado 20", body.Metadata.PageSize)
	}
	if body.Data == nil {
		t.Fatal("data deve ser [] e não null")
	}
	if len(body.Data) != 0 {
		t.Errorf("len(data) = %d, esperado 0", len(body.Data))
	}
}

type failingService struct {
	err error
}

func (s failingService) Search(context.Context, domain.Filters, domain.Page) (domain.Result, error) {
	return domain.Result{}, s.err
}

func TestSearchMapsErrors(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		status int
	}{
		{name: "entrada inválida", err: domain.ErrInvalidInput, status: http.StatusBadRequest},
		{name: "grafo indisponível", err: domain.ErrUnavailable, status: http.StatusServiceUnavailable},
		{name: "timeout", err: domain.ErrTimeout, status: http.StatusGatewayTimeout},
		{name: "erro inesperado", err: errors.New("boom"), status: http.StatusInternalServerError},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler := transport.NewHandler(failingService{err: test.err}, 20)
			mux := http.NewServeMux()
			handler.Register(mux)

			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, "/search", nil)
			mux.ServeHTTP(recorder, request)

			if recorder.Code != test.status {
				t.Fatalf("status = %d, esperado %d", recorder.Code, test.status)
			}

			var body map[string]string
			if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
				t.Fatalf("JSON inválido: %v", err)
			}
			if body["error"] == "" {
				t.Fatal("corpo de erro sem campo error")
			}
		})
	}
}
