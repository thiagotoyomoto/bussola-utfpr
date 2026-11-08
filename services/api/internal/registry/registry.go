// Package registry é a raiz de composição do módulo de cadastro (registry).
//
// O módulo é dono das tabelas de organizações, unidades organizacionais,
// tipos de unidade organizacional, professores, disponibilidade de orientação
// de TCC e temas de TCC. As camadas seguem o padrão dos demais módulos:
//
//	domain/      entidades, erros e portas (interfaces)
//	app/         casos de uso e validação (depende só de domain)
//	store/       adapter Postgres
//	transport/   handlers HTTP
//
// Nenhum outro módulo acessa as tabelas do registry por SQL; a integração deve
// passar pela API HTTP (ou por uma porta pública adicionada aqui no futuro).
package registry

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/registry/app"
	"br.edu.utfpr.bussola/api/internal/registry/store"
	"br.edu.utfpr.bussola/api/internal/registry/transport"
)

// Module é a raiz de composição do módulo.
type Module struct {
	handler *transport.Handler
}

// New monta o módulo com o pool Postgres informado.
func New(pool *pgxpool.Pool) (*Module, error) {
	if pool == nil {
		return nil, errors.New("registry: pool Postgres é obrigatório")
	}

	repository := store.NewPostgres(pool, nil)
	service := app.NewService(repository)
	return &Module{handler: transport.NewHandler(service)}, nil
}

// Register registra as rotas do módulo no mux informado.
func (m *Module) Register(mux *http.ServeMux) {
	m.handler.Register(mux)
}

// Routes devolve um mux apenas com as rotas do módulo (útil em testes).
func (m *Module) Routes() http.Handler {
	mux := http.NewServeMux()
	m.Register(mux)
	return mux
}
