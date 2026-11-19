package registry

import (
	"errors"

	"github.com/go-chi/chi/v5"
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

// Mount registra as rotas do módulo registry (/registry/v1/...) no
// roteador compartilhado. É o ponto de integração do monolito.
func (m *Module) Mount(r chi.Router) {
	m.handler.Register(r)
}

// Register é um alias de Mount para conveniência.
func (m *Module) Register(r chi.Router) {
	m.Mount(r)
}

// Routes devolve um roteador standalone do módulo registry, para rodar
// como microsserviço sem mudar código.
func (m *Module) Routes() chi.Router {
	return m.handler.Routes()
}
