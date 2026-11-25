package httpapi

import (
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
)

// DefaultAllowedOrigins libera o front-end local (Vite em http://localhost:5173).
var DefaultAllowedOrigins = []string{"http://localhost:5173"}

// Module monta um módulo (auth, registry, search, ...) no roteador raiz.
type Module interface {
	Mount(r chi.Router)
}

// New cria o roteador raiz da API com CORS liberado para os AllowedOrigins.
// Sem argumentos, libera DefaultAllowedOrigins.
func New(allowedOrigins ...string) *chi.Mux {
	if len(allowedOrigins) == 0 {
		allowedOrigins = DefaultAllowedOrigins
	}
	r := chi.NewRouter()
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   allowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token"},
		ExposedHeaders:   []string{"Link"},
		AllowCredentials: true,
		MaxAge:           300,
	}))
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(60 * time.Second))
	return r
}

func Mount(r chi.Router, modules ...Module) {
	for _, m := range modules {
		m.Mount(r)
	}
}
