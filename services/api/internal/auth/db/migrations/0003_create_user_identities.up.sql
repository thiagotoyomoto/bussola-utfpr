CREATE TABLE IF NOT EXISTS auth.user_identities (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES auth."users" (id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    provider_user_id TEXT NOT NULL,
    provider_email TEXT,
    email_verified BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ,
    CONSTRAINT user_identities_provider_user_uk UNIQUE (provider, provider_user_id),

    CONSTRAINT user_identities_user_provider_uk UNIQUE (user_id, provider),
    CONSTRAINT user_identities_provider_not_blank CHECK (length(btrim(provider)) > 0),
    CONSTRAINT user_identities_provider_user_id_not_blank CHECK (length(btrim(provider_user_id)) > 0)
);
