ALTER TABLE "professors"
    DROP CONSTRAINT IF EXISTS professors_organizational_unit_id_fkey;

ALTER TABLE "professors"
    RENAME COLUMN organizational_unit_id TO department_id;

ALTER TABLE "academic_terms"
    DROP CONSTRAINT IF EXISTS academic_terms_organization_id_fkey;

ALTER INDEX IF EXISTS academic_terms_organization_year_term_uidx
    RENAME TO academic_terms_institution_year_term_uidx;

ALTER INDEX IF EXISTS academic_terms_organization_idx
    RENAME TO academic_terms_institution_idx;

ALTER TABLE "academic_terms"
    RENAME COLUMN organization_id TO institution_id;

CREATE TABLE IF NOT EXISTS "institutions" (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ
);

INSERT INTO "institutions" (
    id,
    name,
    created_at,
    updated_at,
    deleted_at
)
SELECT
    id,
    name,
    created_at,
    updated_at,
    deleted_at
FROM "organization"
ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS "departments" (
    id UUID PRIMARY KEY,
    institution_id UUID NOT NULL,
    name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ
);

INSERT INTO "departments" (
    id,
    institution_id,
    name,
    created_at,
    updated_at,
    deleted_at
)
SELECT
    id,
    organization_id,
    name,
    created_at,
    updated_at,
    deleted_at
FROM "organizational_unit"
ON CONFLICT (id) DO NOTHING;

ALTER TABLE "academic_terms"
    DROP CONSTRAINT IF EXISTS academic_terms_institution_id_fkey;

ALTER TABLE "academic_terms"
    ADD CONSTRAINT academic_terms_institution_id_fkey
    FOREIGN KEY (institution_id)
    REFERENCES "institutions" (id)
    ON DELETE CASCADE;

ALTER TABLE "organizational_unit"
    DROP CONSTRAINT IF EXISTS organizational_unit_type_fk;

DROP INDEX IF EXISTS idx_organizational_unit_type;

ALTER TABLE "organizational_unit"
    DROP COLUMN IF EXISTS type_id;

ALTER TABLE "organizational_unit"
    DROP COLUMN IF EXISTS deleted_at;

DROP INDEX IF EXISTS organizational_unit_type_organization_name_uidx;
DROP INDEX IF EXISTS organizational_unit_type_organization_idx;
DROP INDEX IF EXISTS organizational_unit_type_parent_idx;

DROP TABLE IF EXISTS "organizational_unit_type";

ALTER TABLE "organization"
    DROP COLUMN IF EXISTS kind;

ALTER TABLE "organization"
    DROP COLUMN IF EXISTS deleted_at;
