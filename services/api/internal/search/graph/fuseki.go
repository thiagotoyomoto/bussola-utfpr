package graph

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"br.edu.utfpr.bussola/api/internal/search/domain"
)

const (
	defaultFusekiTimeout   = 5 * time.Second
	defaultFusekiPageSize  = 20
	defaultFusekiPageSizeM = 100

	maxResponseBytes = 10 << 20

	// detailsPublicationsChunkSize limita cada resposta de publicações.
	// 5 professores com ~100 pubs somavam ~590 KB na consulta isolada;
	// 20 mantêm folga confortável abaixo de 10 MiB mesmo com detalhes longos.
	detailsPublicationsChunkSize = 20

	sparqlResultsJSON = "application/sparql-results+json"
)

type Config struct {
	QueryURL        string
	Username        string
	Password        string
	Graph           string
	Timeout         time.Duration
	PageSizeDefault int
	PageSizeMax     int

	AcademicTerm *uuid.UUID
}

type Fuseki struct {
	queryURL     string
	username     string
	password     string
	builder      *QueryBuilder
	client       *http.Client
	academicTerm *uuid.UUID

	pageSizeDefault int
	pageSizeMax     int

	now func() time.Time
}

var _ domain.Graph = (*Fuseki)(nil)

func NewFuseki(cfg Config) (*Fuseki, error) {
	if err := validateQueryURL(cfg.QueryURL); err != nil {
		return nil, fmt.Errorf("graph: SEARCH_FUSEKI_QUERY_URL inválida: %w", err)
	}

	builder, err := NewQueryBuilder(cfg.Graph)
	if err != nil {
		return nil, fmt.Errorf("graph: SEARCH_GRAPH inválido: %w", err)
	}

	if cfg.Timeout < 0 {
		return nil, errors.New("graph: timeout não pode ser negativo")
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = defaultFusekiTimeout
	}

	if cfg.Username != "" && cfg.Password == "" {
		return nil, errors.New("graph: senha obrigatória quando o usuário do Fuseki está definido")
	}
	if cfg.AcademicTerm != nil && *cfg.AcademicTerm == uuid.Nil {
		return nil, errors.New("graph: período letivo inválido")
	}

	pageSizeDefault := cfg.PageSizeDefault
	if pageSizeDefault < 1 {
		pageSizeDefault = defaultFusekiPageSize
	}
	pageSizeMax := cfg.PageSizeMax
	if pageSizeMax < 1 {
		pageSizeMax = defaultFusekiPageSizeM
	}
	if pageSizeDefault > pageSizeMax {
		pageSizeDefault = pageSizeMax
	}

	return &Fuseki{
		queryURL:        cfg.QueryURL,
		username:        cfg.Username,
		password:        cfg.Password,
		builder:         builder,
		client:          &http.Client{Timeout: cfg.Timeout},
		academicTerm:    cfg.AcademicTerm,
		pageSizeDefault: pageSizeDefault,
		pageSizeMax:     pageSizeMax,
		now:             time.Now,
	}, nil
}

func (f *Fuseki) SearchProfessors(ctx context.Context, filters domain.Filters, page domain.Page) (domain.Result, error) {
	page = f.normalizePage(page)

	terms, displayTerm, err := f.resolveTerms(ctx)
	if err != nil {
		return domain.Result{}, err
	}

	if len(terms) == 0 && filters.Available != nil && *filters.Available {
		return domain.Result{Items: []domain.Professor{}, Total: 0}, nil
	}

	totalBody, err := f.execute(ctx, f.builder.TotalQuery(filters, terms))
	if err != nil {
		return domain.Result{}, err
	}
	total, err := decodeTotal(totalBody)
	if err != nil {
		return domain.Result{}, err
	}

	result := domain.Result{Items: []domain.Professor{}, Total: total}
	if total == 0 {
		return result, nil
	}

	pageBody, err := f.execute(ctx, f.builder.PageQuery(filters, page, terms))
	if err != nil {
		return domain.Result{}, err
	}
	rows, err := decodePage(pageBody)
	if err != nil {
		return domain.Result{}, err
	}
	if len(rows) == 0 {
		return result, nil
	}

	ids := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}

	acc := newDetailsAccumulator()
	if body, err := f.execute(ctx, f.builder.DetailsCoreQuery(ids)); err != nil {
		return domain.Result{}, err
	} else if err := acc.applyCore(body); err != nil {
		return domain.Result{}, err
	}
	if body, err := f.execute(ctx, f.builder.DetailsAreasQuery(ids, filters.KnowledgeAreas)); err != nil {
		return domain.Result{}, err
	} else if err := acc.applyAreas(body); err != nil {
		return domain.Result{}, err
	}
	if body, err := f.execute(ctx, f.builder.DetailsThemesQuery(ids)); err != nil {
		return domain.Result{}, err
	} else if err := acc.applyThemes(body); err != nil {
		return domain.Result{}, err
	}
	if displayTerm != nil && *displayTerm != uuid.Nil {
		if body, err := f.execute(ctx, f.builder.DetailsAvailabilityQuery(ids, *displayTerm)); err != nil {
			return domain.Result{}, err
		} else if err := acc.applyAvailability(body); err != nil {
			return domain.Result{}, err
		}
	}
	// Publicações são o aspecto mais volumoso: fatia em lotes para manter
	// cada resposta SPARQL bem abaixo de maxResponseBytes (10 MiB). Com a
	// consulta única, 5 professores já somavam ~18 MB.
	for _, chunk := range chunkIDs(ids, detailsPublicationsChunkSize) {
		body, err := f.execute(ctx, f.builder.DetailsPublicationsQuery(chunk))
		if err != nil {
			return domain.Result{}, err
		}
		if err := acc.applyPublications(body); err != nil {
			return domain.Result{}, err
		}
	}

	result.Items = acc.build(rows)
	return result, nil
}

