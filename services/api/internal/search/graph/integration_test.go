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

// integrationGraph é o grafo temporário usado pelo teste de integração. A
// fixture nunca é carregada no grafo de produção urn:bussola:search.
const integrationGraph = "urn:bussola:test-search"

var (
	integrationCampus = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-aaaaaaaaaaaa")
	integrationAna    = uuid.MustParse("018f4f2a-3c1b-7d2e-9a4f-555555555555")
)

// TestFusekiIntegration valida o contrato de busca ponta a ponta contra um
// Fuseki real. O teste é opcional: sem TEST_FUSEKI_URL ele é pulado.
//
// A fixture data/examples/search.ttl é carregada via Graph Store Protocol no
// grafo temporário urn:bussola:test-search e removida ao final. O período
// letivo é fixado em 2026/2 para que o resultado não dependa do relógio.
//
// Exemplo:
//
//	TEST_FUSEKI_URL='http://localhost:3030/bussola' \
//	FUSEKI_SERVICE_PASSWORD='change-me-service' \
//	  go test ./internal/search/graph -run TestFusekiIntegration -v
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

	override := term // 2026/2 na fixture; evita depender do relógio.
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

	t.Run("nome sem acento encontra nome acentuado", func(t *testing.T) {
		// A fixture guarda bussola:normalizedName "joao da silva" para
		// "João da Silva"; o filtro já chega normalizado pelo caso de uso.
		result := integrationSearch(t, fuseki, domain.Filters{Name: "joao"}, domain.Page{Page: 1, PageSize: 20})
		requireIntegrationTotal(t, result, 1)
		joao := requireIntegrationProfessor(t, result, professorB)
		if joao.Name != "João da Silva" {
			t.Fatalf("nome = %q, esperado %q", joao.Name, "João da Silva")
		}
	})

	t.Run("area pai retorna professores de areas filhas", func(t *testing.T) {
		// areaB (Ciência da Computação) é pai de areaA (Engenharia de
		// Software); Maria e Ana estão apenas na área filha.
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
		organization := maria.Organizations[0]
		if organization.ID != unit || organization.Name != "Departamento de Informática" {
			t.Fatalf("organização = %+v", organization)
		}
		if organization.InstitutionID != institution || organization.InstitutionName != "Universidade Tecnológica Federal do Paraná" {
			t.Fatalf("instituição = (%s, %q)", organization.InstitutionID, organization.InstitutionName)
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

	t.Run("instituicao e organizacao em niveis diferentes", func(t *testing.T) {
		byInstitution := integrationSearch(t, fuseki, domain.Filters{Institution: &institution}, domain.Page{Page: 1, PageSize: 20})
		requireIntegrationTotal(t, byInstitution, 3)

		byCampus := integrationSearch(t, fuseki, domain.Filters{Organization: &integrationCampus}, domain.Page{Page: 1, PageSize: 20})
		requireIntegrationTotal(t, byCampus, 3)

		byDepartment := integrationSearch(t, fuseki, domain.Filters{Organization: &unit}, domain.Page{Page: 1, PageSize: 20})
		requireIntegrationTotal(t, byDepartment, 2)
		requireIntegrationProfessor(t, byDepartment, professorA)
		requireIntegrationProfessor(t, byDepartment, professorB)
		requireIntegrationAbsent(t, byDepartment, integrationAna)
	})

	t.Run("combinacao de filtros usa AND", func(t *testing.T) {
		available := true
		byNameAndAvailability := integrationSearch(t, fuseki, domain.Filters{
			Name:      "silva",
			Available: &available,
		}, domain.Page{Page: 1, PageSize: 20})
		requireIntegrationTotal(t, byNameAndAvailability, 1)
		requireIntegrationProfessor(t, byNameAndAvailability, professorA)

		byAreaAndOrganization := integrationSearch(t, fuseki, domain.Filters{
			KnowledgeAreas: []uuid.UUID{areaA},
			Organization:   &unit,
		}, domain.Page{Page: 1, PageSize: 20})
		requireIntegrationTotal(t, byAreaAndOrganization, 1)
		requireIntegrationProfessor(t, byAreaAndOrganization, professorA)

		byInstitutionAndOrganization := integrationSearch(t, fuseki, domain.Filters{
			Institution:  &institution,
			Organization: &unit,
		}, domain.Page{Page: 1, PageSize: 20})
		requireIntegrationTotal(t, byInstitutionAndOrganization, 2)
		requireIntegrationProfessor(t, byInstitutionAndOrganization, professorA)
		requireIntegrationProfessor(t, byInstitutionAndOrganization, professorB)
	})

	t.Run("paginacao e total", func(t *testing.T) {
		firstPage := integrationSearch(t, fuseki, domain.Filters{}, domain.Page{Page: 1, PageSize: 2})
		requireIntegrationTotal(t, firstPage, 3)
		if len(firstPage.Items) != 2 {
			t.Fatalf("len(items) = %d, esperado 2", len(firstPage.Items))
		}
		// Ordem por nome normalizado: ana beatriz conceicao, joao da silva,
		// maria silva.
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

// integrationCredentials reaproveita as credenciais do módulo de busca. Sem
// senha configurada, o teste tenta acesso anônimo e pula se o Fuseki exigir
// autenticação.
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
	// services/api/internal/search/graph -> raiz do repositório.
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
