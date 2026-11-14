// Package app contém o caso de uso do módulo de busca. Depende apenas da porta
// domain.Graph, sem conhecer HTTP nem o Fuseki.
package app

import (
	"context"
	"fmt"
	"strconv"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/graph_events"
	"br.edu.utfpr.bussola/api/internal/search/domain"
)

const (
	defaultPageSize    = 20
	defaultPageSizeMax = 100

	// maxKnowledgeAreas é o limite de áreas aceito por requisição. Os valores
	// são combinados com OR pelo adapter.
	maxKnowledgeAreas = 20
)

// Config reúne os limites de paginação aplicados pelo caso de uso. Os valores
// vêm da configuração do módulo na composição.
type Config struct {
	PageSizeDefault int
	PageSizeMax     int
}

// SearchInput reúne os filtros crus recebidos pelo transporte, ainda como
// strings. O caso de uso é responsável por validar e normalizar cada campo.
type SearchInput struct {
	Name           string
	KnowledgeAreas []string
	Available      string
	Institution    string
	Organization   string
	Page           string
	PageSize       string
}

// Service valida os filtros e orquestra a consulta à porta Graph.
type Service struct {
	graph           domain.Graph
	pageSizeDefault int
	pageSizeMax     int
}

// NewService monta o caso de uso com a porta de grafo e os limites de
// paginação informados. Limites ausentes ou inválidos caem nos defaults para
// manter a composição tolerante; a validação estrita da configuração acontece
// no boot do módulo.
func NewService(graph domain.Graph, cfg Config) *Service {
	max := cfg.PageSizeMax
	if max < 1 {
		max = defaultPageSizeMax
	}

	pageSize := cfg.PageSizeDefault
	if pageSize < 1 {
		pageSize = defaultPageSize
	}
	if pageSize > max {
		pageSize = max
	}

	return &Service{
		graph:           graph,
		pageSizeDefault: pageSize,
		pageSizeMax:     max,
	}
}

// Search valida e normaliza os filtros crus e consulta o grafo. Entradas
// inválidas devolvem domain.ErrInvalidInput antes de qualquer chamada ao
// grafo.
func (s *Service) Search(ctx context.Context, input SearchInput) (domain.Result, error) {
	filters, page, err := s.build(input)
	if err != nil {
		return domain.Result{}, err
	}

	result, err := s.graph.SearchProfessors(ctx, filters, page)
	if err != nil {
		return domain.Result{}, err
	}
	if result.Items == nil {
		result.Items = []domain.Professor{}
	}
	return result, nil
}

// build converte os filtros crus em domain.Filters/domain.Page. A ordem das
// áreas é preservada: o builder as combina com OR.
func (s *Service) build(input SearchInput) (domain.Filters, domain.Page, error) {
	filters := domain.Filters{
		// Nome vazio ou só com espaços é ignorado pela normalização.
		Name: graph_events.NormalizePersonName(input.Name),
	}

	if len(input.KnowledgeAreas) > maxKnowledgeAreas {
		return domain.Filters{}, domain.Page{}, fmt.Errorf(
			"%w: knowledge_area aceita no máximo %d valores",
			domain.ErrInvalidInput, maxKnowledgeAreas,
		)
	}
	if len(input.KnowledgeAreas) > 0 {
		filters.KnowledgeAreas = make([]uuid.UUID, 0, len(input.KnowledgeAreas))
		for _, raw := range input.KnowledgeAreas {
			id, err := parseUUID("knowledge_area", raw)
			if err != nil {
				return domain.Filters{}, domain.Page{}, err
			}
			filters.KnowledgeAreas = append(filters.KnowledgeAreas, id)
		}
	}

	available, err := parseAvailable(input.Available)
	if err != nil {
		return domain.Filters{}, domain.Page{}, err
	}
	filters.Available = available

	if input.Institution != "" {
		id, err := parseUUID("institution", input.Institution)
		if err != nil {
			return domain.Filters{}, domain.Page{}, err
		}
		filters.Institution = &id
	}

	if input.Organization != "" {
		id, err := parseUUID("organization", input.Organization)
		if err != nil {
			return domain.Filters{}, domain.Page{}, err
		}
		filters.Organization = &id
	}

	page, err := s.parsePage(input.Page, input.PageSize)
	if err != nil {
		return domain.Filters{}, domain.Page{}, err
	}

	return filters, page, nil
}

// parseUUID aceita apenas UUIDs canônicos. IRIs, slugs, UUIDs nulos e texto
// livre são rejeitados com ErrInvalidInput.
func parseUUID(field, raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil || id == uuid.Nil {
		return uuid.Nil, fmt.Errorf("%w: %s deve ser um UUID canônico", domain.ErrInvalidInput, field)
	}
	return id, nil
}

// parseAvailable converte o booleano cru. Vazio significa filtro ausente.
func parseAvailable(raw string) (*bool, error) {
	if raw == "" {
		return nil, nil
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: available deve ser true ou false", domain.ErrInvalidInput)
	}
	return &value, nil
}

// parsePage aplica os defaults e valida page/page_size. Valores fora da faixa
// retornam ErrInvalidInput.
func (s *Service) parsePage(rawPage, rawPageSize string) (domain.Page, error) {
	page := domain.Page{Page: 1, PageSize: s.pageSizeDefault}

	if rawPage != "" {
		value, err := strconv.Atoi(rawPage)
		if err != nil || value < 1 {
			return domain.Page{}, fmt.Errorf("%w: page deve ser um inteiro maior ou igual a 1", domain.ErrInvalidInput)
		}
		page.Page = value
	}

	if rawPageSize != "" {
		value, err := strconv.Atoi(rawPageSize)
		if err != nil || value < 1 || value > s.pageSizeMax {
			return domain.Page{}, fmt.Errorf(
				"%w: page_size deve ser um inteiro entre 1 e %d",
				domain.ErrInvalidInput, s.pageSizeMax,
			)
		}
		page.PageSize = value
	}

	return page, nil
}
