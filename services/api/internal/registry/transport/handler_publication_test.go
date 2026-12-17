package transport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/registry/domain"
)

type publicationQueryService struct {
	Service

	gotProfessorID uuid.UUID
	gotQuery       string
	gotCategories  []string
	gotYearMin     *int
	gotYearMax     *int
	gotPage        int
	gotPageSize    int
	page           domain.PublicationPage
	err            error
}

func (s *publicationQueryService) ListPublications(
	_ context.Context,
	professorID uuid.UUID,
	query string,
	categories []string,
	yearMin, yearMax *int,
	page, pageSize int,
) (domain.PublicationPage, error) {
	s.gotProfessorID = professorID
	s.gotQuery = query
	s.gotCategories = categories
	s.gotYearMin = yearMin
	s.gotYearMax = yearMax
	s.gotPage = page
	s.gotPageSize = pageSize
	if s.err != nil {
		return domain.PublicationPage{}, s.err
	}
	return s.page, nil
}

func TestListPublicationsQueryParams(t *testing.T) {
	base := "/registry/v1/professor/" + professorID.String() + "/publication"
	tests := []struct {
		name       string
		target     string
		wantStatus int
	}{
		{"sem filtros", base, http.StatusOK},
		{"q", base + "?q=dados%20abertos", http.StatusOK},
		{"q vazio", base + "?q=", http.StatusOK},
		{"q repetido", base + "?q=a&q=b", http.StatusBadRequest},
		{"q longo", base + "?q=" + strings.Repeat("a", 201), http.StatusBadRequest},
		{"category", base + "?category=Artigos%20completos", http.StatusOK},
		{"category vazia", base + "?category=", http.StatusOK},
		{"category repetida", base + "?category=a&category=b", http.StatusOK},
		{"category longa", base + "?category=" + strings.Repeat("a", 256), http.StatusBadRequest},
		{"year_min", base + "?year_min=2020", http.StatusOK},
		{"year_min vazio", base + "?year_min=", http.StatusOK},
		{"year_min texto", base + "?year_min=abc", http.StatusBadRequest},
		{"year_min antigo", base + "?year_min=1899", http.StatusBadRequest},
		{"year_min futuro", base + "?year_min=2101", http.StatusBadRequest},
		{"year_min repetido", base + "?year_min=2020&year_min=2021", http.StatusBadRequest},
		{"year_max", base + "?year_max=2024", http.StatusOK},
		{"year_max vazio", base + "?year_max=", http.StatusOK},
		{"year_max texto", base + "?year_max=abc", http.StatusBadRequest},
		{"year_max antigo", base + "?year_max=1899", http.StatusBadRequest},
		{"year_max futuro", base + "?year_max=2101", http.StatusBadRequest},
		{"year_max repetido", base + "?year_max=2024&year_max=2025", http.StatusBadRequest},
		{"page e page_size", base + "?page=2&page_size=5", http.StatusOK},
		{"page inválida", base + "?page=0", http.StatusBadRequest},
		{"page_size inválido", base + "?page_size=101", http.StatusBadRequest},
		{"page_size repetido", base + "?page_size=5&page_size=10", http.StatusBadRequest},
		{"professor inválido", "/registry/v1/professor/not-a-uuid/publication", http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &publicationQueryService{Service: &fakeService{}}
			mux := newTestMux(svc)

			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.target, nil))
			if rec.Code != tt.wantStatus {
				t.Fatalf("GET %s status = %d, esperava %d (body=%s)", tt.target, rec.Code, tt.wantStatus, rec.Body.String())
			}
		})
	}
}

