package graphwriter

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type healthResponse struct {
	Status        string `json:"status"`
	Broker        string `json:"broker"`
	AppliedTotal  uint64 `json:"applied_total"`
	FailureTotal  uint64 `json:"failure_total"`
	RejectedTotal uint64 `json:"rejected_total"`
	BrokerErrors  uint64 `json:"broker_errors_total"`
	LastApplied   string `json:"last_applied_at,omitempty"`
	LastDelivery  string `json:"last_delivery_at,omitempty"`
}

// NewHandler expõe GET /healthz (liveness + estado do consumo) e GET /metrics
// (formato de texto do Prometheus). connected informa se há conexão AMQP
// aberta; sem broker, o /healthz responde 503.
func NewHandler(metrics *Metrics, connected func() bool) http.Handler {
	if metrics == nil {
		metrics = NewMetrics()
	}
	if connected == nil {
		connected = func() bool { return true }
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		snapshot := metrics.Snapshot()
		up := connected()

		response := healthResponse{
			Status:        "ok",
			Broker:        "connected",
			AppliedTotal:  snapshot.Applied,
			FailureTotal:  snapshot.Failed,
			RejectedTotal: snapshot.Rejected,
			BrokerErrors:  snapshot.BrokerErrors,
			LastApplied:   formatTime(snapshot.LastApplied),
			LastDelivery:  formatTime(snapshot.LastDelivery),
		}
		if !up {
			response.Status = "unavailable"
			response.Broker = "disconnected"
		}

		w.Header().Set("Content-Type", "application/json")
		if up {
			w.WriteHeader(http.StatusOK)
		} else {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		_ = json.NewEncoder(w).Encode(response)
	})

	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		snapshot := metrics.Snapshot()
		up := 0
		if connected() {
			up = 1
		}

		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		w.WriteHeader(http.StatusOK)

		fmt.Fprintln(w, "# HELP graph_writer_events_delivered_total Entregas recebidas do broker (inclui redeliveries).")
		fmt.Fprintln(w, "# TYPE graph_writer_events_delivered_total counter")
		fmt.Fprintf(w, "graph_writer_events_delivered_total %d\n", snapshot.Delivered)

		fmt.Fprintln(w, "# HELP graph_writer_events_redelivered_total Entregas marcadas como redelivery pelo broker.")
		fmt.Fprintln(w, "# TYPE graph_writer_events_redelivered_total counter")
		fmt.Fprintf(w, "graph_writer_events_redelivered_total %d\n", snapshot.Redelivered)

		fmt.Fprintln(w, "# HELP graph_writer_events_applied_total Eventos aplicados no grafo com ack.")
		fmt.Fprintln(w, "# TYPE graph_writer_events_applied_total counter")
		fmt.Fprintf(w, "graph_writer_events_applied_total %d\n", snapshot.Applied)

		fmt.Fprintln(w, "# HELP graph_writer_events_failed_total Eventos descartados para a DLQ.")
		fmt.Fprintln(w, "# TYPE graph_writer_events_failed_total counter")
		fmt.Fprintf(w, "graph_writer_events_failed_total %d\n", snapshot.Failed)

		fmt.Fprintln(w, "# HELP graph_writer_events_requeued_total Devoluções com requeue (falha transitória).")
		fmt.Fprintln(w, "# TYPE graph_writer_events_requeued_total counter")
		fmt.Fprintf(w, "graph_writer_events_requeued_total %d\n", snapshot.Requeued)

		fmt.Fprintln(w, "# HELP graph_writer_events_rejected_total Rejeições sem requeue (vão para a DLQ).")
		fmt.Fprintln(w, "# TYPE graph_writer_events_rejected_total counter")
		fmt.Fprintf(w, "graph_writer_events_rejected_total %d\n", snapshot.Rejected)

		fmt.Fprintln(w, "# HELP graph_writer_broker_errors_total Falhas de conexão/canal com o broker e de ack/nack.")
		fmt.Fprintln(w, "# TYPE graph_writer_broker_errors_total counter")
		fmt.Fprintf(w, "graph_writer_broker_errors_total %d\n", snapshot.BrokerErrors)

		fmt.Fprintln(w, "# HELP graph_writer_last_applied_timestamp_seconds Instante do último evento aplicado.")
		fmt.Fprintln(w, "# TYPE graph_writer_last_applied_timestamp_seconds gauge")
		fmt.Fprintf(w, "graph_writer_last_applied_timestamp_seconds %d\n", unixSeconds(snapshot.LastApplied))

		fmt.Fprintln(w, "# HELP graph_writer_last_delivery_timestamp_seconds Instante da última entrega recebida.")
		fmt.Fprintln(w, "# TYPE graph_writer_last_delivery_timestamp_seconds gauge")
		fmt.Fprintf(w, "graph_writer_last_delivery_timestamp_seconds %d\n", unixSeconds(snapshot.LastDelivery))

		fmt.Fprintln(w, "# HELP graph_writer_broker_connected Indica conexão AMQP aberta (1) ou não (0).")
		fmt.Fprintln(w, "# TYPE graph_writer_broker_connected gauge")
		fmt.Fprintf(w, "graph_writer_broker_connected %d\n", up)

		// A profundidade das filas e DLQs vive no broker; o lag operacional é
		// coberto pela reconcile periódica (eventos ausentes/desatualizados).
	})

	return mux
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func unixSeconds(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

func formatFloat(value float64) string {
	return fmt.Sprintf("%.3f", value)
}
