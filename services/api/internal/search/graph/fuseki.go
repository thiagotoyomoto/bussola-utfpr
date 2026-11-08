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

	// maxResponseBytes limita a resposta do Fuseki a 10 MiB.
	maxResponseBytes = 10 << 20

	sparqlResultsJSON = "application/sparql-results+json"
)

// Config reúne os parâmetros do cliente Fuseki. Os campos espelham a
// configuração do módulo para que a composição apenas transporte os valores.
type Config struct {
	QueryURL        string
	Username        string
	Password        string
	Graph           string
	Timeout         time.Duration
	PageSizeDefault int
	PageSizeMax     int
	// AcademicTerm sobrepõe a resolução automática do período letivo.
	AcademicTerm *uuid.UUID
}

// Fuseki é o adapter HTTP que consulta a visão materializada no Fuseki.
//
// O cliente não faz retry no MVP: uma falha do grafo é devolvida como
// ErrUnavailable ou ErrTimeout e o handler decide o status HTTP.
type Fuseki struct {
	queryURL     string
	username     string
	password     string
	builder      *QueryBuilder
	client       *http.Client
	academicTerm *uuid.UUID

	pageSizeDefault int
	pageSizeMax     int

	// now é injetável para que a resolução do período letivo seja
	// determinística nos testes. A query usa um literal xsd:dateTime derivado
	// desse instante, nunca NOW() do SPARQL.
	now func() time.Time
}

var _ domain.Graph = (*Fuseki)(nil)

// NewFuseki cria o cliente. A validação é estrutural: URL, grafo, timeout,
// credencial e período. O Fuseki não é contactado durante a construção.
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

// SearchProfessors executa o fluxo período → total → página → detalhes e
// devolve o resultado tipado.
func (f *Fuseki) SearchProfessors(ctx context.Context, filters domain.Filters, page domain.Page) (domain.Result, error) {
	page = f.normalizePage(page)

	terms, displayTerm, err := f.resolveTerms(ctx)
	if err != nil {
		return domain.Result{}, err
	}

	// Sem período no grafo, available=true não pode ser satisfeito.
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

	detailsBody, err := f.execute(ctx, f.builder.DetailsQuery(ids, displayTerm))
	if err != nil {
		return domain.Result{}, err
	}
	items, err := decodeDetails(detailsBody, rows)
	if err != nil {
		return domain.Result{}, err
	}

	result.Items = items
	return result, nil
}

// resolveTerms devolve todos os períodos usados no filtro e o período escolhido
// para exibição de available/maxStudents.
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

// normalizePage aplica defaults e limites de paginação como defesa adicional;
// a validação de entrada continua no caso de uso.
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

// execute envia uma consulta SPARQL ao Fuseki e devolve o corpo JSON.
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
		// Descarta o corpo limitado para permitir reutilização da conexão sem
		// expor detalhes da consulta em mensagens de erro.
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

// requestError classifica falhas de rede, timeout e cancelamento.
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
