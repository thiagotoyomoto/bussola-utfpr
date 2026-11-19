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

const defaultUnitTypeName = "Departamento"

// ImportResult resume o que foi criado e o que já existia no banco.
type ImportResult struct {
	OrganizationID            uuid.UUID
	OrganizationalUnitID      uuid.UUID
	OrganizationCreated       bool
	OrganizationalUnitCreated bool
	ProfessorsCreated         int
	ProfessorsUnchanged       int
}

// Import grava a organização, a unidade organizacional e os professores dentro
// de uma única transação. A carga é idempotente: organização, tipo raiz,
// unidade e professor são localizados pelo nome antes de qualquer inserção,
// então rodar o comando mais de uma vez não cria duplicatas.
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

	result.OrganizationID, result.OrganizationCreated, err = ensureOrganization(
		ctx, tx, generator, staff.Organization,
	)
	if err != nil {
		return ImportResult{}, err
	}

	typeID, err := ensureOrganizationalUnitType(ctx, tx, generator, result.OrganizationID)
	if err != nil {
		return ImportResult{}, err
	}

	result.OrganizationalUnitID, result.OrganizationalUnitCreated, err = ensureOrganizationalUnit(
		ctx, tx, generator, result.OrganizationID, typeID, staff.OrganizationalUnit,
	)
	if err != nil {
		return ImportResult{}, err
	}

	for _, professor := range staff.Professors {
		created, err := ensureProfessor(ctx, tx, generator, result.OrganizationalUnitID, professor.FullName)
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

func ensureOrganization(
	ctx context.Context,
	tx pgx.Tx,
	generator idgen.Generator,
	name string,
) (uuid.UUID, bool, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
		SELECT id
		  FROM registry."organization"
		 WHERE name = $1
		   AND deleted_at IS NULL
		 ORDER BY created_at
		 LIMIT 1
	`, name).Scan(&id)
	switch {
	case err == nil:
		return id, false, nil
	case !errors.Is(err, pgx.ErrNoRows):
		return uuid.Nil, false, fmt.Errorf("buscar organização %q: %w", name, err)
	}

	id = generator.New()
	if _, err := tx.Exec(ctx, `
		INSERT INTO registry."organization" (id, kind, name, created_at, updated_at)
		VALUES ($1, 'university', $2, now(), now())
	`, id, name); err != nil {
		return uuid.Nil, false, fmt.Errorf("inserir organização %q: %w", name, err)
	}
	return id, true, nil
}

func ensureOrganizationalUnitType(
	ctx context.Context,
	tx pgx.Tx,
	generator idgen.Generator,
	organizationID uuid.UUID,
) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
		SELECT id
		  FROM registry."organizational_unit_type"
		 WHERE organization_id = $1
		   AND lower(name) = lower($2)
		   AND parent_type_id IS NULL
		   AND deleted_at IS NULL
		 ORDER BY created_at
		 LIMIT 1
	`, organizationID, defaultUnitTypeName).Scan(&id)
	switch {
	case err == nil:
		return id, nil
	case !errors.Is(err, pgx.ErrNoRows):
		return uuid.Nil, fmt.Errorf("buscar tipo %q: %w", defaultUnitTypeName, err)
	}

	id = generator.New()
	if _, err := tx.Exec(ctx, `
		INSERT INTO registry."organizational_unit_type"
			(id, organization_id, parent_type_id, name, created_at, updated_at)
		VALUES ($1, $2, NULL, $3, now(), now())
	`, id, organizationID, defaultUnitTypeName); err != nil {
		return uuid.Nil, fmt.Errorf("inserir tipo %q: %w", defaultUnitTypeName, err)
	}
	return id, nil
}

func ensureOrganizationalUnit(
	ctx context.Context,
	tx pgx.Tx,
	generator idgen.Generator,
	organizationID, typeID uuid.UUID,
	name string,
) (uuid.UUID, bool, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
		SELECT id
		  FROM registry."organizational_unit"
		 WHERE organization_id = $1
		   AND name = $2
		   AND deleted_at IS NULL
		 ORDER BY created_at
		 LIMIT 1
	`, organizationID, name).Scan(&id)
	switch {
	case err == nil:
		return id, false, nil
	case !errors.Is(err, pgx.ErrNoRows):
		return uuid.Nil, false, fmt.Errorf("buscar unidade organizacional %q: %w", name, err)
	}

	id = generator.New()
	if _, err := tx.Exec(ctx, `
		INSERT INTO registry."organizational_unit"
			(id, organization_id, parent_id, type_id, name, created_at, updated_at)
		VALUES ($1, $2, NULL, $3, $4, now(), now())
	`, id, organizationID, typeID, name); err != nil {
		return uuid.Nil, false, fmt.Errorf("inserir unidade organizacional %q: %w", name, err)
	}
	return id, true, nil
}

func ensureProfessor(
	ctx context.Context,
	tx pgx.Tx,
	generator idgen.Generator,
	organizationalUnitID uuid.UUID,
	fullName string,
) (bool, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
		SELECT id
		  FROM registry."professors"
		 WHERE organizational_unit_id = $1
		   AND full_name = $2
		   AND deleted_at IS NULL
		 ORDER BY created_at
		 LIMIT 1
	`, organizationalUnitID, fullName).Scan(&id)
	switch {
	case err == nil:
		return false, nil
	case !errors.Is(err, pgx.ErrNoRows):
		return false, fmt.Errorf("buscar professor %q: %w", fullName, err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO registry."professors" (id, organizational_unit_id, full_name, created_at, updated_at)
		VALUES ($1, $2, $3, now(), now())
	`, generator.New(), organizationalUnitID, fullName); err != nil {
		return false, fmt.Errorf("inserir professor %q: %w", fullName, err)
	}
	return true, nil
}
