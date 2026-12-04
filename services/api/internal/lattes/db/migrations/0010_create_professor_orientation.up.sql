CREATE TABLE IF NOT EXISTS lattes.professor_orientation (
    id           UUID PRIMARY KEY,
    professor_id UUID NOT NULL,
    position     SMALLINT NOT NULL,
    type         TEXT NOT NULL,
    status       TEXT NOT NULL,
    details      TEXT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ,
    CONSTRAINT professor_orientation_position_check CHECK (position >= 0),
    CONSTRAINT professor_orientation_details_check CHECK (btrim(details) <> '')
);

CREATE INDEX IF NOT EXISTS professor_orientation_professor_idx
    ON lattes.professor_orientation (professor_id);
