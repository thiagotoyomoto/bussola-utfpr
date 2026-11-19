// Package graph_events define o envelope e os contratos dos eventos de domínio
// usados para sincronizar o Postgres com o grafo de conhecimento (Fuseki/Jena).
//
// Cada evento é gravado na outbox do módulo dono do agregado (public.outbox
// para o `registry`, lattes.outbox para o `lattes`) dentro da mesma transação
// da escrita de domínio. As colunas aggregate_type/aggregate_id/type espelham
// o envelope e servem ao roteamento do CDC (Conduit, routing key
// bussola.<module>.<aggregate_type>); o envelope completo vai em payload
// (JSONB). O consumidor lê o payload e traduz os dados para triplas no grafo
// urn:bussola:search.
//
// O envelope é versionado e tem o formato:
//
//	{
//	  "event_id": "<uuid v7>",
//	  "event_version": "v1",
//	  "event_type": "<Aggregate><Created|Updated|Deleted|Upserted>",
//	  "occurred_at": "<RFC3339>",
//	  "producer": "bussola-api",
//	  "aggregate": {"type": "<aggregate_type>", "id": "<uuid>"},
//	  "data": { ... contrato do agregado ... }
//	}
//
// Todo data inclui updated_at em RFC3339. A fonte é a coluna updated_at do
// Postgres (com fallback para created_at quando a linha ainda não foi
// atualizada). No grafo, updated_at é traduzido para dcterms:modified, usado
// apenas para reconciliação/diagnóstico e nunca como filtro de busca.
//
// Eventos de remoção lógica (Deleted) incluem deleted_at no data para que o
// consumidor remova as triplas do IRI (ou grave bussola:deletedAt).
package graph_events

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	idgen "br.edu.utfpr.bussola/api/internal/shared/id"
)

const (
	// EventVersion é a versão estável do envelope. Mudanças incompatíveis no
	// formato exigem uma nova versão (v2) e tratamento no consumidor.
	EventVersion = "v1"

	// Producer identifica o serviço que publica os eventos.
	Producer = "bussola-api"
)

// AggregateType identifica o agregado de domínio que originou o evento. Os
// valores coincidem com os nomes usados pelo consumidor para selecionar o
// tradutor de triplas.
type AggregateType string

const (
	AggregateOrganization              AggregateType = "organization"
	AggregateOrganizationalUnit        AggregateType = "organizational_unit"
	AggregateOrganizationalUnitType    AggregateType = "organizational_unit_type"
	AggregateAcademicTerm              AggregateType = "academic_term"
	AggregateProfessor                 AggregateType = "professor"
	AggregateProfessorAvailability     AggregateType = "professor_availability"
	AggregateTccTheme                  AggregateType = "tcc_theme"
	AggregateProfessorLattesIdentity   AggregateType = "professor_lattes_identity"
	AggregateProfessorLattesCurriculum AggregateType = "professor_lattes_curriculum"
	AggregateKnowledgeArea             AggregateType = "knowledge_area"
)

// EventType identifica a operação sofrida pelo agregado no formato
// <Aggregate><Created|Updated|Deleted>. As operações de upsert do Lattes usam
// o sufixo Upserted, pois a identidade e o currículo são substituídos por
// inteiro a cada coleta.
type EventType string

