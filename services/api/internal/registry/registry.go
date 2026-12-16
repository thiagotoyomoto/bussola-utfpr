package registry

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/registry/app"
	"br.edu.utfpr.bussola/api/internal/registry/store"
	"br.edu.utfpr.bussola/api/internal/registry/transport"
)

type Module struct {
	handler *transport.Handler
}

func New(pool *pgxpool.Pool, authenticate ...func(http.Handler) http.Handler) (*Module, error) {
	if pool == nil {
		return nil, errors.New("registry: pool Postgres é obrigatório")
	}

	repository := store.NewPostgres(pool, nil)
	service := app.NewService(repository)
	return &Module{handler: transport.NewHandler(service, authenticate...)}, nil
}

func (m *Module) Mount(r chi.Router) {
	m.handler.Register(r)
}

func (m *Module) Register(r chi.Router) {
	m.Mount(r)
}

func (m *Module) Routes() chi.Router {
	return m.handler.Routes()
}
