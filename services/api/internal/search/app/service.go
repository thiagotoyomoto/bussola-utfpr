package app

import (
	"context"
	"fmt"
	"strconv"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/search/domain"
)

const (
	defaultPageSize    = 20
	defaultPageSizeMax = 100

	maxKnowledgeAreas      = 20
	maxOrganizations       = 20
	maxOrganizationalUnits = 20
)

type Config struct {
	PageSizeDefault int
	PageSizeMax     int
}

type SearchInput struct {
	KnowledgeAreas      []string
	Available           string
	Organizations       []string
	OrganizationalUnits []string
	Page                string
	PageSize            string
}

type Service struct {
	graph           domain.Graph
	pageSizeDefault int
	pageSizeMax     int
}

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

func (s *Service) SearchGraph(ctx context.Context, input SearchInput) (domain.Result, error) {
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

	if hasEntityFilters(filters) {
		filterGraph, err := s.graph.ResolveFilterGraph(ctx, filters, result.Items)
		if err != nil {
			return domain.Result{}, err
		}
		result.FilterGraph = filterGraph
	}
	return result, nil
}

func hasEntityFilters(filters domain.Filters) bool {
	return len(filters.KnowledgeAreas) > 0 ||
		len(filters.Organization) > 0 ||
		len(filters.OrganizationalUnits) > 0
}

func (s *Service) build(input SearchInput) (domain.Filters, domain.Page, error) {
	filters := domain.Filters{}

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

	if len(input.Organizations) > maxOrganizations {
		return domain.Filters{}, domain.Page{}, fmt.Errorf(
			"%w: organization aceita no máximo %d valores",
			domain.ErrInvalidInput, maxOrganizations,
		)
	}
	if len(input.Organizations) > 0 {
		filters.Organization = make([]uuid.UUID, 0, len(input.Organizations))
		for _, raw := range input.Organizations {
			id, err := parseUUID("organization", raw)
			if err != nil {
				return domain.Filters{}, domain.Page{}, err
			}
			filters.Organization = append(filters.Organization, id)
		}
	}

	if len(input.OrganizationalUnits) > maxOrganizationalUnits {
		return domain.Filters{}, domain.Page{}, fmt.Errorf(
			"%w: organizational_unit aceita no máximo %d valores",
			domain.ErrInvalidInput, maxOrganizationalUnits,
		)
	}
	if len(input.OrganizationalUnits) > 0 {
		filters.OrganizationalUnits = make([]uuid.UUID, 0, len(input.OrganizationalUnits))
		for _, raw := range input.OrganizationalUnits {
			id, err := parseUUID("organizational_unit", raw)
			if err != nil {
				return domain.Filters{}, domain.Page{}, err
			}
			filters.OrganizationalUnits = append(filters.OrganizationalUnits, id)
		}
	}

	page, err := s.parsePage(input.Page, input.PageSize)
	if err != nil {
		return domain.Filters{}, domain.Page{}, err
	}

	return filters, page, nil
}

func parseUUID(field, raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil || id == uuid.Nil {
		return uuid.Nil, fmt.Errorf("%w: %s deve ser um UUID canônico", domain.ErrInvalidInput, field)
	}
	return id, nil
}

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
