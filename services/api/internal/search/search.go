package search

import (
	"context"
	"fmt"
	"net/http"

	"br.edu.utfpr.bussola/api/internal/search/domain"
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

	return &Module{
		handler: transport.NewHandler(emptyService{}, cfg.PageSizeDefault),
	}, nil
}

// Register registra as rotas do módulo no mux informado.
func (m *Module) Register(mux *http.ServeMux) {
	m.handler.Register(mux)
}

// emptyService mantém a rota funcional enquanto o cliente Fuseki (task 04) e o
// caso de uso (task 05) não são implementados.
type emptyService struct{}

func (emptyService) Search(context.Context, domain.Filters, domain.Page) (domain.Result, error) {
	return domain.Result{Items: []domain.Professor{}}, nil
}