const (
	OrganizationCreated EventType = "OrganizationCreated"
	OrganizationUpdated EventType = "OrganizationUpdated"
	OrganizationDeleted EventType = "OrganizationDeleted"

	OrganizationalUnitCreated EventType = "OrganizationalUnitCreated"
	OrganizationalUnitUpdated EventType = "OrganizationalUnitUpdated"
	OrganizationalUnitDeleted EventType = "OrganizationalUnitDeleted"

	// OrganizationalUnitTypeDeleted representa a remoção lógica de um tipo do
	// catálogo interno. O tipo não possui triplas próprias no grafo: o evento
	// existe apenas para rastrear a alteração do catálogo consumido pelas
	// unidades organizacionais.
	OrganizationalUnitTypeDeleted EventType = "OrganizationalUnitTypeDeleted"

	AcademicTermCreated EventType = "AcademicTermCreated"
	AcademicTermUpdated EventType = "AcademicTermUpdated"
	AcademicTermDeleted EventType = "AcademicTermDeleted"

	ProfessorCreated EventType = "ProfessorCreated"
	ProfessorUpdated EventType = "ProfessorUpdated"
	ProfessorDeleted EventType = "ProfessorDeleted"

	// ProfessorAvailabilityUpdated representa o upsert da disponibilidade de
	// um professor em um período letivo (não há create/delete separados).
	ProfessorAvailabilityUpdated EventType = "ProfessorAvailabilityUpdated"

	TccThemeCreated EventType = "TccThemeCreated"
	TccThemeUpdated EventType = "TccThemeUpdated"
	TccThemeDeleted EventType = "TccThemeDeleted"

	ProfessorLattesIdentityUpserted   EventType = "ProfessorLattesIdentityUpserted"
	ProfessorLattesCurriculumUpserted EventType = "ProfessorLattesCurriculumUpserted"

	// KnowledgeAreaUpserted representa a criação ou atualização de um nó do
	// catálogo de áreas do conhecimento. O agregado é o próprio nó (id).
	KnowledgeAreaUpserted EventType = "KnowledgeAreaUpserted"
)

// allowedEventTypes restringe cada agregado aos event_types que o consumidor
// sabe traduzir. Isso evita publicar combinações inválidas (por exemplo,
// OrganizationCreated com aggregate professor).
var allowedEventTypes = map[AggregateType]map[EventType]struct{}{
	AggregateOrganization: {
		OrganizationCreated: {},
		OrganizationUpdated: {},
		OrganizationDeleted: {},
	},
	AggregateOrganizationalUnit: {
		OrganizationalUnitCreated: {},
		OrganizationalUnitUpdated: {},
		OrganizationalUnitDeleted: {},
	},
	AggregateOrganizationalUnitType: {
		OrganizationalUnitTypeDeleted: {},
	},
	AggregateAcademicTerm: {
		AcademicTermCreated: {},
		AcademicTermUpdated: {},
		AcademicTermDeleted: {},
	},
	AggregateProfessor: {
		ProfessorCreated: {},
		ProfessorUpdated: {},
		ProfessorDeleted: {},
	},
	AggregateProfessorAvailability: {
		ProfessorAvailabilityUpdated: {},
	},
	AggregateTccTheme: {
		TccThemeCreated: {},
		TccThemeUpdated: {},
		TccThemeDeleted: {},
	},
	AggregateProfessorLattesIdentity: {
		ProfessorLattesIdentityUpserted: {},
	},
	AggregateProfessorLattesCurriculum: {
		ProfessorLattesCurriculumUpserted: {},
	},
	AggregateKnowledgeArea: {
		KnowledgeAreaUpserted: {},
	},
}

// OrganizationData espelha a leitura de registry.Organization e carrega os
// campos consumidos pelo grafo (foaf:Organization + rdfs:label). UpdatedAt é
// obrigatório e vira dcterms:modified.
type OrganizationData struct {
	ID          uuid.UUID  `json:"id"`
	Kind        string     `json:"kind"`
	Name        string     `json:"name"`
	Acronym     string     `json:"acronym"`
	Description string     `json:"description"`
	UpdatedAt   time.Time  `json:"updated_at"`
	DeletedAt   *time.Time `json:"deleted_at,omitempty"`
}

// OrganizationalUnitData espelha registry.OrganizationalUnit e já traz o tipo
// do catálogo desnormalizado (type_name/type_level), pois
// organizational_unit_type não gera triplas próprias.
type OrganizationalUnitData struct {
	ID             uuid.UUID  `json:"id"`
	OrganizationID uuid.UUID  `json:"organization_id"`
	ParentID       *uuid.UUID `json:"parent_id"`
	TypeID         uuid.UUID  `json:"type_id"`
	TypeName       string     `json:"type_name"`
	TypeLevel      int        `json:"type_level"`
	Name           string     `json:"name"`
	Acronym        string     `json:"acronym"`
	Description    string     `json:"description"`
	UpdatedAt      time.Time  `json:"updated_at"`
	DeletedAt      *time.Time `json:"deleted_at,omitempty"`
}

