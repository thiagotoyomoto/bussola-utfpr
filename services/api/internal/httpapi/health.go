package httpapi

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
)

type Health struct {
	Ping func(ctx context.Context) error
}

func (h Health) Mount(r chi.Router) {
	r.Get("/healthz", h.healthz)
	r.Get("/readyz", h.readyz)
}

func (h Health) Routes() chi.Router {
	r := New()
	h.Mount(r)
	return r
}

func (h Health) healthz(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}

func (h Health) readyz(w http.ResponseWriter, r *http.Request) {
	if h.Ping != nil {
		if err := h.Ping(r.Context()); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
	}
	w.WriteHeader(http.StatusOK)
}
