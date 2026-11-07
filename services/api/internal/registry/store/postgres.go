// Package store implementa a persistência do módulo registry em Postgres.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/registry/domain"
	idgen "br.edu.utfpr.bussola/api/internal/shared/id"
)

// Postgres implementa domain.Store sobre as tabelas institutions, departments,
// professors, professor_tcc_availability e professor_tcc_themes.
type Postgres struct {
	pool  *pgxpool.Pool
	newID func() uuid.UUID
}

// NewPostgres cria o adapter. newID é injetável para testes determinísticos.
func NewPostgres(pool *pgxpool.Pool, newID func() uuid.UUID) *Postgres {
	if newID == nil {
		generator := idgen.Generator{}
		newID = generator.New
	}
	return &Postgres{pool: pool, newID: newID}
}

type queryRower interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// --- Instituições ---

func (s *Postgres) ListInstitutions(ctx context.Context) ([]domain.Institution, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, created_at, updated_at
		  FROM "institutions"
		 WHERE deleted_at IS NULL
		 ORDER BY name, created_at`)
	if err != nil {
		return nil, fmt.Errorf("registry: list institutions: %w", err)
	}
	defer rows.Close()

	institutions := make([]domain.Institution, 0)
	for rows.Next() {
		var institution domain.Institution
		if err := rows.Scan(
			&institution.ID, &institution.Name,
			&institution.CreatedAt, &institution.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("registry: scan institution: %w", err)
		}
		institutions = append(institutions, institution)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("registry: iterate institutions: %w", err)
	}
	return institutions, nil
}

func (s *Postgres) GetInstitution(ctx context.Context, id uuid.UUID) (*domain.Institution, error) {
	var institution domain.Institution
	err := s.pool.QueryRow(ctx, `
		SELECT id, name, created_at, updated_at
		  FROM "institutions"
		 WHERE id = $1
		   AND deleted_at IS NULL`, id,
	).Scan(
		&institution.ID, &institution.Name,
		&institution.CreatedAt, &institution.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("registry: get institution: %w", err)
	}
	return &institution, nil
}

func (s *Postgres) CreateInstitution(ctx context.Context, input domain.InstitutionCreate) (*domain.Institution, error) {
	var institution domain.Institution
	err := s.pool.QueryRow(ctx, `
		INSERT INTO "institutions" (id, name, created_at, updated_at)
		VALUES ($1, $2, now(), now())
		RETURNING id, name, created_at, updated_at`,
		s.newID(), input.Name,
	).Scan(
		&institution.ID, &institution.Name,
		&institution.CreatedAt, &institution.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("registry: create institution: %w", mapPGError(err))
	}
	return &institution, nil
}

func (s *Postgres) UpdateInstitution(ctx context.Context, id uuid.UUID, patch domain.InstitutionPatch) (*domain.Institution, error) {
	var name any
	if patch.Name != nil {
		name = *patch.Name
	}

	var institution domain.Institution
	err := s.pool.QueryRow(ctx, `
		UPDATE "institutions"
		   SET name = COALESCE($2::text, name),
		       updated_at = now()
		 WHERE id = $1
		   AND deleted_at IS NULL
		 RETURNING id, name, created_at, updated_at`,
		id, name,
	).Scan(
		&institution.ID, &institution.Name,
		&institution.CreatedAt, &institution.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("registry: update institution: %w", mapPGError(err))
	}
	return &institution, nil
}

// --- Períodos letivos ---

const academicTermSelect = `
	SELECT id, institution_id, year, term, name, starts_on, ends_on, created_at, updated_at
	  FROM "academic_terms"`

func (s *Postgres) ListAcademicTerms(ctx context.Context, institutionID uuid.UUID) ([]domain.AcademicTerm, error) {
	if err := ensureInstitution(ctx, s.pool, institutionID); err != nil {
		return nil, err
	}

	rows, err := s.pool.Query(ctx, academicTermSelect+`
		 WHERE institution_id = $1
		   AND deleted_at IS NULL
		 ORDER BY year DESC, term DESC, starts_on DESC`, institutionID)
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

func (s *Postgres) GetAcademicTerm(ctx context.Context, institutionID, academicTermID uuid.UUID) (*domain.AcademicTerm, error) {
	term, err := scanAcademicTerm(s.pool.QueryRow(ctx, academicTermSelect+`
		 WHERE id = $1
		   AND institution_id = $2
		   AND deleted_at IS NULL`, academicTermID, institutionID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("registry: get academic term: %w", err)
	}
	return &term, nil
}

func (s *Postgres) CreateAcademicTerm(ctx context.Context, institutionID uuid.UUID, input domain.AcademicTermCreate) (*domain.AcademicTerm, error) {
	if err := ensureInstitution(ctx, s.pool, institutionID); err != nil {
		return nil, err
	}

	term, err := scanAcademicTerm(s.pool.QueryRow(ctx, `
		INSERT INTO "academic_terms"
			(id, institution_id, year, term, name, starts_on, ends_on, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, now(), now())
		RETURNING id, institution_id, year, term, name, starts_on, ends_on, created_at, updated_at`,
		s.newID(), institutionID, input.Year, input.Term, input.Name, input.StartsOn, input.EndsOn,
	))
	if err != nil {
		return nil, fmt.Errorf("registry: create academic term: %w", mapPGError(err))
	}
	return &term, nil
}

func (s *Postgres) UpdateAcademicTerm(ctx context.Context, institutionID, academicTermID uuid.UUID, patch domain.AcademicTermPatch) (*domain.AcademicTerm, error) {
	if err := ensureInstitution(ctx, s.pool, institutionID); err != nil {
		return nil, err
	}

	var year, termNumber, name, startsOn, endsOn any
	if patch.Year != nil {
		year = *patch.Year
	}
	if patch.Term != nil {
		termNumber = *patch.Term
	}
	if patch.Name != nil {
		name = *patch.Name
	}
	if patch.StartsOn != nil {
		startsOn = *patch.StartsOn
	}
	if patch.EndsOn != nil {
		endsOn = *patch.EndsOn
	}

	result, err := scanAcademicTerm(s.pool.QueryRow(ctx, `
		UPDATE "academic_terms"
		   SET year = COALESCE($3::integer, year),
		       term = COALESCE($4::smallint, term),
		       name = COALESCE($5::text, name),
		       starts_on = COALESCE($6::date, starts_on),
		       ends_on = COALESCE($7::date, ends_on),
		       updated_at = now()
		 WHERE id = $1
		   AND institution_id = $2
		   AND deleted_at IS NULL
		 RETURNING id, institution_id, year, term, name, starts_on, ends_on, created_at, updated_at`,
		academicTermID, institutionID, year, termNumber, name, startsOn, endsOn,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("registry: update academic term: %w", mapPGError(err))
	}
	return &result, nil
}

// --- Departamentos ---

func (s *Postgres) ListDepartments(ctx context.Context, institutionID uuid.UUID) ([]domain.Department, error) {
	if err := ensureInstitution(ctx, s.pool, institutionID); err != nil {
		return nil, err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id, institution_id, name, created_at, updated_at
		  FROM "departments"
		 WHERE institution_id = $1
		   AND deleted_at IS NULL
		 ORDER BY name, created_at`, institutionID)
	if err != nil {
		return nil, fmt.Errorf("registry: list departments: %w", err)
	}
	defer rows.Close()

	departments := make([]domain.Department, 0)
	for rows.Next() {
		var department domain.Department
		if err := rows.Scan(
			&department.ID, &department.InstitutionID, &department.Name,
			&department.CreatedAt, &department.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("registry: scan department: %w", err)
		}
		departments = append(departments, department)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("registry: iterate departments: %w", err)
	}
	return departments, nil
}

