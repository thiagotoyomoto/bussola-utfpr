CREATE TABLE IF NOT EXISTS "departments" (
    id UUID PRIMARY KEY,
    institution_id UUID NOT NULL,
    name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ
);
