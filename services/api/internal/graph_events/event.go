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
	EventVersion = "v1"

	Producer = "bussola-api"
)

type AggregateType string

const (
	AggregateOrganization              AggregateType = "organization"
	AggregateOrganizationalUnit        AggregateType = "organizational_unit"
	AggregateOrganizationalUnitType    AggregateType = "organizational_unit_type"
	AggregateAcademicTerm              AggregateType = "academic_term"
	AggregateProfessor                 AggregateType = "professor"
	AggregateProfessorAvailability     AggregateType = "professor_availability"
	AggregateTccTheme                  AggregateType = "tcc_theme"
	AggregateCourse                    AggregateType = "course"
	AggregateProfessorLattesIdentity   AggregateType = "professor_lattes_identity"
	AggregateProfessorLattesCurriculum AggregateType = "professor_lattes_curriculum"
	AggregateKnowledgeArea             AggregateType = "knowledge_area"
	AggregateProfessorPublication      AggregateType = "professor_publication"
)

// EventType: <Aggregate><Created|Updated|Deleted|Upserted>; Lattes usa Upserted.
type EventType string

const (
	OrganizationCreated EventType = "OrganizationCreated"
	OrganizationUpdated EventType = "OrganizationUpdated"
	OrganizationDeleted EventType = "OrganizationDeleted"

	OrganizationalUnitCreated EventType = "OrganizationalUnitCreated"
	OrganizationalUnitUpdated EventType = "OrganizationalUnitUpdated"
	OrganizationalUnitDeleted EventType = "OrganizationalUnitDeleted"

	OrganizationalUnitTypeDeleted EventType = "OrganizationalUnitTypeDeleted"

	AcademicTermCreated EventType = "AcademicTermCreated"
	AcademicTermUpdated EventType = "AcademicTermUpdated"
	AcademicTermDeleted EventType = "AcademicTermDeleted"

	ProfessorCreated EventType = "ProfessorCreated"
	ProfessorUpdated EventType = "ProfessorUpdated"
	ProfessorDeleted EventType = "ProfessorDeleted"

	ProfessorAvailabilityUpdated EventType = "ProfessorAvailabilityUpdated"

	TccThemeCreated EventType = "TccThemeCreated"
	TccThemeUpdated EventType = "TccThemeUpdated"
	TccThemeDeleted EventType = "TccThemeDeleted"

	CourseCreated EventType = "CourseCreated"
	CourseUpdated EventType = "CourseUpdated"
	CourseDeleted EventType = "CourseDeleted"

	ProfessorLattesIdentityUpserted   EventType = "ProfessorLattesIdentityUpserted"
	ProfessorLattesCurriculumUpserted EventType = "ProfessorLattesCurriculumUpserted"

	KnowledgeAreaUpserted EventType = "KnowledgeAreaUpserted"

	ProfessorPublicationsUpserted EventType = "ProfessorPublicationsUpserted"
)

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
	AggregateCourse: {
		CourseCreated: {},
		CourseUpdated: {},
		CourseDeleted: {},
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
	AggregateProfessorPublication: {
		ProfessorPublicationsUpserted: {},
	},
}

type OrganizationData struct {
	ID          uuid.UUID  `json:"id"`
	Kind        string     `json:"kind"`
	Name        string     `json:"name"`
	Acronym     string     `json:"acronym"`
	Description string     `json:"description"`
	UpdatedAt   time.Time  `json:"updated_at"`
	DeletedAt   *time.Time `json:"deleted_at,omitempty"`
}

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

type OrganizationalUnitTypeData struct {
	ID             uuid.UUID  `json:"id"`
	OrganizationID uuid.UUID  `json:"organization_id"`
	ParentTypeID   *uuid.UUID `json:"parent_type_id"`
	Name           string     `json:"name"`
	Level          int        `json:"level"`
	UpdatedAt      time.Time  `json:"updated_at"`
	DeletedAt      *time.Time `json:"deleted_at,omitempty"`
}

