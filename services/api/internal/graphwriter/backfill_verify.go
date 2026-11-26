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

type backfillCounter interface {
	Counts(ctx context.Context) (BackfillCounts, error)
}

type BackfillCount struct {
	Postgres int64
	Graph    int64
}

func (c BackfillCount) OK() bool { return c.Postgres == c.Graph }

func (c BackfillCount) String() string {
	return fmt.Sprintf("postgres=%d grafo=%d", c.Postgres, c.Graph)
}

type BackfillComparison struct {
	Organizations       BackfillCount
	OrganizationalUnits BackfillCount
	AcademicTerms       BackfillCount
	Professors          BackfillCount
	Availabilities      BackfillCount
	Themes              BackfillCount
	KnowledgeAreas      BackfillCount
	LattesCurriculums   BackfillCount
	Publications        BackfillCount
}

func (c BackfillComparison) OK() bool {
	return c.Organizations.OK() &&
		c.OrganizationalUnits.OK() &&
		c.AcademicTerms.OK() &&
		c.Professors.OK() &&
		c.Availabilities.OK() &&
		c.Themes.OK() &&
		c.KnowledgeAreas.OK() &&
		c.LattesCurriculums.OK() &&
		c.Publications.OK()
}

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
		{"professor_lattes_curriculum", c.LattesCurriculums},
		{"professor_publication", c.Publications},
	}
	differences := make([]string, 0)
	for _, check := range checks {
		if !check.count.OK() {
			differences = append(differences, check.name+": "+check.count.String())
		}
	}
	return differences
}

type BackfillVerifier struct {
	queryURL string
	username string
	password string
	client   *http.Client
}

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
		{"professor_lattes_curriculum", "?s " + bussolaHasKnowledgeArea + " ?area .", &graphCounts.LattesCurriculums},
		{
			"professor_publication",
			"?s a " + biboDocument + " . ?professor " + brcrisHasPublication + " ?s .",
			&graphCounts.Publications,
		},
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
		LattesCurriculums:   BackfillCount{Postgres: postgres.LattesCurriculums, Graph: graphCounts.LattesCurriculums},
		Publications:        BackfillCount{Postgres: postgres.Publications, Graph: graphCounts.Publications},
	}, nil
}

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
