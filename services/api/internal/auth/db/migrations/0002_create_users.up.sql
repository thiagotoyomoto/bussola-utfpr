-- Identidade local do módulo `auth`. Sem FKs para fora do schema.
CREATE TABLE IF NOT EXISTS auth."users" (
    id UUID PRIMARY KEY,
    email TEXT NOT NULL,
    name TEXT NOT NULL,
    picture_url TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ
);

-- E-mail é a identidade canônica local; unicidade case-insensitive sem depender de CITEXT.
CREATE UNIQUE INDEX IF NOT EXISTS users_email_lower_uidx ON auth."users" (lower(email));