type AcademicTermData struct {
	ID             uuid.UUID  `json:"id"`
	OrganizationID uuid.UUID  `json:"organization_id"`
	Name           string     `json:"name"`
	StartsOn       time.Time  `json:"starts_on"`
	EndsOn         time.Time  `json:"ends_on"`
	UpdatedAt      time.Time  `json:"updated_at"`
	DeletedAt      *time.Time `json:"deleted_at,omitempty"`
}

type ProfessorData struct {
	ID                   uuid.UUID  `json:"id"`
	OrganizationalUnitID uuid.UUID  `json:"organizational_unit_id"`
	FullName             string     `json:"full_name"`
	NormalizedName       string     `json:"normalized_name"`
	UpdatedAt            time.Time  `json:"updated_at"`
	DeletedAt            *time.Time `json:"deleted_at,omitempty"`
}

type ProfessorAvailabilityData struct {
	ID             uuid.UUID   `json:"id"`
	ProfessorID    uuid.UUID   `json:"professor_id"`
	AcademicTermID uuid.UUID   `json:"academic_term_id"`
	Status         string      `json:"status"`
	ThemeIDs       []uuid.UUID `json:"theme_ids"`
	UpdatedAt      time.Time   `json:"updated_at"`
	DeletedAt      *time.Time  `json:"deleted_at,omitempty"`
}

