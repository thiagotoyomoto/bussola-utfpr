package graph

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/search/domain"
)

const integrationGraph = "urn:bussola:test-search"

var (
	integrationCampus = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-aaaaaaaaaaaa")
	integrationAna    = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-555555555555")
)

func TestFusekiIntegration(t *testing.T) {
	baseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("TEST_FUSEKI_URL")), "/")
	if baseURL == "" {
		t.Skip("TEST_FUSEKI_URL não definido; pulando teste de integração com Fuseki")
	}

	username, password := integrationCredentials()
	client := &http.Client{Timeout: 15 * time.Second}

	loadIntegrationFixture(t, client, baseURL, username, password)
	t.Cleanup(func() {
		deleteIntegrationGraph(t, client, baseURL, username, password)
	})

	override := term
	fuseki, err := NewFuseki(Config{
		QueryURL:     baseURL + "/query",
		Username:     username,
		Password:     password,
		Graph:        integrationGraph,
		Timeout:      10 * time.Second,
		AcademicTerm: &override,
	})
	if err != nil {
		t.Fatalf("NewFuseki erro = %v", err)
	}

	t.Run("area pai retorna professores de areas filhas", func(t *testing.T) {

		result := integrationSearch(t, fuseki, domain.Filters{KnowledgeAreas: []uuid.UUID{areaB}}, domain.Page{Page: 1, PageSize: 20})
		requireIntegrationTotal(t, result, 3)
		requireIntegrationProfessor(t, result, professorA)
		requireIntegrationProfessor(t, result, integrationAna)
		requireIntegrationProfessor(t, result, professorB)
	})

	t.Run("multiplas areas usam OR", func(t *testing.T) {
		onlyChild := integrationSearch(t, fuseki, domain.Filters{KnowledgeAreas: []uuid.UUID{areaA}}, domain.Page{Page: 1, PageSize: 20})
		requireIntegrationTotal(t, onlyChild, 2)
		requireIntegrationProfessor(t, onlyChild, professorA)
		requireIntegrationProfessor(t, onlyChild, integrationAna)
		requireIntegrationAbsent(t, onlyChild, professorB)

		union := integrationSearch(t, fuseki, domain.Filters{KnowledgeAreas: []uuid.UUID{areaA, areaB}}, domain.Page{Page: 1, PageSize: 20})
		requireIntegrationTotal(t, union, 3)
		requireIntegrationProfessor(t, union, professorA)
		requireIntegrationProfessor(t, union, professorB)
		requireIntegrationProfessor(t, union, integrationAna)
	})

	t.Run("available true", func(t *testing.T) {
		available := true
		result := integrationSearch(t, fuseki, domain.Filters{Available: &available}, domain.Page{Page: 1, PageSize: 20})
		requireIntegrationTotal(t, result, 1)

		maria := requireIntegrationProfessor(t, result, professorA)
		if maria.Available == nil || !*maria.Available {
			t.Fatalf("available = %v, esperado true", maria.Available)
		}
		if maria.MaxStudents == nil || *maria.MaxStudents != 3 {
			t.Fatalf("max_students = %v, esperado 3", maria.MaxStudents)
		}
		if len(maria.Organizations) != 1 {
			t.Fatalf("organizações = %+v, esperada 1", maria.Organizations)
		}
		org := maria.Organizations[0]
		if org.ID != unit || org.Name != "Departamento de Informática" {
			t.Fatalf("organização = %+v", org)
		}
		if org.InstitutionID != organization || org.InstitutionName != "Universidade Tecnológica Federal do Paraná" {
			t.Fatalf("instituição = (%s, %q)", org.InstitutionID, org.InstitutionName)
		}
		if len(maria.KnowledgeAreas) != 1 || maria.KnowledgeAreas[0].ID != areaA {
			t.Fatalf("áreas = %+v", maria.KnowledgeAreas)
		}
		if maria.LattesURL != "http://lattes.cnpq.br/1234567890123456" {
			t.Fatalf("lattes_url = %q", maria.LattesURL)
		}
	})

	t.Run("available false inclui professor sem registro", func(t *testing.T) {
		available := false
		result := integrationSearch(t, fuseki, domain.Filters{Available: &available}, domain.Page{Page: 1, PageSize: 20})
		requireIntegrationTotal(t, result, 2)
		requireIntegrationAbsent(t, result, professorA)

		joao := requireIntegrationProfessor(t, result, professorB)
		if joao.Available == nil || *joao.Available {
			t.Fatalf("available de João = %v, esperado false", joao.Available)
		}
		if joao.MaxStudents == nil || *joao.MaxStudents != 0 {
			t.Fatalf("max_students de João = %v, esperado 0", joao.MaxStudents)
		}

		ana := requireIntegrationProfessor(t, result, integrationAna)
		if ana.Available != nil || ana.MaxStudents != nil {
			t.Fatalf("Ana deveria ter available/max_students nulos: %+v", ana)
		}
		if ana.LattesURL != "" {
			t.Fatalf("lattes_url de Ana = %q, esperado vazio", ana.LattesURL)
		}
	})

	t.Run("organizacao e unidades em niveis diferentes", func(t *testing.T) {
		byOrganization := integrationSearch(t, fuseki, domain.Filters{Organization: []uuid.UUID{organization}}, domain.Page{Page: 1, PageSize: 20})
		requireIntegrationTotal(t, byOrganization, 3)

		byMultipleOrganizations := integrationSearch(t, fuseki, domain.Filters{Organization: []uuid.UUID{organization, organizationB}}, domain.Page{Page: 1, PageSize: 20})
		requireIntegrationTotal(t, byMultipleOrganizations, 3)
		requireIntegrationProfessor(t, byMultipleOrganizations, professorA)
		requireIntegrationProfessor(t, byMultipleOrganizations, professorB)
		requireIntegrationProfessor(t, byMultipleOrganizations, integrationAna)

		byCampus := integrationSearch(t, fuseki, domain.Filters{OrganizationalUnits: []uuid.UUID{integrationCampus}}, domain.Page{Page: 1, PageSize: 20})
		requireIntegrationTotal(t, byCampus, 3)

		byDepartment := integrationSearch(t, fuseki, domain.Filters{OrganizationalUnits: []uuid.UUID{unit}}, domain.Page{Page: 1, PageSize: 20})
		requireIntegrationTotal(t, byDepartment, 2)
		requireIntegrationProfessor(t, byDepartment, professorA)
		requireIntegrationProfessor(t, byDepartment, professorB)
		requireIntegrationAbsent(t, byDepartment, integrationAna)

		byMultipleUnits := integrationSearch(t, fuseki, domain.Filters{OrganizationalUnits: []uuid.UUID{unit, integrationCampus}}, domain.Page{Page: 1, PageSize: 20})
		requireIntegrationTotal(t, byMultipleUnits, 3)
	})

	t.Run("combinacao de filtros usa AND", func(t *testing.T) {
		available := true
		byAreaAndAvailability := integrationSearch(t, fuseki, domain.Filters{
			KnowledgeAreas: []uuid.UUID{areaA},
			Available:      &available,
		}, domain.Page{Page: 1, PageSize: 20})
		requireIntegrationTotal(t, byAreaAndAvailability, 1)
		requireIntegrationProfessor(t, byAreaAndAvailability, professorA)

		byAreaAndOrganization := integrationSearch(t, fuseki, domain.Filters{
			KnowledgeAreas:      []uuid.UUID{areaA},
			OrganizationalUnits: []uuid.UUID{unit},
		}, domain.Page{Page: 1, PageSize: 20})
		requireIntegrationTotal(t, byAreaAndOrganization, 1)
		requireIntegrationProfessor(t, byAreaAndOrganization, professorA)

		byOrganizationAndUnit := integrationSearch(t, fuseki, domain.Filters{
			Organization:        []uuid.UUID{organization},
			OrganizationalUnits: []uuid.UUID{unit},
		}, domain.Page{Page: 1, PageSize: 20})
		requireIntegrationTotal(t, byOrganizationAndUnit, 2)
		requireIntegrationProfessor(t, byOrganizationAndUnit, professorA)
		requireIntegrationProfessor(t, byOrganizationAndUnit, professorB)
	})

	t.Run("grafo do filtro inclui entidades e vinculos", func(t *testing.T) {
		all := integrationSearch(t, fuseki, domain.Filters{}, domain.Page{Page: 1, PageSize: 20})
		requireIntegrationTotal(t, all, 3)

		areaGraph, err := fuseki.ResolveFilterGraph(context.Background(), domain.Filters{
			KnowledgeAreas: []uuid.UUID{areaB},
		}, all.Items)
		if err != nil {
			t.Fatalf("ResolveFilterGraph(área) erro = %v", err)
		}
		areaNode := requireFilterNode(t, areaGraph, areaB)
		if areaNode.Kind != domain.FilterNodeKnowledgeArea || areaNode.Name != "Ciência da Computação" {
			t.Fatalf("nó área = %+v", areaNode)
		}
		requireFilterLink(t, areaGraph, areaA, areaB, domain.FilterLinkBroader)

		orgGraph, err := fuseki.ResolveFilterGraph(context.Background(), domain.Filters{
			Organization: []uuid.UUID{organization},
		}, all.Items)
		if err != nil {
			t.Fatalf("ResolveFilterGraph(organização) erro = %v", err)
		}
		orgNode := requireFilterNode(t, orgGraph, organization)
		if orgNode.Kind != domain.FilterNodeOrganization || orgNode.Name != "Universidade Tecnológica Federal do Paraná" {
			t.Fatalf("nó organização = %+v", orgNode)
		}
		requireFilterLink(t, orgGraph, unit, organization, domain.FilterLinkOrganizationalUnitOf)
		requireFilterLink(t, orgGraph, integrationCampus, organization, domain.FilterLinkOrganizationalUnitOf)

		unitGraph, err := fuseki.ResolveFilterGraph(context.Background(), domain.Filters{
			OrganizationalUnits: []uuid.UUID{integrationCampus},
		}, all.Items)
		if err != nil {
			t.Fatalf("ResolveFilterGraph(unidade) erro = %v", err)
		}
		campusNode := requireFilterNode(t, unitGraph, integrationCampus)
		if campusNode.Kind != domain.FilterNodeOrganizationalUnit || campusNode.Name != "Campus Curitiba" {
			t.Fatalf("nó campus = %+v", campusNode)
		}
		requireFilterLink(t, unitGraph, unit, integrationCampus, domain.FilterLinkOrganizationalUnitOf)

		deptGraph, err := fuseki.ResolveFilterGraph(context.Background(), domain.Filters{
			OrganizationalUnits: []uuid.UUID{unit},
		}, all.Items)
		if err != nil {
			t.Fatalf("ResolveFilterGraph(unidade com sigla) erro = %v", err)
		}
		deptNode := requireFilterNode(t, deptGraph, unit)
		if deptNode.Abbreviation != "DAINF" {
			t.Fatalf("sigla do departamento = %q, esperado DAINF", deptNode.Abbreviation)
		}
	})

	t.Run("paginacao e total", func(t *testing.T) {
		firstPage := integrationSearch(t, fuseki, domain.Filters{}, domain.Page{Page: 1, PageSize: 2})
		requireIntegrationTotal(t, firstPage, 3)
		if len(firstPage.Items) != 2 {
			t.Fatalf("len(items) = %d, esperado 2", len(firstPage.Items))
		}

		if firstPage.Items[0].ID != integrationAna || firstPage.Items[1].ID != professorB {
			t.Fatalf("ordem da página 1 = %v, esperado [%s %s]", integrationIDs(firstPage.Items), integrationAna, professorB)
		}

		secondPage := integrationSearch(t, fuseki, domain.Filters{}, domain.Page{Page: 2, PageSize: 2})
		requireIntegrationTotal(t, secondPage, 3)
		if len(secondPage.Items) != 1 || secondPage.Items[0].ID != professorA {
			t.Fatalf("página 2 = %v, esperado [%s]", integrationIDs(secondPage.Items), professorA)
		}
	})
}