func TestListPublicationsForwardsFiltersAndSerializesResponse(t *testing.T) {
	year := 2024
	doi := "http://dx.doi.org/10.1234/abc"
	createdAt := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	svc := &publicationQueryService{
		Service: &fakeService{},
		page: domain.PublicationPage{
			Items: []domain.Publication{
				{
					ID:          uuid.New(),
					ProfessorID: professorID,
					Category:    "Artigos completos publicados em periódicos",
					Title:       "Dados abertos",
					Details:     "BERARDI, R. Dados abertos. 2024.",
					Year:        &year,
					DOI:         &doi,
					CreatedAt:   createdAt,
				},
			},
			Total:             3,
			TotalPublications: 76,
			Page:              2,
			PageSize:          5,
			Categories:        []string{"Artigos completos publicados em periódicos"},
			Years:             []int{2025, 2024, 2020},
		},
	}
	mux := newTestMux(svc)

	target := "/registry/v1/professor/" + professorID.String() +
		"/publication?q=dados%20abertos&category=Artigos%20completos&category=Resumos&year_min=2020&year_max=2024&page=2&page_size=5"
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, esperava 200 (body=%s)", rec.Code, rec.Body.String())
	}
	if svc.gotProfessorID != professorID {
		t.Fatalf("professor_id = %s, esperava %s", svc.gotProfessorID, professorID)
	}
	if svc.gotQuery != "dados abertos" {
		t.Fatalf("q = %q, esperava %q", svc.gotQuery, "dados abertos")
	}
	if len(svc.gotCategories) != 2 || svc.gotCategories[0] != "Artigos completos" || svc.gotCategories[1] != "Resumos" {
		t.Fatalf("category = %v, esperava [Artigos completos Resumos]", svc.gotCategories)
	}
	if svc.gotYearMin == nil || *svc.gotYearMin != 2020 {
		t.Fatalf("year_min = %v, esperava 2020", svc.gotYearMin)
	}
	if svc.gotYearMax == nil || *svc.gotYearMax != 2024 {
		t.Fatalf("year_max = %v, esperava 2024", svc.gotYearMax)
	}
	if svc.gotPage != 2 || svc.gotPageSize != 5 {
		t.Fatalf("page/page_size = %d/%d, esperava 2/5", svc.gotPage, svc.gotPageSize)
	}

	var body publicationListResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Meta.Page != 2 || body.Meta.PageSize != 5 || body.Meta.Total != 3 {
		t.Fatalf("meta = %+v", body.Meta)
	}
	if body.TotalPublications != 76 {
		t.Fatalf("total_publications = %d, esperava 76", body.TotalPublications)
	}
	if len(body.Filters.Categories) != 1 || len(body.Filters.Years) != 3 {
		t.Fatalf("filters = %+v", body.Filters)
	}
	if len(body.Data) != 1 {
		t.Fatalf("data len = %d, esperava 1", len(body.Data))
	}
	if body.Data[0].Title != "Dados abertos" || body.Data[0].Category != "Artigos completos publicados em periódicos" {
		t.Fatalf("publicação = %+v", body.Data[0])
	}
	if body.Data[0].Year == nil || *body.Data[0].Year != 2024 {
		t.Fatalf("ano = %v", body.Data[0].Year)
	}
	if body.Data[0].DOI == nil || *body.Data[0].DOI != doi {
		t.Fatalf("doi = %v", body.Data[0].DOI)
	}
}

func TestListPublicationsEmptyResponseUsesEmptyArrays(t *testing.T) {
	svc := &publicationQueryService{
		Service: &fakeService{},
		page: domain.PublicationPage{
			Items:    []domain.Publication{},
			Total:    0,
			Page:     1,
			PageSize: 20,
		},
	}
	mux := newTestMux(svc)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodGet,
		"/registry/v1/professor/"+professorID.String()+"/publication",
		nil,
	))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, esperava 200 (body=%s)", rec.Code, rec.Body.String())
	}
	raw := rec.Body.String()
	for _, fragment := range []string{`"data":[]`, `"categories":[]`, `"years":[]`} {
		if !strings.Contains(raw, fragment) {
			t.Fatalf("resposta não contém %s: %s", fragment, raw)
		}
	}
}

func TestListPublicationsMapsNotFound(t *testing.T) {
	svc := &publicationQueryService{
		Service: &fakeService{},
		err:     domain.ErrNotFound,
	}
	mux := newTestMux(svc)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(
		http.MethodGet,
		"/registry/v1/professor/"+professorID.String()+"/publication",
		nil,
	))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, esperava 404 (body=%s)", rec.Code, rec.Body.String())
	}
}
