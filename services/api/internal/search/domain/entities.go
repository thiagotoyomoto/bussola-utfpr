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

type Professor struct {
	ID             uuid.UUID
	Name           string
	Organizations  []Organization
	KnowledgeAreas []KnowledgeArea
	Themes         []Theme

	Available *bool

	MaxStudents *int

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
