CREATE TABLE IF NOT EXISTS registry."course" (
    id UUID PRIMARY KEY,
    organizational_unit_id UUID NOT NULL
        REFERENCES registry."organizational_unit" (id) ON DELETE RESTRICT,
    name TEXT NOT NULL,
    acronym TEXT,
    description TEXT,
    degree_level TEXT NOT NULL
        CONSTRAINT course_degree_level_check
        CHECK (degree_level IN ('UNDERGRADUATE', 'SPECIALIZATION', 'MASTER', 'DOCTORAL')),
    modality TEXT
        CONSTRAINT course_modality_check
        CHECK (modality IN ('BACHARELADO', 'LICENCIATURA', 'TECNOLOGIA')),
    active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ,
    CONSTRAINT course_name_check
        CHECK (btrim(name) <> ''),
    CONSTRAINT course_modality_undergraduate_check
        CHECK (
            (degree_level = 'UNDERGRADUATE' AND modality IS NOT NULL)
            OR (degree_level <> 'UNDERGRADUATE' AND modality IS NULL)
        )
);

CREATE UNIQUE INDEX IF NOT EXISTS course_unit_name_uidx
    ON registry."course" (organizational_unit_id, lower(name))
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS course_unit_idx
    ON registry."course" (organizational_unit_id)
    WHERE deleted_at IS NULL;
