package graphwriter

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// statsStore é o subconjunto de Store usado pelos endpoints operacionais.
type statsStore interface {
	Stats(ctx context.Context) (Stats, error)
	Ping(ctx context.Context) error
}

type healthResponse struct {
	Status       string  `json:"status"`
	Database     string  `json:"database"`
	LagSeconds   float64 `json:"lag_seconds"`
	Pending      int64   `json:"pending"`
	Processing   int64   `json:"processing"`
	Failed       int64   `json:"failed"`
	ClaimedTotal uint64  `json:"claimed_total"`
	AppliedTotal uint64  `json:"applied_total"`
	FailureTotal uint64  `json:"failure_total"`
	PollErrors   uint64  `json:"poll_errors_total"`
	LastPoll     string  `json:"last_poll_at,omitempty"`
	LastApplied  string  `json:"last_applied_at,omitempty"`
}

// NewHandler expõe GET /healthz (liveness + estado da fila) e GET /metrics
// (formato de texto do Prometheus).
func NewHandler(store statsStore, metrics *Metrics) http.Handler {
	if metrics == nil {
		metrics = NewMetrics()
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()

		if err := store.Ping(ctx); err != nil {
			writeHealthError(w)
			return
		}
		stats, err := store.Stats(ctx)
		if err != nil {
			writeHealthError(w)
			return
		}

		snapshot := metrics.Snapshot()
		response := healthResponse{
			Status:       "ok",
			Database:     "ok",
			LagSeconds:   stats.Lag.Seconds(),
			Pending:      stats.Pending,
			Processing:   stats.Processing,
			Failed:       stats.Failed,
			ClaimedTotal: snapshot.Claimed,
			AppliedTotal: snapshot.Applied,
			FailureTotal: snapshot.Failed,
			PollErrors:   snapshot.PollErrors,
			LastPoll:     formatTime(snapshot.LastPoll),
			LastApplied:  formatTime(snapshot.LastApplied),
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(response)
	})

	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()

		stats, statsErr := store.Stats(ctx)
		snapshot := metrics.Snapshot()

		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		w.WriteHeader(http.StatusOK)

		fmt.Fprintln(w, "# HELP graph_writer_events_claimed_total Eventos reservados pelo processo.")
		fmt.Fprintln(w, "# TYPE graph_writer_events_claimed_total counter")
		fmt.Fprintf(w, "graph_writer_events_claimed_total %d\n", snapshot.Claimed)

		fmt.Fprintln(w, "# HELP graph_writer_events_applied_total Eventos aplicados e marcados done.")
		fmt.Fprintln(w, "# TYPE graph_writer_events_applied_total counter")
		fmt.Fprintf(w, "graph_writer_events_applied_total %d\n", snapshot.Applied)

		fmt.Fprintln(w, "# HELP graph_writer_events_failed_total Tentativas de evento que falharam.")
		fmt.Fprintln(w, "# TYPE graph_writer_events_failed_total counter")
		fmt.Fprintf(w, "graph_writer_events_failed_total %d\n", snapshot.Failed)

		fmt.Fprintln(w, "# HELP graph_writer_poll_errors_total Falhas de claim/marcação/consulta de métricas.")
		fmt.Fprintln(w, "# TYPE graph_writer_poll_errors_total counter")
		fmt.Fprintf(w, "graph_writer_poll_errors_total %d\n", snapshot.PollErrors)

		fmt.Fprintln(w, "# HELP graph_writer_last_poll_timestamp_seconds Instante da última rodada de polling.")
		fmt.Fprintln(w, "# TYPE graph_writer_last_poll_timestamp_seconds gauge")
		fmt.Fprintf(w, "graph_writer_last_poll_timestamp_seconds %d\n", unixSeconds(snapshot.LastPoll))

		fmt.Fprintln(w, "# HELP graph_writer_last_applied_timestamp_seconds Instante do último evento aplicado.")
		fmt.Fprintln(w, "# TYPE graph_writer_last_applied_timestamp_seconds gauge")
		fmt.Fprintf(w, "graph_writer_last_applied_timestamp_seconds %d\n", unixSeconds(snapshot.LastApplied))

		statsError := 0
		if statsErr != nil {
			statsError = 1
		}
		fmt.Fprintln(w, "# HELP graph_writer_stats_error Indica falha ao consultar o estado no Postgres.")
		fmt.Fprintln(w, "# TYPE graph_writer_stats_error gauge")
		fmt.Fprintf(w, "graph_writer_stats_error %d\n", statsError)

		if statsErr != nil {
			return
		}

		fmt.Fprintln(w, "# HELP graph_writer_event_lag_seconds now()-occurred_at do evento mais antigo não concluído.")
		fmt.Fprintln(w, "# TYPE graph_writer_event_lag_seconds gauge")
		fmt.Fprintf(w, "graph_writer_event_lag_seconds %s\n", formatFloat(stats.Lag.Seconds()))

		fmt.Fprintln(w, "# HELP graph_writer_pending_events Eventos com status pending.")
		fmt.Fprintln(w, "# TYPE graph_writer_pending_events gauge")
		fmt.Fprintf(w, "graph_writer_pending_events %d\n", stats.Pending)

		fmt.Fprintln(w, "# HELP graph_writer_processing_events Eventos com status processing.")
		fmt.Fprintln(w, "# TYPE graph_writer_processing_events gauge")
		fmt.Fprintf(w, "graph_writer_processing_events %d\n", stats.Processing)

		fmt.Fprintln(w, "# HELP graph_writer_failed_events Eventos com status failed (inclui DLQ manual).")
		fmt.Fprintln(w, "# TYPE graph_writer_failed_events gauge")
		fmt.Fprintf(w, "graph_writer_failed_events %d\n", stats.Failed)
	})

	return mux
}

func writeHealthError(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusServiceUnavailable)
	_ = json.NewEncoder(w).Encode(healthResponse{
		Status:   "unavailable",
		Database: "unavailable",
	})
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
