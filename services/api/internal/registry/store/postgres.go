package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/graph_events"
	lattesdomain "br.edu.utfpr.bussola/api/internal/lattes/domain"
	"br.edu.utfpr.bussola/api/internal/registry/domain"
	idgen "br.edu.utfpr.bussola/api/internal/shared/id"
)

type Postgres struct {
	pool    *pgxpool.Pool
	newID   func() uuid.UUID
	publish eventPublisher
}

func NewPostgres(pool *pgxpool.Pool, newID func() uuid.UUID) *Postgres {
	if newID == nil {
		generator := idgen.Generator{}
		newID = generator.New
	}
	return &Postgres{pool: pool, newID: newID, publish: insertOutboxEvent}
}

type queryRower interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (s *Postgres) ListOrganizations(ctx context.Context) ([]domain.Organization, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, kind, name, COALESCE(acronym, ''), COALESCE(description, ''),
		       created_at, updated_at
		  FROM registry."organization"
		 WHERE deleted_at IS NULL
		 ORDER BY name, created_at`)
	if err != nil {
		return nil, fmt.Errorf("registry: list organizations: %w", err)
	}
	defer rows.Close()

	organizations := make([]domain.Organization, 0)
	for rows.Next() {
		organization, err := scanOrganization(rows)
		if err != nil {
			return nil, fmt.Errorf("registry: scan organization: %w", err)
		}
		organizations = append(organizations, organization)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("registry: iterate organizations: %w", err)
	}
	return organizations, nil
}

func (s *Postgres) GetOrganization(ctx context.Context, id uuid.UUID) (*domain.Organization, error) {
	organization, err := scanOrganization(s.pool.QueryRow(ctx, `
		SELECT id, kind, name, COALESCE(acronym, ''), COALESCE(description, ''),
		       created_at, updated_at
		  FROM registry."organization"
		 WHERE id = $1
		   AND deleted_at IS NULL`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("registry: get organization: %w", err)
	}
	return &organization, nil
}

func (s *Postgres) CreateOrganization(ctx context.Context, input domain.OrganizationCreate) (*domain.Organization, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("registry: begin create organization: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	organization, err := scanOrganization(tx.QueryRow(ctx, `
		INSERT INTO registry."organization"
			(id, kind, name, acronym, description, created_at, updated_at)
		VALUES ($1, $2, $3, NULLIF($4::text, ''), NULLIF($5::text, ''), now(), now())
		RETURNING id, kind, name, COALESCE(acronym, ''), COALESCE(description, ''),
		          created_at, updated_at`,
		s.newID(), string(input.Kind), input.Name, input.Acronym, input.Description,
	))
	if err != nil {
		return nil, fmt.Errorf("registry: create organization: %w", mapPGError(err))
	}

	event, err := graph_events.NewOrganizationEvent(
		graph_events.OrganizationCreated,
		organizationEventData(organization),
		eventTime(organization.CreatedAt, organization.UpdatedAt),
	)
	if err != nil {
		return nil, fmt.Errorf("registry: create organization event: %w", err)
	}
	if err := s.publishEvent(ctx, tx, event); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("registry: commit create organization: %w", err)
	}
	return &organization, nil
}

func (s *Postgres) UpdateOrganization(ctx context.Context, id uuid.UUID, patch domain.OrganizationPatch) (*domain.Organization, error) {
	var kind, name, acronym, description any
	if patch.Kind != nil {
		kind = string(*patch.Kind)
	}
	if patch.Name != nil {
		name = *patch.Name
	}
	if patch.Acronym != nil {
		acronym = *patch.Acronym
	}
	if patch.Description != nil {
		description = *patch.Description
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("registry: begin update organization: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	organization, err := scanOrganization(tx.QueryRow(ctx, `
		UPDATE registry."organization"
		   SET kind = COALESCE($2::varchar, kind),
		       name = COALESCE($3::text, name),
		       acronym = COALESCE($4::text, acronym),
		       description = COALESCE($5::text, description),
		       updated_at = now()
		 WHERE id = $1
		   AND deleted_at IS NULL
		 RETURNING id, kind, name, COALESCE(acronym, ''), COALESCE(description, ''),
		          created_at, updated_at`,
		id, kind, name, acronym, description,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("registry: update organization: %w", mapPGError(err))
	}

	event, err := graph_events.NewOrganizationEvent(
		graph_events.OrganizationUpdated,
		organizationEventData(organization),
		eventTime(organization.CreatedAt, organization.UpdatedAt),
	)
	if err != nil {
		return nil, fmt.Errorf("registry: update organization event: %w", err)
	}
	if err := s.publishEvent(ctx, tx, event); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("registry: commit update organization: %w", err)
	}
	return &organization, nil
}

const academicTermSelect = `
	SELECT id, organization_id, name, starts_on, ends_on, created_at, updated_at
	  FROM registry."academic_term"`

func (s *Postgres) ListAcademicTerms(ctx context.Context, organizationID uuid.UUID) ([]domain.AcademicTerm, error) {
	if err := ensureOrganization(ctx, s.pool, organizationID); err != nil {
		return nil, err
	}

	rows, err := s.pool.Query(ctx, academicTermSelect+`
		 WHERE organization_id = $1
		   AND deleted_at IS NULL
		 ORDER BY starts_on DESC, ends_on DESC, name DESC`, organizationID)
	if err != nil {
		return nil, fmt.Errorf("registry: list academic terms: %w", err)
	}
	defer rows.Close()

	terms := make([]domain.AcademicTerm, 0)
	for rows.Next() {
		term, err := scanAcademicTerm(rows)
		if err != nil {
			return nil, err
		}
		terms = append(terms, term)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("registry: iterate academic terms: %w", err)
	}
	return terms, nil
}

func (s *Postgres) GetAcademicTerm(ctx context.Context, organizationID, academicTermID uuid.UUID) (*domain.AcademicTerm, error) {
	term, err := scanAcademicTerm(s.pool.QueryRow(ctx, academicTermSelect+`
		 WHERE id = $1
		   AND organization_id = $2
		   AND deleted_at IS NULL`, academicTermID, organizationID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("registry: get academic term: %w", err)
	}
	return &term, nil
}

func (s *Postgres) CreateAcademicTerm(ctx context.Context, organizationID uuid.UUID, input domain.AcademicTermCreate) (*domain.AcademicTerm, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("registry: begin create academic term: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := ensureOrganization(ctx, tx, organizationID); err != nil {
		return nil, err
	}

	term, err := scanAcademicTerm(tx.QueryRow(ctx, `
		INSERT INTO registry."academic_term"
			(id, organization_id, name, starts_on, ends_on, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, now(), now())
		RETURNING id, organization_id, name, starts_on, ends_on, created_at, updated_at`,
		s.newID(), organizationID, input.Name, input.StartsOn, input.EndsOn,
	))
	if err != nil {
		return nil, fmt.Errorf("registry: create academic term: %w", mapPGError(err))
	}

	event, err := graph_events.NewAcademicTermEvent(
		graph_events.AcademicTermCreated,
		academicTermEventData(term),
		eventTime(term.CreatedAt, term.UpdatedAt),
	)
	if err != nil {
		return nil, fmt.Errorf("registry: create academic term event: %w", err)
	}
	if err := s.publishEvent(ctx, tx, event); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("registry: commit create academic term: %w", err)
	}
	return &term, nil
}

func (s *Postgres) UpdateAcademicTerm(ctx context.Context, organizationID, academicTermID uuid.UUID, patch domain.AcademicTermPatch) (*domain.AcademicTerm, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("registry: begin update academic term: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := ensureOrganization(ctx, tx, organizationID); err != nil {
		return nil, err
	}

	var name, startsOn, endsOn any
	if patch.Name != nil {
		name = *patch.Name
	}
	if patch.StartsOn != nil {
		startsOn = *patch.StartsOn
	}
	if patch.EndsOn != nil {
		endsOn = *patch.EndsOn
	}

	result, err := scanAcademicTerm(tx.QueryRow(ctx, `
		UPDATE registry."academic_term"
		   SET name = COALESCE($3::text, name),
		       starts_on = COALESCE($4::date, starts_on),
		       ends_on = COALESCE($5::date, ends_on),
		       updated_at = now()
		 WHERE id = $1
		   AND organization_id = $2
		   AND deleted_at IS NULL
		 RETURNING id, organization_id, name, starts_on, ends_on, created_at, updated_at`,
		academicTermID, organizationID, name, startsOn, endsOn,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("registry: update academic term: %w", mapPGError(err))
	}

	event, err := graph_events.NewAcademicTermEvent(
		graph_events.AcademicTermUpdated,
		academicTermEventData(result),
		eventTime(result.CreatedAt, result.UpdatedAt),
	)
	if err != nil {
		return nil, fmt.Errorf("registry: update academic term event: %w", err)
	}
	if err := s.publishEvent(ctx, tx, event); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("registry: commit update academic term: %w", err)
	}
	return &result, nil
}

func (s *Postgres) ListOrganizationalUnitTypes(ctx context.Context, organizationID uuid.UUID) ([]domain.OrganizationalUnitType, error) {
	if err := ensureOrganization(ctx, s.pool, organizationID); err != nil {
		return nil, err
	}

	rows, err := s.pool.Query(ctx, `
		WITH RECURSIVE type_tree AS (
			SELECT id, organization_id, parent_type_id, name, created_at, updated_at,
			       1 AS level
			  FROM registry."organizational_unit_type"
			 WHERE organization_id = $1
			   AND deleted_at IS NULL
			   AND parent_type_id IS NULL
			UNION ALL
			SELECT child.id, child.organization_id, child.parent_type_id, child.name,
			       child.created_at, child.updated_at, tree.level + 1
			  FROM registry."organizational_unit_type" child
			  JOIN type_tree tree ON child.parent_type_id = tree.id
			 WHERE child.organization_id = $1
			   AND child.deleted_at IS NULL
		)
		SELECT id, organization_id, parent_type_id::text, name, level, created_at, updated_at
		  FROM type_tree
		 ORDER BY level, name, id`, organizationID)
	if err != nil {
		return nil, fmt.Errorf("registry: list organizational unit types: %w", err)
	}
	defer rows.Close()

	types := make([]domain.OrganizationalUnitType, 0)
	for rows.Next() {
		unitType, err := scanOrganizationalUnitType(rows)
		if err != nil {
			return nil, fmt.Errorf("registry: scan organizational unit type: %w", err)
		}
		types = append(types, unitType)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("registry: iterate organizational unit types: %w", err)
	}
	return types, nil
}

func (s *Postgres) CreateOrganizationalUnitType(ctx context.Context, organizationID uuid.UUID, input domain.OrganizationalUnitTypeCreate) (*domain.OrganizationalUnitType, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("registry: begin create organizational unit type: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := ensureOrganization(ctx, tx, organizationID); err != nil {
		return nil, err
	}

	var parentTypeID any
	if input.ParentTypeID != nil {

		var found uuid.UUID
		err := tx.QueryRow(ctx, `
			SELECT id
			  FROM registry."organizational_unit_type"
			 WHERE id = $1
			   AND organization_id = $2
			   AND deleted_at IS NULL
			 FOR SHARE`, *input.ParentTypeID, organizationID).Scan(&found)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		if err != nil {
			return nil, fmt.Errorf("registry: check organizational unit type parent: %w", err)
		}
		parentTypeID = *input.ParentTypeID
	}

	unitType, err := scanOrganizationalUnitType(tx.QueryRow(ctx, `
		WITH RECURSIVE ancestors AS (
			SELECT id, parent_type_id, 1 AS level
			  FROM registry."organizational_unit_type"
			 WHERE id = $3::uuid
			UNION ALL
			SELECT parent.id, parent.parent_type_id, ancestors.level + 1
			  FROM registry."organizational_unit_type" parent
			  JOIN ancestors ON parent.id = ancestors.parent_type_id
		),
		created AS (
			INSERT INTO registry."organizational_unit_type"
				(id, organization_id, parent_type_id, name, created_at, updated_at)
			VALUES ($1, $2, $3, $4, now(), now())
			RETURNING id, organization_id, parent_type_id, name, created_at, updated_at
		)
		SELECT created.id, created.organization_id, created.parent_type_id::text,
		       created.name, COALESCE((SELECT max(level) FROM ancestors), 0) + 1,
		       created.created_at, created.updated_at
		  FROM created`,
		s.newID(), organizationID, parentTypeID, input.Name,
	))
	if err != nil {
		return nil, fmt.Errorf("registry: create organizational unit type: %w", mapPGError(err))
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("registry: commit create organizational unit type: %w", err)
	}
	return &unitType, nil
}

func (s *Postgres) DeleteOrganizationalUnitType(ctx context.Context, organizationID, organizationalUnitTypeID uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("registry: begin delete organizational unit type: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var found uuid.UUID
	err = tx.QueryRow(ctx, `
		SELECT id
		  FROM registry."organizational_unit_type"
		 WHERE id = $1
		   AND organization_id = $2
		   AND deleted_at IS NULL
		 FOR UPDATE`, organizationalUnitTypeID, organizationID).Scan(&found)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("registry: lock organizational unit type: %w", err)
	}

	var hasActiveChildren bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			  FROM registry."organizational_unit_type"
			 WHERE parent_type_id = $1
			   AND organization_id = $2
			   AND deleted_at IS NULL
		)`, organizationalUnitTypeID, organizationID).Scan(&hasActiveChildren); err != nil {
		return fmt.Errorf("registry: check organizational unit type children: %w", err)
	}
	if hasActiveChildren {
		return fmt.Errorf("%w: tipo possui tipos-filho ativos", domain.ErrConflict)
	}

	var inUse bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			  FROM registry."organizational_unit"
			 WHERE type_id = $1
			   AND organization_id = $2
			   AND deleted_at IS NULL
		)`, organizationalUnitTypeID, organizationID).Scan(&inUse); err != nil {
		return fmt.Errorf("registry: check organizational unit type usage: %w", err)
	}
	if inUse {
		return fmt.Errorf("%w: tipo em uso por unidade ativa", domain.ErrConflict)
	}

	info, err := loadOrganizationalUnitTypeInfo(ctx, tx, organizationalUnitTypeID)
	if err != nil {
		return err
	}

	var (
		unitType  domain.OrganizationalUnitType
		parentID  sql.NullString
		deletedAt sql.NullTime
	)
	err = tx.QueryRow(ctx, `
		UPDATE registry."organizational_unit_type"
		   SET deleted_at = now(),
		       updated_at = now()
		 WHERE id = $1
		   AND organization_id = $2
		 RETURNING id, organization_id, parent_type_id::text, name,
		           created_at, updated_at, deleted_at`,
		organizationalUnitTypeID, organizationID,
	).Scan(
		&unitType.ID, &unitType.OrganizationID, &parentID, &unitType.Name,
		&unitType.CreatedAt, &unitType.UpdatedAt, &deletedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("registry: delete organizational unit type: %w", mapPGError(err))
	}
	if parentID.Valid {
		parsed, parseErr := uuid.Parse(parentID.String)
		if parseErr != nil {
			return fmt.Errorf("registry: parse organizational unit type parent: %w", parseErr)
		}
		unitType.ParentTypeID = &parsed
	}

	event, err := graph_events.NewOrganizationalUnitTypeEvent(
		graph_events.OrganizationalUnitTypeDeleted,
		graph_events.OrganizationalUnitTypeData{
			ID:             unitType.ID,
			OrganizationID: unitType.OrganizationID,
			ParentTypeID:   unitType.ParentTypeID,
			Name:           unitType.Name,
			Level:          info.Level,
			UpdatedAt:      eventTime(unitType.CreatedAt, unitType.UpdatedAt),
			DeletedAt:      timeOrNil(deletedAt),
		},
		eventTime(unitType.CreatedAt, unitType.UpdatedAt),
	)
	if err != nil {
		return fmt.Errorf("registry: delete organizational unit type event: %w", err)
	}
	if err := s.publishEvent(ctx, tx, event); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("registry: commit delete organizational unit type: %w", err)
	}
	return nil
}

func timeOrNil(value sql.NullTime) *time.Time {
	if !value.Valid {
		return nil
	}
	return &value.Time
}

const organizationalUnitSelect = `
	SELECT u.id, u.organization_id, u.parent_id::text, u.type_id, t.name,
	       u.name, COALESCE(u.acronym, ''), COALESCE(u.description, ''),
	       u.created_at, u.updated_at
	  FROM registry."organizational_unit" u
	  JOIN registry."organizational_unit_type" t ON t.id = u.type_id`

func (s *Postgres) ListOrganizationalUnits(ctx context.Context, organizationID uuid.UUID, query string, page, pageSize int) ([]domain.OrganizationalUnit, error) {
	if err := ensureOrganization(ctx, s.pool, organizationID); err != nil {
		return nil, err
	}

	// page <= 0 desliga a paginação (retorna tudo); ordem inclui u.id como
	// desempate para páginas estáveis no scroll infinito.
	paged := page >= 1 && pageSize >= 1
	offset := 0
	if paged {
		offset = (page - 1) * pageSize
	}

	if query == "" {
		args := []any{organizationID}
		if paged {
			args = append(args, pageSize, offset)
		}
		rows, err := s.pool.Query(ctx, organizationalUnitSelect+`
		 WHERE u.organization_id = $1
		   AND u.deleted_at IS NULL
		 ORDER BY u.name, u.created_at, u.id`+optionalPaging(2, paged), args...)
		if err != nil {
			return nil, fmt.Errorf("registry: list organizational units: %w", err)
		}
		defer rows.Close()

		units := make([]domain.OrganizationalUnit, 0)
		for rows.Next() {
			unit, err := scanOrganizationalUnit(rows)
			if err != nil {
				return nil, fmt.Errorf("registry: scan organizational unit: %w", err)
			}
			units = append(units, unit)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("registry: iterate organizational units: %w", err)
		}
		return units, nil
	}

	// Busca insensível a caixa e acentos via registry.normalized_search
	// (lower + unaccent, com índices trigram). A query chega com trim
	// aplicado; curingas do LIKE são escapados aqui. Casa substring
	// contígua em nome ou sigla, com exatas e prefixos primeiro.
	escaped := escapeLikePattern(query)
	args := []any{organizationID, escaped}
	if paged {
		args = append(args, pageSize, offset)
	}

	rows, err := s.pool.Query(ctx, organizationalUnitSelect+`
		 WHERE u.organization_id = $1
		   AND u.deleted_at IS NULL
		   AND (registry.normalized_search(u.name) LIKE '%' || registry.normalized_search($2) || '%' ESCAPE '\'
		     OR registry.normalized_search(u.acronym) LIKE '%' || registry.normalized_search($2) || '%' ESCAPE '\')
		 ORDER BY
		   CASE
		     WHEN registry.normalized_search(u.acronym) = registry.normalized_search($2) THEN 0
		     WHEN registry.normalized_search(u.name) = registry.normalized_search($2) THEN 1
		     WHEN registry.normalized_search(u.acronym) LIKE registry.normalized_search($2) || '%' ESCAPE '\' THEN 2
		     WHEN registry.normalized_search(u.name) LIKE registry.normalized_search($2) || '%' ESCAPE '\' THEN 3
		     ELSE 4
		   END,
		   u.name, u.created_at, u.id`+optionalPaging(3, paged), args...)
	if err != nil {
		return nil, fmt.Errorf("registry: list organizational units: %w", err)
	}
	defer rows.Close()

	units := make([]domain.OrganizationalUnit, 0)
	for rows.Next() {
		unit, err := scanOrganizationalUnit(rows)
		if err != nil {
			return nil, fmt.Errorf("registry: scan organizational unit: %w", err)
		}
		units = append(units, unit)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("registry: iterate organizational units: %w", err)
	}
	return units, nil
}

func (s *Postgres) GetOrganizationalUnit(ctx context.Context, organizationID, organizationalUnitID uuid.UUID) (*domain.OrganizationalUnit, error) {
	unit, err := scanOrganizationalUnit(s.pool.QueryRow(ctx, organizationalUnitSelect+`
		 WHERE u.id = $1
		   AND u.organization_id = $2
		   AND u.deleted_at IS NULL`, organizationalUnitID, organizationID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("registry: get organizational unit: %w", err)
	}
	return &unit, nil
}

func (s *Postgres) CreateOrganizationalUnit(ctx context.Context, organizationID uuid.UUID, input domain.OrganizationalUnitCreate) (*domain.OrganizationalUnit, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("registry: begin create organizational unit: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := ensureOrganization(ctx, tx, organizationID); err != nil {
		return nil, err
	}

	var typeParent sql.NullString
	err = tx.QueryRow(ctx, `
		SELECT parent_type_id::text
		  FROM registry."organizational_unit_type"
		 WHERE id = $1
		   AND organization_id = $2
		   AND deleted_at IS NULL
		 FOR SHARE`, input.TypeID, organizationID).Scan(&typeParent)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("registry: check organizational unit type: %w", err)
	}

	var parentTypeID *uuid.UUID
	if typeParent.Valid {
		parsed, err := uuid.Parse(typeParent.String)
		if err != nil {
			return nil, fmt.Errorf("registry: parse organizational unit type parent: %w", err)
		}
		parentTypeID = &parsed
	}

	typeInfo, err := loadOrganizationalUnitTypeInfo(ctx, tx, input.TypeID)
	if err != nil {
		return nil, err
	}

	if input.ParentID != nil {
		var parentUnitTypeIDText string
		err := tx.QueryRow(ctx, `
			SELECT type_id::text
			  FROM registry."organizational_unit"
			 WHERE id = $1
			   AND organization_id = $2
			   AND deleted_at IS NULL
			 FOR SHARE`, *input.ParentID, organizationID).Scan(&parentUnitTypeIDText)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: parent_id não encontrado na organização", domain.ErrInvalidInput)
		}
		if err != nil {
			return nil, fmt.Errorf("registry: check organizational unit parent: %w", err)
		}
		parentUnitTypeID, parseErr := uuid.Parse(parentUnitTypeIDText)
		if parseErr != nil {
			return nil, fmt.Errorf("registry: parse organizational unit parent type: %w", parseErr)
		}
		if parentTypeID == nil || *parentTypeID != parentUnitTypeID {
			return nil, fmt.Errorf(
				"%w: type_id do pai deve ser igual ao parent_type_id do novo tipo",
				domain.ErrInvalidInput,
			)
		}
	} else if parentTypeID != nil {
		return nil, fmt.Errorf(
			"%w: unidade raiz exige tipo raiz (parent_type_id nulo)",
			domain.ErrInvalidInput,
		)
	}

	var parentID any
	if input.ParentID != nil {
		parentID = *input.ParentID
	}

	unit, err := scanOrganizationalUnit(tx.QueryRow(ctx, `
		INSERT INTO registry."organizational_unit"
			(id, organization_id, parent_id, type_id, name, acronym, description, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6::text, ''), NULLIF($7::text, ''), now(), now())
		RETURNING id, organization_id, parent_id::text, type_id,
		          (SELECT name FROM registry."organizational_unit_type" WHERE id = $4),
		          name, COALESCE(acronym, ''), COALESCE(description, ''), created_at, updated_at`,
		s.newID(), organizationID, parentID, input.TypeID,
		input.Name, input.Acronym, input.Description,
	))
	if err != nil {
		return nil, fmt.Errorf("registry: create organizational unit: %w", mapPGError(err))
	}
	if unit.TypeName == "" {
		unit.TypeName = typeInfo.Name
	}

	event, err := graph_events.NewOrganizationalUnitEvent(
		graph_events.OrganizationalUnitCreated,
		organizationalUnitEventData(unit, typeInfo),
		eventTime(unit.CreatedAt, unit.UpdatedAt),
	)
	if err != nil {
		return nil, fmt.Errorf("registry: create organizational unit event: %w", err)
	}
	if err := s.publishEvent(ctx, tx, event); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("registry: commit create organizational unit: %w", err)
	}
	return &unit, nil
}

func (s *Postgres) UpdateOrganizationalUnit(ctx context.Context, organizationID, organizationalUnitID uuid.UUID, patch domain.OrganizationalUnitPatch) (*domain.OrganizationalUnit, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("registry: begin update organizational unit: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := ensureOrganization(ctx, tx, organizationID); err != nil {
		return nil, err
	}

	var name any
	if patch.Name != nil {
		name = *patch.Name
	}

	unit, err := scanOrganizationalUnit(tx.QueryRow(ctx, `
		UPDATE registry."organizational_unit" AS u
		   SET name = COALESCE($3::text, name),
		       updated_at = now()
		 WHERE u.id = $1
		   AND u.organization_id = $2
		   AND u.deleted_at IS NULL
		 RETURNING u.id, u.organization_id, u.parent_id::text, u.type_id,
		           (SELECT t.name FROM registry."organizational_unit_type" AS t WHERE t.id = u.type_id),
		           u.name, COALESCE(u.acronym, ''), COALESCE(u.description, ''), u.created_at, u.updated_at`,
		organizationalUnitID, organizationID, name,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("registry: update organizational unit: %w", mapPGError(err))
	}

	typeInfo, err := loadOrganizationalUnitTypeInfo(ctx, tx, unit.TypeID)
	if err != nil {
		return nil, err
	}
	if unit.TypeName == "" {
		unit.TypeName = typeInfo.Name
	}

	event, err := graph_events.NewOrganizationalUnitEvent(
		graph_events.OrganizationalUnitUpdated,
		organizationalUnitEventData(unit, typeInfo),
		eventTime(unit.CreatedAt, unit.UpdatedAt),
	)
	if err != nil {
		return nil, fmt.Errorf("registry: update organizational unit event: %w", err)
	}
	if err := s.publishEvent(ctx, tx, event); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("registry: commit update organizational unit: %w", err)
	}
	return &unit, nil
}

const professorSelect = `
	SELECT p.id, p.organizational_unit_id, p.full_name, COALESCE(p.email, ''), p.created_at, p.updated_at
	  FROM registry."professors" p`

func (s *Postgres) ListProfessors(ctx context.Context) ([]domain.Professor, error) {
	rows, err := s.pool.Query(ctx, professorSelect+`
		 WHERE p.deleted_at IS NULL
		 ORDER BY p.full_name, p.created_at`)
	if err != nil {
		return nil, fmt.Errorf("registry: list professors: %w", err)
	}
	defer rows.Close()

	professors := make([]domain.Professor, 0)
	ids := make([]string, 0)
	for rows.Next() {
		professor, err := scanProfessor(rows)
		if err != nil {
			return nil, err
		}
		professors = append(professors, professor)
		ids = append(ids, professor.ID.String())
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("registry: iterate professors: %w", err)
	}
	if len(professors) > 0 {
		availabilities, err := s.listAvailabilities(ctx, ids)
		if err != nil {
			return nil, err
		}
		for i := range professors {
			professors[i].Availabilities = availabilities[professors[i].ID]
		}
		if err := s.attachAvailabilities(ctx, professors); err != nil {
			return nil, err
		}
	}
	return professors, nil
}

func (s *Postgres) GetProfessor(ctx context.Context, id uuid.UUID) (*domain.Professor, error) {
	professor, err := scanProfessor(s.pool.QueryRow(ctx, professorSelect+`
		 WHERE p.id = $1
		   AND p.deleted_at IS NULL`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("registry: get professor: %w", err)
	}

	availabilities, err := s.listAvailabilities(ctx, []string{id.String()})
	if err != nil {
		return nil, err
	}
	professor.Availabilities = availabilities[id]
	professors := []domain.Professor{professor}
	if err := s.attachAvailabilities(ctx, professors); err != nil {
		return nil, err
	}
	return &professors[0], nil
}

func (s *Postgres) GetProfessorByEmail(ctx context.Context, email string) (*domain.Professor, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	professor, err := scanProfessor(s.pool.QueryRow(ctx, professorSelect+`
		 WHERE lower(btrim(p.email)) = $1
		   AND p.deleted_at IS NULL`, email))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("registry: get professor by email: %w", err)
	}
	professors := []domain.Professor{professor}
	if err := s.attachAvailabilities(ctx, professors); err != nil {
		return nil, err
	}
	return &professors[0], nil
}

func (s *Postgres) GetProfessorByUserID(ctx context.Context, userID uuid.UUID) (*domain.Professor, error) {
	professor, err := scanProfessor(s.pool.QueryRow(ctx, `
		SELECT p.id, p.organizational_unit_id, p.full_name, COALESCE(p.email, ''),
		       p.created_at, p.updated_at
		  FROM registry."professor_user" pu
		  JOIN registry."professors" p ON p.id = pu.professor_id
		 WHERE pu.user_id = $1
		   AND p.deleted_at IS NULL`, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("registry: get professor by user: %w", err)
	}
	professors := []domain.Professor{professor}
	if err := s.attachAvailabilities(ctx, professors); err != nil {
		return nil, err
	}
	return &professors[0], nil
}

func (s *Postgres) CreateProfessor(ctx context.Context, input domain.ProfessorCreate) (*domain.Professor, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("registry: begin create professor: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := ensureOrganizationalUnit(ctx, tx, input.OrganizationalUnitID); err != nil {
		return nil, err
	}

	var institutionName string
	if err := tx.QueryRow(ctx, `
		SELECT o.name
		  FROM registry."organizational_unit" u
		  JOIN registry."organization" o ON o.id = u.organization_id
		 WHERE u.id = $1
		   AND u.deleted_at IS NULL
		   AND o.deleted_at IS NULL`, input.OrganizationalUnitID).Scan(&institutionName); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("registry: resolve institution: %w", err)
	}

	professorID := s.newID()
	var professor domain.Professor
	err = tx.QueryRow(ctx, `
		INSERT INTO registry."professors" (id, organizational_unit_id, full_name, email, created_at, updated_at)
		VALUES ($1, $2, $3, NULLIF($4::text, ''), now(), now())
		RETURNING id, organizational_unit_id, full_name, COALESCE(email, ''), created_at, updated_at`,
		professorID, input.OrganizationalUnitID, input.FullName, input.Email,
	).Scan(
		&professor.ID, &professor.OrganizationalUnitID, &professor.FullName, &professor.Email,
		&professor.CreatedAt, &professor.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("registry: create professor: %w", mapPGError(err))
	}

	professorEvent, err := graph_events.NewProfessorEvent(
		graph_events.ProfessorCreated,
		professorEventData(professor),
		eventTime(professor.CreatedAt, professor.UpdatedAt),
	)
	if err != nil {
		return nil, fmt.Errorf("registry: create professor event: %w", err)
	}
	if err := s.publishEvent(ctx, tx, professorEvent); err != nil {
		return nil, err
	}

	// A busca no Lattes é disparada pela fila do RabbitMQ via outbox, na
	// mesma transação: o Conduit publica a linha no exchange `cdc` (routing
	// key bussola.registry.lattes_identity_request) e o consumer do Lattes
	// resolve a identidade sem etapa manual.
	identityPayload, err := json.Marshal(lattesdomain.IdentityRequest{
		ProfessorID: professor.ID,
		FullName:    professor.FullName,
		Institution: institutionName,
	})
	if err != nil {
		return nil, fmt.Errorf("registry: marshal lattes identity request: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO registry.outbox (id, aggregate_type, aggregate_id, type, payload)
		VALUES ($1, $2, $3, $4, $5)`,
		s.newID(),
		lattesdomain.OutboxAggregateIdentityRequest,
		professor.ID.String(),
		lattesdomain.OutboxTypeIdentityRequested,
		identityPayload,
	); err != nil {
		return nil, fmt.Errorf("registry: enqueue lattes identity: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("registry: commit create professor: %w", err)
	}
	return &professor, nil
}

