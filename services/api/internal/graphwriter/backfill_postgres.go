package graphwriter

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/graph_events"
)

// BackfillStore lê as tabelas de domínio para o backfill inicial. Todas as
// consultas trazem apenas linhas ativas (deleted_at IS NULL) na ordem de
// dependência do grafo; linhas removidas logicamente não geram triplas.
//
// O volume é lido por agregado, e não em um único slice global: o backfill
// aplica um grupo por vez para manter a memória proporcional ao maior grupo.
// Se o volume crescer, a evolução natural é paginar cada método por id.
type BackfillStore struct {
	pool *pgxpool.Pool
}

// NewBackfillStore cria o leitor.
func NewBackfillStore(pool *pgxpool.Pool) *BackfillStore {
	return &BackfillStore{pool: pool}
}

var _ BackfillSource = (*BackfillStore)(nil)

// OrganizationEvents devolve as organizações ativas.
func (s *BackfillStore) OrganizationEvents(ctx context.Context) ([]graph_events.Event, error) {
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
		data.UpdatedAt = backfillTime(createdAt, updatedAt)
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

// OrganizationalUnitEvents devolve as unidades ativas em ordem hierárquica
// (raízes antes das filhas), com o tipo do catálogo já desnormalizado
// (type_name/type_level) como no payload transacional.
func (s *BackfillStore) OrganizationalUnitEvents(ctx context.Context) ([]graph_events.Event, error) {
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
		var (
			data      graph_events.OrganizationalUnitData
			parentID  sql.NullString
			createdAt time.Time
			updatedAt sql.NullTime
		)
		if err := rows.Scan(
			&data.ID, &data.OrganizationID, &parentID, &data.TypeID, &data.Name,
			&data.Acronym, &data.Description, &createdAt, &updatedAt,
			&data.TypeName, &data.TypeLevel,
		); err != nil {
			return nil, fmt.Errorf("ler organizational_unit: %w", err)
		}
		data.ParentID, err = backfillOptionalUUID(parentID)
		if err != nil {
			return nil, fmt.Errorf("organizational_unit %s: parent_id inválido: %w", data.ID, err)
		}
		data.UpdatedAt = backfillTime(createdAt, updatedAt)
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

// AcademicTermEvents devolve os períodos letivos ativos.
func (s *BackfillStore) AcademicTermEvents(ctx context.Context) ([]graph_events.Event, error) {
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
		var (
			data      graph_events.AcademicTermData
			createdAt time.Time
			updatedAt sql.NullTime
		)
		if err := rows.Scan(
			&data.ID, &data.OrganizationID, &data.Year, &data.Term, &data.Name,
			&data.StartsOn, &data.EndsOn, &createdAt, &updatedAt,
		); err != nil {
			return nil, fmt.Errorf("ler academic_term: %w", err)
		}
		data.UpdatedAt = backfillTime(createdAt, updatedAt)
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

// ProfessorEvents devolve os professores ativos.
func (s *BackfillStore) ProfessorEvents(ctx context.Context) ([]graph_events.Event, error) {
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
		var (
			data      graph_events.ProfessorData
			createdAt time.Time
			updatedAt sql.NullTime
		)
		if err := rows.Scan(
			&data.ID, &data.OrganizationalUnitID, &data.FullName,
			&createdAt, &updatedAt,
		); err != nil {
			return nil, fmt.Errorf("ler professor: %w", err)
		}
		data.UpdatedAt = backfillTime(createdAt, updatedAt)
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

// AvailabilityEvents devolve as disponibilidades ativas.
func (s *BackfillStore) AvailabilityEvents(ctx context.Context) ([]graph_events.Event, error) {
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
		var (
			data           graph_events.ProfessorAvailabilityData
			academicTermID sql.NullString
			createdAt      time.Time
			updatedAt      sql.NullTime
		)
		if err := rows.Scan(
			&data.ID, &data.ProfessorID, &academicTermID, &data.Available,
			&data.MaxStudents, &data.Notes, &createdAt, &updatedAt,
		); err != nil {
			return nil, fmt.Errorf("ler professor_tcc_availability: %w", err)
		}
		data.AcademicTermID, err = backfillOptionalUUID(academicTermID)
		if err != nil {
			return nil, fmt.Errorf("professor_availability %s: academic_term_id inválido: %w", data.ID, err)
		}
		data.UpdatedAt = backfillTime(createdAt, updatedAt)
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

// ThemeEvents devolve os temas de TCC ativos.
func (s *BackfillStore) ThemeEvents(ctx context.Context) ([]graph_events.Event, error) {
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
		var (
			data      graph_events.TccThemeData
			createdAt time.Time
			updatedAt sql.NullTime
		)
		if err := rows.Scan(
			&data.ID, &data.ProfessorID, &data.Title, &data.Description,
			&data.Active, &createdAt, &updatedAt,
		); err != nil {
			return nil, fmt.Errorf("ler professor_tcc_theme: %w", err)
		}
		data.UpdatedAt = backfillTime(createdAt, updatedAt)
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

// LattesIdentityEvents devolve as identidades Lattes. A tabela não possui
// remoção lógica: toda linha existente representa o identificador atual do
// professor.
func (s *BackfillStore) LattesIdentityEvents(ctx context.Context) ([]graph_events.Event, error) {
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
		var (
			data      graph_events.ProfessorLattesIdentityData
			createdAt time.Time
			updatedAt sql.NullTime
		)
		if err := rows.Scan(
			&data.ProfessorID, &data.LattesID10, &data.LattesID16,
			&data.LattesURL, &createdAt, &updatedAt,
		); err != nil {
			return nil, fmt.Errorf("ler professor_lattes_identity: %w", err)
		}
		data.UpdatedAt = backfillTime(createdAt, updatedAt)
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

// LattesCurriculumEvents devolve cada currículo com o caminho completo de áreas
// já desnormalizado, exatamente como o evento transacional emitido por
// CompleteCurriculum. Currículos sem áreas também são emitidos: eles limpam
// eventuais bussola:hasKnowledgeArea remanescentes de uma execução anterior.
func (s *BackfillStore) LattesCurriculumEvents(ctx context.Context) ([]graph_events.Event, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, professor_id, created_at, updated_at
		  FROM lattes.professor_lattes_curriculum
		 ORDER BY professor_id, id`)
	if err != nil {
		return nil, fmt.Errorf("consultar professor_lattes_curriculum: %w", err)
	}
	defer rows.Close()

	type curriculumHeader struct {
		id          uuid.UUID
		professorID uuid.UUID
		updatedAt   time.Time
	}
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
		header.updatedAt = backfillTime(createdAt, updatedAt)
		headers = append(headers, header)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterar professor_lattes_curriculum: %w", err)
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

// knowledgeAreasByCurriculum carrega as áreas vinculadas e agrupa por
// currículo. O caminho (path) já contém a hierarquia; parent_id vira
// skos:broader no tradutor.
func (s *BackfillStore) knowledgeAreasByCurriculum(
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
		area.ParentID, err = backfillOptionalUUID(parentID)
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

// BackfillCounts é o retrato das tabelas de origem usado na verificação
// pós-backfill. Cada contador tem um equivalente no grafo (ver
// backfill_verify.go).
type BackfillCounts struct {
	Organizations       int64
	OrganizationalUnits int64
	AcademicTerms       int64
	Professors          int64
	Availabilities      int64
	Themes              int64
	KnowledgeAreas      int64
	LattesIdentities    int64
	LattesCurriculums   int64
}

// Counts conta as linhas ativas que o backfill deveria materializar. As áreas
// consideram apenas nós efetivamente vinculados a algum currículo, pois o
// catálogo pode reter nós órfãos após uma troca de currículo.
func (s *BackfillStore) Counts(ctx context.Context) (BackfillCounts, error) {
	var counts BackfillCounts
	err := s.pool.QueryRow(ctx, `
		SELECT
		    (SELECT count(*) FROM registry."organization" WHERE deleted_at IS NULL),
		    (SELECT count(*) FROM registry."organizational_unit" WHERE deleted_at IS NULL),
		    (SELECT count(*) FROM registry."academic_terms" WHERE deleted_at IS NULL),
		    (SELECT count(*) FROM registry."professors" WHERE deleted_at IS NULL),
		    (SELECT count(*) FROM registry."professor_tcc_availability" WHERE deleted_at IS NULL),
		    (SELECT count(*) FROM registry."professor_tcc_themes" WHERE deleted_at IS NULL),
		    (SELECT count(DISTINCT lattes_knowledge_area_id)
		       FROM lattes.professor_lattes_curriculum_knowledge_areas),
		    (SELECT count(*) FROM lattes.professor_lattes_identity),
		    (SELECT count(*)
		       FROM lattes.professor_lattes_curriculum curriculum
		      WHERE EXISTS (
		          SELECT 1
		            FROM lattes.professor_lattes_curriculum_knowledge_areas link
		           WHERE link.professor_lattes_curriculum_id = curriculum.id
		      ))`).Scan(
		&counts.Organizations,
		&counts.OrganizationalUnits,
		&counts.AcademicTerms,
		&counts.Professors,
		&counts.Availabilities,
		&counts.Themes,
		&counts.KnowledgeAreas,
		&counts.LattesIdentities,
		&counts.LattesCurriculums,
	)
	if err != nil {
		return BackfillCounts{}, fmt.Errorf("contar tabelas de origem: %w", err)
	}
	return counts, nil
}

// backfillTime espelha eventTime do registry/lattes: updated_at quando
// presente, com fallback para created_at.
func backfillTime(createdAt time.Time, updatedAt sql.NullTime) time.Time {
	if updatedAt.Valid && !updatedAt.Time.IsZero() {
		return updatedAt.Time.UTC()
	}
	return createdAt.UTC()
}

// backfillOptionalUUID converte parent_id/academic_term_id nulos.
func backfillOptionalUUID(value sql.NullString) (*uuid.UUID, error) {
	if !value.Valid {
		return nil, nil
	}
	parsed, err := uuid.Parse(value.String)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}
