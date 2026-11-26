CREATE TABLE IF NOT EXISTS lattes.professor_publication (
    id           UUID PRIMARY KEY,
    professor_id UUID NOT NULL,
    position     SMALLINT NOT NULL,
    category     TEXT NOT NULL,
    title        TEXT NOT NULL,
    details      TEXT NOT NULL,
    year         SMALLINT,
    doi          TEXT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ,
    CONSTRAINT professor_publication_position_check CHECK (position >= 0),
    CONSTRAINT professor_publication_category_check CHECK (btrim(category) <> ''),
    CONSTRAINT professor_publication_title_check CHECK (btrim(title) <> ''),
    CONSTRAINT professor_publication_details_check CHECK (details <> ''),
    CONSTRAINT professor_publication_year_check
        CHECK (year IS NULL OR year BETWEEN 1900 AND 2100)
);

CREATE INDEX IF NOT EXISTS professor_publication_professor_idx
    ON lattes.professor_publication (professor_id);