func (s *Postgres) UpdateProfessor(ctx context.Context, id uuid.UUID, patch domain.ProfessorPatch) (*domain.Professor, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("registry: begin update professor: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if patch.OrganizationalUnitID != nil {
		if err := ensureOrganizationalUnit(ctx, tx, *patch.OrganizationalUnitID); err != nil {
			return nil, err
		}
	}

	var organizationalUnitID any
	if patch.OrganizationalUnitID != nil {
		organizationalUnitID = *patch.OrganizationalUnitID
	}
	var fullName any
	if patch.FullName != nil {
		fullName = *patch.FullName
	}
	var email any
	if patch.Email != nil {
		email = *patch.Email
	}

	var professor domain.Professor
	err = tx.QueryRow(ctx, `
		UPDATE registry."professors"
		   SET organizational_unit_id = COALESCE($2::uuid, organizational_unit_id),
		       full_name = COALESCE($3::text, full_name),
		       email = COALESCE($4::text, email),
		       updated_at = now()
		 WHERE id = $1
		   AND deleted_at IS NULL
		 RETURNING id, organizational_unit_id, full_name, COALESCE(email, ''), created_at, updated_at`,
		id, organizationalUnitID, fullName, email,
	).Scan(
		&professor.ID, &professor.OrganizationalUnitID, &professor.FullName, &professor.Email,
		&professor.CreatedAt, &professor.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("registry: update professor: %w", mapPGError(err))
	}

	professorEvent, err := graph_events.NewProfessorEvent(
		graph_events.ProfessorUpdated,
		professorEventData(professor),
		eventTime(professor.CreatedAt, professor.UpdatedAt),
	)
	if err != nil {
		return nil, fmt.Errorf("registry: update professor event: %w", err)
	}
	if err := s.publishEvent(ctx, tx, professorEvent); err != nil {
		return nil, err
	}

	if patch.Availability != nil {
		if patch.Availability.AcademicTermID == nil {
			return nil, fmt.Errorf("%w: academic_term_id é obrigatório na disponibilidade", domain.ErrInvalidInput)
		}
		if err := ensureAcademicTerm(ctx, tx, *patch.Availability.AcademicTermID); err != nil {
			return nil, err
		}
		if _, err := upsertAvailability(ctx, tx, s.newID(), id, patch.Availability); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("registry: commit update professor: %w", err)
	}
	return s.GetProfessor(ctx, id)
}