func (s *Postgres) GetDepartment(ctx context.Context, institutionID, departmentID uuid.UUID) (*domain.Department, error) {
	var department domain.Department
	err := s.pool.QueryRow(ctx, `
		SELECT id, institution_id, name, created_at, updated_at
		  FROM "departments"
		 WHERE id = $1
		   AND institution_id = $2
		   AND deleted_at IS NULL`, departmentID, institutionID,
	).Scan(
		&department.ID, &department.InstitutionID, &department.Name,
		&department.CreatedAt, &department.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("registry: get department: %w", err)
	}
	return &department, nil
}

func (s *Postgres) CreateDepartment(ctx context.Context, institutionID uuid.UUID, input domain.DepartmentCreate) (*domain.Department, error) {
	if err := ensureInstitution(ctx, s.pool, institutionID); err != nil {
		return nil, err
	}

	var department domain.Department
	err := s.pool.QueryRow(ctx, `
		INSERT INTO "departments" (id, institution_id, name, created_at, updated_at)
		VALUES ($1, $2, $3, now(), now())
		RETURNING id, institution_id, name, created_at, updated_at`,
		s.newID(), institutionID, input.Name,
	).Scan(
		&department.ID, &department.InstitutionID, &department.Name,
		&department.CreatedAt, &department.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("registry: create department: %w", mapPGError(err))
	}
	return &department, nil
}