func (f *Fuseki) ResolveFilterGraph(ctx context.Context, filters domain.Filters, professors []domain.Professor) (domain.FilterGraph, error) {
	graph := domain.FilterGraph{}
	if len(filters.KnowledgeAreas) == 0 && len(filters.Organization) == 0 && len(filters.OrganizationalUnits) == 0 {
		return graph, nil
	}

	describeBody, err := f.execute(ctx, f.builder.FilterDescribeQuery(filters))
	if err != nil {
		return domain.FilterGraph{}, err
	}
	nodes, err := decodeFilterEntities(describeBody, filters)
	if err != nil {
		return domain.FilterGraph{}, err
	}
	graph.Nodes = nodes

	areas, units := pageEntities(professors)

	if len(filters.KnowledgeAreas) > 0 && len(areas) > 0 {
		areaBody, err := f.execute(ctx, f.builder.FilterAreaLinksQuery(filters, areas))
		if err != nil {
			return domain.FilterGraph{}, err
		}
		links, err := decodeFilterLinks(areaBody, "area", "selectedArea", domain.FilterLinkBroader,
			[]string{entityKnowledgeArea}, []string{entityKnowledgeArea})
		if err != nil {
			return domain.FilterGraph{}, err
		}
		graph.Links = appendFilterLinks(graph.Links, links)
	}

	if len(areas) > 0 {
		ancestorsBody, err := f.execute(ctx, f.builder.FilterAreaAncestorsQuery(areas))
		if err != nil {
			return domain.FilterGraph{}, err
		}
		ancestorNodes, ancestorLinks, err := decodeFilterAreaAncestors(ancestorsBody)
		if err != nil {
			return domain.FilterGraph{}, err
		}
		ancestorNodes = withoutPageAreas(ancestorNodes, areas)
		graph.Nodes = appendFilterNodes(graph.Nodes, ancestorNodes)
		graph.Links = appendFilterLinks(graph.Links, ancestorLinks)
	}

	if (len(filters.Organization) > 0 || len(filters.OrganizationalUnits) > 0) && len(units) > 0 {
		unitBody, err := f.execute(ctx, f.builder.FilterUnitLinksQuery(filters, units))
		if err != nil {
			return domain.FilterGraph{}, err
		}
		links, err := decodeFilterLinks(unitBody, "unit", "selected", domain.FilterLinkOrganizationalUnitOf,
			[]string{entityOrganizationalUnit, entityOrganization},
			[]string{entityOrganization, entityOrganizationalUnit})
		if err != nil {
			return domain.FilterGraph{}, err
		}
		graph.Links = appendFilterLinks(graph.Links, links)
	}

	return graph, nil
}

func appendFilterNodes(nodes []domain.FilterNode, extra []domain.FilterNode) []domain.FilterNode {
	byID := make(map[uuid.UUID]int, len(nodes)+len(extra))
	for i, node := range nodes {
		byID[node.ID] = i
	}
	for _, node := range extra {
		if i, ok := byID[node.ID]; ok {
			if nodes[i].Name == "" {
				nodes[i].Name = node.Name
			}
			if nodes[i].Path == "" {
				nodes[i].Path = node.Path
			}
			if nodes[i].Abbreviation == "" {
				nodes[i].Abbreviation = node.Abbreviation
			}
			continue
		}
		byID[node.ID] = len(nodes)
		nodes = append(nodes, node)
	}
	return nodes
}

func appendFilterLinks(links []domain.FilterLink, extra []domain.FilterLink) []domain.FilterLink {
	seen := make(map[domain.FilterLink]struct{}, len(links)+len(extra))
	for _, link := range links {
		seen[link] = struct{}{}
	}
	for _, link := range extra {
		if _, duplicate := seen[link]; duplicate {
			continue
		}
		seen[link] = struct{}{}
		links = append(links, link)
	}
	return links
}

