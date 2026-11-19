package search

import (
	"fmt"

	"github.com/go-chi/chi/v5"

	"br.edu.utfpr.bussola/api/internal/search/app"
	"br.edu.utfpr.bussola/api/internal/search/graph"
	"br.edu.utfpr.bussola/api/internal/search/transport"
)

type Module struct {
	handler *transport.Handler
}

func New(cfg Config) (*Module, error) {
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("search: configuração inválida: %w", err)
	}

	fuseki, err := graph.NewFuseki(graph.Config{
		QueryURL:        cfg.FusekiQueryURL,
		Username:        cfg.FusekiUsername,
		Password:        cfg.FusekiPassword,
		Graph:           cfg.Graph,
		Timeout:         cfg.Timeout,
		PageSizeDefault: cfg.PageSizeDefault,
		PageSizeMax:     cfg.PageSizeMax,
		AcademicTerm:    cfg.AcademicTerm,
	})
	if err != nil {
		return nil, fmt.Errorf("search: grafo inválido: %w", err)
	}

	service := app.NewService(fuseki, app.Config{
		PageSizeDefault: cfg.PageSizeDefault,
		PageSizeMax:     cfg.PageSizeMax,
	})

	return &Module{
		handler: transport.NewHandler(service, cfg.PageSizeDefault),
	}, nil
}

// Mount registra as rotas do módulo search (/search/v1) no roteador
// compartilhado. É o ponto de integração do monolito.
func (m *Module) Mount(r chi.Router) {
	m.handler.Register(r)
}

// Register é um alias de Mount para conveniência.
func (m *Module) Register(r chi.Router) {
	m.Mount(r)
}

// Routes devolve um roteador standalone do módulo search, para rodar
// como microsserviço sem mudar código.
func (m *Module) Routes() chi.Router {
	return m.handler.Routes()
}
