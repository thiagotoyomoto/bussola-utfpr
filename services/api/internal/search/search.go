package search

import (
	"fmt"
	"net/http"

	"br.edu.utfpr.bussola/api/internal/search/app"
	"br.edu.utfpr.bussola/api/internal/search/graph"
	"br.edu.utfpr.bussola/api/internal/search/transport"
)

// Module é a raiz de composição do módulo de busca.
type Module struct {
	handler *transport.Handler
}

// New monta o módulo a partir da configuração. O Fuseki não é contactado
// durante a inicialização.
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

// Register registra as rotas do módulo no mux informado.
func (m *Module) Register(mux *http.ServeMux) {
	m.handler.Register(mux)
}