func integrationCredentials() (string, string) {
	username := strings.TrimSpace(os.Getenv("TEST_FUSEKI_USERNAME"))
	if username == "" {
		username = strings.TrimSpace(os.Getenv("SEARCH_FUSEKI_USERNAME"))
	}
	password := os.Getenv("TEST_FUSEKI_PASSWORD")
	if password == "" {
		password = os.Getenv("FUSEKI_SERVICE_PASSWORD")
	}
	if username == "" && password != "" {
		username = "service"
	}
	return username, password
}

func loadIntegrationFixture(t *testing.T, client *http.Client, baseURL, username, password string) {
	t.Helper()

	path := integrationFixturePath(t)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ler fixture %s: %v", path, err)
	}

	request, err := http.NewRequest(http.MethodPut, integrationGraphStoreURL(baseURL), bytes.NewReader(data))
	if err != nil {
		t.Fatalf("montar requisição de carga: %v", err)
	}
	request.Header.Set("Content-Type", "text/turtle")
	if username != "" {
		request.SetBasicAuth(username, password)
	}

	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("carregar fixture no Fuseki: %v", err)
	}
	defer response.Body.Close()

	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
		if password == "" {
			t.Skipf("Fuseki exigiu autenticação (%d) e FUSEKI_SERVICE_PASSWORD/TEST_FUSEKI_PASSWORD não está definido", response.StatusCode)
		}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		t.Fatalf("carregar fixture: status %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
	}
}