// DeleteProfessor remove logicamente um professor.
func (s *Postgres) DeleteProfessor(ctx context.Context, id uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("registry: begin delete professor: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		professor domain.Professor
		deletedAt sql.NullTime
	)
	err = tx.QueryRow(ctx, `
		UPDATE registry."professors"
		   SET deleted_at = now(), updated_at = now()
		 WHERE id = $1
		   AND deleted_at IS NULL
		 RETURNING id, organizational_unit_id, full_name, COALESCE(email, ''), created_at, updated_at, deleted_at`,
		id,
	).Scan(
		&professor.ID, &professor.OrganizationalUnitID, &professor.FullName, &professor.Email,
		&professor.CreatedAt, &professor.UpdatedAt, &deletedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("registry: delete professor: %w", mapPGError(err))
	}

	event, err := graph_events.NewProfessorEvent(
		graph_events.ProfessorDeleted,
		professorEventDataWithDeleted(professor, timeOrNil(deletedAt)),
		eventTime(professor.CreatedAt, professor.UpdatedAt),
	)
	if err != nil {
		return fmt.Errorf("registry: delete professor event: %w", err)
	}
	if err := s.publishEvent(ctx, tx, event); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("registry: commit delete professor: %w", err)
	}
	return nil
}

// LinkProfessorUser grava o vínculo 1:1 em registry.professor_user. É
// idempotente para o mesmo par; conflitos com outro usuário/docente retornam
// ErrConflict.
func (s *Postgres) LinkProfessorUser(ctx context.Context, professorID, userID uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("registry: begin link professor user: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var professorExists bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			  FROM registry."professors"
			 WHERE id = $1
			   AND deleted_at IS NULL
		)`, professorID).Scan(&professorExists); err != nil {
		return fmt.Errorf("registry: check professor for link: %w", err)
	}
	if !professorExists {
		return domain.ErrNotFound
	}

	var insertedUserID uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO registry."professor_user" (professor_id, user_id, created_at, updated_at)
		VALUES ($1, $2, now(), now())
		ON CONFLICT (professor_id) DO NOTHING
		RETURNING user_id`, professorID, userID).Scan(&insertedUserID)
	switch {
	case err == nil:
	case errors.Is(err, pgx.ErrNoRows):
		var existingUserID uuid.UUID
		if err := tx.QueryRow(ctx, `
			SELECT user_id
			  FROM registry."professor_user"
			 WHERE professor_id = $1`, professorID).Scan(&existingUserID); err != nil {
			return fmt.Errorf("registry: read existing professor user link: %w", err)
		}
		if existingUserID != userID {
			return fmt.Errorf("%w: professor já vinculado a outro usuário", domain.ErrConflict)
		}
	default:
		return fmt.Errorf("registry: link professor user: %w", mapPGError(err))
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("registry: commit link professor user: %w", err)
	}
	return nil
}

