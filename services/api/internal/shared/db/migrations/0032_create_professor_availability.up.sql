CREATE TABLE IF NOT EXISTS registry."professor_availability" (
    id UUID PRIMARY KEY,
    professor_id UUID NOT NULL
        REFERENCES registry."professors" (id) ON DELETE CASCADE,
    academic_term_id UUID NOT NULL
        REFERENCES registry."academic_terms" (id) ON DELETE RESTRICT,
    status TEXT NOT NULL
        CONSTRAINT professor_availability_status_check
        CHECK (status IN ('available', 'unavailable', 'not_informed')),
    theme_ids UUID[] NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS professor_availability_professor_term_uidx
    ON registry."professor_availability" (professor_id, academic_term_id)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS professor_availability_professor_idx
    ON registry."professor_availability" (professor_id)
    WHERE deleted_at IS NULL;