// OrganizationalUnitTypeData espelha um tipo do catálogo interno. O tipo não
// gera triplas: o evento registra a remoção lógica para que o consumidor saiba
// que o catálogo mudou, mas unidades que o referenciavam já foram validadas e
// não podem existir ativas no momento da remoção. Level é derivado da cadeia
// de ParentTypeID.
type OrganizationalUnitTypeData struct {
	ID             uuid.UUID  `json:"id"`
	OrganizationID uuid.UUID  `json:"organization_id"`
	ParentTypeID   *uuid.UUID `json:"parent_type_id"`
	Name           string     `json:"name"`
	Level          int        `json:"level"`
	UpdatedAt      time.Time  `json:"updated_at"`
	DeletedAt      *time.Time `json:"deleted_at,omitempty"`
}

// AcademicTermData espelha registry.AcademicTerm. StartsOn/EndsOn seguem o
// formato RFC3339 para que o consumidor monte vivo:start/vivo:end.
type AcademicTermData struct {
	ID             uuid.UUID  `json:"id"`
	OrganizationID uuid.UUID  `json:"organization_id"`
	Year           int        `json:"year"`
	Term           int        `json:"term"`
	Name           string     `json:"name"`
	StartsOn       time.Time  `json:"starts_on"`
	EndsOn         time.Time  `json:"ends_on"`
	UpdatedAt      time.Time  `json:"updated_at"`
	DeletedAt      *time.Time `json:"deleted_at,omitempty"`
}

// ProfessorData espelha registry.Professor. NormalizedName é derivado de
// FullName pelo construtor com a mesma normalização sem acento usada na busca
// (bussola:normalizedName).
type ProfessorData struct {
	ID                   uuid.UUID  `json:"id"`
	OrganizationalUnitID uuid.UUID  `json:"organizational_unit_id"`
	FullName             string     `json:"full_name"`
	NormalizedName       string     `json:"normalized_name"`
	UpdatedAt            time.Time  `json:"updated_at"`
	DeletedAt            *time.Time `json:"deleted_at,omitempty"`
}

// ProfessorAvailabilityData espelha professor_tcc_availability. Notes fica
// apenas no Postgres; o campo existe no payload para preservar o snapshot da
// linha, mas o tradutor não o escreve no grafo.
type ProfessorAvailabilityData struct {
	ID             uuid.UUID  `json:"id"`
	ProfessorID    uuid.UUID  `json:"professor_id"`
	AcademicTermID *uuid.UUID `json:"academic_term_id"`
	Available      bool       `json:"available"`
	MaxStudents    int        `json:"max_students"`
	Notes          string     `json:"notes"`
	UpdatedAt      time.Time  `json:"updated_at"`
	DeletedAt      *time.Time `json:"deleted_at,omitempty"`
}

