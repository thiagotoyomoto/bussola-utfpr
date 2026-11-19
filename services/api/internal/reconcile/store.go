package reconcile

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/graph_events"
)

// Store lê snapshots de domínio e grava eventos de reparo nas outboxes
// (registry.outbox para agregados do `registry`, lattes.outbox para agregados
// do `lattes`). Os eventos entram na fila do CDC e o consumidor AMQP
// (graph-writer) os aplica com o mesmo tradutor e a mesma idempotência.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore cria o adapter. pool nil falha no primeiro uso, não na construção,
// seguindo o padrão dos stores vizinhos.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Snapshot devolve os eventos de um agregado a partir das tabelas de domínio
// (linhas ativas). O formato é o mesmo do BackfillStore: o reconciliador usa
// key/updated_at/data para o diff e o event para reconstruir o reparo.
func (s *Store) Snapshot(ctx context.Context, aggregate graph_events.AggregateType) ([]graph_events.Event, error) {
	switch aggregate {
	case graph_events.AggregateOrganization:
		return s.organizationEvents(ctx)
	case graph_events.AggregateOrganizationalUnit:
		return s.organizationalUnitEvents(ctx)
	case graph_events.AggregateAcademicTerm:
		return s.academicTermEvents(ctx)
	case graph_events.AggregateProfessor:
		return s.professorEvents(ctx)
	case graph_events.AggregateProfessorAvailability:
		return s.availabilityEvents(ctx)
	case graph_events.AggregateTccTheme:
		return s.themeEvents(ctx)
	case graph_events.AggregateProfessorLattesIdentity:
		return s.lattesIdentityEvents(ctx)
	case graph_events.AggregateProfessorLattesCurriculum:
		return s.lattesCurriculumEvents(ctx)
	default:
		return nil, fmt.Errorf("%w: agregado %q sem snapshot", ErrInvalidInput, aggregate)
	}
}

// Repair reconstrói um evento (novo id, occurred_at novo, data preservada do
// Postgres) e o enfileira em graph_events. key é o id da linha, exceto no
// Lattes (identity/curriculum), onde é o professor_id — mesma convenção do
// diff. O event_type é validado contra o agregado pelos construtores.
func (s *Store) Repair(ctx context.Context, aggregate graph_events.AggregateType, key uuid.UUID, eventType graph_events.EventType) (graph_events.Event, error) {
	if key == uuid.Nil {
		return graph_events.Event{}, fmt.Errorf("%w: chave vazia", ErrInvalidInput)
	}
	if eventType == "" {
		return graph_events.Event{}, fmt.Errorf("%w: event_type vazio", ErrInvalidInput)
	}
	occurredAt := time.Now().UTC()

	var (
		event graph_events.Event
		err   error
	)
	switch aggregate {
	case graph_events.AggregateOrganization:
		var data graph_events.OrganizationData
		if data, err = s.organizationRow(ctx, key); err == nil {
			event, err = graph_events.NewOrganizationEvent(eventType, data, occurredAt)
		}
	case graph_events.AggregateOrganizationalUnit:
		var data graph_events.OrganizationalUnitData
		if data, err = s.organizationalUnitRow(ctx, key); err == nil {
			event, err = graph_events.NewOrganizationalUnitEvent(eventType, data, occurredAt)
		}
	case graph_events.AggregateAcademicTerm:
		var data graph_events.AcademicTermData
		if data, err = s.academicTermRow(ctx, key); err == nil {
			event, err = graph_events.NewAcademicTermEvent(eventType, data, occurredAt)
		}
	case graph_events.AggregateProfessor:
		var data graph_events.ProfessorData
		if data, err = s.professorRow(ctx, key); err == nil {
			event, err = graph_events.NewProfessorEvent(eventType, data, occurredAt)
		}
	case graph_events.AggregateProfessorAvailability:
		var data graph_events.ProfessorAvailabilityData
		if data, err = s.availabilityRow(ctx, key); err == nil {
			event, err = graph_events.NewProfessorAvailabilityEvent(eventType, data, occurredAt)
		}
	case graph_events.AggregateTccTheme:
		var data graph_events.TccThemeData
		if data, err = s.themeRow(ctx, key); err == nil {
			event, err = graph_events.NewTccThemeEvent(eventType, data, occurredAt)
		}
	case graph_events.AggregateProfessorLattesIdentity:
		var data graph_events.ProfessorLattesIdentityData
		if data, err = s.lattesIdentityRow(ctx, key); err == nil {
			event, err = graph_events.NewProfessorLattesIdentityEvent(eventType, data, occurredAt)
		}
	case graph_events.AggregateProfessorLattesCurriculum:
		var data graph_events.ProfessorLattesCurriculumData
		if data, err = s.lattesCurriculumRow(ctx, key); err == nil {
			event, err = graph_events.NewProfessorLattesCurriculumEvent(eventType, data, occurredAt)
		}
	default:
		return graph_events.Event{}, fmt.Errorf("%w: agregado %q sem reparo", ErrInvalidInput, aggregate)
	}
	if err != nil {
		return graph_events.Event{}, err
	}
	if err := event.Validate(); err != nil {
		return graph_events.Event{}, fmt.Errorf("reconcile: evento de reparo inválido: %w", err)
	}

	if err := s.insertOutboxEvent(ctx, event); err != nil {
		return graph_events.Event{}, err
	}
	return event, nil
}

