CREATE TABLE IF NOT EXISTS auth."admin_api_keys" (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL
        REFERENCES auth."users" (id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    description TEXT,
    token_hash TEXT NOT NULL,
    token_prefix TEXT NOT NULL,
    expires_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ,
    CONSTRAINT admin_api_keys_token_hash_uk UNIQUE (token_hash),
    CONSTRAINT admin_api_keys_name_not_blank
        CHECK (length(btrim(name)) > 0)
);

CREATE INDEX IF NOT EXISTS admin_api_keys_user_id_idx
    ON auth."admin_api_keys" (user_id);
