-- Catálogo de tipos de unidade organizacional por organização.
-- FK interna ao schema `registry`; nenhuma referência para fora.
CREATE TABLE IF NOT EXISTS registry."organizational_unit_type" (
    id UUID PRIMARY KEY,

    organization_id UUID NOT NULL
        REFERENCES registry."organization" (id) ON DELETE RESTRICT,

    parent_type_id UUID,

    name VARCHAR(120) NOT NULL
        CONSTRAINT organizational_unit_type_name_check
        CHECK (btrim(name) <> ''),

    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ,

    CONSTRAINT organizational_unit_type_id_organization_uk
        UNIQUE (id, organization_id),

    CONSTRAINT organizational_unit_type_parent_fk
        FOREIGN KEY (parent_type_id, organization_id)
        REFERENCES registry."organizational_unit_type" (id, organization_id)
        ON DELETE RESTRICT,

    CONSTRAINT organizational_unit_type_not_self_parent
        CHECK (parent_type_id IS NULL OR parent_type_id <> id)
);

-- Nome ativo é único por organização, sem diferenciar maiúsculas/minúsculas.
CREATE UNIQUE INDEX IF NOT EXISTS organizational_unit_type_organization_name_uidx
    ON registry."organizational_unit_type" (organization_id, lower(name))
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS organizational_unit_type_organization_idx
    ON registry."organizational_unit_type" (organization_id)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS organizational_unit_type_parent_idx
    ON registry."organizational_unit_type" (parent_type_id)
    WHERE deleted_at IS NULL;
