-- Sessões do scs (pgxstore). O token é hasheado pelo SessionManager
-- (HashTokenInStore=true) antes de ser gravado; data é o gob da sessão.
CREATE TABLE IF NOT EXISTS sessions (
    token TEXT PRIMARY KEY,
    data BYTEA NOT NULL,
    expiry TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS sessions_expiry_idx ON sessions (expiry);
