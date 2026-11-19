-- Disponibilidade de um professor para orientação de TCC.
--
-- A disponibilidade é única por par professor + período letivo, permitindo
-- manter o histórico por semestre. FKs internas ao schema `registry`.
CREATE TABLE IF NOT EXISTS registry."professor_tcc_availability" (
    id UUID PRIMARY KEY,
    professor_id UUID NOT NULL
        REFERENCES registry."professors" (id) ON DELETE CASCADE,
    available BOOLEAN NOT NULL DEFAULT false,
    max_students INTEGER NOT NULL DEFAULT 0,
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ,
    academic_term_id UUID
        REFERENCES registry."academic_terms" (id),
    CONSTRAINT professor_tcc_availability_max_students_check
        CHECK (max_students >= 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS professor_tcc_availability_professor_term_uidx
    ON registry."professor_tcc_availability" (professor_id, academic_term_id);