type TccThemeData struct {
	ID          uuid.UUID  `json:"id"`
	ProfessorID uuid.UUID  `json:"professor_id"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Active      bool       `json:"active"`
	UpdatedAt   time.Time  `json:"updated_at"`
	DeletedAt   *time.Time `json:"deleted_at,omitempty"`
}

// CourseData carrega o snapshot de um curso para o grafo.
type CourseData struct {
	ID                   uuid.UUID  `json:"id"`
	OrganizationalUnitID uuid.UUID  `json:"organizational_unit_id"`
	Name                 string     `json:"name"`
	Acronym              string     `json:"acronym"`
	Description          string     `json:"description"`
	DegreeLevel          string     `json:"degree_level"`
	Active               bool       `json:"active"`
	UpdatedAt            time.Time  `json:"updated_at"`
	DeletedAt            *time.Time `json:"deleted_at,omitempty"`
}

type ProfessorLattesIdentityData struct {
	ProfessorID uuid.UUID `json:"professor_id"`
	LattesID10  string    `json:"lattes_id_10"`
	LattesID16  string    `json:"lattes_id_16"`
	LattesURL   string    `json:"lattes_url"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type KnowledgeAreaData struct {
	ID         uuid.UUID  `json:"id"`
	Name       string     `json:"name"`
	Normalized string     `json:"normalized"`
	Path       string     `json:"path"`
	Level      int        `json:"level"`
	ParentID   *uuid.UUID `json:"parent_id"`
	UpdatedAt  *time.Time `json:"updated_at,omitempty"`
}

type ProfessorLattesCurriculumData struct {
	ProfessorID  uuid.UUID           `json:"professor_id"`
	CurriculumID uuid.UUID           `json:"curriculum_id"`
	Areas        []KnowledgeAreaData `json:"areas"`
	UpdatedAt    time.Time           `json:"updated_at"`
}

// ProfessorPublicationData descreve uma publicação normalizada do currículo
// Lattes. Year e DOI são opcionais (nulos quando o parser não os localiza).
type ProfessorPublicationData struct {
	ID       uuid.UUID `json:"id"`
	Position int       `json:"position"`
	Category string    `json:"category"`
	Title    string    `json:"title"`
	Details  string    `json:"details"`
	Year     *int      `json:"year,omitempty"`
	DOI      *string   `json:"doi,omitempty"`
}

// ProfessorPublicationsData carrega a lista completa de publicações de um
// professor: o replace no grafo (DELETE + INSERT) exige a lista inteira para
// remover os nós antigos que não vieram no novo scrape.
type ProfessorPublicationsData struct {
	ProfessorID  uuid.UUID                  `json:"professor_id"`
	Publications []ProfessorPublicationData `json:"publications"`
	UpdatedAt    time.Time                  `json:"updated_at"`
}

type Aggregate struct {
	Type AggregateType `json:"type"`
	ID   uuid.UUID     `json:"id"`
}

type Envelope struct {
	EventID      uuid.UUID       `json:"event_id"`
	EventVersion string          `json:"event_version"`
	EventType    EventType       `json:"event_type"`
	OccurredAt   time.Time       `json:"occurred_at"`
	Producer     string          `json:"producer"`
	Aggregate    Aggregate       `json:"aggregate"`
	Data         json.RawMessage `json:"data"`
}

type Event struct {
	ID            uuid.UUID
	AggregateType AggregateType
	AggregateID   uuid.UUID
	EventType     EventType
	Payload       json.RawMessage
	OccurredAt    time.Time
}

var newEventID = func() uuid.UUID {
	return idgen.Generator{}.New()
}

func NewOrganizationEvent(eventType EventType, data OrganizationData, occurredAt time.Time) (Event, error) {
	return newEvent(AggregateOrganization, data.ID, eventType, data, occurredAt)
}

func NewOrganizationalUnitEvent(eventType EventType, data OrganizationalUnitData, occurredAt time.Time) (Event, error) {
	return newEvent(AggregateOrganizationalUnit, data.ID, eventType, data, occurredAt)
}

func NewOrganizationalUnitTypeEvent(eventType EventType, data OrganizationalUnitTypeData, occurredAt time.Time) (Event, error) {
	return newEvent(AggregateOrganizationalUnitType, data.ID, eventType, data, occurredAt)
}

func NewAcademicTermEvent(eventType EventType, data AcademicTermData, occurredAt time.Time) (Event, error) {
	return newEvent(AggregateAcademicTerm, data.ID, eventType, data, occurredAt)
}

func NewProfessorEvent(eventType EventType, data ProfessorData, occurredAt time.Time) (Event, error) {
	data.NormalizedName = NormalizePersonName(data.FullName)
	return newEvent(AggregateProfessor, data.ID, eventType, data, occurredAt)
}

func NewProfessorAvailabilityEvent(eventType EventType, data ProfessorAvailabilityData, occurredAt time.Time) (Event, error) {
	return newEvent(AggregateProfessorAvailability, data.ID, eventType, data, occurredAt)
}

func NewTccThemeEvent(eventType EventType, data TccThemeData, occurredAt time.Time) (Event, error) {
	return newEvent(AggregateTccTheme, data.ID, eventType, data, occurredAt)
}

// NewCourseEvent cria um evento do agregado course.
func NewCourseEvent(eventType EventType, data CourseData, occurredAt time.Time) (Event, error) {
	return newEvent(AggregateCourse, data.ID, eventType, data, occurredAt)
}

func NewProfessorLattesIdentityEvent(eventType EventType, data ProfessorLattesIdentityData, occurredAt time.Time) (Event, error) {
	return newEvent(AggregateProfessorLattesIdentity, data.ProfessorID, eventType, data, occurredAt)
}

func NewProfessorLattesCurriculumEvent(eventType EventType, data ProfessorLattesCurriculumData, occurredAt time.Time) (Event, error) {
	return newEvent(AggregateProfessorLattesCurriculum, data.CurriculumID, eventType, data, occurredAt)
}

func NewKnowledgeAreaEvent(eventType EventType, data KnowledgeAreaData, occurredAt time.Time) (Event, error) {
	return newEvent(AggregateKnowledgeArea, data.ID, eventType, data, occurredAt)
}

func NewProfessorPublicationsEvent(eventType EventType, data ProfessorPublicationsData, occurredAt time.Time) (Event, error) {
	return newEvent(AggregateProfessorPublication, data.ProfessorID, eventType, data, occurredAt)
}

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

func (e Event) Outbox() (aggregateType string, aggregateID string, eventType string) {
	return string(e.AggregateType), e.AggregateID.String(), string(e.EventType)
}

func (e Event) Envelope() (Envelope, error) {
	var envelope Envelope
	if err := json.Unmarshal(e.Payload, &envelope); err != nil {
		return Envelope{}, fmt.Errorf("graph_events: decodificar envelope: %w", err)
	}
	return envelope, nil
}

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

func isDeletedEvent(eventType EventType) bool {
	return strings.HasSuffix(string(eventType), "Deleted")
}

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
		if value.ID == uuid.Nil {
			return fmt.Errorf("graph_events: id obrigatório na disponibilidade")
		}
		if value.ProfessorID == uuid.Nil {
			return fmt.Errorf("graph_events: professor_id obrigatório na disponibilidade")
		}
		if value.AcademicTermID == uuid.Nil {
			return fmt.Errorf("graph_events: academic_term_id obrigatório na disponibilidade")
		}
		switch value.Status {
		case "available", "unavailable", "not_informed":
		default:
			return fmt.Errorf("graph_events: status inválido %q na disponibilidade", value.Status)
		}
		return validateUpdatedAt(value.UpdatedAt)
	case TccThemeData:
		return validateUpdatedAt(value.UpdatedAt)
	case CourseData:
		if value.ID == uuid.Nil {
			return fmt.Errorf("graph_events: id obrigatório no curso")
		}
		if value.OrganizationalUnitID == uuid.Nil {
			return fmt.Errorf("graph_events: organizational_unit_id obrigatório no curso")
		}
		if strings.TrimSpace(value.Name) == "" {
			return fmt.Errorf("graph_events: name obrigatório no curso")
		}
		if err := validateUpdatedAt(value.UpdatedAt); err != nil {
			return err
		}
		return validateCourseLevel(value.DegreeLevel)
	case ProfessorLattesIdentityData:
		return validateUpdatedAt(value.UpdatedAt)
	case KnowledgeAreaData:
		if value.UpdatedAt == nil {
			return fmt.Errorf("graph_events: updated_at obrigatório")
		}
		if err := validateUpdatedAt(*value.UpdatedAt); err != nil {
			return err
		}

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
	case ProfessorPublicationsData:
		if value.ProfessorID == uuid.Nil {
			return fmt.Errorf("graph_events: professor_id obrigatório nas publicações")
		}
		if err := validateUpdatedAt(value.UpdatedAt); err != nil {
			return err
		}
		for index, publication := range value.Publications {
			if err := validatePublication(publication); err != nil {
				return fmt.Errorf("graph_events: publicação %d: %w", index, err)
			}
		}
		return nil
	default:
		return fmt.Errorf("graph_events: data de tipo %T não suportado", data)
	}
}

