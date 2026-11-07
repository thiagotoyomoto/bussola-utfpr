CREATE TABLE IF NOT EXISTS "professors" (
    id UUID PRIMARY KEY,
    department_id UUID NOT NULL,
    full_name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ
);