// TccThemeData espelha professor_tcc_themes. A ligação professor↔tema é
// decidida no tradutor (task 06); o payload carrega apenas o snapshot.
type TccThemeData struct {
	ID          uuid.UUID  `json:"id"`
	ProfessorID uuid.UUID  `json:"professor_id"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Active      bool       `json:"active"`
	UpdatedAt   time.Time  `json:"updated_at"`
	DeletedAt   *time.Time `json:"deleted_at,omitempty"`
}

// ProfessorLattesIdentityData espelha professor_lattes_identity. O agregado é
// identificado pelo professor_id, que é único na tabela.
type ProfessorLattesIdentityData struct {
	ProfessorID uuid.UUID `json:"professor_id"`
	LattesID10  string    `json:"lattes_id_10"`
	LattesID16  string    `json:"lattes_id_16"`
	LattesURL   string    `json:"lattes_url"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// KnowledgeAreaData é um nó desnormalizado de lattes_knowledge_areas. Path é o
// caminho completo de slugs (skos:notation) e ParentID vira skos:broader.
// UpdatedAt é obrigatório apenas no evento standalone (KnowledgeAreaUpserted);
// dentro do payload do currículo as áreas são snapshot sem relógio próprio.
type KnowledgeAreaData struct {
	ID         uuid.UUID  `json:"id"`
	Name       string     `json:"name"`
	Normalized string     `json:"normalized"`
	Path       string     `json:"path"`
	Level      int        `json:"level"`
	ParentID   *uuid.UUID `json:"parent_id"`
	UpdatedAt  *time.Time `json:"updated_at,omitempty"`
}

// ProfessorLattesCurriculumData espelha professor_lattes_curriculum e já traz
// todas as áreas do caminho em uma lista plana, para que o consumidor não
// precise consultar lattes_knowledge_areas. O agregado é identificado pelo
// curriculum_id.
type ProfessorLattesCurriculumData struct {
	ProfessorID  uuid.UUID           `json:"professor_id"`
	CurriculumID uuid.UUID           `json:"curriculum_id"`
	Areas        []KnowledgeAreaData `json:"areas"`
	UpdatedAt    time.Time           `json:"updated_at"`
}

// Aggregate identifica a instância do agregado dentro do envelope.
type Aggregate struct {
	Type AggregateType `json:"type"`
	ID   uuid.UUID     `json:"id"`
}

// Envelope é a representação serializada do evento. Data permanece como JSON
// bruto para que o consumidor decodifique apenas o contrato do agregado que
// conhece. event_type é redundante com a coluna `type` do outbox de propósito:
// o consumidor AMQP reconstrói o Event só do corpo, sem depender de headers
// do broker.
type Envelope struct {
	EventID      uuid.UUID       `json:"event_id"`
	EventVersion string          `json:"event_version"`
	EventType    EventType       `json:"event_type"`
	OccurredAt   time.Time       `json:"occurred_at"`
	Producer     string          `json:"producer"`
	Aggregate    Aggregate       `json:"aggregate"`
	Data         json.RawMessage `json:"data"`
}

// Event é o evento pronto para ser gravado na tabela outbox. Payload
// contém o Envelope completo (JSON), enquanto os demais campos são atalhos
// para as colunas id, aggregate_type, aggregate_id, type e occurred_at.
type Event struct {
	ID            uuid.UUID
	AggregateType AggregateType
	AggregateID   uuid.UUID
	EventType     EventType
	Payload       json.RawMessage
	OccurredAt    time.Time
}

// newEventID é injetável nos testes para produzir IDs determinísticos. Em
// produção gera UUIDv7, ordenável por tempo e compatível com a aplicação.
var newEventID = func() uuid.UUID {
	return idgen.Generator{}.New()
}

// NewOrganizationEvent cria um evento de organização.
func NewOrganizationEvent(eventType EventType, data OrganizationData, occurredAt time.Time) (Event, error) {
	return newEvent(AggregateOrganization, data.ID, eventType, data, occurredAt)
}

// NewOrganizationalUnitEvent cria um evento de unidade organizacional.
func NewOrganizationalUnitEvent(eventType EventType, data OrganizationalUnitData, occurredAt time.Time) (Event, error) {
	return newEvent(AggregateOrganizationalUnit, data.ID, eventType, data, occurredAt)
}

// NewOrganizationalUnitTypeEvent cria um evento do catálogo interno de tipos de
// unidade organizacional. Ele não produz triplas no grafo.
func NewOrganizationalUnitTypeEvent(eventType EventType, data OrganizationalUnitTypeData, occurredAt time.Time) (Event, error) {
	return newEvent(AggregateOrganizationalUnitType, data.ID, eventType, data, occurredAt)
}

// NewAcademicTermEvent cria um evento de período letivo.
func NewAcademicTermEvent(eventType EventType, data AcademicTermData, occurredAt time.Time) (Event, error) {
	return newEvent(AggregateAcademicTerm, data.ID, eventType, data, occurredAt)
}

// NewProfessorEvent cria um evento de professor. NormalizedName é sempre
// recalculado a partir de FullName para garantir a mesma chave sem acento da
// busca.
func NewProfessorEvent(eventType EventType, data ProfessorData, occurredAt time.Time) (Event, error) {
	data.NormalizedName = NormalizePersonName(data.FullName)
	return newEvent(AggregateProfessor, data.ID, eventType, data, occurredAt)
}

// NewProfessorAvailabilityEvent cria um evento de disponibilidade de
// orientação. O agregado é a linha de professor_tcc_availability.
func NewProfessorAvailabilityEvent(eventType EventType, data ProfessorAvailabilityData, occurredAt time.Time) (Event, error) {
	return newEvent(AggregateProfessorAvailability, data.ID, eventType, data, occurredAt)
}

// NewTccThemeEvent cria um evento de tema de TCC.
func NewTccThemeEvent(eventType EventType, data TccThemeData, occurredAt time.Time) (Event, error) {
	return newEvent(AggregateTccTheme, data.ID, eventType, data, occurredAt)
}

// NewProfessorLattesIdentityEvent cria um evento de identidade Lattes. O
// agregado é o professor, pois professor_id é único em
// professor_lattes_identity.
func NewProfessorLattesIdentityEvent(eventType EventType, data ProfessorLattesIdentityData, occurredAt time.Time) (Event, error) {
	return newEvent(AggregateProfessorLattesIdentity, data.ProfessorID, eventType, data, occurredAt)
}

// NewProfessorLattesCurriculumEvent cria um evento de currículo Lattes com as
// áreas desnormalizadas. O agregado é o curriculum_id.
func NewProfessorLattesCurriculumEvent(eventType EventType, data ProfessorLattesCurriculumData, occurredAt time.Time) (Event, error) {
	return newEvent(AggregateProfessorLattesCurriculum, data.CurriculumID, eventType, data, occurredAt)
}

// NewKnowledgeAreaEvent cria um evento de área do conhecimento. O agregado é
// o próprio nó (id), replicado pelo registry em `knowledge_area`.
func NewKnowledgeAreaEvent(eventType EventType, data KnowledgeAreaData, occurredAt time.Time) (Event, error) {
	return newEvent(AggregateKnowledgeArea, data.ID, eventType, data, occurredAt)
}

// newEvent monta o envelope, serializa o payload e valida o resultado.
func newEvent(aggregateType AggregateType, aggregateID uuid.UUID, eventType EventType, data any, occurredAt time.Time) (Event, error) {
	if aggregateID == uuid.Nil {
		return Event{}, fmt.Errorf("graph_events: aggregate id obrigatório")
	}
	if err := eventType.validateFor(aggregateType); err != nil {
		return Event{}, err
	}
	if occurredAt.IsZero() {
		return Event{}, fmt.Errorf("graph_events: occurred_at obrigatório")
	}
	if err := validateData(data); err != nil {
		return Event{}, err
	}

	occurredAt = occurredAt.UTC()
	dataJSON, err := json.Marshal(data)
	if err != nil {
		return Event{}, fmt.Errorf("graph_events: serializar data: %w", err)
	}

	eventID := newEventID()
	if eventID == uuid.Nil {
		return Event{}, fmt.Errorf("graph_events: event id obrigatório")
	}

	envelope := Envelope{
		EventID:      eventID,
		EventVersion: EventVersion,
		EventType:    eventType,
		OccurredAt:   occurredAt,
		Producer:     Producer,
		Aggregate: Aggregate{
			Type: aggregateType,
			ID:   aggregateID,
		},
		Data: dataJSON,
	}
	payload, err := json.Marshal(envelope)
	if err != nil {
		return Event{}, fmt.Errorf("graph_events: serializar envelope: %w", err)
	}

	event := Event{
		ID:            eventID,
		AggregateType: aggregateType,
		AggregateID:   aggregateID,
		EventType:     eventType,
		Payload:       payload,
		OccurredAt:    occurredAt,
	}
	if err := event.Validate(); err != nil {
		return Event{}, err
	}
	return event, nil
}

// validateFor confirma que eventType pertence ao agregado informado.
func (t EventType) validateFor(aggregateType AggregateType) error {
	allowed, ok := allowedEventTypes[aggregateType]
	if !ok {
		return fmt.Errorf("graph_events: aggregate type %q desconhecido", aggregateType)
	}
	if _, ok := allowed[t]; !ok {
		return fmt.Errorf("graph_events: event type %q não pertence ao agregado %q", t, aggregateType)
	}
	return nil
}

// Outbox devolve os valores das colunas da tabela outbox correspondentes ao
// evento. O roteamento do CDC usa aggregate_type com o prefixo do módulo
// (bussola.<module>.<aggregate_type>), a chave é o aggregate_id e type é o
// event_type. Centraliza a regra para produtores (stores) e reparo
// (reconcile) nunca divergirem.
func (e Event) Outbox() (aggregateType string, aggregateID string, eventType string) {
	return string(e.AggregateType), e.AggregateID.String(), string(e.EventType)
}

// Envelope devolve o envelope decodificado a partir do payload.
func (e Event) Envelope() (Envelope, error) {
	var envelope Envelope
	if err := json.Unmarshal(e.Payload, &envelope); err != nil {
		return Envelope{}, fmt.Errorf("graph_events: decodificar envelope: %w", err)
	}
	return envelope, nil
}

// Validate confere o envelope e os campos obrigatórios do evento. Ele é
// aplicado pelos construtores e pode ser reutilizado por produtores que
// montem Event manualmente.
func (e Event) Validate() error {
	if e.ID == uuid.Nil {
		return fmt.Errorf("graph_events: event id obrigatório")
	}
	if e.AggregateType == "" {
		return fmt.Errorf("graph_events: aggregate type obrigatório")
	}
	if e.AggregateID == uuid.Nil {
		return fmt.Errorf("graph_events: aggregate id obrigatório")
	}
	if e.OccurredAt.IsZero() {
		return fmt.Errorf("graph_events: occurred_at obrigatório")
	}
	if err := e.EventType.validateFor(e.AggregateType); err != nil {
		return err
	}
	if len(e.Payload) == 0 {
		return fmt.Errorf("graph_events: payload obrigatório")
	}

	var envelope Envelope
	if err := json.Unmarshal(e.Payload, &envelope); err != nil {
		return fmt.Errorf("graph_events: decodificar envelope: %w", err)
	}
	if envelope.EventVersion != EventVersion {
		return fmt.Errorf("graph_events: event_version %q inválida; esperava %q", envelope.EventVersion, EventVersion)
	}
	if envelope.EventID != e.ID {
		return fmt.Errorf("graph_events: event_id do envelope não coincide com o evento")
	}
	if envelope.Producer != Producer {
		return fmt.Errorf("graph_events: producer %q inválido; esperava %q", envelope.Producer, Producer)
	}
	// event_type é preenchido pelos construtores; payloads antigos ou de
	// terceiros podem não tê-lo (o consumidor preenche pelo header `type`).
	// Quando presente, precisa coincidir com o evento.
	if envelope.EventType != "" && envelope.EventType != e.EventType {
		return fmt.Errorf("graph_events: event_type do envelope (%q) não coincide com o evento (%q)", envelope.EventType, e.EventType)
	}
	if !envelope.OccurredAt.Equal(e.OccurredAt) {
		return fmt.Errorf("graph_events: occurred_at do envelope não coincide com o evento")
	}
	if envelope.Aggregate != (Aggregate{Type: e.AggregateType, ID: e.AggregateID}) {
		return fmt.Errorf("graph_events: aggregate do envelope não coincide com o evento")
	}
	if len(envelope.Data) == 0 || string(envelope.Data) == "null" {
		return fmt.Errorf("graph_events: data obrigatório")
	}

	var data struct {
		UpdatedAt time.Time `json:"updated_at"`
	}
	if err := json.Unmarshal(envelope.Data, &data); err != nil {
		return fmt.Errorf("graph_events: updated_at deve ser RFC3339: %w", err)
	}
	if data.UpdatedAt.IsZero() {
		return fmt.Errorf("graph_events: updated_at obrigatório")
	}

	if isDeletedEvent(e.EventType) {
		var deleted struct {
			DeletedAt *time.Time `json:"deleted_at"`
		}
		if err := json.Unmarshal(envelope.Data, &deleted); err != nil {
			return fmt.Errorf("graph_events: deleted_at deve ser RFC3339: %w", err)
		}
		if deleted.DeletedAt == nil {
			return fmt.Errorf("graph_events: deleted_at obrigatório em evento %q", e.EventType)
		}
	}

	return nil
}

// isDeletedEvent informa se o event_type representa remoção lógica.
func isDeletedEvent(eventType EventType) bool {
	return strings.HasSuffix(string(eventType), "Deleted")
}

// validateData aplica validações específicas do contrato de cada agregado.
func validateData(data any) error {
	switch value := data.(type) {
	case OrganizationData:
		return validateUpdatedAt(value.UpdatedAt)
	case OrganizationalUnitData:
		return validateUpdatedAt(value.UpdatedAt)
	case OrganizationalUnitTypeData:
		return validateUpdatedAt(value.UpdatedAt)
	case AcademicTermData:
		return validateUpdatedAt(value.UpdatedAt)
	case ProfessorData:
		return validateUpdatedAt(value.UpdatedAt)
	case ProfessorAvailabilityData:
		return validateUpdatedAt(value.UpdatedAt)
	case TccThemeData:
		return validateUpdatedAt(value.UpdatedAt)
	case ProfessorLattesIdentityData:
		return validateUpdatedAt(value.UpdatedAt)
	case KnowledgeAreaData:
		if value.UpdatedAt == nil {
			return fmt.Errorf("graph_events: updated_at obrigatório")
		}
		if err := validateUpdatedAt(*value.UpdatedAt); err != nil {
			return err
		}
		// KnowledgeAreaData não carrega updated_at próprio no payload do
		// currículo; no evento standalone o produtor preenche com o relógio
		// de ingestão. A consistência estrutural segue a mesma regra.
		return validateKnowledgeArea(value)
	case ProfessorLattesCurriculumData:
		if value.ProfessorID == uuid.Nil {
			return fmt.Errorf("graph_events: professor_id obrigatório no currículo")
		}
		if value.CurriculumID == uuid.Nil {
			return fmt.Errorf("graph_events: curriculum_id obrigatório")
		}
		if err := validateUpdatedAt(value.UpdatedAt); err != nil {
			return err
		}
		for index, area := range value.Areas {
			if err := validateKnowledgeArea(area); err != nil {
				return fmt.Errorf("graph_events: área %d: %w", index, err)
			}
		}
		return nil
	default:
		return fmt.Errorf("graph_events: data de tipo %T não suportado", data)
	}
}

// validateUpdatedAt exige o timestamp que vira dcterms:modified no grafo.
func validateUpdatedAt(updatedAt time.Time) error {
	if updatedAt.IsZero() {
		return fmt.Errorf("graph_events: updated_at obrigatório")
	}
	return nil
}

// validateKnowledgeArea confere a consistência entre level, path e parent_id,
// espelhando os CHECKs de lattes_knowledge_areas. Assim o payload nunca
// diverge da hierarquia persistida.
func validateKnowledgeArea(area KnowledgeAreaData) error {
	if area.ID == uuid.Nil {
		return fmt.Errorf("id obrigatório")
	}
	if strings.TrimSpace(area.Name) == "" {
		return fmt.Errorf("name obrigatório")
	}
	if area.Normalized == "" {
		return fmt.Errorf("normalized obrigatório")
	}
	if area.Path == "" {
		return fmt.Errorf("path obrigatório")
	}
	if area.Level < 1 {
		return fmt.Errorf("level inválido: %d", area.Level)
	}

	segments := strings.Split(area.Path, "/")
	if len(segments) != area.Level {
		return fmt.Errorf("path %q não tem %d níveis", area.Path, area.Level)
	}
	if segments[len(segments)-1] != area.Normalized {
		return fmt.Errorf("path %q não termina em %q", area.Path, area.Normalized)
	}
	if area.Level == 1 && area.ParentID != nil {
		return fmt.Errorf("área raiz não pode ter parent_id")
	}
	if area.Level > 1 && area.ParentID == nil {
		return fmt.Errorf("área de nível %d exige parent_id", area.Level)
	}
	return nil
}
