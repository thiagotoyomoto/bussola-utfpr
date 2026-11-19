CREATE TABLE IF NOT EXISTS "user_passwords" (
    user_id UUID PRIMARY KEY
        REFERENCES "users" (id) ON DELETE CASCADE,
    password_hash TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ,
    CONSTRAINT user_passwords_password_hash_not_blank
        CHECK (length(btrim(password_hash)) > 0)
);