const themeSelect = `
	SELECT id, professor_id, title, description, active, created_at, updated_at
	  FROM registry."professor_tcc_themes"`

func (s *Postgres) ListThemes(ctx context.Context, professorID uuid.UUID) ([]domain.Theme, error) {
	if err := ensureProfessor(ctx, s.pool, professorID); err != nil {
		return nil, err
	}

	rows, err := s.pool.Query(ctx, themeSelect+`
		 WHERE professor_id = $1
		   AND deleted_at IS NULL
		 ORDER BY active DESC, title, created_at`, professorID)
	if err != nil {
		return nil, fmt.Errorf("registry: list themes: %w", err)
	}
	defer rows.Close()

	themes := make([]domain.Theme, 0)
	for rows.Next() {
		theme, err := scanTheme(rows)
		if err != nil {
			return nil, err
		}
		themes = append(themes, theme)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("registry: iterate themes: %w", err)
	}
	return themes, nil
}

const publicationSelect = `
	SELECT id, professor_id, position, category, title, details, year, doi,
	       created_at, updated_at
	  FROM lattes.professor_publication`

// ListPublications lista as publicações de um docente com filtros opcionais
// (título, categorias e intervalo de anos) e paginação via LIMIT/OFFSET. A
// ordenação por título e id mantém páginas estáveis e preserva a ordem já
// exibida pelo /search. O filtro textual usa registry.normalized_search
// (minúsculas e sem acentos) com escape de curingas do LIKE.
func (s *Postgres) ListPublications(
	ctx context.Context,
	professorID uuid.UUID,
	filter domain.PublicationFilter,
	limit, offset int,
) ([]domain.Publication, int, error) {
	if limit < 1 {
		return nil, 0, fmt.Errorf("%w: limit deve ser maior que zero", domain.ErrInvalidInput)
	}
	if offset < 0 {
		return nil, 0, fmt.Errorf("%w: offset deve ser maior ou igual a zero", domain.ErrInvalidInput)
	}
	if err := ensureProfessor(ctx, s.pool, professorID); err != nil {
		return nil, 0, err
	}

	where := ` WHERE professor_id = $1`
	args := []any{professorID}
	if filter.Query != "" {
		args = append(args, escapeLikePattern(filter.Query))
		where += fmt.Sprintf(
			` AND registry.normalized_search(title) LIKE '%%' || registry.normalized_search($%d) || '%%' ESCAPE '\'`,
			len(args),
		)
	}
	if len(filter.Categories) > 0 {
		args = append(args, filter.Categories)
		where += fmt.Sprintf(` AND category = ANY($%d)`, len(args))
	}
	if filter.YearMin != nil {
		args = append(args, *filter.YearMin)
		where += fmt.Sprintf(` AND year >= $%d`, len(args))
	}
	if filter.YearMax != nil {
		args = append(args, *filter.YearMax)
		where += fmt.Sprintf(` AND year <= $%d`, len(args))
	}

	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM lattes.professor_publication`+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("registry: count publications: %w", err)
	}
	if total == 0 {
		return []domain.Publication{}, 0, nil
	}

	limitParam := len(args) + 1
	offsetParam := len(args) + 2
	queryArgs := append(append([]any{}, args...), limit, offset)
	rows, err := s.pool.Query(ctx,
		publicationSelect+where+fmt.Sprintf(` ORDER BY title, id LIMIT $%d OFFSET $%d`, limitParam, offsetParam),
		queryArgs...,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("registry: list publications: %w", err)
	}
	defer rows.Close()

	publications := make([]domain.Publication, 0)
	for rows.Next() {
		publication, err := scanPublication(rows)
		if err != nil {
			return nil, 0, err
		}
		publications = append(publications, publication)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("registry: iterate publications: %w", err)
	}
	return publications, total, nil
}

// ListPublicationFilters devolve o total de publicações do docente e as
// opções distintas de categoria e ano usadas pelos selects de filtro.
func (s *Postgres) ListPublicationFilters(ctx context.Context, professorID uuid.UUID) (int, []string, []int, error) {
	if err := ensureProfessor(ctx, s.pool, professorID); err != nil {
		return 0, nil, nil, err
	}

	var total int
	if err := s.pool.QueryRow(ctx, `
		SELECT count(*)
		  FROM lattes.professor_publication
		 WHERE professor_id = $1`, professorID).Scan(&total); err != nil {
		return 0, nil, nil, fmt.Errorf("registry: count publications: %w", err)
	}

	categoryRows, err := s.pool.Query(ctx, `
		SELECT DISTINCT category
		  FROM lattes.professor_publication
		 WHERE professor_id = $1
		 ORDER BY category`, professorID)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("registry: list publication categories: %w", err)
	}
	defer categoryRows.Close()

	categories := make([]string, 0)
	for categoryRows.Next() {
		var category string
		if err := categoryRows.Scan(&category); err != nil {
			return 0, nil, nil, fmt.Errorf("registry: scan publication category: %w", err)
		}
		categories = append(categories, category)
	}
	if err := categoryRows.Err(); err != nil {
		return 0, nil, nil, fmt.Errorf("registry: iterate publication categories: %w", err)
	}

	yearRows, err := s.pool.Query(ctx, `
		SELECT DISTINCT year
		  FROM lattes.professor_publication
		 WHERE professor_id = $1
		   AND year IS NOT NULL
		 ORDER BY year DESC`, professorID)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("registry: list publication years: %w", err)
	}
	defer yearRows.Close()

	years := make([]int, 0)
	for yearRows.Next() {
		var year sql.NullInt64
		if err := yearRows.Scan(&year); err != nil {
			return 0, nil, nil, fmt.Errorf("registry: scan publication year: %w", err)
		}
		if year.Valid {
			years = append(years, int(year.Int64))
		}
	}
	if err := yearRows.Err(); err != nil {
		return 0, nil, nil, fmt.Errorf("registry: iterate publication years: %w", err)
	}

	return total, categories, years, nil
}

func (s *Postgres) GetTheme(ctx context.Context, professorID, themeID uuid.UUID) (*domain.Theme, error) {
	theme, err := scanTheme(s.pool.QueryRow(ctx, themeSelect+`
		 WHERE id = $1
		   AND professor_id = $2
		   AND deleted_at IS NULL`, themeID, professorID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("registry: get theme: %w", err)
	}
	return &theme, nil
}

func (s *Postgres) CreateTheme(ctx context.Context, professorID uuid.UUID, input domain.ThemeCreate) (*domain.Theme, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("registry: begin create theme: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := ensureProfessor(ctx, tx, professorID); err != nil {
		return nil, err
	}

	active := true
	if input.Active != nil {
		active = *input.Active
	}

	var theme domain.Theme
	err = tx.QueryRow(ctx, `
		INSERT INTO registry."professor_tcc_themes"
			(id, professor_id, title, description, active, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, now(), now())
		RETURNING id, professor_id, title, description, active, created_at, updated_at`,
		s.newID(), professorID, input.Title, input.Description, active,
	).Scan(
		&theme.ID, &theme.ProfessorID, &theme.Title, &theme.Description,
		&theme.Active, &theme.CreatedAt, &theme.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("registry: create theme: %w", mapPGError(err))
	}

	event, err := graph_events.NewTccThemeEvent(
		graph_events.TccThemeCreated,
		themeEventData(theme),
		eventTime(theme.CreatedAt, theme.UpdatedAt),
	)
	if err != nil {
		return nil, fmt.Errorf("registry: create theme event: %w", err)
	}
	if err := s.publishEvent(ctx, tx, event); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("registry: commit create theme: %w", err)
	}
	return &theme, nil
}

func (s *Postgres) UpdateTheme(ctx context.Context, professorID, themeID uuid.UUID, patch domain.ThemePatch) (*domain.Theme, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("registry: begin update theme: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var title, description, active any
	if patch.Title != nil {
		title = *patch.Title
	}
	if patch.Description != nil {
		description = *patch.Description
	}
	if patch.Active != nil {
		active = *patch.Active
	}

	var theme domain.Theme
	err = tx.QueryRow(ctx, `
		UPDATE registry."professor_tcc_themes"
		   SET title = COALESCE($3::text, title),
		       description = COALESCE($4::text, description),
		       active = COALESCE($5::boolean, active),
		       updated_at = now()
		 WHERE id = $1
		   AND professor_id = $2
		   AND deleted_at IS NULL
		 RETURNING id, professor_id, title, description, active, created_at, updated_at`,
		themeID, professorID, title, description, active,
	).Scan(
		&theme.ID, &theme.ProfessorID, &theme.Title, &theme.Description,
		&theme.Active, &theme.CreatedAt, &theme.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("registry: update theme: %w", mapPGError(err))
	}

	event, err := graph_events.NewTccThemeEvent(
		graph_events.TccThemeUpdated,
		themeEventData(theme),
		eventTime(theme.CreatedAt, theme.UpdatedAt),
	)
	if err != nil {
		return nil, fmt.Errorf("registry: update theme event: %w", err)
	}
	if err := s.publishEvent(ctx, tx, event); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("registry: commit update theme: %w", err)
	}
	return &theme, nil
}

const availabilitySelect = `
	SELECT a.id, a.professor_id, a.academic_term_id, a.status, a.theme_ids, a.created_at, a.updated_at,
	       t.id AS term_id, t.organization_id AS term_organization_id, t.name AS term_name,
	       t.starts_on AS term_starts_on, t.ends_on AS term_ends_on,
	       t.created_at AS term_created_at, t.updated_at AS term_updated_at
	  FROM registry."professor_availability" a
	  JOIN registry."academic_term" t ON t.id = a.academic_term_id`

func (s *Postgres) ListAvailabilities(ctx context.Context, professorID uuid.UUID) ([]domain.Availability, error) {
	if err := ensureProfessor(ctx, s.pool, professorID); err != nil {
		return nil, err
	}

	rows, err := s.pool.Query(ctx, availabilitySelect+`
		 WHERE a.professor_id = $1
		   AND a.deleted_at IS NULL
		 ORDER BY a.created_at, a.id`, professorID)
	if err != nil {
		return nil, fmt.Errorf("registry: list availabilities: %w", err)
	}
	defer rows.Close()

	items := make([]domain.Availability, 0)
	for rows.Next() {
		item, err := scanAvailability(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("registry: iterate availabilities: %w", err)
	}
	return items, nil
}

func (s *Postgres) GetAvailability(ctx context.Context, professorID, availabilityID uuid.UUID) (*domain.Availability, error) {
	item, err := scanAvailability(s.pool.QueryRow(ctx, availabilitySelect+`
		 WHERE a.id = $1
		   AND a.professor_id = $2
		   AND a.deleted_at IS NULL`, availabilityID, professorID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("registry: get availability: %w", err)
	}
	return &item, nil
}

func (s *Postgres) CreateAvailability(ctx context.Context, professorID uuid.UUID, input domain.AvailabilityCreate) (*domain.Availability, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("registry: begin create availability: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := ensureProfessor(ctx, tx, professorID); err != nil {
		return nil, err
	}
	if err := ensureProfessorAcademicTerm(ctx, tx, professorID, input.AcademicTermID); err != nil {
		return nil, err
	}

	themeIDs := input.ThemeIDs
	if themeIDs == nil {
		themeIDs = []uuid.UUID{}
	}

	var item domain.Availability
	err = tx.QueryRow(ctx, `
		INSERT INTO registry."professor_availability"
			(id, professor_id, academic_term_id, status, theme_ids, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, now(), now())
		RETURNING id, professor_id, academic_term_id, status, theme_ids, created_at, updated_at`,
		s.newID(), professorID, input.AcademicTermID, string(input.Status), themeIDs,
	).Scan(
		&item.ID, &item.ProfessorID, &item.AcademicTermID, &item.Status,
		&item.ThemeIDs, &item.CreatedAt, &item.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("registry: create availability: %w", mapPGError(err))
	}
	if item.ThemeIDs == nil {
		item.ThemeIDs = []uuid.UUID{}
	}

	term, err := academicTermOf(ctx, tx, item.AcademicTermID)
	if err != nil {
		return nil, err
	}
	item.AcademicTerm = term

	event, err := graph_events.NewProfessorAvailabilityEvent(
		graph_events.ProfessorAvailabilityUpdated,
		availabilityEventData(item),
		eventTime(item.CreatedAt, item.UpdatedAt),
	)
	if err != nil {
		return nil, fmt.Errorf("registry: create availability event: %w", err)
	}
	if err := s.publishEvent(ctx, tx, event); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("registry: commit create availability: %w", err)
	}
	return &item, nil
}

func (s *Postgres) UpdateAvailability(ctx context.Context, professorID, availabilityID uuid.UUID, patch domain.AvailabilityPatch) (*domain.Availability, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("registry: begin update availability: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var status, themeIDs any
	if patch.Status != nil {
		status = string(*patch.Status)
	}
	if patch.ThemeIDs != nil {
		ids := *patch.ThemeIDs
		if ids == nil {
			ids = []uuid.UUID{}
		}
		themeIDs = ids
	}

	var item domain.Availability
	err = tx.QueryRow(ctx, `
		UPDATE registry."professor_availability"
		   SET status = COALESCE($3::text, status),
		       theme_ids = COALESCE($4::uuid[], theme_ids),
		       updated_at = now()
		 WHERE id = $1
		   AND professor_id = $2
		   AND deleted_at IS NULL
		 RETURNING id, professor_id, academic_term_id, status, theme_ids, created_at, updated_at`,
		availabilityID, professorID, status, themeIDs,
	).Scan(
		&item.ID, &item.ProfessorID, &item.AcademicTermID, &item.Status,
		&item.ThemeIDs, &item.CreatedAt, &item.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("registry: update availability: %w", mapPGError(err))
	}
	if item.ThemeIDs == nil {
		item.ThemeIDs = []uuid.UUID{}
	}

	term, err := academicTermOf(ctx, tx, item.AcademicTermID)
	if err != nil {
		return nil, err
	}
	item.AcademicTerm = term

	event, err := graph_events.NewProfessorAvailabilityEvent(
		graph_events.ProfessorAvailabilityUpdated,
		availabilityEventData(item),
		eventTime(item.CreatedAt, item.UpdatedAt),
	)
	if err != nil {
		return nil, fmt.Errorf("registry: update availability event: %w", err)
	}
	if err := s.publishEvent(ctx, tx, event); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("registry: commit update availability: %w", err)
	}
	return &item, nil
}

func ensureProfessorAcademicTerm(ctx context.Context, db queryRower, professorID, academicTermID uuid.UUID) error {
	if err := ensureAcademicTerm(ctx, db, academicTermID); err != nil {
		return err
	}

	var professorOrg uuid.UUID
	if err := db.QueryRow(ctx, `
		SELECT u.organization_id
		  FROM registry."professors" p
		  JOIN registry."organizational_unit" u ON u.id = p.organizational_unit_id
		 WHERE p.id = $1
		   AND p.deleted_at IS NULL
		   AND u.deleted_at IS NULL`, professorID).Scan(&professorOrg); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrNotFound
		}
		return fmt.Errorf("registry: resolve professor organization: %w", err)
	}

	var termOrg uuid.UUID
	if err := db.QueryRow(ctx, `
		SELECT organization_id
		  FROM registry."academic_term"
		 WHERE id = $1
		   AND deleted_at IS NULL`, academicTermID).Scan(&termOrg); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrNotFound
		}
		return fmt.Errorf("registry: resolve academic term organization: %w", err)
	}

	if professorOrg != termOrg {
		return fmt.Errorf("%w: academic_term_id does not belong to professor organization", domain.ErrInvalidInput)
	}
	return nil
}

func scanAvailability(row pgx.Row) (domain.Availability, error) {
	var item domain.Availability
	err := row.Scan(
		&item.ID, &item.ProfessorID, &item.AcademicTermID, &item.Status,
		&item.ThemeIDs, &item.CreatedAt, &item.UpdatedAt,
		&item.AcademicTerm.ID, &item.AcademicTerm.OrganizationID, &item.AcademicTerm.Name,
		&item.AcademicTerm.StartsOn, &item.AcademicTerm.EndsOn,
		&item.AcademicTerm.CreatedAt, &item.AcademicTerm.UpdatedAt,
	)
	if err != nil {
		return item, fmt.Errorf("registry: scan availability: %w", err)
	}
	if item.ThemeIDs == nil {
		item.ThemeIDs = []uuid.UUID{}
	}
	return item, nil
}

func academicTermOf(ctx context.Context, db queryRower, academicTermID uuid.UUID) (domain.AcademicTerm, error) {
	term, err := scanAcademicTerm(db.QueryRow(ctx, academicTermSelect+`
		 WHERE id = $1
		   AND deleted_at IS NULL`, academicTermID))
	if err != nil {
		return domain.AcademicTerm{}, fmt.Errorf("registry: load academic term: %w", err)
	}
	return term, nil
}

func (s *Postgres) UpsertKnowledgeArea(ctx context.Context, area domain.KnowledgeArea) (*domain.KnowledgeArea, error) {
	if area.ID == uuid.Nil {
		return nil, fmt.Errorf("%w: id da área é obrigatório", domain.ErrInvalidInput)
	}
	stored, err := scanKnowledgeArea(s.pool.QueryRow(ctx, `
		INSERT INTO registry."knowledge_area"
			(id, name, name_normalized, parent_id, level, path, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, now(), now())
		ON CONFLICT (id) DO UPDATE
		   SET name = EXCLUDED.name,
		       name_normalized = EXCLUDED.name_normalized,
		       parent_id = EXCLUDED.parent_id,
		       level = EXCLUDED.level,
		       path = EXCLUDED.path,
		       updated_at = now()
		RETURNING id, name, name_normalized, parent_id, level, path, created_at, updated_at`,
		area.ID, area.Name, area.Normalized, nullableUUID(area.ParentID), area.Level, area.Path,
	))
	if err != nil {
		return nil, fmt.Errorf("registry: upsert knowledge area: %w", mapPGError(err))
	}
	return &stored, nil
}

func (s *Postgres) ListKnowledgeAreas(ctx context.Context, limit, offset int, query string) ([]domain.KnowledgeArea, int, error) {
	if limit < 1 {
		return nil, 0, fmt.Errorf("%w: limit deve ser maior que zero", domain.ErrInvalidInput)
	}
	if offset < 0 {
		return nil, 0, fmt.Errorf("%w: offset deve ser maior ou igual a zero", domain.ErrInvalidInput)
	}

	if query == "" {
		var total int
		if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM registry."knowledge_area"`).Scan(&total); err != nil {
			return nil, 0, fmt.Errorf("registry: count knowledge areas: %w", err)
		}
		if total == 0 {
			return []domain.KnowledgeArea{}, 0, nil
		}

		rows, err := s.pool.Query(ctx, `
		SELECT id, name, name_normalized, parent_id, level, path, created_at, updated_at
		  FROM registry."knowledge_area"
		 ORDER BY path, id
		 LIMIT $1 OFFSET $2`, limit, offset)
		if err != nil {
			return nil, 0, fmt.Errorf("registry: list knowledge areas: %w", err)
		}
		defer rows.Close()

		areas := make([]domain.KnowledgeArea, 0)
		for rows.Next() {
			area, err := scanKnowledgeArea(rows)
			if err != nil {
				return nil, 0, fmt.Errorf("registry: scan knowledge area: %w", err)
			}
			areas = append(areas, area)
		}
		if err := rows.Err(); err != nil {
			return nil, 0, fmt.Errorf("registry: iterate knowledge areas: %w", err)
		}
		return areas, total, nil
	}

	segments := strings.Split(query, "/")
	escaped := make([]string, 0, len(segments))
	for _, segment := range segments {
		if segment == "" {
			continue
		}
		escaped = append(escaped, escapeLikePattern(segment))
	}
	if len(escaped) == 0 {
		return []domain.KnowledgeArea{}, 0, nil
	}
	last := escaped[len(escaped)-1]
	pathPattern := "%" + strings.Join(escaped, "%/%") + "%"
	namePattern := "%" + last + "%"

	var total int
	if err := s.pool.QueryRow(ctx, `
		SELECT count(*)
		  FROM registry."knowledge_area"
		 WHERE path ILIKE $1 ESCAPE '\'
		    OR name_normalized ILIKE $2 ESCAPE '\'`, pathPattern, namePattern).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("registry: count knowledge areas: %w", err)
	}
	if total == 0 {
		return []domain.KnowledgeArea{}, 0, nil
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id, name, name_normalized, parent_id, level, path, created_at, updated_at
		  FROM registry."knowledge_area"
		 WHERE path ILIKE $1 ESCAPE '\'
		    OR name_normalized ILIKE $2 ESCAPE '\'
		 ORDER BY
		   CASE
		     WHEN path = $3 THEN 0
		     WHEN path LIKE $3 || '/%' THEN 1
		     WHEN path LIKE $3 || '%' THEN 2
		     WHEN name_normalized LIKE $4 || '%' THEN 3
		     ELSE 4
		   END,
		   path, id
		 LIMIT $5 OFFSET $6`, pathPattern, namePattern, query, escaped[len(escaped)-1], limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("registry: list knowledge areas: %w", err)
	}
	defer rows.Close()

	areas := make([]domain.KnowledgeArea, 0)
	for rows.Next() {
		area, err := scanKnowledgeArea(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("registry: scan knowledge area: %w", err)
		}
		areas = append(areas, area)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("registry: iterate knowledge areas: %w", err)
	}
	return areas, total, nil
}

// escapeLikePattern escapa os curingas do LIKE ('\', '%' e '_').
func escapeLikePattern(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `%`, `\%`)
	value = strings.ReplaceAll(value, `_`, `\_`)
	return value
}

// optionalPaging devolve o sufixo LIMIT/OFFSET com placeholders a partir de
// firstParam (ex.: firstParam=2 gera " LIMIT $2 OFFSET $3"), ou string
// vazia quando a paginação está desligada.
func optionalPaging(firstParam int, paged bool) string {
	if !paged {
		return ""
	}
	return fmt.Sprintf(` LIMIT $%d OFFSET $%d`, firstParam, firstParam+1)
}

func nullableUUID(id *uuid.UUID) any {
	if id == nil {
		return nil
	}
	return *id
}

func scanKnowledgeArea(row pgx.Row) (domain.KnowledgeArea, error) {
	var (
		area     domain.KnowledgeArea
		parentID sql.NullString
	)
	err := row.Scan(
		&area.ID, &area.Name, &area.Normalized, &parentID, &area.Level,
		&area.Path, &area.CreatedAt, &area.UpdatedAt,
	)
	if err != nil {
		return area, err
	}
	if parentID.Valid {
		parsed, err := uuid.Parse(parentID.String)
		if err != nil {
			return area, err
		}
		area.ParentID = &parsed
	}
	return area, nil
}

func scanOrganization(row pgx.Row) (domain.Organization, error) {
	var (
		organization domain.Organization
		kind         string
	)
	err := row.Scan(
		&organization.ID, &kind, &organization.Name,
		&organization.Acronym, &organization.Description,
		&organization.CreatedAt, &organization.UpdatedAt,
	)
	organization.Kind = domain.OrganizationKind(kind)
	return organization, err
}

func scanOrganizationalUnitType(row pgx.Row) (domain.OrganizationalUnitType, error) {
	var (
		unitType     domain.OrganizationalUnitType
		parentTypeID sql.NullString
	)
	err := row.Scan(
		&unitType.ID, &unitType.OrganizationID, &parentTypeID, &unitType.Name,
		&unitType.Level, &unitType.CreatedAt, &unitType.UpdatedAt,
	)
	if err != nil {
		return unitType, err
	}
	if parentTypeID.Valid {
		parsed, err := uuid.Parse(parentTypeID.String)
		if err != nil {
			return unitType, err
		}
		unitType.ParentTypeID = &parsed
	}
	return unitType, nil
}

func scanOrganizationalUnit(row pgx.Row) (domain.OrganizationalUnit, error) {
	var (
		unit     domain.OrganizationalUnit
		parentID sql.NullString
	)
	err := row.Scan(
		&unit.ID, &unit.OrganizationID, &parentID, &unit.TypeID, &unit.TypeName, &unit.Name,
		&unit.Acronym, &unit.Description, &unit.CreatedAt, &unit.UpdatedAt,
	)
	if err != nil {
		return unit, err
	}
	if parentID.Valid {
		parsed, err := uuid.Parse(parentID.String)
		if err != nil {
			return unit, err
		}
		unit.ParentID = &parsed
	}
	return unit, nil
}

func scanProfessor(row pgx.Row) (domain.Professor, error) {
	var professor domain.Professor
	err := row.Scan(
		&professor.ID, &professor.OrganizationalUnitID, &professor.FullName, &professor.Email,
		&professor.CreatedAt, &professor.UpdatedAt,
	)
	return professor, err
}

func scanAcademicTerm(row pgx.Row) (domain.AcademicTerm, error) {
	var term domain.AcademicTerm
	err := row.Scan(
		&term.ID, &term.OrganizationID, &term.Name,
		&term.StartsOn, &term.EndsOn, &term.CreatedAt, &term.UpdatedAt,
	)
	return term, err
}

func scanTheme(row pgx.Row) (domain.Theme, error) {
	var theme domain.Theme
	err := row.Scan(
		&theme.ID, &theme.ProfessorID, &theme.Title, &theme.Description,
		&theme.Active, &theme.CreatedAt, &theme.UpdatedAt,
	)
	return theme, err
}

func scanPublication(row pgx.Row) (domain.Publication, error) {
	var (
		publication domain.Publication
		year        sql.NullInt64
		doi         sql.NullString
	)
	err := row.Scan(
		&publication.ID, &publication.ProfessorID, &publication.Position,
		&publication.Category, &publication.Title, &publication.Details,
		&year, &doi, &publication.CreatedAt, &publication.UpdatedAt,
	)
	if err != nil {
		return publication, fmt.Errorf("registry: scan publication: %w", err)
	}
	if year.Valid {
		value := int(year.Int64)
		publication.Year = &value
	}
	if doi.Valid {
		value := doi.String
		publication.DOI = &value
	}
	return publication, nil
}

func (s *Postgres) listAvailabilities(ctx context.Context, professorIDs []string) (map[uuid.UUID][]domain.ProfessorAvailability, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT professor_id, academic_term_id, available, notes
		  FROM registry."professor_tcc_availability"
		 WHERE professor_id = ANY($1::uuid[])
		   AND deleted_at IS NULL
		 ORDER BY created_at`, professorIDs)
	if err != nil {
		return nil, fmt.Errorf("registry: list availabilities: %w", err)
	}
	defer rows.Close()

	result := make(map[uuid.UUID][]domain.ProfessorAvailability)
	for rows.Next() {
		var (
			professorID  uuid.UUID
			academicTerm sql.NullString
			available    bool
			notes        string
		)
		if err := rows.Scan(
			&professorID, &academicTerm, &available, &notes,
		); err != nil {
			return nil, fmt.Errorf("registry: scan availability: %w", err)
		}
		availability := domain.ProfessorAvailability{
			Available: available,
			Notes:     notes,
		}
		if academicTerm.Valid {
			termID, err := uuid.Parse(academicTerm.String)
			if err != nil {
				return nil, fmt.Errorf("registry: parse availability academic term: %w", err)
			}
			availability.AcademicTermID = &termID
		}
		result[professorID] = append(result[professorID], availability)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("registry: iterate availabilities: %w", err)
	}
	return result, nil
}

