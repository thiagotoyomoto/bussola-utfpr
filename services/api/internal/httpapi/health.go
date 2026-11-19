package httpapi

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
)

// Health é o módulo de sondas. Mantido separado dos módulos de negócio
// para que cada microsserviço possa expor /healthz e /readyz reutilizando
// o mesmo código.
type Health struct {
	// Ping verifica dependências (ex.: Postgres). Se nil, /readyz sempre
	// responde 200.
	Ping func(ctx context.Context) error
}

// Mount registra /healthz e /readyz no roteador compartilhado.
func (h Health) Mount(r chi.Router) {
	r.Get("/healthz", h.healthz)
	r.Get("/readyz", h.readyz)
}

// Routes devolve um roteador standalone só com as sondas.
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
