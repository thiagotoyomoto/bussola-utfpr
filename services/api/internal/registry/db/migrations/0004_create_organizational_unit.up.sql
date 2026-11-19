-- Unidade organizacional hierárquica de uma organização.
--
-- A FK composta (parent_id, organization_id) garante que uma unidade só
-- possa ter como pai outra unidade da mesma organização. Todas as FKs são
-- internas ao schema `registry`.
CREATE TABLE IF NOT EXISTS registry."organizational_unit" (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    organization_id UUID NOT NULL
        REFERENCES registry."organization" (id) ON DELETE RESTRICT,

    parent_id UUID,

    type_id UUID NOT NULL,

    name VARCHAR(255) NOT NULL,
    acronym VARCHAR(60),
    description TEXT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ,

    CONSTRAINT organizational_unit_id_organization_uk
        UNIQUE (id, organization_id),

    CONSTRAINT organizational_unit_parent_fk
        FOREIGN KEY (parent_id, organization_id)
        REFERENCES registry."organizational_unit" (id, organization_id)
        ON DELETE RESTRICT,

    CONSTRAINT organizational_unit_not_self_parent
        CHECK (parent_id IS NULL OR parent_id <> id),

    CONSTRAINT organizational_unit_type_fk
        FOREIGN KEY (type_id, organization_id)
        REFERENCES registry."organizational_unit_type" (id, organization_id)
        ON DELETE RESTRICT
);

CREATE INDEX IF NOT EXISTS idx_organizational_unit_organization
    ON registry."organizational_unit" (organization_id);

CREATE INDEX IF NOT EXISTS idx_organizational_unit_parent
    ON registry."organizational_unit" (parent_id);

CREATE INDEX IF NOT EXISTS idx_organizational_unit_type
    ON registry."organizational_unit" (type_id);
