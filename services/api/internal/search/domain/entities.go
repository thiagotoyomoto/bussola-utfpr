package domain

import "github.com/google/uuid"

type Filters struct {
	KnowledgeAreas []uuid.UUID

	Available *bool

	Organization []uuid.UUID

	OrganizationalUnits []uuid.UUID

	// PublicationTitle é o texto livre do filtro publication.title, já
	// normalizado (trim). Vazio significa sem filtro textual.
	PublicationTitle string

	// PublicationProfessors restringe a busca aos professores com match no
	// título, ordenados pela relevância BM25 resolvida no Postgres. Vazio com
	// PublicationTitle preenchido significa que nenhum professor teve match.
	PublicationProfessors []PublicationTitleMatch

	// ProfessorName é o texto livre do filtro professor.name, já
	// normalizado (trim). Vazio significa sem filtro. A filtragem é feita
	// no grafo (sem BM25): full text básico por tokens, case insensitive
	// e ignorando acentos via nome normalizado.
	ProfessorName string

	// ProfessorID restringe a busca a um docente específico (UUID canônico).
	// Nil significa sem filtro.
	ProfessorID *uuid.UUID

	// ThemeName é o texto livre do filtro theme.name, já normalizado
	// (trim). Vazio significa sem filtro textual.
	ThemeName string

	// PublicationYearMin e PublicationYearMax filtram professores por ano
	// de publicação (bussola:year). Nil significa sem limite. Quando o
	// filtro está ativo, publicações sem ano são descartadas.
	PublicationYearMin *int
	PublicationYearMax *int

	// ThemeProfessors restringe a busca aos professores com match no nome
	// do tema, ordenados pela relevância BM25 resolvida no Postgres. Vazio
	// com ThemeName preenchido significa que nenhum professor teve match.
	ThemeProfessors []ThemeNameMatch

	// ThemeCountMin e ThemeCountMax filtram professores pela quantidade de
	// temas ofertados no período letivo (temas vinculados ao registro de
	// disponibilidade). Nil significa sem limite naquele extremo.
	ThemeCountMin *int
	ThemeCountMax *int

	// SortField define a ordenação explícita da listagem. Vazio mantém o
	// comportamento padrão: relevância BM25 quando há filtro textual
	// rankeado, senão nome normalizado. SortOrder aceita asc (default) ou
	// desc e se aplica ao campo/ordenação primária.
	SortField SortField
	SortOrder SortOrder
}

// SortField identifica os campos disponíveis para ordenação da listagem de
// docentes.
type SortField string

const (
	SortFieldName         SortField = "name"
	SortFieldThemeCount   SortField = "theme_count"
	SortFieldAvailability SortField = "availability"
)

func IsValidSortField(field SortField) bool {
	switch field {
	case SortFieldName, SortFieldThemeCount, SortFieldAvailability:
		return true
	default:
		return false
	}
}

// SortOrder identifica a direção da ordenação.
type SortOrder string

const (
	SortOrderAsc  SortOrder = "asc"
	SortOrderDesc SortOrder = "desc"
)

func IsValidSortOrder(order SortOrder) bool {
	switch order {
	case SortOrderAsc, SortOrderDesc:
		return true
	default:
		return false
	}
}

// PublicationTitleMatch é um professor que teve match no título de ao menos
// uma publicação. Score é o BM25 negativo devolvido pelo pg_textsearch (quanto
// menor, mais relevante); Rank agrupa professores com o mesmo score para que
// o desempate seja feito por nome no grafo. PublicationIDs são as publicações
// do professor com match (score < 0) usadas para filtrar o `publications[]`
// da resposta; vazio mantém o comportamento antigo (sem filtro por publicação)
// para compatibilidade com fakes.
type PublicationTitleMatch struct {
	ProfessorID    uuid.UUID
	Score          float64
	Rank           int
	PublicationIDs []uuid.UUID
}

// ThemeNameMatch é um professor que teve match no nome de ao menos um tema
// de TCC. Segue o mesmo contrato de PublicationTitleMatch: Score é o BM25
// negativo (menor = mais relevante), Rank agrupa empates para desempate por
// nome no grafo e ThemeIDs são os temas com match usados para filtrar o
// `themes[]` da resposta; vazio mantém o comportamento antigo (sem filtro
// por tema) para compatibilidade com fakes.
type ThemeNameMatch struct {
	ProfessorID uuid.UUID
	Score       float64
	Rank        int
	ThemeIDs    []uuid.UUID
}

type Page struct {
	Page     int
	PageSize int
}

type Organization struct {
	ID              uuid.UUID
	Name            string
	Abbreviation    string
	InstitutionID   uuid.UUID
	InstitutionName string
}

type KnowledgeArea struct {
	ID   uuid.UUID
	Name string
	Path string
}

// Theme é um tema de TCC ofertado por um professor.
type Theme struct {
	ID          uuid.UUID
	Title       string
	Description string
}

// Publication é a produção científica do professor materializada no grafo
// como urn:bussola:publication:<uuid> (bibo:Document). Year e DOI são
// opcionais no grafo: nil quando as triplas não existem.
type Publication struct {
	ID       uuid.UUID
	Title    string
	Details  string
	Category string
	Year     *int
	DOI      *string
}

// AvailabilityStatus é o estado da disponibilidade de um professor em um
// período letivo, espelhando o agregado professor_availability do registry.
type AvailabilityStatus string

const (
	AvailabilityStatusAvailable   AvailabilityStatus = "available"
	AvailabilityStatusUnavailable AvailabilityStatus = "unavailable"
)

// Availability é a disponibilidade do professor no período letivo de
// exibição: o ID é o do registro no grafo (urn:bussola:availability:<uuid>),
// o status deriva de bussola:isAvailable e os temas são os vinculados ao
// registro via bussola:forTccTheme.
type Availability struct {
	ID             uuid.UUID
	AcademicTermID uuid.UUID
	Status         AvailabilityStatus
	Available      bool
	ThemeIDs       []uuid.UUID
}

type Professor struct {
	ID             uuid.UUID
	Name           string
	Organizations  []Organization
	KnowledgeAreas []KnowledgeArea
	Themes         []Theme
	Publications   []Publication

	Available *bool

	// Availability é o registro de disponibilidade no período de exibição.
	// Nil quando não há registro no período considerado.
	Availability *Availability

	LattesURL string
}

type Result struct {
	Items []Professor
	Total int

	FilterGraph FilterGraph
}

type FilterNodeKind string

const (
	FilterNodeKnowledgeArea      FilterNodeKind = "knowledge_area"
	FilterNodeOrganization       FilterNodeKind = "organization"
	FilterNodeOrganizationalUnit FilterNodeKind = "organizational_unit"
)

type FilterNode struct {
	ID           uuid.UUID
	Kind         FilterNodeKind
	Name         string
	Path         string
	Abbreviation string
}

const (
	FilterLinkBroader              = "broader"
	FilterLinkOrganizationalUnitOf = "organizationalUnitOf"
)

type FilterLink struct {
	From  uuid.UUID
	To    uuid.UUID
	Label string
}

type FilterGraph struct {
	Nodes []FilterNode
	Links []FilterLink
}
