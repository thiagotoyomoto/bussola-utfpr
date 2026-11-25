-- Rollback da 0039: recria a tabela como era após a 0029 (schema lattes).
-- lease só em processing
CREATE TABLE IF NOT EXISTS lattes.lattes_request (
    id UUID PRIMARY KEY,
    type TEXT NOT NULL,
    payload JSONB NOT NULL,
    status TEXT NOT NULL,
    lease_until TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ,
    CONSTRAINT lattes_request_type_check CHECK (type IN ('identity', 'curriculum')),
    CONSTRAINT lattes_request_status_check CHECK (status IN ('pending', 'processing', 'done', 'failed'))
);

CREATE INDEX IF NOT EXISTS lattes_request_claim_idx
    ON lattes.lattes_request (created_at)
    WHERE status IN ('pending', 'processing');

CREATE INDEX IF NOT EXISTS lattes_request_status_idx
    ON lattes.lattes_request (status);
