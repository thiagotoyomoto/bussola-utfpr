-- Fila de requisições do módulo de busca no Lattes.
--
-- O worker lê uma requisição por vez (intervalo configurável) e usa
-- lease_until para recuperar requisições de instâncias que caíram no meio do
-- processamento.
CREATE TABLE IF NOT EXISTS "lattes_request" (
    id UUID PRIMARY KEY,
    type TEXT NOT NULL,
    payload JSONB NOT NULL,
    status TEXT NOT NULL,
    lease_until TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ,
    CONSTRAINT lattes_request_type_check CHECK (type IN ('identity', 'curriculum')),
    CONSTRAINT lattes_request_status_check CHECK (status IN ('pending', 'processing', 'done', 'failed'))
);

-- Apoia o claim (ORDER BY created_at) e a recuperação de leases expirados.
CREATE INDEX IF NOT EXISTS lattes_request_claim_idx
    ON "lattes_request" (created_at)
    WHERE status IN ('pending', 'processing');

CREATE INDEX IF NOT EXISTS lattes_request_status_idx
    ON "lattes_request" (status);
