CREATE TABLE IF NOT EXISTS registry."professor_user" (
    professor_id UUID PRIMARY KEY
        REFERENCES registry."professors" (id) ON DELETE CASCADE,
    user_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ,
    CONSTRAINT professor_user_user_id_uk UNIQUE (user_id)
);