// attachAvailabilities preenche o modelo novo de disponibilidade
// (registry.professor_availability, com status + theme_ids) nos professores
// listados. Garante fatias não nulas para serializar como [].
func (s *Postgres) attachAvailabilities(ctx context.Context, professors []domain.Professor) error {
	ids := make([]string, 0, len(professors))
	for _, professor := range professors {
		ids = append(ids, professor.ID.String())
	}
	rows, err := s.pool.Query(ctx, `
		SELECT professor_id, id, academic_term_id, status, theme_ids, created_at, updated_at
		  FROM registry."professor_availability"
		 WHERE professor_id = ANY($1::uuid[])
		   AND deleted_at IS NULL
		 ORDER BY created_at, id`, ids)
	if err != nil {
		return fmt.Errorf("registry: list professor availabilities: %w", err)
	}
	defer rows.Close()

	byProfessor := make(map[uuid.UUID][]domain.Availability, len(professors))
	for rows.Next() {
		var item domain.Availability
		if err := rows.Scan(
			&item.ProfessorID, &item.ID, &item.AcademicTermID,
			&item.Status, &item.ThemeIDs, &item.CreatedAt, &item.UpdatedAt,
		); err != nil {
			return fmt.Errorf("registry: scan professor availability: %w", err)
		}
		if item.ThemeIDs == nil {
			item.ThemeIDs = []uuid.UUID{}
		}
		byProfessor[item.ProfessorID] = append(byProfessor[item.ProfessorID], item)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("registry: iterate professor availabilities: %w", err)
	}
	for i := range professors {
		professors[i].Availability = byProfessor[professors[i].ID]
		if professors[i].Availability == nil {
			professors[i].Availability = []domain.Availability{}
		}
	}
	return nil
}

