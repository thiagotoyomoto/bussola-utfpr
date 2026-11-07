-- Base do modelo organizacional genérico: organização e unidades
-- organizacionais hierárquicas.
--
-- A hierarquia atual é representada por parent_id. A FK composta
-- (parent_id, organization_id) garante que uma unidade só possa ter como pai
-- outra unidade da mesma organização.
CREATE TABLE IF NOT EXISTS "organization" (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    name VARCHAR(255) NOT NULL,
    acronym VARCHAR(60),
    description TEXT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS "organizational_unit" (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    organization_id UUID NOT NULL
        REFERENCES "organization" (id) ON DELETE RESTRICT,

    parent_id UUID,

    name VARCHAR(255) NOT NULL,
    acronym VARCHAR(60),
    description TEXT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ,

    CONSTRAINT organizational_unit_id_organization_uk
        UNIQUE (id, organization_id),

    CONSTRAINT organizational_unit_parent_fk
        FOREIGN KEY (parent_id, organization_id)
        REFERENCES "organizational_unit" (id, organization_id)
        ON DELETE RESTRICT,

    CONSTRAINT organizational_unit_not_self_parent
        CHECK (parent_id IS NULL OR parent_id <> id)
);

CREATE INDEX IF NOT EXISTS idx_organizational_unit_organization
    ON "organizational_unit" (organization_id);

CREATE INDEX IF NOT EXISTS idx_organizational_unit_parent
    ON "organizational_unit" (parent_id);
