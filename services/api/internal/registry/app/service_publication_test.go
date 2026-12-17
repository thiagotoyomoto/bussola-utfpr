package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/registry/domain"
)

type publicationStore struct {
	fakeStore

	listCalls      int
	filtersCalls   int
	gotProfessorID uuid.UUID
	gotFilter      domain.PublicationFilter
	gotLimit       int
	gotOffset      int

	items             []domain.Publication
	total             int
	totalPublications int
	categories        []string
	years             []int
	listErr           error
	filtersErr        error
}

func (s *publicationStore) ListPublications(
	_ context.Context,
	professorID uuid.UUID,
	filter domain.PublicationFilter,
	limit, offset int,
) ([]domain.Publication, int, error) {
	s.listCalls++
	s.gotProfessorID = professorID
	s.gotFilter = filter
	s.gotLimit = limit
	s.gotOffset = offset
	return s.items, s.total, s.listErr
}

func (s *publicationStore) ListPublicationFilters(
	_ context.Context,
	professorID uuid.UUID,
) (int, []string, []int, error) {
	s.filtersCalls++
	s.gotProfessorID = professorID
	return s.totalPublications, s.categories, s.years, s.filtersErr
}

func TestListPublicationsForwardsFiltersAndPagination(t *testing.T) {
	store := &publicationStore{
		items: []domain.Publication{
			{ID: uuid.New(), Category: "Artigos completos publicados em periódicos", Title: "Dados abertos"},
		},
		total:             12,
		totalPublications: 76,
		categories:        []string{"Artigos completos publicados em periódicos"},
		years:             []int{2025, 2020},
	}
	service := NewService(store)
	professorID := uuid.New()
	yearMin := 2020
	yearMax := 2024

	page, err := service.ListPublications(
		context.Background(),
		professorID,
		"  dados abertos  ",
		[]string{
			"  Artigos completos publicados em periódicos  ",
			"",
			"Resumos",
			"Resumos",
		},
		&yearMin,
		&yearMax,
		2,
		10,
	)
	if err != nil {
		t.Fatalf("ListPublications() error = %v", err)
	}
	if store.listCalls != 1 || store.filtersCalls != 1 {
		t.Fatalf("chamadas = list %d/filters %d, esperava 1/1", store.listCalls, store.filtersCalls)
	}
	if store.gotProfessorID != professorID {
		t.Fatalf("professor_id = %s, esperava %s", store.gotProfessorID, professorID)
	}
	if store.gotFilter.Query != "dados abertos" {
		t.Fatalf("query = %q", store.gotFilter.Query)
	}
	if len(store.gotFilter.Categories) != 2 ||
		store.gotFilter.Categories[0] != "Artigos completos publicados em periódicos" ||
		store.gotFilter.Categories[1] != "Resumos" {
		t.Fatalf("categories = %v", store.gotFilter.Categories)
	}
	if store.gotFilter.YearMin == nil || *store.gotFilter.YearMin != 2020 {
		t.Fatalf("year_min = %v, esperava 2020", store.gotFilter.YearMin)
	}
	if store.gotFilter.YearMax == nil || *store.gotFilter.YearMax != 2024 {
		t.Fatalf("year_max = %v, esperava 2024", store.gotFilter.YearMax)
	}
	if store.gotLimit != 10 || store.gotOffset != 10 {
		t.Fatalf("limit/offset = %d/%d, esperava 10/10", store.gotLimit, store.gotOffset)
	}
	if page.Total != 12 || page.TotalPublications != 76 || page.Page != 2 || page.PageSize != 10 {
		t.Fatalf("página = %+v", page)
	}
	if len(page.Items) != 1 || len(page.Categories) != 1 || len(page.Years) != 2 {
		t.Fatalf("resultado inesperado: %+v", page)
	}
}

func TestListPublicationsNormalizesNilSlices(t *testing.T) {
	store := &publicationStore{}
	service := NewService(store)

	page, err := service.ListPublications(
		context.Background(),
		uuid.New(),
		"",
		nil,
		nil,
		nil,
		1,
		20,
	)
	if err != nil {
		t.Fatalf("ListPublications() error = %v", err)
	}
	if page.Items == nil {
		t.Fatal("Items deveria ser [] em vez de nil")
	}
	if page.Categories == nil {
		t.Fatal("Categories deveria ser [] em vez de nil")
	}
	if page.Years == nil {
		t.Fatal("Years deveria ser [] em vez de nil")
	}
}

func TestListPublicationsValidation(t *testing.T) {
	id := uuid.New()
	longQuery := strings.Repeat("a", 201)
	longCategory := strings.Repeat("a", 256)
	tooOld := 1899
	tooNew := 2101
	yearMin := 2024
	yearMax := 2020

	tests := []struct {
		name       string
		id         uuid.UUID
		query      string
		categories []string
		yearMin    *int
		yearMax    *int
		page       int
		pageSize   int
	}{
		{"professor vazio", uuid.Nil, "", nil, nil, nil, 1, 20},
		{"page zero", id, "", nil, nil, nil, 0, 20},
		{"page_size zero", id, "", nil, nil, nil, 1, 0},
		{"page_size acima do máximo", id, "", nil, nil, nil, 1, 101},
		{"q longa", id, longQuery, nil, nil, nil, 1, 20},
		{"category longa", id, "", []string{longCategory}, nil, nil, 1, 20},
		{"ano mínimo antigo", id, "", nil, &tooOld, nil, 1, 20},
		{"ano máximo antigo", id, "", nil, nil, &tooOld, 1, 20},
		{"ano mínimo futuro", id, "", nil, &tooNew, nil, 1, 20},
		{"ano máximo futuro", id, "", nil, nil, &tooNew, 1, 20},
		{"intervalo invertido", id, "", nil, &yearMin, &yearMax, 1, 20},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &publicationStore{}
			service := NewService(store)

			_, err := service.ListPublications(
				context.Background(), tt.id, tt.query, tt.categories, tt.yearMin, tt.yearMax, tt.page, tt.pageSize,
			)
			if !errors.Is(err, domain.ErrInvalidInput) {
				t.Fatalf("erro = %v, esperava ErrInvalidInput", err)
			}
			if store.listCalls != 0 || store.filtersCalls != 0 {
				t.Fatal("store não deveria ser chamado com entrada inválida")
			}
		})
	}
}

func TestListPublicationsPropagatesStoreErrors(t *testing.T) {
	wantErr := errors.New("falha")
	service := NewService(&publicationStore{listErr: wantErr})

	if _, err := service.ListPublications(
		context.Background(), uuid.New(), "", nil, nil, nil, 1, 20,
	); !errors.Is(err, wantErr) {
		t.Fatalf("erro = %v, esperava %v", err, wantErr)
	}

	service = NewService(&publicationStore{filtersErr: wantErr})
	if _, err := service.ListPublications(
		context.Background(), uuid.New(), "", nil, nil, nil, 1, 20,
	); !errors.Is(err, wantErr) {
		t.Fatalf("erro de filtros = %v, esperava %v", err, wantErr)
	}
}
