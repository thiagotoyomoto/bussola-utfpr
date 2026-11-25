package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"br.edu.utfpr.bussola/api/internal/registry/domain"
)

func TestNormalizeKnowledgeAreaQuery(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"vazio", "", ""},
		{"brancos", "   ", ""},
		{"minusculas", "ciencia", "ciencia"},
		{"acentos e caixa", "Ciências Exatas", "ciencias-exatas"},
		{"hierarquico com espacos", "Ciências Exatas / Ciência", "ciencias-exatas/ciencia"},
		{"segmentos vazios", "a//b", "a/b"},
		{"barra final", "engenharia/", "engenharia"},
		{"so simbolos", "!!!", ""},
		{"hifen preservado", "ciencia-da-computacao", "ciencia-da-computacao"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := normalizeKnowledgeAreaQuery(tt.input); got != tt.want {
				t.Fatalf("normalizeKnowledgeAreaQuery(%q) = %q, esperava %q", tt.input, got, tt.want)
			}
		})
	}
}

type knowledgeAreaStore struct {
	fakeStore

	calls    int
	gotQuery string
	items    []domain.KnowledgeArea
	total    int
}

func (s *knowledgeAreaStore) ListKnowledgeAreas(_ context.Context, _, _ int, query string) ([]domain.KnowledgeArea, int, error) {
	s.calls++
	s.gotQuery = query
	return s.items, s.total, nil
}

func TestListKnowledgeAreasForwardsNormalizedQuery(t *testing.T) {
	store := &knowledgeAreaStore{}
	service := NewService(store)

	if _, err := service.ListKnowledgeAreas(context.Background(), 1, 20, "Ciência da Computação"); err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if store.calls != 1 {
		t.Fatalf("store chamado %d vezes, esperava 1", store.calls)
	}
	if store.gotQuery != "ciencia-da-computacao" {
		t.Fatalf("query = %q, esperava %q", store.gotQuery, "ciencia-da-computacao")
	}
}

func TestListKnowledgeAreasRejectsLongQuery(t *testing.T) {
	store := &knowledgeAreaStore{}
	service := NewService(store)

	if _, err := service.ListKnowledgeAreas(context.Background(), 1, 20, strings.Repeat("a", 101)); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("query longa deveria retornar ErrInvalidInput, foi %v", err)
	}
	if store.calls != 0 {
		t.Fatal("store não deveria ser chamado com query inválida")
	}
}

func TestListKnowledgeAreasSymbolsOnlyReturnsEmpty(t *testing.T) {
	store := &knowledgeAreaStore{}
	service := NewService(store)

	page, err := service.ListKnowledgeAreas(context.Background(), 2, 10, "!!!")
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if page.Total != 0 || len(page.Items) != 0 {
		t.Fatalf("esperava página vazia, foi %+v", page)
	}
	if page.Page != 2 || page.PageSize != 10 {
		t.Fatalf("paginação não preservada: %+v", page)
	}
	if store.calls != 0 {
		t.Fatal("store não deveria ser chamado quando a query normaliza para vazio")
	}
}
