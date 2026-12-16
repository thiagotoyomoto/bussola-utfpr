package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"br.edu.utfpr.bussola/api/internal/graph_events"
	"br.edu.utfpr.bussola/api/internal/registry/domain"
)

type eventPublisher func(ctx context.Context, tx pgx.Tx, event graph_events.Event) error

func insertOutboxEvent(ctx context.Context, tx pgx.Tx, event graph_events.Event) error {
	if err := event.Validate(); err != nil {
		return fmt.Errorf("registry: validar outbox event: %w", err)
	}

	aggregateType, aggregateID, eventType := event.Outbox()
	if _, err := tx.Exec(ctx, `
		INSERT INTO registry.outbox (id, aggregate_type, aggregate_id, type, payload)
		VALUES ($1, $2, $3, $4, $5)`,
		event.ID, aggregateType, aggregateID, eventType, event.Payload,
	); err != nil {
		return fmt.Errorf("registry: publicar outbox event %s: %w", event.EventType, err)
	}
	return nil
}

func (s *Postgres) publishEvent(ctx context.Context, tx pgx.Tx, event graph_events.Event) error {
	if s.publish == nil {
		return insertOutboxEvent(ctx, tx, event)
	}
	return s.publish(ctx, tx, event)
}

func eventTime(createdAt time.Time, updatedAt *time.Time) time.Time {
	if updatedAt != nil && !updatedAt.IsZero() {
		return updatedAt.UTC()
	}
	return createdAt.UTC()
}

type organizationalUnitTypeInfo struct {
	Name  string
	Level int
}

func loadOrganizationalUnitTypeInfo(ctx context.Context, db queryRower, typeID uuid.UUID) (organizationalUnitTypeInfo, error) {
	var info organizationalUnitTypeInfo
	err := db.QueryRow(ctx, `
		WITH RECURSIVE ancestors AS (
			SELECT id, parent_type_id, 1 AS level
			  FROM registry."organizational_unit_type"
			 WHERE id = $1
			UNION ALL
			SELECT parent.id, parent.parent_type_id, ancestors.level + 1
			  FROM registry."organizational_unit_type" parent
			  JOIN ancestors ON parent.id = ancestors.parent_type_id
		)
		SELECT t.name, COALESCE((SELECT max(level) FROM ancestors), 1)
		  FROM registry."organizational_unit_type" t
		 WHERE t.id = $1`, typeID).Scan(&info.Name, &info.Level)
	if errors.Is(err, pgx.ErrNoRows) {
		return info, domain.ErrNotFound
	}
	if err != nil {
		return info, fmt.Errorf("registry: carregar tipo de unidade organizacional: %w", err)
	}
	return info, nil
}

func organizationEventData(organization domain.Organization) graph_events.OrganizationData {
	return graph_events.OrganizationData{
		ID:          organization.ID,
		Kind:        string(organization.Kind),
		Name:        organization.Name,
		Acronym:     organization.Acronym,
		Description: organization.Description,
		UpdatedAt:   eventTime(organization.CreatedAt, organization.UpdatedAt),
	}
}

func organizationalUnitEventData(unit domain.OrganizationalUnit, info organizationalUnitTypeInfo) graph_events.OrganizationalUnitData {
	return graph_events.OrganizationalUnitData{
		ID:             unit.ID,
		OrganizationID: unit.OrganizationID,
		ParentID:       unit.ParentID,
		TypeID:         unit.TypeID,
		TypeName:       info.Name,
		TypeLevel:      info.Level,
		Name:           unit.Name,
		Acronym:        unit.Acronym,
		Description:    unit.Description,
		UpdatedAt:      eventTime(unit.CreatedAt, unit.UpdatedAt),
	}
}

func academicTermEventData(term domain.AcademicTerm) graph_events.AcademicTermData {
	return graph_events.AcademicTermData{
		ID:             term.ID,
		OrganizationID: term.OrganizationID,
		Name:           term.Name,
		StartsOn:       term.StartsOn,
		EndsOn:         term.EndsOn,
		UpdatedAt:      eventTime(term.CreatedAt, term.UpdatedAt),
	}
}

func professorEventData(professor domain.Professor) graph_events.ProfessorData {
	return graph_events.ProfessorData{
		ID:                   professor.ID,
		OrganizationalUnitID: professor.OrganizationalUnitID,
		FullName:             professor.FullName,
		UpdatedAt:            eventTime(professor.CreatedAt, professor.UpdatedAt),
	}
}

// professorEventDataWithDeleted anexa o deleted_at ao snapshot de remoção.
func professorEventDataWithDeleted(professor domain.Professor, deletedAt *time.Time) graph_events.ProfessorData {
	data := professorEventData(professor)
	data.DeletedAt = deletedAt
	if deletedAt != nil {
		data.UpdatedAt = deletedAt.UTC()
	}
	return data
}

func themeEventData(theme domain.Theme) graph_events.TccThemeData {
	return graph_events.TccThemeData{
		ID:          theme.ID,
		ProfessorID: theme.ProfessorID,
		Title:       theme.Title,
		Description: theme.Description,
		Active:      theme.Active,
		UpdatedAt:   eventTime(theme.CreatedAt, theme.UpdatedAt),
	}
}

// courseEventData converte um curso para o snapshot do grafo.
func courseEventData(course domain.Course) graph_events.CourseData {
	return graph_events.CourseData{
		ID:                   course.ID,
		OrganizationalUnitID: course.OrganizationalUnitID,
		Name:                 course.Name,
		Acronym:              course.Acronym,
		Description:          course.Description,
		DegreeLevel:          string(course.DegreeLevel),
		Active:               course.Active,
		UpdatedAt:            eventTime(course.CreatedAt, course.UpdatedAt),
	}
}

// courseEventDataWithDeleted anexa o deleted_at ao snapshot de remoção.
func courseEventDataWithDeleted(course domain.Course, deletedAt *time.Time) graph_events.CourseData {
	data := courseEventData(course)
	data.DeletedAt = deletedAt
	if deletedAt != nil {
		data.UpdatedAt = deletedAt.UTC()
	}
	return data
}

func availabilityEventData(item domain.Availability) graph_events.ProfessorAvailabilityData {
	themeIDs := item.ThemeIDs
	if themeIDs == nil {
		themeIDs = []uuid.UUID{}
	}
	return graph_events.ProfessorAvailabilityData{
		ID:             item.ID,
		ProfessorID:    item.ProfessorID,
		AcademicTermID: item.AcademicTermID,
		Status:         string(item.Status),
		ThemeIDs:       themeIDs,
		UpdatedAt:      eventTime(item.CreatedAt, item.UpdatedAt),
	}
}

type availabilitySnapshot struct {
	ID             uuid.UUID
	ProfessorID    uuid.UUID
	AcademicTermID uuid.UUID
	Available      bool
	Notes          string
	CreatedAt      time.Time
	UpdatedAt      *time.Time
}

func (a availabilitySnapshot) domain() domain.ProfessorAvailability {
	termID := a.AcademicTermID
	return domain.ProfessorAvailability{
		AcademicTermID: &termID,
		Available:      a.Available,
		Notes:          a.Notes,
	}
}
