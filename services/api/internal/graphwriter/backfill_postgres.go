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

type BackfillStore struct {
	pool *pgxpool.Pool
}

func NewBackfillStore(pool *pgxpool.Pool) *BackfillStore {
	return &BackfillStore{pool: pool}
}

var _ BackfillSource = (*BackfillStore)(nil)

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

func (s *BackfillStore) AcademicTermEvents(ctx context.Context) ([]graph_events.Event, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, organization_id, name, starts_on, ends_on,
		       created_at, updated_at
		  FROM registry."academic_term"
		 WHERE deleted_at IS NULL
		 ORDER BY starts_on, ends_on, name, id`)
	if err != nil {
		return nil, fmt.Errorf("consultar academic_term: %w", err)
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
			&data.ID, &data.OrganizationID, &data.Name,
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
		return nil, fmt.Errorf("iterar academic_term: %w", err)
	}
	return events, nil
}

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

func (s *BackfillStore) AvailabilityEvents(ctx context.Context) ([]graph_events.Event, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, professor_id, academic_term_id, status, theme_ids,
		       created_at, updated_at
		  FROM registry."professor_availability"
		 WHERE deleted_at IS NULL
		 ORDER BY professor_id, academic_term_id, created_at, id`)
	if err != nil {
		return nil, fmt.Errorf("consultar professor_availability: %w", err)
	}
	defer rows.Close()

	events := make([]graph_events.Event, 0)
	for rows.Next() {
		var (
			data      graph_events.ProfessorAvailabilityData
			createdAt time.Time
			updatedAt sql.NullTime
		)
		if err := rows.Scan(
			&data.ID, &data.ProfessorID, &data.AcademicTermID, &data.Status,
			&data.ThemeIDs, &createdAt, &updatedAt,
		); err != nil {
			return nil, fmt.Errorf("ler professor_availability: %w", err)
		}
		if data.ThemeIDs == nil {
			data.ThemeIDs = []uuid.UUID{}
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
		return nil, fmt.Errorf("iterar professor_availability: %w", err)
	}
	return events, nil
}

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

// CourseEvents carrega cursos ativos como eventos de criação.
func (s *BackfillStore) CourseEvents(ctx context.Context) ([]graph_events.Event, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, organizational_unit_id, name, COALESCE(acronym, ''), COALESCE(description, ''),
		       degree_level, active, created_at, updated_at
		  FROM registry."course"
		 WHERE deleted_at IS NULL
		 ORDER BY name, created_at, id`)
	if err != nil {
		return nil, fmt.Errorf("consultar course: %w", err)
	}
	defer rows.Close()

	events := make([]graph_events.Event, 0)
	for rows.Next() {
		var (
			data      graph_events.CourseData
			createdAt time.Time
			updatedAt sql.NullTime
		)
		if err := rows.Scan(
			&data.ID, &data.OrganizationalUnitID, &data.Name, &data.Acronym, &data.Description,
			&data.DegreeLevel, &data.Active, &createdAt, &updatedAt,
		); err != nil {
			return nil, fmt.Errorf("ler course: %w", err)
		}
		data.UpdatedAt = backfillTime(createdAt, updatedAt)
		event, err := graph_events.NewCourseEvent(
			graph_events.CourseCreated, data, data.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterar course: %w", err)
	}
	return events, nil
}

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

// PublicationEvents lê uma linha por professor (currículo LEFT JOIN
// publicações) e devolve um ProfessorPublicationsUpserted por professor,
// inclusive com a lista vazia — o tradutor precisa do evento para apagar nós
// antigos de quem não tem mais publicações no currículo.
func (s *BackfillStore) PublicationEvents(ctx context.Context) ([]graph_events.Event, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT curr.professor_id, curr.created_at, curr.updated_at,
		       pub.id::text, pub.position::bigint, pub.category, pub.title,
		       pub.details, pub.year::bigint, pub.doi
		  FROM lattes.professor_lattes_curriculum curr
		  LEFT JOIN lattes.professor_publication pub
		         ON pub.professor_id = curr.professor_id
		 ORDER BY curr.professor_id, curr.created_at, curr.id,
		          pub.position, pub.id`)
	if err != nil {
		return nil, fmt.Errorf("consultar professor_publication: %w", err)
	}
	defer rows.Close()

	type publicationGroup struct {
		professorID  uuid.UUID
		updatedAt    time.Time
		publications []graph_events.ProfessorPublicationData
	}

	groups := make([]publicationGroup, 0)
	var current *publicationGroup
	for rows.Next() {
		var (
			professorID uuid.UUID
			createdAt   time.Time
			updatedAt   sql.NullTime
			id          sql.NullString
			position    sql.NullInt64
			category    sql.NullString
			title       sql.NullString
			details     sql.NullString
			year        sql.NullInt64
			doi         sql.NullString
		)
		if err := rows.Scan(
			&professorID, &createdAt, &updatedAt,
			&id, &position, &category, &title, &details, &year, &doi,
		); err != nil {
			return nil, fmt.Errorf("ler professor_publication: %w", err)
		}
		if current == nil || current.professorID != professorID {
			groups = append(groups, publicationGroup{
				professorID:  professorID,
				updatedAt:    backfillTime(createdAt, updatedAt),
				publications: make([]graph_events.ProfessorPublicationData, 0),
			})
			current = &groups[len(groups)-1]
		}

		// Currículo sem publicações: a linha existe só por causa do LEFT JOIN.
		if !id.Valid {
			continue
		}
		// Só as categorias bibliográficas elegíveis vão para o grafo; o
		// restante continua no banco sem gerar nós.
		if !graph_events.IsGraphPublicationCategory(category.String) {
			continue
		}
		publicationID, err := uuid.Parse(id.String)
		if err != nil {
			return nil, fmt.Errorf("professor_publication com id inválido %q: %w", id.String, err)
		}
		publication := graph_events.ProfessorPublicationData{
			ID:       publicationID,
			Position: int(position.Int64),
			Category: category.String,
			Title:    title.String,
			Details:  details.String,
		}
		if year.Valid {
			value := int(year.Int64)
			publication.Year = &value
		}
		if doi.Valid {
			value := doi.String
			publication.DOI = &value
		}
		current.publications = append(current.publications, publication)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterar professor_publication: %w", err)
	}

	events := make([]graph_events.Event, 0, len(groups))
	for _, group := range groups {
		event, err := graph_events.NewProfessorPublicationsEvent(
			graph_events.ProfessorPublicationsUpserted,
			graph_events.ProfessorPublicationsData{
				ProfessorID:  group.professorID,
				Publications: group.publications,
				UpdatedAt:    group.updatedAt,
			},
			group.updatedAt,
		)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, nil
}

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

