-- Fila de requisições do módulo de busca no Lattes.
--
-- O worker lê uma requisição por vez (intervalo configurável) e usa
-- lease_until para recuperar requisições de instâncias que caíram no meio do
-- processamento.
--
-- Tabela isolada no schema `lattes`; sem FKs para fora do schema.
-- `payload.professor_id` é referência lógica ao agregado de outro módulo
-- (sem FK, para não acoplar o ciclo de vida e permitir a extração do módulo).
-- O lease só existe enquanto a requisição está em processamento;
-- requisições pendentes ficam sem lease (NULL).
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

-- Apoia o claim (ORDER BY created_at) e a recuperação de leases expirados.
CREATE INDEX IF NOT EXISTS lattes_request_claim_idx
    ON lattes.lattes_request (created_at)
    WHERE status IN ('pending', 'processing');

CREATE INDEX IF NOT EXISTS lattes_request_status_idx
    ON lattes.lattes_request (status);
