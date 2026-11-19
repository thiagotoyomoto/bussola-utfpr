package domain

import "github.com/google/uuid"

type Filters struct {
	Name string

	KnowledgeAreas []uuid.UUID

	Available *bool

	Institution *uuid.UUID

	Organization *uuid.UUID
}

type Page struct {
	Page     int
	PageSize int
}

type Organization struct {
	ID              uuid.UUID
	Name            string
	InstitutionID   uuid.UUID
	InstitutionName string
}

type KnowledgeArea struct {
	ID   uuid.UUID
	Name string
	Path string
}

type Professor struct {
	ID             uuid.UUID
	Name           string
	Organizations  []Organization
	KnowledgeAreas []KnowledgeArea

	Available *bool

	MaxStudents *int

	LattesURL string
}

type Result struct {
	Items []Professor
	Total int
}
