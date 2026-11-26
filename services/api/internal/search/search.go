package search

import (
	"fmt"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/search/app"
	"br.edu.utfpr.bussola/api/internal/search/domain"
	"br.edu.utfpr.bussola/api/internal/search/graph"
	searchpostgres "br.edu.utfpr.bussola/api/internal/search/postgres"
	"br.edu.utfpr.bussola/api/internal/search/transport"
)

type Module struct {
	handler *transport.Handler
}

// New compõe o módulo. O pool é usado apenas pelo filtro publication.title
// (consulta BM25); sem o parâmetro a busca continua exclusivamente no grafo.
// Um pool nil é aceito para manter o módulo utilizável sem Postgres (o filtro
// responde 503 quando usado).
func New(cfg Config, pool *pgxpool.Pool) (*Module, error) {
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

	var publicationTitles domain.PublicationTitleStore
	if pool != nil {
		store, err := searchpostgres.NewPublicationTitleStore(pool, searchpostgres.Config{
			Timeout:    cfg.PublicationTitleTimeout,
			MaxMatches: cfg.PublicationTitleMaxMatches,
		})
		if err != nil {
			return nil, fmt.Errorf("search: store de publicações inválido: %w", err)
		}
		publicationTitles = store
	}

	service := app.NewService(fuseki, app.Config{
		PageSizeDefault:   cfg.PageSizeDefault,
		PageSizeMax:       cfg.PageSizeMax,
		PublicationTitles: publicationTitles,
	})

	return &Module{
		handler: transport.NewHandler(service, cfg.PageSizeDefault),
	}, nil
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
