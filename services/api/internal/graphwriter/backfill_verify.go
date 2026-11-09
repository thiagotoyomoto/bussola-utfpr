package graphwriter

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const maxCountResponseBytes = 1 << 20

// DeriveQueryURL monta a URL de consulta a partir da URL de update do Fuseki.
// O dataset é o mesmo; só o endpoint muda de /update para /query.
func DeriveQueryURL(updateURL string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(updateURL))
	if err != nil {
		return "", fmt.Errorf("graph-writer: FUSEKI_UPDATE_URL inválida: %w", err)
	}
	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", fmt.Errorf("graph-writer: FUSEKI_UPDATE_URL inválida: %q", updateURL)
	}
	if !strings.HasSuffix(parsed.Path, "/update") {
		return "", fmt.Errorf(
			"graph-writer: não é possível derivar a consulta de %q; use FUSEKI_UPDATE_URL terminando em /update",
			updateURL,
		)
	}
	parsed.Path = strings.TrimSuffix(parsed.Path, "/update") + "/query"
	return parsed.String(), nil
}

// backfillCounter é o subconjunto de BackfillStore usado pela verificação.
type backfillCounter interface {
	Counts(ctx context.Context) (BackfillCounts, error)
}

// BackfillCount compara a contagem de uma tabela do Postgres com o número de
// sujeitos do tipo correspondente no grafo.
type BackfillCount struct {
	Postgres int64
	Graph    int64
}

// OK informa se as contagens coincidem.
func (c BackfillCount) OK() bool { return c.Postgres == c.Graph }

func (c BackfillCount) String() string {
	return fmt.Sprintf("postgres=%d grafo=%d", c.Postgres, c.Graph)
}

// BackfillComparison é o retrato da verificação pós-backfill. As contagens de
// conhecimento/currículo usam apenas nós/currículos com áreas vinculadas,
// porque lattes_knowledge_areas pode reter nós órfãos de coletas anteriores.
type BackfillComparison struct {
	Organizations       BackfillCount
	OrganizationalUnits BackfillCount
	AcademicTerms       BackfillCount
	Professors          BackfillCount
	Availabilities      BackfillCount
	Themes              BackfillCount
	KnowledgeAreas      BackfillCount
	LattesIdentities    BackfillCount
	LattesCurriculums   BackfillCount
}

// OK informa se todas as contagens coincidem.
func (c BackfillComparison) OK() bool {
	return c.Organizations.OK() &&
		c.OrganizationalUnits.OK() &&
		c.AcademicTerms.OK() &&
		c.Professors.OK() &&
		c.Availabilities.OK() &&
		c.Themes.OK() &&
		c.KnowledgeAreas.OK() &&
		c.LattesIdentities.OK() &&
		c.LattesCurriculums.OK()
}

// Differences descreve apenas as contagens divergentes, para log/erro.
func (c BackfillComparison) Differences() []string {
	checks := []struct {
		name  string
		count BackfillCount
	}{
		{"organization", c.Organizations},
		{"organizational_unit", c.OrganizationalUnits},
		{"academic_term", c.AcademicTerms},
		{"professor", c.Professors},
		{"professor_availability", c.Availabilities},
		{"tcc_theme", c.Themes},
		{"knowledge_area", c.KnowledgeAreas},
		{"professor_lattes_identity", c.LattesIdentities},
		{"professor_lattes_curriculum", c.LattesCurriculums},
	}
	differences := make([]string, 0)
	for _, check := range checks {
		if !check.count.OK() {
			differences = append(differences, check.name+": "+check.count.String())
		}
	}
	return differences
}

// BackfillVerifier consulta o Fuseki por contagens de sujeitos por tipo.
type BackfillVerifier struct {
	queryURL string
	username string
	password string
	client   *http.Client
}

// NewBackfillVerifier valida a URL de consulta e as credenciais. O Fuseki não
// é contactado na construção.
func NewBackfillVerifier(queryURL, username, password string, timeout time.Duration) (*BackfillVerifier, error) {
	if err := validateHTTPURL(queryURL); err != nil {
		return nil, fmt.Errorf("graph-writer: URL de consulta do backfill inválida: %w", err)
	}
	if timeout <= 0 {
		timeout = DefaultFusekiTimeout
	}
	if username != "" && password == "" {
		return nil, fmt.Errorf("graph-writer: senha obrigatória quando o usuário do Fuseki está definido")
	}
	return &BackfillVerifier{
		queryURL: queryURL,
		username: username,
		password: password,
		client:   &http.Client{Timeout: timeout},
	}, nil
}

