-- Período letivo (semestre/trimestre) do calendário de uma instituição.
--
-- A disponibilidade de TCC passa a ser única por (professor, período letivo),
-- permitindo manter o histórico de disponibilidades por semestre.
CREATE TABLE IF NOT EXISTS "academic_terms" (
    id UUID PRIMARY KEY,
    institution_id UUID NOT NULL
        REFERENCES "institutions" (id) ON DELETE CASCADE,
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

CREATE UNIQUE INDEX IF NOT EXISTS academic_terms_institution_year_term_uidx
    ON "academic_terms" (institution_id, year, term)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS academic_terms_institution_idx
    ON "academic_terms" (institution_id)
    WHERE deleted_at IS NULL;

ALTER TABLE "professor_tcc_availability"
    ADD COLUMN IF NOT EXISTS academic_term_id UUID
        REFERENCES "academic_terms" (id);

-- Antes havia no máximo uma disponibilidade por professor. Agora a
-- unicidade é por professor + período letivo.
ALTER TABLE "professor_tcc_availability"
    DROP CONSTRAINT IF EXISTS professor_tcc_availability_professor_id_key;

CREATE UNIQUE INDEX IF NOT EXISTS professor_tcc_availability_professor_term_uidx
    ON "professor_tcc_availability" (professor_id, academic_term_id);
