CREATE TABLE IF NOT EXISTS lattes.professor_lattes_curriculum (
    id UUID PRIMARY KEY,
    professor_id UUID UNIQUE NOT NULL,
    content JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ
);
