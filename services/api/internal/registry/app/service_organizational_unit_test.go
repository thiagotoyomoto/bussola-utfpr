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

	calls     int
	gotQuery  string
	gotPage   int
	gotPageSz int
	units     []domain.OrganizationalUnit
}

func (s *organizationalUnitStore) ListOrganizationalUnits(_ context.Context, _ uuid.UUID, query string, page, pageSize int) ([]domain.OrganizationalUnit, error) {
	s.calls++
	s.gotQuery = query
	s.gotPage = page
	s.gotPageSz = pageSize
	return s.units, nil
}

func TestListOrganizationalUnitsForwardsTrimmedQuery(t *testing.T) {
	store := &organizationalUnitStore{}
	service := NewService(store)

	if _, err := service.ListOrganizationalUnits(context.Background(), uuid.New(), "  dainf ", 0, 0); err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if store.calls != 1 {
		t.Fatalf("store chamado %d vezes, esperava 1", store.calls)
	}
	if store.gotQuery != "dainf" {
		t.Fatalf("query = %q, esperava %q", store.gotQuery, "dainf")
	}
	if store.gotPage != 0 || store.gotPageSz != 0 {
		t.Fatalf("page/page_size = %d/%d, esperava 0/0", store.gotPage, store.gotPageSz)
	}
}

func TestListOrganizationalUnitsRejectsLongQuery(t *testing.T) {
	store := &organizationalUnitStore{}
	service := NewService(store)

	if _, err := service.ListOrganizationalUnits(context.Background(), uuid.New(), strings.Repeat("a", 101), 0, 0); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("query longa deveria retornar ErrInvalidInput, foi %v", err)
	}
	if store.calls != 0 {
		t.Fatal("store não deveria ser chamado com query inválida")
	}
}

func TestListOrganizationalUnitsEmptyQueryListsAll(t *testing.T) {
	store := &organizationalUnitStore{}
	service := NewService(store)

	if _, err := service.ListOrganizationalUnits(context.Background(), uuid.New(), "   ", 0, 0); err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if store.calls != 1 || store.gotQuery != "" {
		t.Fatalf("query vazia deveria repassar filtro desativado, foi %q", store.gotQuery)
	}
}

func TestListOrganizationalUnitsForwardsPagination(t *testing.T) {
	store := &organizationalUnitStore{}
	service := NewService(store)

	if _, err := service.ListOrganizationalUnits(context.Background(), uuid.New(), "", 2, 25); err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if store.gotPage != 2 || store.gotPageSz != 25 {
		t.Fatalf("page/page_size = %d/%d, esperava 2/25", store.gotPage, store.gotPageSz)
	}
}

func TestListOrganizationalUnitsRejectsInvalidPageSize(t *testing.T) {
	for _, pageSize := range []int{0, -1, 101} {
		store := &organizationalUnitStore{}
		service := NewService(store)

		if _, err := service.ListOrganizationalUnits(context.Background(), uuid.New(), "", 1, pageSize); !errors.Is(err, domain.ErrInvalidInput) {
			t.Fatalf("page_size=%d deveria retornar ErrInvalidInput, foi %v", pageSize, err)
		}
		if store.calls != 0 {
			t.Fatalf("store não deveria ser chamado com page_size=%d", pageSize)
		}
	}
}
