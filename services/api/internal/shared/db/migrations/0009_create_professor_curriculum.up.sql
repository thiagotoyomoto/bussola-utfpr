CREATE TABLE IF NOT EXISTS "professor_curriculum" (
    id UUID PRIMARY KEY,
    professor_id UUID UNIQUE NOT NULL,
    curriculum_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ
);
