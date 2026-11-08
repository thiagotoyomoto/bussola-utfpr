// Package domain contém as entidades, erros e portas do módulo de busca.
package domain

import "github.com/google/uuid"

// Filters reúne os critérios de busca de docentes. Os valores de Name já
// chegam normalizados pelo caso de uso; os identificadores já foram validados
// como UUIDs canônicos.
type Filters struct {
	// Name é a parte do nome do professor, em minúsculas e sem acentos.
	Name string
	// KnowledgeAreas são os UUIDs das áreas selecionadas; a combinação é OR.
	KnowledgeAreas []uuid.UUID
	// Available filtra pela disponibilidade no período considerado. Nil não
	// filtra; false inclui professores sem registro no período.
	Available *bool
	// Institution é o UUID da organização raiz (instituição).
	Institution *uuid.UUID
	// Organization é o UUID de uma organização ou unidade em qualquer nível.
	Organization *uuid.UUID
}

// Page descreve a paginação da busca.
type Page struct {
	Page     int
	PageSize int
}

// Organization representa uma unidade organizacional associada a um professor,
// incluindo a organização raiz (instituição) correspondente.
type Organization struct {
	ID              uuid.UUID
	Name            string
	InstitutionID   uuid.UUID
	InstitutionName string
}

// KnowledgeArea representa uma área de conhecimento associada a um professor.
type KnowledgeArea struct {
	ID   uuid.UUID
	Name string
	Path string
}

// Professor é um docente retornado pela busca.
type Professor struct {
	ID             uuid.UUID
	Name           string
	Organizations  []Organization
	KnowledgeAreas []KnowledgeArea
	// Available é nil quando não há registro de disponibilidade no período.
	Available *bool
	// MaxStudents é nil quando não há disponibilidade registrada.
	MaxStudents *int
	// LattesURL é vazia quando o professor não possui identificador Lattes.
	LattesURL string
}

// Result é o resultado paginado da busca.
type Result struct {
	Items []Professor
	Total int
}
