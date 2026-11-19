-- Período letivo (semestre/trimestre) do calendário de uma organização.
-- FK interna ao schema `registry`; nenhuma referência para fora.
CREATE TABLE IF NOT EXISTS registry."academic_terms" (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL
        REFERENCES registry."organization" (id) ON DELETE CASCADE,
    year INTEGER NOT NULL,
    term SMALLINT NOT NULL,
    name TEXT NOT NULL,
    starts_on DATE NOT NULL,
    ends_on DATE NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ,
    CONSTRAINT academic_terms_year_check
        CHECK (year BETWEEN 1900 AND 9999),
    CONSTRAINT academic_terms_term_check
        CHECK (term BETWEEN 1 AND 4),
    CONSTRAINT academic_terms_name_check
        CHECK (btrim(name) <> ''),
    CONSTRAINT academic_terms_period_check
        CHECK (ends_on > starts_on)
);

CREATE UNIQUE INDEX IF NOT EXISTS academic_terms_organization_year_term_uidx
    ON registry."academic_terms" (organization_id, year, term)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS academic_terms_organization_idx
    ON registry."academic_terms" (organization_id)
    WHERE deleted_at IS NULL;