// insertOutboxEvent grava o envelope em outbox na mesma forma do write
// transacional dos stores de domínio. O consumidor AMQP aplica a partir daí.
//
// Roteamento por módulo: eventos de agregados do `lattes`
// (professor_lattes_identity, professor_lattes_curriculum) vão para
// lattes.outbox (routing key bussola.lattes.<aggregate_type>); os demais
// (agregados do `registry`) vão para registry.outbox
// (bussola.registry.<aggregate_type>).
func (s *Store) insertOutboxEvent(ctx context.Context, event graph_events.Event) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("reconcile: iniciar reparo: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	aggregateType, aggregateID, eventType := event.Outbox()
	table := outboxTable(aggregateType)
	if _, err := tx.Exec(ctx, `
		INSERT INTO `+table+` (id, aggregate_type, aggregate_id, type, payload)
		VALUES ($1, $2, $3, $4, $5)`,
		event.ID, aggregateType, aggregateID, eventType, event.Payload,
	); err != nil {
		return fmt.Errorf("reconcile: reemitir evento %s (%s): %w", event.ID, event.EventType, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("reconcile: commit do reparo: %w", err)
	}
	return nil
}

// outboxTable escolhe a outbox do módulo dono do agregado: agregados do
// `lattes` publicam em lattes.outbox, os demais (registry) em registry.outbox.
// Tabela nova precisa entrar aqui para o reparo continuar funcionando.
func outboxTable(aggregateType string) string {
	switch graph_events.AggregateType(aggregateType) {
	case graph_events.AggregateProfessorLattesIdentity,
		graph_events.AggregateProfessorLattesCurriculum:
		return "lattes.outbox"
	default:
		return "registry.outbox"
	}
}

// snapshotTime espelha eventTime dos stores: updated_at quando presente, com
// fallback para created_at.
func snapshotTime(createdAt time.Time, updatedAt sql.NullTime) time.Time {
	if updatedAt.Valid && !updatedAt.Time.IsZero() {
		return updatedAt.Time.UTC()
	}
	return createdAt.UTC()
}

// optionalUUID converte parent_id/academic_term_id nulos.
func optionalUUID(value sql.NullString) (*uuid.UUID, error) {
	if !value.Valid {
		return nil, nil
	}
	parsed, err := uuid.Parse(value.String)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

// OrganizationEvents devolve as organizações ativas.
func (s *Store) organizationEvents(ctx context.Context) ([]graph_events.Event, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, kind, name, COALESCE(acronym, ''), COALESCE(description, ''),
		       created_at, updated_at
		  FROM registry."organization"
		 WHERE deleted_at IS NULL
		 ORDER BY name, created_at, id`)
	if err != nil {
		return nil, fmt.Errorf("consultar organizations: %w", err)
	}
	defer rows.Close()

	events := make([]graph_events.Event, 0)
	for rows.Next() {
		var (
			data      graph_events.OrganizationData
			createdAt time.Time
			updatedAt sql.NullTime
		)
		if err := rows.Scan(
			&data.ID, &data.Kind, &data.Name, &data.Acronym, &data.Description,
			&createdAt, &updatedAt,
		); err != nil {
			return nil, fmt.Errorf("ler organization: %w", err)
		}
		data.UpdatedAt = snapshotTime(createdAt, updatedAt)
		event, err := graph_events.NewOrganizationEvent(
			graph_events.OrganizationCreated, data, data.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterar organizations: %w", err)
	}
	return events, nil
}

// organizationRow carrega uma organização ativa pelo id.
func (s *Store) organizationRow(ctx context.Context, id uuid.UUID) (graph_events.OrganizationData, error) {
	var (
		data      graph_events.OrganizationData
		createdAt time.Time
		updatedAt sql.NullTime
	)
	err := s.pool.QueryRow(ctx, `
		SELECT id, kind, name, COALESCE(acronym, ''), COALESCE(description, ''),
		       created_at, updated_at
		  FROM registry."organization"
		 WHERE id = $1
		   AND deleted_at IS NULL`,
		id,
	).Scan(
		&data.ID, &data.Kind, &data.Name, &data.Acronym, &data.Description,
		&createdAt, &updatedAt,
	)
	if err != nil {
		return graph_events.OrganizationData{}, notFoundOr("organization", id, err)
	}
	data.UpdatedAt = snapshotTime(createdAt, updatedAt)
	return data, nil
}

// OrganizationalUnitEvents devolve as unidades ativas em ordem hierárquica
// (raízes antes das filhas), com o tipo do catálogo já desnormalizado
// (type_name/type_level) como no payload transacional.
func (s *Store) organizationalUnitEvents(ctx context.Context) ([]graph_events.Event, error) {
	rows, err := s.pool.Query(ctx, `
		WITH RECURSIVE unit_type_level AS (
			SELECT id, parent_type_id, 1 AS level
			  FROM registry."organizational_unit_type"
			UNION
			SELECT parent.id, parent.parent_type_id, child.level + 1
			  FROM registry."organizational_unit_type" parent
			  JOIN unit_type_level child ON parent.id = child.parent_type_id
			 WHERE child.level < 64
		),
		unit_depth AS (
			SELECT id, 0 AS depth
			  FROM registry."organizational_unit"
			 WHERE parent_id IS NULL
			UNION
			SELECT unit.id, depth.depth + 1
			  FROM registry."organizational_unit" unit
			  JOIN unit_depth depth ON unit.parent_id = depth.id
			 WHERE depth.depth < 64
		)
		SELECT u.id, u.organization_id, u.parent_id::text, u.type_id, u.name,
		       COALESCE(u.acronym, ''), COALESCE(u.description, ''),
		       u.created_at, u.updated_at,
		       t.name,
		       COALESCE((SELECT max(ut.level) FROM unit_type_level ut WHERE ut.id = u.type_id), 1)
		  FROM registry."organizational_unit" u
		  JOIN registry."organizational_unit_type" t ON t.id = u.type_id
		  LEFT JOIN unit_depth d ON d.id = u.id
		 WHERE u.deleted_at IS NULL
		 ORDER BY COALESCE(d.depth, 0), u.name, u.created_at, u.id`)
	if err != nil {
		return nil, fmt.Errorf("consultar organizational_units: %w", err)
	}
	defer rows.Close()

	events := make([]graph_events.Event, 0)
	for rows.Next() {
		data, err := scanOrganizationalUnit(rows)
		if err != nil {
			return nil, err
		}
		event, err := graph_events.NewOrganizationalUnitEvent(
			graph_events.OrganizationalUnitCreated, data, data.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterar organizational_units: %w", err)
	}
	return events, nil
}

// organizationalUnitRow carrega uma unidade ativa pelo id, com o nível do
// tipo derivado da cadeia de parent_type_id (mesma regra do snapshot).
func (s *Store) organizationalUnitRow(ctx context.Context, id uuid.UUID) (graph_events.OrganizationalUnitData, error) {
	row := s.pool.QueryRow(ctx, `
		WITH RECURSIVE ancestors AS (
			SELECT id, parent_type_id, 1 AS level
			  FROM registry."organizational_unit_type"
			 WHERE id = (SELECT type_id FROM registry."organizational_unit" WHERE id = $1)
			UNION ALL
			SELECT parent.id, parent.parent_type_id, ancestors.level + 1
			  FROM registry."organizational_unit_type" parent
			  JOIN ancestors ON parent.id = ancestors.parent_type_id
			 WHERE ancestors.level < 64
		)
		SELECT u.id, u.organization_id, u.parent_id::text, u.type_id, u.name,
		       COALESCE(u.acronym, ''), COALESCE(u.description, ''),
		       u.created_at, u.updated_at,
		       t.name,
		       COALESCE((SELECT max(a.level) FROM ancestors a), 1)
		  FROM registry."organizational_unit" u
		  JOIN registry."organizational_unit_type" t ON t.id = u.type_id
		 WHERE u.id = $1
		   AND u.deleted_at IS NULL`,
		id,
	)
	data, err := scanOrganizationalUnit(row)
	if err != nil {
		return graph_events.OrganizationalUnitData{}, notFoundOr("organizational_unit", id, err)
	}
	return data, nil
}

// organizationalUnitRowScanner cobre QueryRow e Rows (ambos têm Scan).
type organizationalUnitRowScanner interface {
	Scan(dest ...any) error
}

func scanOrganizationalUnit(row organizationalUnitRowScanner) (graph_events.OrganizationalUnitData, error) {
	var (
		data      graph_events.OrganizationalUnitData
		parentID  sql.NullString
		createdAt time.Time
		updatedAt sql.NullTime
	)
	if err := row.Scan(
		&data.ID, &data.OrganizationID, &parentID, &data.TypeID, &data.Name,
		&data.Acronym, &data.Description, &createdAt, &updatedAt,
		&data.TypeName, &data.TypeLevel,
	); err != nil {
		return graph_events.OrganizationalUnitData{}, fmt.Errorf("ler organizational_unit: %w", err)
	}
	parentUUID, err := optionalUUID(parentID)
	if err != nil {
		return graph_events.OrganizationalUnitData{}, fmt.Errorf("organizational_unit %s: parent_id inválido: %w", data.ID, err)
	}
	data.ParentID = parentUUID
	data.UpdatedAt = snapshotTime(createdAt, updatedAt)
	return data, nil
}

// AcademicTermEvents devolve os períodos letivos ativos.
func (s *Store) academicTermEvents(ctx context.Context) ([]graph_events.Event, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, organization_id, year, term, name, starts_on, ends_on,
		       created_at, updated_at
		  FROM registry."academic_terms"
		 WHERE deleted_at IS NULL
		 ORDER BY year, term, name, id`)
	if err != nil {
		return nil, fmt.Errorf("consultar academic_terms: %w", err)
	}
	defer rows.Close()

	events := make([]graph_events.Event, 0)
	for rows.Next() {
		data, err := scanAcademicTerm(rows)
		if err != nil {
			return nil, err
		}
		event, err := graph_events.NewAcademicTermEvent(
			graph_events.AcademicTermCreated, data, data.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterar academic_terms: %w", err)
	}
	return events, nil
}

// academicTermRow carrega um período letivo ativo pelo id.
func (s *Store) academicTermRow(ctx context.Context, id uuid.UUID) (graph_events.AcademicTermData, error) {
	data, err := scanAcademicTerm(s.pool.QueryRow(ctx, `
		SELECT id, organization_id, year, term, name, starts_on, ends_on,
		       created_at, updated_at
		  FROM registry."academic_terms"
		 WHERE id = $1
		   AND deleted_at IS NULL`,
		id,
	))
	if err != nil {
		return graph_events.AcademicTermData{}, notFoundOr("academic_term", id, err)
	}
	return data, nil
}

// academicTermRowScanner cobre QueryRow e Rows (ambos têm Scan).
type academicTermRowScanner interface {
	Scan(dest ...any) error
}

func scanAcademicTerm(row academicTermRowScanner) (graph_events.AcademicTermData, error) {
	var (
		data      graph_events.AcademicTermData
		createdAt time.Time
		updatedAt sql.NullTime
	)
	if err := row.Scan(
		&data.ID, &data.OrganizationID, &data.Year, &data.Term, &data.Name,
		&data.StartsOn, &data.EndsOn, &createdAt, &updatedAt,
	); err != nil {
		return graph_events.AcademicTermData{}, fmt.Errorf("ler academic_term: %w", err)
	}
	data.UpdatedAt = snapshotTime(createdAt, updatedAt)
	return data, nil
}

// ProfessorEvents devolve os professores ativos.
func (s *Store) professorEvents(ctx context.Context) ([]graph_events.Event, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, organizational_unit_id, full_name, created_at, updated_at
		  FROM registry."professors"
		 WHERE deleted_at IS NULL
		 ORDER BY full_name, created_at, id`)
	if err != nil {
		return nil, fmt.Errorf("consultar professors: %w", err)
	}
	defer rows.Close()

	events := make([]graph_events.Event, 0)
	for rows.Next() {
		data, err := scanProfessor(rows)
		if err != nil {
			return nil, err
		}
		event, err := graph_events.NewProfessorEvent(
			graph_events.ProfessorCreated, data, data.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterar professors: %w", err)
	}
	return events, nil
}

// professorRow carrega um professor ativo pelo id.
func (s *Store) professorRow(ctx context.Context, id uuid.UUID) (graph_events.ProfessorData, error) {
	data, err := scanProfessor(s.pool.QueryRow(ctx, `
		SELECT id, organizational_unit_id, full_name, created_at, updated_at
		  FROM registry."professors"
		 WHERE id = $1
		   AND deleted_at IS NULL`,
		id,
	))
	if err != nil {
		return graph_events.ProfessorData{}, notFoundOr("professor", id, err)
	}
	return data, nil
}

// professorRowScanner cobre QueryRow e Rows (ambos têm Scan).
type professorRowScanner interface {
	Scan(dest ...any) error
}

func scanProfessor(row professorRowScanner) (graph_events.ProfessorData, error) {
	var (
		data      graph_events.ProfessorData
		createdAt time.Time
		updatedAt sql.NullTime
	)
	if err := row.Scan(
		&data.ID, &data.OrganizationalUnitID, &data.FullName,
		&createdAt, &updatedAt,
	); err != nil {
		return graph_events.ProfessorData{}, fmt.Errorf("ler professor: %w", err)
	}
	data.UpdatedAt = snapshotTime(createdAt, updatedAt)
	return data, nil
}

// AvailabilityEvents devolve as disponibilidades ativas.
func (s *Store) availabilityEvents(ctx context.Context) ([]graph_events.Event, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, professor_id, academic_term_id::text, available, max_students,
		       notes, created_at, updated_at
		  FROM registry."professor_tcc_availability"
		 WHERE deleted_at IS NULL
		 ORDER BY professor_id, academic_term_id NULLS FIRST, created_at, id`)
	if err != nil {
		return nil, fmt.Errorf("consultar professor_tcc_availability: %w", err)
	}
	defer rows.Close()

	events := make([]graph_events.Event, 0)
	for rows.Next() {
		data, err := scanAvailability(rows)
		if err != nil {
			return nil, err
		}
		event, err := graph_events.NewProfessorAvailabilityEvent(
			graph_events.ProfessorAvailabilityUpdated, data, data.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterar professor_tcc_availability: %w", err)
	}
	return events, nil
}

// availabilityRow carrega uma disponibilidade ativa pelo id.
func (s *Store) availabilityRow(ctx context.Context, id uuid.UUID) (graph_events.ProfessorAvailabilityData, error) {
	data, err := scanAvailability(s.pool.QueryRow(ctx, `
		SELECT id, professor_id, academic_term_id::text, available, max_students,
		       notes, created_at, updated_at
		  FROM registry."professor_tcc_availability"
		 WHERE id = $1
		   AND deleted_at IS NULL`,
		id,
	))
	if err != nil {
		return graph_events.ProfessorAvailabilityData{}, notFoundOr("professor_availability", id, err)
	}
	return data, nil
}

// availabilityRowScanner cobre QueryRow e Rows (ambos têm Scan).
type availabilityRowScanner interface {
	Scan(dest ...any) error
}

func scanAvailability(row availabilityRowScanner) (graph_events.ProfessorAvailabilityData, error) {
	var (
		data           graph_events.ProfessorAvailabilityData
		academicTermID sql.NullString
		createdAt      time.Time
		updatedAt      sql.NullTime
	)
	if err := row.Scan(
		&data.ID, &data.ProfessorID, &academicTermID, &data.Available,
		&data.MaxStudents, &data.Notes, &createdAt, &updatedAt,
	); err != nil {
		return graph_events.ProfessorAvailabilityData{}, fmt.Errorf("ler professor_tcc_availability: %w", err)
	}
	termUUID, err := optionalUUID(academicTermID)
	if err != nil {
		return graph_events.ProfessorAvailabilityData{}, fmt.Errorf("professor_availability %s: academic_term_id inválido: %w", data.ID, err)
	}
	data.AcademicTermID = termUUID
	data.UpdatedAt = snapshotTime(createdAt, updatedAt)
	return data, nil
}

// ThemeEvents devolve os temas de TCC ativos.
func (s *Store) themeEvents(ctx context.Context) ([]graph_events.Event, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, professor_id, title, description, active, created_at, updated_at
		  FROM registry."professor_tcc_themes"
		 WHERE deleted_at IS NULL
		 ORDER BY professor_id, title, created_at, id`)
	if err != nil {
		return nil, fmt.Errorf("consultar professor_tcc_themes: %w", err)
	}
	defer rows.Close()

	events := make([]graph_events.Event, 0)
	for rows.Next() {
		data, err := scanTheme(rows)
		if err != nil {
			return nil, err
		}
		event, err := graph_events.NewTccThemeEvent(
			graph_events.TccThemeCreated, data, data.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterar professor_tcc_themes: %w", err)
	}
	return events, nil
}

// themeRow carrega um tema ativo pelo id.
func (s *Store) themeRow(ctx context.Context, id uuid.UUID) (graph_events.TccThemeData, error) {
	data, err := scanTheme(s.pool.QueryRow(ctx, `
		SELECT id, professor_id, title, description, active, created_at, updated_at
		  FROM registry."professor_tcc_themes"
		 WHERE id = $1
		   AND deleted_at IS NULL`,
		id,
	))
	if err != nil {
		return graph_events.TccThemeData{}, notFoundOr("tcc_theme", id, err)
	}
	return data, nil
}

// themeRowScanner cobre QueryRow e Rows (ambos têm Scan).
type themeRowScanner interface {
	Scan(dest ...any) error
}

func scanTheme(row themeRowScanner) (graph_events.TccThemeData, error) {
	var (
		data      graph_events.TccThemeData
		createdAt time.Time
		updatedAt sql.NullTime
	)
	if err := row.Scan(
		&data.ID, &data.ProfessorID, &data.Title, &data.Description,
		&data.Active, &createdAt, &updatedAt,
	); err != nil {
		return graph_events.TccThemeData{}, fmt.Errorf("ler professor_tcc_theme: %w", err)
	}
	data.UpdatedAt = snapshotTime(createdAt, updatedAt)
	return data, nil
}

// LattesIdentityEvents devolve as identidades Lattes. A tabela não possui
// remoção lógica: toda linha existente representa o identificador atual do
// professor.
func (s *Store) lattesIdentityEvents(ctx context.Context) ([]graph_events.Event, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT professor_id, lattes_10_id, lattes_16_id, lattes_url,
		       created_at, updated_at
		  FROM lattes.professor_lattes_identity
		 ORDER BY professor_id`)
	if err != nil {
		return nil, fmt.Errorf("consultar professor_lattes_identity: %w", err)
	}
	defer rows.Close()

	events := make([]graph_events.Event, 0)
	for rows.Next() {
		data, err := scanLattesIdentity(rows)
		if err != nil {
			return nil, err
		}
		event, err := graph_events.NewProfessorLattesIdentityEvent(
			graph_events.ProfessorLattesIdentityUpserted, data, data.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterar professor_lattes_identity: %w", err)
	}
	return events, nil
}

// lattesIdentityRow carrega a identidade de um professor.
func (s *Store) lattesIdentityRow(ctx context.Context, professorID uuid.UUID) (graph_events.ProfessorLattesIdentityData, error) {
	data, err := scanLattesIdentity(s.pool.QueryRow(ctx, `
		SELECT professor_id, lattes_10_id, lattes_16_id, lattes_url,
		       created_at, updated_at
		  FROM lattes.professor_lattes_identity
		 WHERE professor_id = $1`,
		professorID,
	))
	if err != nil {
		return graph_events.ProfessorLattesIdentityData{}, notFoundOr("lattes.professor_lattes_identity", professorID, err)
	}
	return data, nil
}

// lattesIdentityRowScanner cobre QueryRow e Rows (ambos têm Scan).
type lattesIdentityRowScanner interface {
	Scan(dest ...any) error
}

func scanLattesIdentity(row lattesIdentityRowScanner) (graph_events.ProfessorLattesIdentityData, error) {
	var (
		data      graph_events.ProfessorLattesIdentityData
		createdAt time.Time
		updatedAt sql.NullTime
	)
	if err := row.Scan(
		&data.ProfessorID, &data.LattesID10, &data.LattesID16,
		&data.LattesURL, &createdAt, &updatedAt,
	); err != nil {
		return graph_events.ProfessorLattesIdentityData{}, fmt.Errorf("ler professor_lattes_identity: %w", err)
	}
	data.UpdatedAt = snapshotTime(createdAt, updatedAt)
	return data, nil
}

// LattesCurriculumEvents devolve cada currículo com o caminho completo de áreas
// já desnormalizado. Currículos sem áreas também são emitidos: eles limpam
// eventuais bussola:hasKnowledgeArea remanescentes de uma execução anterior.
func (s *Store) lattesCurriculumEvents(ctx context.Context) ([]graph_events.Event, error) {
	headers, err := s.lattesCurriculumHeaders(ctx, uuid.Nil)
	if err != nil {
		return nil, err
	}

	areasByCurriculum, err := s.knowledgeAreasByCurriculum(ctx)
	if err != nil {
		return nil, err
	}

	events := make([]graph_events.Event, 0, len(headers))
	for _, header := range headers {
		data := graph_events.ProfessorLattesCurriculumData{
			ProfessorID:  header.professorID,
			CurriculumID: header.id,
			Areas:        areasByCurriculum[header.id],
			UpdatedAt:    header.updatedAt,
		}
		event, err := graph_events.NewProfessorLattesCurriculumEvent(
			graph_events.ProfessorLattesCurriculumUpserted, data, data.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, nil
}

// lattesCurriculumRow carrega o currículo de um professor (a tabela tem UNIQUE
// em professor_id, como no diff do reconciliador).
func (s *Store) lattesCurriculumRow(ctx context.Context, professorID uuid.UUID) (graph_events.ProfessorLattesCurriculumData, error) {
	headers, err := s.lattesCurriculumHeaders(ctx, professorID)
	if err != nil {
		return graph_events.ProfessorLattesCurriculumData{}, err
	}
	if len(headers) == 0 {
		return graph_events.ProfessorLattesCurriculumData{}, fmt.Errorf(
			"%w: professor_lattes_curriculum do professor %s", ErrNotFound, professorID,
		)
	}

	areasByCurriculum, err := s.knowledgeAreasByCurriculum(ctx)
	if err != nil {
		return graph_events.ProfessorLattesCurriculumData{}, err
	}
	return graph_events.ProfessorLattesCurriculumData{
		ProfessorID:  headers[0].professorID,
		CurriculumID: headers[0].id,
		Areas:        areasByCurriculum[headers[0].id],
		UpdatedAt:    headers[0].updatedAt,
	}, nil
}

type curriculumHeader struct {
	id          uuid.UUID
	professorID uuid.UUID
	updatedAt   time.Time
}

// lattesCurriculumHeaders lista currículos; com professorID vazio, todos.
func (s *Store) lattesCurriculumHeaders(ctx context.Context, professorID uuid.UUID) ([]curriculumHeader, error) {
	query := `
		SELECT id, professor_id, created_at, updated_at
		  FROM lattes.professor_lattes_curriculum`
	var args []any
	if professorID != uuid.Nil {
		query += ` WHERE professor_id = $1`
		args = append(args, professorID)
	}
	query += ` ORDER BY professor_id, id`

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("consultar professor_lattes_curriculum: %w", err)
	}
	defer rows.Close()

	headers := make([]curriculumHeader, 0)
	for rows.Next() {
		var (
			header    curriculumHeader
			createdAt time.Time
			updatedAt sql.NullTime
		)
		if err := rows.Scan(&header.id, &header.professorID, &createdAt, &updatedAt); err != nil {
			return nil, fmt.Errorf("ler professor_lattes_curriculum: %w", err)
		}
		header.updatedAt = snapshotTime(createdAt, updatedAt)
		headers = append(headers, header)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterar professor_lattes_curriculum: %w", err)
	}
	return headers, nil
}

// knowledgeAreasByCurriculum carrega as áreas vinculadas e agrupa por
// currículo. O caminho (path) já contém a hierarquia; parent_id vira
// skos:broader no tradutor.
func (s *Store) knowledgeAreasByCurriculum(
	ctx context.Context,
) (map[uuid.UUID][]graph_events.KnowledgeAreaData, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT link.professor_lattes_curriculum_id,
		       area.id, area.name, area.name_normalized, area.path, area.level,
		       area.parent_id::text
		  FROM lattes.professor_lattes_curriculum_knowledge_areas link
		  JOIN lattes.lattes_knowledge_areas area ON area.id = link.lattes_knowledge_area_id
		 ORDER BY link.professor_lattes_curriculum_id, area.path`)
	if err != nil {
		return nil, fmt.Errorf("consultar áreas do currículo: %w", err)
	}
	defer rows.Close()

	result := make(map[uuid.UUID][]graph_events.KnowledgeAreaData)
	seen := make(map[uuid.UUID]map[uuid.UUID]struct{})
	for rows.Next() {
		var (
			curriculumID uuid.UUID
			parentID     sql.NullString
			area         graph_events.KnowledgeAreaData
		)
		if err := rows.Scan(
			&curriculumID, &area.ID, &area.Name, &area.Normalized,
			&area.Path, &area.Level, &parentID,
		); err != nil {
			return nil, fmt.Errorf("ler área do currículo: %w", err)
		}
		area.ParentID, err = optionalUUID(parentID)
		if err != nil {
			return nil, fmt.Errorf("área %s: parent_id inválido: %w", area.ID, err)
		}
		if seen[curriculumID] == nil {
			seen[curriculumID] = make(map[uuid.UUID]struct{})
		}
		if _, duplicate := seen[curriculumID][area.ID]; duplicate {
			continue
		}
		seen[curriculumID][area.ID] = struct{}{}
		result[curriculumID] = append(result[curriculumID], area)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterar áreas do currículo: %w", err)
	}
	return result, nil
}

// notFoundOr traduz pgx.ErrNoRows em ErrNotFound com contexto.
func notFoundOr(table string, id uuid.UUID, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: %s %s", ErrNotFound, table, id)
	}
	return err
}
