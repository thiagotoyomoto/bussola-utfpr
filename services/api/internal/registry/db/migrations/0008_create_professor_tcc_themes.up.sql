-- Temas de TCC cadastrados pelos professores.
--
-- A remoção é lógica (deleted_at) para preservar o histórico; as listagens
-- ignoram linhas removidas. FK interna ao schema `registry`.
CREATE TABLE IF NOT EXISTS registry."professor_tcc_themes" (
    id UUID PRIMARY KEY,
    professor_id UUID NOT NULL
        REFERENCES registry."professors" (id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ,
    CONSTRAINT professor_tcc_themes_title_check
        CHECK (btrim(title) <> '')
);

CREATE INDEX IF NOT EXISTS professor_tcc_themes_professor_idx
    ON registry."professor_tcc_themes" (professor_id);

CREATE INDEX IF NOT EXISTS professor_tcc_themes_active_idx
    ON registry."professor_tcc_themes" (professor_id, active)
    WHERE deleted_at IS NULL;