func applyAvailabilityPatch(availability *domain.ProfessorAvailability, patch *domain.ProfessorAvailabilityPatch) {
	if patch.AcademicTermID != nil {
		availability.AcademicTermID = patch.AcademicTermID
	}
	if patch.Available != nil {
		availability.Available = *patch.Available
	}
	if patch.Notes != nil {
		availability.Notes = *patch.Notes
	}
}

func upsertAvailability(ctx context.Context, tx pgx.Tx, newID, professorID uuid.UUID, patch *domain.ProfessorAvailabilityPatch) (availabilitySnapshot, error) {
	var available, notes any
	if patch.Available != nil {
		available = *patch.Available
	}
	if patch.Notes != nil {
		notes = *patch.Notes
	}

	var stored availabilitySnapshot
	err := tx.QueryRow(ctx, `
		INSERT INTO registry."professor_tcc_availability"
			(id, professor_id, academic_term_id, available, notes, created_at, updated_at)
		VALUES (
			$1, $2, $3,
			COALESCE($4::boolean, false),
			COALESCE($5::text, ''),
			now(), now()
		)
		ON CONFLICT (professor_id, academic_term_id) DO UPDATE
		   SET available = COALESCE($4::boolean, registry."professor_tcc_availability".available),
		       notes = COALESCE($5::text, registry."professor_tcc_availability".notes),
		       updated_at = now(),
		       deleted_at = NULL
		RETURNING id, professor_id, academic_term_id, available, notes, created_at, updated_at`,
		newID, professorID, *patch.AcademicTermID, available, notes,
	).Scan(
		&stored.ID, &stored.ProfessorID, &stored.AcademicTermID,
		&stored.Available, &stored.Notes,
		&stored.CreatedAt, &stored.UpdatedAt,
	)
	if err != nil {
		return availabilitySnapshot{}, fmt.Errorf("registry: upsert availability: %w", mapPGError(err))
	}
	return stored, nil
}