type BackfillCounts struct {
	Organizations       int64
	OrganizationalUnits int64
	AcademicTerms       int64
	Professors          int64
	Availabilities      int64
	Themes              int64
	Courses             int64
	KnowledgeAreas      int64
	LattesCurriculums   int64
	Publications        int64
}

func (s *BackfillStore) Counts(ctx context.Context) (BackfillCounts, error) {
	var counts BackfillCounts
	err := s.pool.QueryRow(ctx, `
		SELECT
		    (SELECT count(*) FROM registry."organization" WHERE deleted_at IS NULL),
		    (SELECT count(*) FROM registry."organizational_unit" WHERE deleted_at IS NULL),
		    (SELECT count(*) FROM registry."academic_term" WHERE deleted_at IS NULL),
		    (SELECT count(*) FROM registry."professors" WHERE deleted_at IS NULL),
		    (SELECT count(*) FROM registry."professor_availability" WHERE deleted_at IS NULL),
		    (SELECT count(*) FROM registry."professor_tcc_themes" WHERE deleted_at IS NULL),
		    (SELECT count(*) FROM registry."course" WHERE deleted_at IS NULL),
		    (SELECT count(DISTINCT lattes_knowledge_area_id)
		       FROM lattes.professor_lattes_curriculum_knowledge_areas),
		    (SELECT count(*)
		       FROM lattes.professor_lattes_curriculum curriculum
		      WHERE EXISTS (
		          SELECT 1
		            FROM lattes.professor_lattes_curriculum_knowledge_areas link
		           WHERE link.professor_lattes_curriculum_id = curriculum.id
		      )),
		    (SELECT count(*)
	       FROM lattes.professor_publication
	      WHERE category IN (
	          'Trabalhos completos publicados em anais de congressos',
	          'Artigos completos publicados em periódicos',
	          'Artigos aceitos para publicação',
	          'Capítulos de livros publicados',
	          'Livros publicados/organizados ou edições'
	      ))`).Scan(
		&counts.Organizations,
		&counts.OrganizationalUnits,
		&counts.AcademicTerms,
		&counts.Professors,
		&counts.Availabilities,
		&counts.Themes,
		&counts.Courses,
		&counts.KnowledgeAreas,
		&counts.LattesCurriculums,
		&counts.Publications,
	)
	if err != nil {
		return BackfillCounts{}, fmt.Errorf("contar tabelas de origem: %w", err)
	}
	return counts, nil
}

func backfillTime(createdAt time.Time, updatedAt sql.NullTime) time.Time {
	if updatedAt.Valid && !updatedAt.Time.IsZero() {
		return updatedAt.Time.UTC()
	}
	return createdAt.UTC()
}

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
