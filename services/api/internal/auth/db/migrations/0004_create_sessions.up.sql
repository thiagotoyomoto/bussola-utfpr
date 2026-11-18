-- Sessões do scs (pgxstore). O token é hasheado pelo SessionManager
-- (HashTokenInStore=true) antes de ser gravado; data é o gob da sessão.
-- Sem FKs; tabela isolada no schema `auth`.
CREATE TABLE IF NOT EXISTS auth.sessions (
    token TEXT PRIMARY KEY,
    data BYTEA NOT NULL,
    expiry TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS sessions_expiry_idx ON auth.sessions (expiry);
