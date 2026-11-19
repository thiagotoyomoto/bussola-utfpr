package registry

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/registry/app"
	"br.edu.utfpr.bussola/api/internal/registry/store"
	"br.edu.utfpr.bussola/api/internal/registry/transport"
)

type Module struct {
	handler *transport.Handler
}

func New(pool *pgxpool.Pool) (*Module, error) {
	if pool == nil {
		return nil, errors.New("registry: pool Postgres é obrigatório")
	}

	repository := store.NewPostgres(pool, nil)
	service := app.NewService(repository)
	return &Module{handler: transport.NewHandler(service)}, nil
}

func (m *Module) Register(mux *http.ServeMux) {
	m.handler.Register(mux)
}

func (m *Module) Routes() http.Handler {
	mux := http.NewServeMux()
	m.Register(mux)
	return mux
}
