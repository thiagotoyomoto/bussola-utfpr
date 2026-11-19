CREATE TABLE IF NOT EXISTS "professor_tcc_availability" (
    id UUID PRIMARY KEY,
    professor_id UUID UNIQUE NOT NULL
        REFERENCES "professors" (id) ON DELETE CASCADE,
    available BOOLEAN NOT NULL DEFAULT false,
    max_students INTEGER NOT NULL DEFAULT 0,
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ,
    CONSTRAINT professor_tcc_availability_max_students_check
        CHECK (max_students >= 0)
);