func withoutPageAreas(nodes []domain.FilterNode, areas []uuid.UUID) []domain.FilterNode {
	page := make(map[uuid.UUID]struct{}, len(areas))
	for _, area := range areas {
		page[area] = struct{}{}
	}
	filtered := nodes[:0]
	for _, node := range nodes {
		if _, isPage := page[node.ID]; isPage {
			continue
		}
		filtered = append(filtered, node)
	}
	return filtered
}

func pageEntities(professors []domain.Professor) (areas, units []uuid.UUID) {
	areaSeen := make(map[uuid.UUID]struct{})
	unitSeen := make(map[uuid.UUID]struct{})
	for _, professor := range professors {
		for _, area := range professor.KnowledgeAreas {
			if _, duplicate := areaSeen[area.ID]; duplicate {
				continue
			}
			areaSeen[area.ID] = struct{}{}
			areas = append(areas, area.ID)
		}
		for _, organization := range professor.Organizations {
			if _, duplicate := unitSeen[organization.ID]; duplicate {
				continue
			}
			unitSeen[organization.ID] = struct{}{}
			units = append(units, organization.ID)
		}
	}
	return areas, units
}

func (f *Fuseki) resolveTerms(ctx context.Context) ([]uuid.UUID, *uuid.UUID, error) {
	if f.academicTerm != nil {
		term := *f.academicTerm
		return []uuid.UUID{term}, &term, nil
	}

	currentBody, err := f.execute(ctx, f.builder.CurrentTermsQuery(f.now()))
	if err != nil {
		return nil, nil, err
	}
	current, err := decodeTerms(currentBody)
	if err != nil {
		return nil, nil, err
	}
	if len(current) > 0 {
		terms := make([]uuid.UUID, 0, len(current))
		for _, term := range current {
			terms = append(terms, term.ID)
		}
		display := latestTerm(current)
		displayID := display.ID
		return terms, &displayID, nil
	}

	latestBody, err := f.execute(ctx, f.builder.LatestTermQuery())
	if err != nil {
		return nil, nil, err
	}
	latest, err := decodeTerms(latestBody)
	if err != nil {
		return nil, nil, err
	}
	if len(latest) == 0 {
		return nil, nil, nil
	}

	display := latestTerm(latest)
	displayID := display.ID
	return []uuid.UUID{displayID}, &displayID, nil
}

func (f *Fuseki) normalizePage(page domain.Page) domain.Page {
	if page.Page < 1 {
		page.Page = 1
	}
	if page.PageSize < 1 {
		page.PageSize = f.pageSizeDefault
	}
	if page.PageSize > f.pageSizeMax {
		page.PageSize = f.pageSizeMax
	}
	return page
}

func chunkIDs(ids []uuid.UUID, size int) [][]uuid.UUID {
	if size < 1 || len(ids) <= size {
		return [][]uuid.UUID{ids}
	}
	chunks := make([][]uuid.UUID, 0, (len(ids)+size-1)/size)
	for start := 0; start < len(ids); start += size {
		end := start + size
		if end > len(ids) {
			end = len(ids)
		}
		chunks = append(chunks, ids[start:end])
	}
	return chunks
}

func (f *Fuseki) execute(ctx context.Context, query string) ([]byte, error) {
	form := url.Values{"query": {query}}.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, f.queryURL, strings.NewReader(form))
	if err != nil {
		return nil, requestError(ctx, err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Accept", sparqlResultsJSON)
	if f.username != "" {
		request.SetBasicAuth(f.username, f.password)
	}

	response, err := f.client.Do(request)
	if err != nil {
		return nil, requestError(ctx, err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {

		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		if response.StatusCode == http.StatusBadRequest {
			return nil, fmt.Errorf("graph: consulta rejeitada pelo Fuseki (status %d)", response.StatusCode)
		}
		return nil, fmt.Errorf("%w: Fuseki respondeu status %d", domain.ErrUnavailable, response.StatusCode)
	}

	if contentType := response.Header.Get("Content-Type"); contentType != "" {
		mediaType, _, err := mime.ParseMediaType(contentType)
		if err != nil || (mediaType != sparqlResultsJSON && mediaType != "application/json") {
			return nil, fmt.Errorf("%w: Content-Type inesperado %q", domain.ErrUnavailable, contentType)
		}
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return nil, requestError(ctx, err)
	}
	if len(body) > maxResponseBytes {
		return nil, fmt.Errorf("%w: resposta do Fuseki excedeu %d bytes", domain.ErrUnavailable, maxResponseBytes)
	}
	return body, nil
}

func requestError(ctx context.Context, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("%w: %v", domain.ErrTimeout, ctxErr)
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("%w: %v", domain.ErrTimeout, err)
	}

	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return fmt.Errorf("%w: %v", domain.ErrTimeout, err)
	}
	return fmt.Errorf("%w: %v", domain.ErrUnavailable, err)
}

func validateQueryURL(raw string) error {
	if strings.TrimSpace(raw) == "" {
		return errors.New("é obrigatória")
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return errors.New("deve usar http ou https")
	}
	if parsed.Host == "" {
		return errors.New("deve conter host")
	}
	return nil
}
