package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/registry/domain"
)

type organizationalUnitStore struct {
	fakeStore

	calls    int
	gotQuery string
	units    []domain.OrganizationalUnit
}

func (s *organizationalUnitStore) ListOrganizationalUnits(_ context.Context, _ uuid.UUID, query string) ([]domain.OrganizationalUnit, error) {
	s.calls++
	s.gotQuery = query
	return s.units, nil
}

func TestListOrganizationalUnitsForwardsTrimmedQuery(t *testing.T) {
	store := &organizationalUnitStore{}
	service := NewService(store)

	if _, err := service.ListOrganizationalUnits(context.Background(), uuid.New(), "  dainf "); err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if store.calls != 1 {
		t.Fatalf("store chamado %d vezes, esperava 1", store.calls)
	}
	if store.gotQuery != "dainf" {
		t.Fatalf("query = %q, esperava %q", store.gotQuery, "dainf")
	}
}

func TestListOrganizationalUnitsRejectsLongQuery(t *testing.T) {
	store := &organizationalUnitStore{}
	service := NewService(store)

	if _, err := service.ListOrganizationalUnits(context.Background(), uuid.New(), strings.Repeat("a", 101)); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("query longa deveria retornar ErrInvalidInput, foi %v", err)
	}
	if store.calls != 0 {
		t.Fatal("store não deveria ser chamado com query inválida")
	}
}

func TestListOrganizationalUnitsEmptyQueryListsAll(t *testing.T) {
	store := &organizationalUnitStore{}
	service := NewService(store)

	if _, err := service.ListOrganizationalUnits(context.Background(), uuid.New(), "   "); err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if store.calls != 1 || store.gotQuery != "" {
		t.Fatalf("query vazia deveria repassar filtro desativado, foi %q", store.gotQuery)
	}
}