func ensureOrganization(ctx context.Context, db queryRower, id uuid.UUID) error {
	var exists bool
	if err := db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			  FROM registry."organization"
			 WHERE id = $1
			   AND deleted_at IS NULL
		)`, id).Scan(&exists); err != nil {
		return fmt.Errorf("registry: check organization: %w", err)
	}
	if !exists {
		return domain.ErrNotFound
	}
	return nil
}

func ensureOrganizationalUnit(ctx context.Context, db queryRower, id uuid.UUID) error {
	var exists bool
	if err := db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			  FROM registry."organizational_unit"
			 WHERE id = $1
			   AND deleted_at IS NULL
		)`, id).Scan(&exists); err != nil {
		return fmt.Errorf("registry: check organizational unit: %w", err)
	}
	if !exists {
		return domain.ErrNotFound
	}
	return nil
}

func ensureProfessor(ctx context.Context, db queryRower, id uuid.UUID) error {
	var exists bool
	if err := db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			  FROM registry."professors"
			 WHERE id = $1
			   AND deleted_at IS NULL
		)`, id).Scan(&exists); err != nil {
		return fmt.Errorf("registry: check professor: %w", err)
	}
	if !exists {
		return domain.ErrNotFound
	}
	return nil
}

func ensureAcademicTerm(ctx context.Context, db queryRower, id uuid.UUID) error {
	var exists bool
	if err := db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			  FROM registry."academic_term"
			 WHERE id = $1
			   AND deleted_at IS NULL
		)`, id).Scan(&exists); err != nil {
		return fmt.Errorf("registry: check academic term: %w", err)
	}
	if !exists {
		return domain.ErrNotFound
	}
	return nil
}