func deleteIntegrationGraph(t *testing.T, client *http.Client, baseURL, username, password string) {
	t.Helper()

	request, err := http.NewRequest(http.MethodDelete, integrationGraphStoreURL(baseURL), nil)
	if err != nil {
		t.Errorf("montar requisição de limpeza: %v", err)
		return
	}
	if username != "" {
		request.SetBasicAuth(username, password)
	}

	response, err := client.Do(request)
	if err != nil {
		t.Errorf("remover grafo temporário %s: %v", integrationGraph, err)
		return
	}
	defer response.Body.Close()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		t.Errorf("remover grafo temporário %s: status %d: %s", integrationGraph, response.StatusCode, strings.TrimSpace(string(body)))
	}
}

func integrationGraphStoreURL(baseURL string) string {
	return baseURL + "/data?" + url.Values{"graph": {integrationGraph}}.Encode()
}

func integrationFixturePath(t *testing.T) string {
	t.Helper()

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("não foi possível localizar o arquivo do teste")
	}

	return filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "..", "data", "examples", "search.ttl")
}

func integrationSearch(t *testing.T, fuseki *Fuseki, filters domain.Filters, page domain.Page) domain.Result {
	t.Helper()

	result, err := fuseki.SearchProfessors(context.Background(), filters, page)
	if err != nil {
		t.Fatalf("SearchProfessors(%+v, %+v) erro = %v", filters, page, err)
	}
	return result
}

