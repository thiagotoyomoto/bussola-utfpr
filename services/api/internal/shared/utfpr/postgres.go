package utfpr

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	idgen "br.edu.utfpr.bussola/api/internal/shared/id"
)

// ImportResult resume o que foi criado e o que já existia no banco.
type ImportResult struct {
	InstitutionID       uuid.UUID
	DepartmentID        uuid.UUID
	InstitutionCreated  bool
	DepartmentCreated   bool
	ProfessorsCreated   int
	ProfessorsUnchanged int
}

// Import grava a instituição, o departamento e os professores dentro de uma
// única transação. A carga é idempotente: instituição, departamento e
// professor são localizados pelo nome antes de qualquer inserção, então rodar
// o comando mais de uma vez não cria duplicatas.
func Import(ctx context.Context, pool *pgxpool.Pool, staff Staff) (ImportResult, error) {
	if pool == nil {
		return ImportResult{}, errors.New("pool de conexões nulo")
	}
	if err := validateStaff(staff); err != nil {
		return ImportResult{}, err
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return ImportResult{}, fmt.Errorf("iniciar transação: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	generator := idgen.Generator{}
	result := ImportResult{}

	result.InstitutionID, result.InstitutionCreated, err = ensureInstitution(ctx, tx, generator, staff.Institution)
	if err != nil {
		return ImportResult{}, err
	}

	result.DepartmentID, result.DepartmentCreated, err = ensureDepartment(
		ctx, tx, generator, result.InstitutionID, staff.Department,
	)
	if err != nil {
		return ImportResult{}, err
	}

	for _, professor := range staff.Professors {
		created, err := ensureProfessor(ctx, tx, generator, result.DepartmentID, professor.FullName)
		if err != nil {
			return ImportResult{}, err
		}
		if created {
			result.ProfessorsCreated++
		} else {
			result.ProfessorsUnchanged++
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return ImportResult{}, fmt.Errorf("confirmar transação: %w", err)
	}

	return result, nil
}

func ensureInstitution(
	ctx context.Context,
	tx pgx.Tx,
	generator idgen.Generator,
	name string,
) (uuid.UUID, bool, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
		SELECT id
		  FROM "institutions"
		 WHERE name = $1
		   AND deleted_at IS NULL
		 ORDER BY created_at
		 LIMIT 1
	`, name).Scan(&id)
	switch {
	case err == nil:
		return id, false, nil
	case !errors.Is(err, pgx.ErrNoRows):
		return uuid.Nil, false, fmt.Errorf("buscar instituição %q: %w", name, err)
	}

	id = generator.New()
	if _, err := tx.Exec(ctx, `
		INSERT INTO "institutions" (id, name, created_at, updated_at)
		VALUES ($1, $2, now(), now())
	`, id, name); err != nil {
		return uuid.Nil, false, fmt.Errorf("inserir instituição %q: %w", name, err)
	}
	return id, true, nil
}

func ensureDepartment(
	ctx context.Context,
	tx pgx.Tx,
	generator idgen.Generator,
	institutionID uuid.UUID,
	name string,
) (uuid.UUID, bool, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
		SELECT id
		  FROM "departments"
		 WHERE institution_id = $1
		   AND name = $2
		   AND deleted_at IS NULL
		 ORDER BY created_at
		 LIMIT 1
	`, institutionID, name).Scan(&id)
	switch {
	case err == nil:
		return id, false, nil
	case !errors.Is(err, pgx.ErrNoRows):
		return uuid.Nil, false, fmt.Errorf("buscar departamento %q: %w", name, err)
	}

	id = generator.New()
	if _, err := tx.Exec(ctx, `
		INSERT INTO "departments" (id, institution_id, name, created_at, updated_at)
		VALUES ($1, $2, $3, now(), now())
	`, id, institutionID, name); err != nil {
		return uuid.Nil, false, fmt.Errorf("inserir departamento %q: %w", name, err)
	}
	return id, true, nil
}

func ensureProfessor(
	ctx context.Context,
	tx pgx.Tx,
	generator idgen.Generator,
	departmentID uuid.UUID,
	fullName string,
) (bool, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
		SELECT id
		  FROM "professors"
		 WHERE department_id = $1
		   AND full_name = $2
		   AND deleted_at IS NULL
		 ORDER BY created_at
		 LIMIT 1
	`, departmentID, fullName).Scan(&id)
	switch {
	case err == nil:
		return false, nil
	case !errors.Is(err, pgx.ErrNoRows):
		return false, fmt.Errorf("buscar professor %q: %w", fullName, err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO "professors" (id, department_id, full_name, created_at, updated_at)
		VALUES ($1, $2, $3, now(), now())
	`, generator.New(), departmentID, fullName); err != nil {
		return false, fmt.Errorf("inserir professor %q: %w", fullName, err)
	}
	return true, nil
}
