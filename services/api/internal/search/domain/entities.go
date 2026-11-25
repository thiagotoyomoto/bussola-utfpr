package domain

import "github.com/google/uuid"

type Filters struct {
	KnowledgeAreas []uuid.UUID

	Available *bool

	Organization []uuid.UUID

	OrganizationalUnits []uuid.UUID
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
	Active      bool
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
// registro via dcterms:subject.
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

	Available *bool

	MaxStudents *int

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