func requireIntegrationTotal(t *testing.T, result domain.Result, want int) {
	t.Helper()
	if result.Total != want {
		t.Fatalf("total = %d, esperado %d (itens: %v)", result.Total, want, integrationIDs(result.Items))
	}
}

func requireIntegrationProfessor(t *testing.T, result domain.Result, id uuid.UUID) domain.Professor {
	t.Helper()
	for _, professor := range result.Items {
		if professor.ID == id {
			return professor
		}
	}
	t.Fatalf("professor %s ausente do resultado %v", id, integrationIDs(result.Items))
	return domain.Professor{}
}

func requireIntegrationAbsent(t *testing.T, result domain.Result, id uuid.UUID) {
	t.Helper()
	for _, professor := range result.Items {
		if professor.ID == id {
			t.Fatalf("professor %s não deveria estar no resultado", id)
		}
	}
}

func integrationIDs(items []domain.Professor) []string {
	ids := make([]string, 0, len(items))
	for _, professor := range items {
		ids = append(ids, professor.ID.String())
	}
	return ids
}

func requireFilterNode(t *testing.T, graph domain.FilterGraph, id uuid.UUID) domain.FilterNode {
	t.Helper()
	for _, node := range graph.Nodes {
		if node.ID == id {
			return node
		}
	}
	t.Fatalf("nó %s ausente do grafo do filtro %+v", id, graph.Nodes)
	return domain.FilterNode{}
}

func requireFilterLink(t *testing.T, graph domain.FilterGraph, from, to uuid.UUID, label string) {
	t.Helper()
	for _, link := range graph.Links {
		if link.From == from && link.To == to && link.Label == label {
			return
		}
	}
	t.Fatalf("vínculo %s->%s (%s) ausente do grafo do filtro %+v", from, to, label, graph.Links)
}
