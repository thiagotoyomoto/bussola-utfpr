CREATE TABLE IF NOT EXISTS lattes.professor_lattes_identity (
    id UUID PRIMARY KEY,
    professor_id UUID UNIQUE NOT NULL,
    lattes_10_id TEXT NOT NULL,
    lattes_16_id TEXT NOT NULL,
    lattes_url TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ,
    CONSTRAINT professor_lattes_identity_id10_check
        CHECK (lattes_10_id ~ '^[A-Za-z0-9]{10}$'),
    CONSTRAINT professor_lattes_identity_id16_check
        CHECK (lattes_16_id ~ '^[0-9]{16}$')
);
