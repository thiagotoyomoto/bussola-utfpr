package graphwriter

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakeStatsStore struct {
	stats    Stats
	statsErr error
	pingErr  error
}

func (f fakeStatsStore) Stats(context.Context) (Stats, error) {
	return f.stats, f.statsErr
}

func (f fakeStatsStore) Ping(context.Context) error {
	return f.pingErr
}

func TestHealthzOK(t *testing.T) {
	metrics := NewMetrics()
	metrics.recordClaim(2)
	metrics.recordApplied()
	metrics.recordFailure()
	metrics.recordPollError()
	metrics.recordPoll()

	handler := NewHandler(fakeStatsStore{
		stats: Stats{Pending: 3, Processing: 1, Failed: 2, Lag: 1500 * time.Millisecond},
	}, metrics)

	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d; esperava 200", response.Code)
	}

	var body healthResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decodificar resposta: %v", err)
	}
	if body.Status != "ok" || body.Database != "ok" {
		t.Fatalf("resposta = %+v", body)
	}
	if body.LagSeconds != 1.5 || body.Pending != 3 || body.Processing != 1 || body.Failed != 2 {
		t.Fatalf("estado = %+v", body)
	}
	if body.ClaimedTotal != 2 || body.AppliedTotal != 1 || body.FailureTotal != 1 || body.PollErrors != 1 {
		t.Fatalf("contadores = %+v", body)
	}
}

func TestHealthzUnavailable(t *testing.T) {
	tests := []struct {
		name  string
		store fakeStatsStore
	}{
		{name: "ping", store: fakeStatsStore{pingErr: errors.New("db fora")}},
		{name: "stats", store: fakeStatsStore{statsErr: errors.New("tabela ausente")}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler := NewHandler(test.store, NewMetrics())
			request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)

			if response.Code != http.StatusServiceUnavailable {
				t.Fatalf("status = %d; esperava 503", response.Code)
			}
		})
	}
}

func TestMetrics(t *testing.T) {
	metrics := NewMetrics()
	metrics.recordClaim(5)
	metrics.recordApplied()
	metrics.recordPoll()

	handler := NewHandler(fakeStatsStore{
		stats: Stats{Pending: 1, Processing: 2, Failed: 3, Lag: 2 * time.Second},
	}, metrics)

	request := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d; esperava 200", response.Code)
	}
	body := response.Body.String()
	for _, expected := range []string{
		"graph_writer_events_claimed_total 5",
		"graph_writer_events_applied_total 1",
		"graph_writer_events_failed_total 0",
		"graph_writer_event_lag_seconds 2.000",
		"graph_writer_pending_events 1",
		"graph_writer_processing_events 2",
		"graph_writer_failed_events 3",
		"graph_writer_stats_error 0",
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("métrica %q ausente no corpo:\n%s", expected, body)
		}
	}
}

func TestMetricsStatsError(t *testing.T) {
	handler := NewHandler(fakeStatsStore{statsErr: errors.New("db fora")}, NewMetrics())

	request := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d; esperava 200", response.Code)
	}
	if !strings.Contains(response.Body.String(), "graph_writer_stats_error 1") {
		t.Fatalf("stats_error ausente:\n%s", response.Body.String())
	}
}