func (s *Postgres) UpdateDepartment(ctx context.Context, institutionID, departmentID uuid.UUID, patch domain.DepartmentPatch) (*domain.Department, error) {
	if err := ensureInstitution(ctx, s.pool, institutionID); err != nil {
		return nil, err
	}

	var name any
	if patch.Name != nil {
		name = *patch.Name
	}

	var department domain.Department
	err := s.pool.QueryRow(ctx, `
		UPDATE "departments"
		   SET name = COALESCE($3::text, name),
		       updated_at = now()
		 WHERE id = $1
		   AND institution_id = $2
		   AND deleted_at IS NULL
		 RETURNING id, institution_id, name, created_at, updated_at`,
		departmentID, institutionID, name,
	).Scan(
		&department.ID, &department.InstitutionID, &department.Name,
		&department.CreatedAt, &department.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("registry: update department: %w", mapPGError(err))
	}
	return &department, nil
}

// --- Professores ---

const professorSelect = `
	SELECT p.id, p.department_id, p.full_name, p.created_at, p.updated_at
	  FROM "professors" p`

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
	return &professor, nil
}

func (s *Postgres) CreateProfessor(ctx context.Context, input domain.ProfessorCreate) (*domain.Professor, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("registry: begin create professor: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := ensureDepartment(ctx, tx, input.DepartmentID); err != nil {
		return nil, err
	}

	professorID := s.newID()
	var professor domain.Professor
	err = tx.QueryRow(ctx, `
		INSERT INTO "professors" (id, department_id, full_name, created_at, updated_at)
		VALUES ($1, $2, $3, now(), now())
		RETURNING id, department_id, full_name, created_at, updated_at`,
		professorID, input.DepartmentID, input.FullName,
	).Scan(
		&professor.ID, &professor.DepartmentID, &professor.FullName,
		&professor.CreatedAt, &professor.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("registry: create professor: %w", mapPGError(err))
	}

	if input.Availability != nil {
		if input.Availability.AcademicTermID == nil {
			return nil, fmt.Errorf("%w: academic_term_id é obrigatório na disponibilidade", domain.ErrInvalidInput)
		}
		if err := ensureAcademicTerm(ctx, tx, *input.Availability.AcademicTermID); err != nil {
			return nil, err
		}

		availability := domain.Availability{AcademicTermID: input.Availability.AcademicTermID}
		applyAvailabilityPatch(&availability, input.Availability)
		if _, err := tx.Exec(ctx, `
			INSERT INTO "professor_tcc_availability"
				(id, professor_id, academic_term_id, available, max_students, notes, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, now(), now())`,
			s.newID(), professorID, availability.AcademicTermID,
			availability.Available, availability.MaxStudents, availability.Notes,
		); err != nil {
			return nil, fmt.Errorf("registry: create availability: %w", mapPGError(err))
		}
		professor.Availabilities = []domain.Availability{availability}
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

	if patch.DepartmentID != nil {
		if err := ensureDepartment(ctx, tx, *patch.DepartmentID); err != nil {
			return nil, err
		}
	}

	var departmentID any
	if patch.DepartmentID != nil {
		departmentID = *patch.DepartmentID
	}
	var fullName any
	if patch.FullName != nil {
		fullName = *patch.FullName
	}

	var professor domain.Professor
	err = tx.QueryRow(ctx, `
		UPDATE "professors"
		   SET department_id = COALESCE($2::uuid, department_id),
		       full_name = COALESCE($3::text, full_name),
		       updated_at = now()
		 WHERE id = $1
		   AND deleted_at IS NULL
		 RETURNING id, department_id, full_name, created_at, updated_at`,
		id, departmentID, fullName,
	).Scan(
		&professor.ID, &professor.DepartmentID, &professor.FullName,
		&professor.CreatedAt, &professor.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("registry: update professor: %w", mapPGError(err))
	}

	if patch.Availability != nil {
		if patch.Availability.AcademicTermID == nil {
			return nil, fmt.Errorf("%w: academic_term_id é obrigatório na disponibilidade", domain.ErrInvalidInput)
		}
		if err := ensureAcademicTerm(ctx, tx, *patch.Availability.AcademicTermID); err != nil {
			return nil, err
		}
		if err := upsertAvailability(ctx, tx, s.newID(), id, patch.Availability); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("registry: commit update professor: %w", err)
	}
	return s.GetProfessor(ctx, id)
}

// --- Temas de TCC ---

const themeSelect = `
	SELECT id, professor_id, title, description, active, created_at, updated_at
	  FROM "professor_tcc_themes"`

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
	if err := ensureProfessor(ctx, s.pool, professorID); err != nil {
		return nil, err
	}

	active := true
	if input.Active != nil {
		active = *input.Active
	}

	var theme domain.Theme
	err := s.pool.QueryRow(ctx, `
		INSERT INTO "professor_tcc_themes"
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
	return &theme, nil
}

func (s *Postgres) UpdateTheme(ctx context.Context, professorID, themeID uuid.UUID, patch domain.ThemePatch) (*domain.Theme, error) {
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
	err := s.pool.QueryRow(ctx, `
		UPDATE "professor_tcc_themes"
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
	return &theme, nil
}

// --- Auxiliares ---

func scanProfessor(row pgx.Row) (domain.Professor, error) {
	var professor domain.Professor
	err := row.Scan(
		&professor.ID, &professor.DepartmentID, &professor.FullName,
		&professor.CreatedAt, &professor.UpdatedAt,
	)
	return professor, err
}

func scanAcademicTerm(row pgx.Row) (domain.AcademicTerm, error) {
	var term domain.AcademicTerm
	err := row.Scan(
		&term.ID, &term.InstitutionID, &term.Year, &term.Term, &term.Name,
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

func (s *Postgres) listAvailabilities(ctx context.Context, professorIDs []string) (map[uuid.UUID][]domain.Availability, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT professor_id, academic_term_id, available, max_students, notes
		  FROM "professor_tcc_availability"
		 WHERE professor_id = ANY($1::uuid[])
		   AND deleted_at IS NULL
		 ORDER BY created_at`, professorIDs)
	if err != nil {
		return nil, fmt.Errorf("registry: list availabilities: %w", err)
	}
	defer rows.Close()

	result := make(map[uuid.UUID][]domain.Availability)
	for rows.Next() {
		var (
			professorID  uuid.UUID
			academicTerm sql.NullString
			available    bool
			maxStudents  int32
			notes        string
		)
		if err := rows.Scan(
			&professorID, &academicTerm, &available, &maxStudents, &notes,
		); err != nil {
			return nil, fmt.Errorf("registry: scan availability: %w", err)
		}
		availability := domain.Availability{
			Available:   available,
			MaxStudents: int(maxStudents),
			Notes:       notes,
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

func applyAvailabilityPatch(availability *domain.Availability, patch *domain.AvailabilityPatch) {
	if patch.AcademicTermID != nil {
		availability.AcademicTermID = patch.AcademicTermID
	}
	if patch.Available != nil {
		availability.Available = *patch.Available
	}
	if patch.MaxStudents != nil {
		availability.MaxStudents = *patch.MaxStudents
	}
	if patch.Notes != nil {
		availability.Notes = *patch.Notes
	}
}

func upsertAvailability(ctx context.Context, tx pgx.Tx, newID, professorID uuid.UUID, patch *domain.AvailabilityPatch) error {
	var available, maxStudents, notes any
	if patch.Available != nil {
		available = *patch.Available
	}
	if patch.MaxStudents != nil {
		maxStudents = *patch.MaxStudents
	}
	if patch.Notes != nil {
		notes = *patch.Notes
	}

	_, err := tx.Exec(ctx, `
		INSERT INTO "professor_tcc_availability"
			(id, professor_id, academic_term_id, available, max_students, notes, created_at, updated_at)
		VALUES (
			$1, $2, $3,
			COALESCE($4::boolean, false),
			COALESCE($5::integer, 0),
			COALESCE($6::text, ''),
			now(), now()
		)
		ON CONFLICT (professor_id, academic_term_id) DO UPDATE
		   SET available = COALESCE($4::boolean, "professor_tcc_availability".available),
		       max_students = COALESCE($5::integer, "professor_tcc_availability".max_students),
		       notes = COALESCE($6::text, "professor_tcc_availability".notes),
		       updated_at = now(),
		       deleted_at = NULL`,
		newID, professorID, *patch.AcademicTermID, available, maxStudents, notes,
	)
	if err != nil {
		return fmt.Errorf("registry: upsert availability: %w", mapPGError(err))
	}
	return nil
}

func ensureInstitution(ctx context.Context, db queryRower, id uuid.UUID) error {
	var exists bool
	if err := db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			  FROM "institutions"
			 WHERE id = $1
			   AND deleted_at IS NULL
		)`, id).Scan(&exists); err != nil {
		return fmt.Errorf("registry: check institution: %w", err)
	}
	if !exists {
		return domain.ErrNotFound
	}
	return nil
}

func ensureDepartment(ctx context.Context, db queryRower, id uuid.UUID) error {
	var exists bool
	if err := db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			  FROM "departments"
			 WHERE id = $1
			   AND deleted_at IS NULL
		)`, id).Scan(&exists); err != nil {
		return fmt.Errorf("registry: check department: %w", err)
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
			  FROM "professors"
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
			  FROM "academic_terms"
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
