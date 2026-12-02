package transport

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/registry/domain"
)

type organizationalUnitQueryService struct {
	Service

	gotQ      string
	gotPage   int
	gotPageSz int
}

func (s *organizationalUnitQueryService) ListOrganizationalUnits(_ context.Context, _ uuid.UUID, q string, page, pageSize int) ([]domain.OrganizationalUnit, error) {
	s.gotQ = q
	s.gotPage = page
	s.gotPageSz = pageSize
	return []domain.OrganizationalUnit{}, nil
}

func TestListOrganizationalUnitsQueryParams(t *testing.T) {
	orgID := uuid.MustParse("018f0a2b-0000-7000-8000-000000000001")
	base := "/registry/v1/organization/" + orgID.String() + "/organizational-unit"

	tests := []struct {
		name       string
		target     string
		wantStatus int
	}{
		{"sem q", base, http.StatusOK},
		{"q simples", base + "?q=dainf", http.StatusOK},
		{"q com espaco", base + "?q=" + strings.ReplaceAll("Dept Info", " ", "%20"), http.StatusOK},
		{"q vazio", base + "?q=", http.StatusOK},
		{"q repetido", base + "?q=a&q=b", http.StatusBadRequest},
		{"q longo", base + "?q=" + strings.Repeat("a", 101), http.StatusBadRequest},
		{"page simples", base + "?page=2", http.StatusOK},
		{"page e page_size", base + "?page=2&page_size=5", http.StatusOK},
		{"page_size sozinho", base + "?page_size=5", http.StatusOK},
		{"q com paginacao", base + "?q=dainf&page=2&page_size=5", http.StatusOK},
		{"page zero", base + "?page=0", http.StatusBadRequest},
		{"page texto", base + "?page=abc", http.StatusBadRequest},
		{"page repetido", base + "?page=1&page=2", http.StatusBadRequest},
		{"page_size zero", base + "?page_size=0", http.StatusBadRequest},
		{"page_size grande", base + "?page_size=101", http.StatusBadRequest},
		{"page_size texto", base + "?page_size=abc", http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &organizationalUnitQueryService{Service: &fakeService{}}
			mux := newTestMux(svc)

			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.target, nil))
			if rec.Code != tt.wantStatus {
				t.Fatalf("GET %s status = %d, esperava %d (body=%s)", tt.target, rec.Code, tt.wantStatus, rec.Body.String())
			}
		})
	}
}

func TestListOrganizationalUnitsForwardsRawQuery(t *testing.T) {
	orgID := uuid.MustParse("018f0a2b-0000-7000-8000-000000000001")
	svc := &organizationalUnitQueryService{Service: &fakeService{}}
	mux := newTestMux(svc)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodGet,
		"/registry/v1/organization/"+orgID.String()+"/organizational-unit?q=DAINF",
		nil,
	))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, esperava %d (body=%s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	if svc.gotQ != "DAINF" {
		t.Fatalf("q repassado = %q, esperava %q", svc.gotQ, "DAINF")
	}
	if body := strings.TrimSpace(rec.Body.String()); body != "[]" {
		t.Fatalf("lista vazia deveria ser [], foi %s", body)
	}
}

func TestListOrganizationalUnitsForwardsPagination(t *testing.T) {
	orgID := uuid.MustParse("018f0a2b-0000-7000-8000-000000000001")
	base := "/registry/v1/organization/" + orgID.String() + "/organizational-unit"

	tests := []struct {
		name       string
		target     string
		wantPage   int
		wantPageSz int
	}{
		{"sem paginacao desliga", base, 0, 0},
		{"page e page_size", base + "?page=2&page_size=5", 2, 5},
		{"page sozinho usa default", base + "?page=3", 3, 20},
		{"page_size sozinho usa default", base + "?page_size=7", 1, 7},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &organizationalUnitQueryService{Service: &fakeService{}}
			mux := newTestMux(svc)

			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.target, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s status = %d, esperava %d (body=%s)", tt.target, rec.Code, http.StatusOK, rec.Body.String())
			}
			if svc.gotPage != tt.wantPage || svc.gotPageSz != tt.wantPageSz {
				t.Fatalf("page/page_size repassados = %d/%d, esperava %d/%d",
					svc.gotPage, svc.gotPageSz, tt.wantPage, tt.wantPageSz)
			}
		})
	}
}
