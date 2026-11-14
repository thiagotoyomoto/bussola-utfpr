package graphwriter

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHealthzOK(t *testing.T) {
	metrics := NewMetrics()
	metrics.recordApplied()
	metrics.recordFailure()

	handler := NewHandler(metrics, func() bool { return true })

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
	if body.Status != "ok" || body.Broker != "connected" {
		t.Fatalf("resposta inesperada: %+v", body)
	}
	if body.AppliedTotal != 1 || body.FailureTotal != 1 {
		t.Fatalf("contadores inesperados: %+v", body)
	}
}

func TestHealthzBrokerDown(t *testing.T) {
	handler := NewHandler(NewMetrics(), func() bool { return false })

	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d; esperava 503", response.Code)
	}
}

func TestMetricsExposContadores(t *testing.T) {
	metrics := NewMetrics()
	metrics.recordDelivery(false)
	metrics.recordDelivery(true)
	metrics.recordApplied()
	metrics.recordFailure()
	metrics.recordRequeue()
	metrics.recordRejected()
	metrics.recordBrokerError()

	handler := NewHandler(metrics, func() bool { return true })

	request := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d; esperava 200", response.Code)
	}
	body := response.Body.String()
	for _, expected := range []string{
		"graph_writer_events_delivered_total 2",
		"graph_writer_events_redelivered_total 1",
		"graph_writer_events_applied_total 1",
		"graph_writer_events_failed_total 1",
		"graph_writer_events_requeued_total 1",
		"graph_writer_events_rejected_total 1",
		"graph_writer_broker_errors_total 1",
		"graph_writer_broker_connected 1",
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("métrica ausente %q em:\n%s", expected, body)
		}
	}
}
