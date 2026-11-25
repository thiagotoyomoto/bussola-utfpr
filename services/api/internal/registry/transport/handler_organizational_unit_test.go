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

	gotQ string
}

func (s *organizationalUnitQueryService) ListOrganizationalUnits(_ context.Context, _ uuid.UUID, q string) ([]domain.OrganizationalUnit, error) {
	s.gotQ = q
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