func validateUpdatedAt(updatedAt time.Time) error {
	if updatedAt.IsZero() {
		return fmt.Errorf("graph_events: updated_at obrigatório")
	}
	return nil
}

// validateCourseLevel valida degree_level em caixa alta.
func validateCourseLevel(degreeLevel string) error {
	switch degreeLevel {
	case "UNDERGRADUATE",
		"SPECIALIZATION",
		"MASTER",
		"DOCTORAL":
		return nil
	default:
		return fmt.Errorf("graph_events: degree_level inválido %q", degreeLevel)
	}
}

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

func validatePublication(publication ProfessorPublicationData) error {
	if publication.ID == uuid.Nil {
		return fmt.Errorf("id obrigatório")
	}
	if publication.Position < 0 {
		return fmt.Errorf("position inválida: %d", publication.Position)
	}
	if strings.TrimSpace(publication.Category) == "" {
		return fmt.Errorf("category obrigatório")
	}
	if strings.TrimSpace(publication.Title) == "" {
		return fmt.Errorf("title obrigatório")
	}
	if publication.Details == "" {
		return fmt.Errorf("details obrigatório")
	}
	if publication.Year != nil && (*publication.Year < 1900 || *publication.Year > 2100) {
		return fmt.Errorf("year inválido: %d", *publication.Year)
	}
	return nil
}