// Verify compara as tabelas do Postgres com as triplas do grafo alvo. É uma
// checagem de contagem por tipo; a comparação semântica do mapeamento com a
// fixture data/examples/search.ttl é feita pelo integration_test.go.
func (v *BackfillVerifier) Verify(
	ctx context.Context,
	graph string,
	counter backfillCounter,
) (BackfillComparison, error) {
	if err := validateGraphIRI(graph); err != nil {
		return BackfillComparison{}, fmt.Errorf("graph-writer: grafo da verificação inválido: %w", err)
	}
	if counter == nil {
		return BackfillComparison{}, fmt.Errorf("graph-writer: verificação sem contador do Postgres")
	}

	postgres, err := counter.Counts(ctx)
	if err != nil {
		return BackfillComparison{}, err
	}

	graphCounts := BackfillCounts{}
	queries := []struct {
		name    string
		pattern string
		target  *int64
	}{
		{
			"organization",
			"?s a " + foafOrganization + " . FILTER NOT EXISTS { ?s a " + bussolaOrganizationalUnit + " }",
			&graphCounts.Organizations,
		},
		{"organizational_unit", "?s a " + bussolaOrganizationalUnit + " .", &graphCounts.OrganizationalUnits},
		{"academic_term", "?s a " + vivoAcademicTerm + " .", &graphCounts.AcademicTerms},
		{"professor", "?s a " + vivoFacultyMember + " .", &graphCounts.Professors},
		{"professor_availability", "?s a " + bussolaAdvisingAvailability + " .", &graphCounts.Availabilities},
		{"tcc_theme", "?s a " + bussolaTccTheme + " .", &graphCounts.Themes},
		{"knowledge_area", "?s a " + bussolaKnowledgeArea + " .", &graphCounts.KnowledgeAreas},
		{"professor_lattes_identity", "?s " + brcrisLattesIdentifier + " ?id .", &graphCounts.LattesIdentities},
		{"professor_lattes_curriculum", "?s " + bussolaHasKnowledgeArea + " ?area .", &graphCounts.LattesCurriculums},
	}
	for _, query := range queries {
		count, err := v.count(ctx, graph, query.pattern)
		if err != nil {
			return BackfillComparison{}, fmt.Errorf("graph-writer: verificar %s: %w", query.name, err)
		}
		*query.target = count
	}

	return BackfillComparison{
		Organizations:       BackfillCount{Postgres: postgres.Organizations, Graph: graphCounts.Organizations},
		OrganizationalUnits: BackfillCount{Postgres: postgres.OrganizationalUnits, Graph: graphCounts.OrganizationalUnits},
		AcademicTerms:       BackfillCount{Postgres: postgres.AcademicTerms, Graph: graphCounts.AcademicTerms},
		Professors:          BackfillCount{Postgres: postgres.Professors, Graph: graphCounts.Professors},
		Availabilities:      BackfillCount{Postgres: postgres.Availabilities, Graph: graphCounts.Availabilities},
		Themes:              BackfillCount{Postgres: postgres.Themes, Graph: graphCounts.Themes},
		KnowledgeAreas:      BackfillCount{Postgres: postgres.KnowledgeAreas, Graph: graphCounts.KnowledgeAreas},
		LattesIdentities:    BackfillCount{Postgres: postgres.LattesIdentities, Graph: graphCounts.LattesIdentities},
		LattesCurriculums:   BackfillCount{Postgres: postgres.LattesCurriculums, Graph: graphCounts.LattesCurriculums},
	}, nil
}

// count executa um SELECT de contagem com ?s como variável do sujeito.
func (v *BackfillVerifier) count(ctx context.Context, graph, pattern string) (int64, error) {
	query := "SELECT (COUNT(DISTINCT ?s) AS ?count) WHERE {\n" +
		"  GRAPH <" + graph + "> {\n" +
		"    " + pattern + "\n" +
		"  }\n" +
		"}"

	form := url.Values{"query": {query}}.Encode()
	request, err := http.NewRequestWithContext(
		ctx, http.MethodPost, v.queryURL, strings.NewReader(form),
	)
	if err != nil {
		return 0, fmt.Errorf("montar consulta: %w", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Accept", "application/sparql-results+json")
	if v.username != "" {
		request.SetBasicAuth(v.username, v.password)
	}

	response, err := v.client.Do(request)
	if err != nil {
		return 0, fmt.Errorf("consultar Fuseki: %w", err)
	}
	defer response.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(response.Body, maxCountResponseBytes))
	if response.StatusCode != http.StatusOK {
		return 0, fmt.Errorf(
			"Fuseki respondeu status %d à consulta: %s",
			response.StatusCode, strings.TrimSpace(string(body)),
		)
	}
	if contentType := response.Header.Get("Content-Type"); contentType != "" {
		mediaType, _, err := mime.ParseMediaType(contentType)
		if err != nil || (mediaType != "application/sparql-results+json" && mediaType != "application/json") {
			return 0, fmt.Errorf("Content-Type inesperado %q", contentType)
		}
	}

	var results struct {
		Results struct {
			Bindings []struct {
				Count struct {
					Type  string `json:"type"`
					Value string `json:"value"`
				} `json:"count"`
			} `json:"bindings"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &results); err != nil {
		return 0, fmt.Errorf("decodificar resposta do Fuseki: %w", err)
	}
	if len(results.Results.Bindings) == 0 || results.Results.Bindings[0].Count.Value == "" {
		return 0, fmt.Errorf("resposta do Fuseki sem ?count")
	}
	var count int64
	if _, err := fmt.Sscanf(results.Results.Bindings[0].Count.Value, "%d", &count); err != nil {
		return 0, fmt.Errorf("contagem inválida %q: %w", results.Results.Bindings[0].Count.Value, err)
	}
	return count, nil
}
