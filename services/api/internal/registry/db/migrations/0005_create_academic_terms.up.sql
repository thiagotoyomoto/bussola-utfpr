CREATE TABLE IF NOT EXISTS registry."academic_term" (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL
        REFERENCES registry."organization" (id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    starts_on DATE NOT NULL,
    ends_on DATE NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ,
    CONSTRAINT academic_term_name_check
        CHECK (btrim(name) <> ''),
    CONSTRAINT academic_term_period_check
        CHECK (ends_on > starts_on)
);

CREATE UNIQUE INDEX IF NOT EXISTS academic_term_organization_name_uidx
    ON registry."academic_term" (organization_id, name)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS academic_term_organization_idx
    ON registry."academic_term" (organization_id)
    WHERE deleted_at IS NULL;
