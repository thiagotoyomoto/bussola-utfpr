CREATE TABLE IF NOT EXISTS "curriculum_lattes" (
    id UUID PRIMARY KEY,
    curriculum_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ
);