func ensureOrganizationalUnitInOrganization(ctx context.Context, db queryRower, organizationID, unitID uuid.UUID) error {
	var exists bool
	if err := db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			  FROM registry."organizational_unit"
			 WHERE id = $1
			   AND organization_id = $2
			   AND deleted_at IS NULL
		)`, unitID, organizationID).Scan(&exists); err != nil {
		return fmt.Errorf("registry: check organizational unit: %w", err)
	}
	if !exists {
		return domain.ErrNotFound
	}
	return nil
}

const courseSelect = `
	SELECT id, organizational_unit_id, name, COALESCE(acronym, ''), COALESCE(description, ''),
	       degree_level, active, created_at, updated_at
	  FROM registry."course"`

// ListCourses lista os cursos ativos de uma unidade organizacional.
func (s *Postgres) ListCourses(ctx context.Context, organizationID, organizationalUnitID uuid.UUID) ([]domain.Course, error) {
	if err := ensureOrganizationalUnitInOrganization(ctx, s.pool, organizationID, organizationalUnitID); err != nil {
		return nil, err
	}

	rows, err := s.pool.Query(ctx, courseSelect+`
		 WHERE organizational_unit_id = $1
		   AND deleted_at IS NULL
		 ORDER BY name, created_at`, organizationalUnitID)
	if err != nil {
		return nil, fmt.Errorf("registry: list courses: %w", err)
	}
	defer rows.Close()

	courses := make([]domain.Course, 0)
	for rows.Next() {
		course, err := scanCourse(rows)
		if err != nil {
			return nil, err
		}
		courses = append(courses, course)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("registry: iterate courses: %w", err)
	}
	return courses, nil
}

// GetCourse busca um curso da unidade organizacional.
func (s *Postgres) GetCourse(ctx context.Context, organizationID, organizationalUnitID, courseID uuid.UUID) (*domain.Course, error) {
	if err := ensureOrganizationalUnitInOrganization(ctx, s.pool, organizationID, organizationalUnitID); err != nil {
		return nil, err
	}
	course, err := scanCourse(s.pool.QueryRow(ctx, courseSelect+`
		 WHERE id = $1
		   AND organizational_unit_id = $2
		   AND deleted_at IS NULL`, courseID, organizationalUnitID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("registry: get course: %w", err)
	}
	return &course, nil
}

// CreateCourse cria um curso ligado à unidade organizacional.
func (s *Postgres) CreateCourse(ctx context.Context, organizationID, organizationalUnitID uuid.UUID, input domain.CourseCreate) (*domain.Course, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("registry: begin create course: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := ensureOrganizationalUnitInOrganization(ctx, tx, organizationID, organizationalUnitID); err != nil {
		return nil, err
	}

	active := true
	if input.Active != nil {
		active = *input.Active
	}

	course, err := scanCourse(tx.QueryRow(ctx, `
		INSERT INTO registry."course"
			(id, organizational_unit_id, name, acronym, description, degree_level, active, created_at, updated_at)
		VALUES ($1, $2, $3, NULLIF($4::text, ''), NULLIF($5::text, ''), $6, $7, now(), now())
		RETURNING id, organizational_unit_id, name, COALESCE(acronym, ''), COALESCE(description, ''),
		          degree_level, active, created_at, updated_at`,
		s.newID(), organizationalUnitID, input.Name, input.Acronym, input.Description,
		string(input.DegreeLevel), active,
	))
	if err != nil {
		return nil, fmt.Errorf("registry: create course: %w", mapPGError(err))
	}

	event, err := graph_events.NewCourseEvent(
		graph_events.CourseCreated,
		courseEventData(course),
		eventTime(course.CreatedAt, course.UpdatedAt),
	)
	if err != nil {
		return nil, fmt.Errorf("registry: create course event: %w", err)
	}
	if err := s.publishEvent(ctx, tx, event); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("registry: commit create course: %w", err)
	}
	return &course, nil
}

// UpdateCourse atualiza parcialmente um curso da unidade organizacional.
func (s *Postgres) UpdateCourse(ctx context.Context, organizationID, organizationalUnitID, courseID uuid.UUID, patch domain.CoursePatch) (*domain.Course, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("registry: begin update course: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := ensureOrganizationalUnitInOrganization(ctx, tx, organizationID, organizationalUnitID); err != nil {
		return nil, err
	}

	var name, acronym, description, degreeLevel, active any
	if patch.Name != nil {
		name = *patch.Name
	}
	if patch.Acronym != nil {
		acronym = *patch.Acronym
	}
	if patch.Description != nil {
		description = *patch.Description
	}
	if patch.DegreeLevel != nil {
		degreeLevel = string(*patch.DegreeLevel)
	}
	if patch.Active != nil {
		active = *patch.Active
	}

	course, err := scanCourse(tx.QueryRow(ctx, `
		UPDATE registry."course"
		   SET name = COALESCE($3::text, name),
		       acronym = CASE WHEN $4::text IS NULL THEN acronym WHEN btrim($4::text) = '' THEN NULL ELSE $4::text END,
		       description = CASE WHEN $5::text IS NULL THEN description WHEN btrim($5::text) = '' THEN NULL ELSE $5::text END,
		       degree_level = COALESCE($6::text, degree_level),
		       active = COALESCE($7::boolean, active),
		       updated_at = now()
		 WHERE id = $1
		   AND organizational_unit_id = $2
		   AND deleted_at IS NULL
		 RETURNING id, organizational_unit_id, name, COALESCE(acronym, ''), COALESCE(description, ''),
		           degree_level, active, created_at, updated_at`,
		courseID, organizationalUnitID, name, acronym, description, degreeLevel, active,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("registry: update course: %w", mapPGError(err))
	}

	event, err := graph_events.NewCourseEvent(
		graph_events.CourseUpdated,
		courseEventData(course),
		eventTime(course.CreatedAt, course.UpdatedAt),
	)
	if err != nil {
		return nil, fmt.Errorf("registry: update course event: %w", err)
	}
	if err := s.publishEvent(ctx, tx, event); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("registry: commit update course: %w", err)
	}
	return &course, nil
}

// DeleteCourse remove logicamente um curso da unidade organizacional.
func (s *Postgres) DeleteCourse(ctx context.Context, organizationID, organizationalUnitID, courseID uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("registry: begin delete course: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := ensureOrganizationalUnitInOrganization(ctx, tx, organizationID, organizationalUnitID); err != nil {
		return err
	}

	var (
		course    domain.Course
		deletedAt sql.NullTime
	)
	err = tx.QueryRow(ctx, `
		UPDATE registry."course"
		   SET deleted_at = now(), updated_at = now()
		 WHERE id = $1
		   AND organizational_unit_id = $2
		   AND deleted_at IS NULL
		 RETURNING id, organizational_unit_id, name, COALESCE(acronym, ''), COALESCE(description, ''),
		           degree_level, active, created_at, updated_at, deleted_at`,
		courseID, organizationalUnitID,
	).Scan(
		&course.ID, &course.OrganizationalUnitID, &course.Name, &course.Acronym, &course.Description,
		&course.DegreeLevel, &course.Active, &course.CreatedAt, &course.UpdatedAt, &deletedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("registry: delete course: %w", mapPGError(err))
	}

	event, err := graph_events.NewCourseEvent(
		graph_events.CourseDeleted,
		courseEventDataWithDeleted(course, timeOrNil(deletedAt)),
		eventTime(course.CreatedAt, course.UpdatedAt),
	)
	if err != nil {
		return fmt.Errorf("registry: delete course event: %w", err)
	}
	if err := s.publishEvent(ctx, tx, event); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("registry: commit delete course: %w", err)
	}
	return nil
}

func scanCourse(row pgx.Row) (domain.Course, error) {
	var (
		course domain.Course
		degree string
	)
	err := row.Scan(
		&course.ID, &course.OrganizationalUnitID, &course.Name,
		&course.Acronym, &course.Description,
		&degree, &course.Active, &course.CreatedAt, &course.UpdatedAt,
	)
	if err != nil {
		return course, fmt.Errorf("registry: scan course: %w", err)
	}
	course.DegreeLevel = domain.DegreeLevel(degree)
	return course, nil
}

func mapPGError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}

	switch pgErr.Code {
	case "23505":
		return fmt.Errorf("%w: %s", domain.ErrConflict, pgErr.ConstraintName)
	case "23503":
		return fmt.Errorf("%w: %s", domain.ErrConflict, pgErr.ConstraintName)
	case "23514":
		return fmt.Errorf("%w: %s", domain.ErrInvalidInput, pgErr.ConstraintName)
	default:
		return err
	}
}
