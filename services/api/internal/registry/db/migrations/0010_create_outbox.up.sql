-- Outbox transacional do módulo `registry` (CDC Postgres -> RabbitMQ).
--
-- Substitui a `public.outbox` do chain shared para os agregados do registry:
-- cada escrita de domínio que precisa ser publicada no RabbitMQ grava, NA MESMA
-- TRANSAÇÃO, uma linha nesta tabela. O Conduit captura o INSERT via replicação
-- lógica (pgoutput, pipeline docker/conduit/pipelines/registry-outbox.yaml) e
-- publica no exchange `cdc` (topic) com routing key
-- bussola.registry.<aggregate_type>;
-- as filas fazem bind seletivo por binding key
-- (bussola.graph-writer.registry.<aggregate_type>, consumidas pelo
-- graph-writer).
--
-- Colunas:
--   id             -> deduplicação/idempotência no consumidor
--   aggregate_type -> parte da routing key (bussola.registry.<aggregate_type>)
--   aggregate_id   -> chave lógica do agregado
--   type           -> tipo do evento (ex.: ProfessorCreated)
--   payload        -> corpo da mensagem (envelope JSON v1 de internal/graph_events)
--
-- Regras de escrita:
--   - apenas INSERT pela aplicação; nunca UPDATE/DELETE direto (outbox é
--     append-only; UPDATE/DELETE quebram o contrato do CDC).
--   - aggregate_type em minúsculas; o roteamento é case-sensitive.
--   - aggregate_id como TEXT para acomodar UUID ou chaves compostas.
CREATE TABLE IF NOT EXISTS registry.outbox (
    id UUID PRIMARY KEY DEFAULT uuidv7(),

    aggregate_type TEXT NOT NULL,
    aggregate_id TEXT NOT NULL,
    type TEXT NOT NULL,

    payload JSONB NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT outbox_aggregate_type_check
        CHECK (aggregate_type <> ''),
    CONSTRAINT outbox_aggregate_id_check
        CHECK (aggregate_id <> ''),
    CONSTRAINT outbox_type_check
        CHECK (type <> '')
);

-- Leitura do Conduit/outbox e auditoria por agregado + tempo.
CREATE INDEX IF NOT EXISTS outbox_aggregate_created_at_id_idx
    ON registry.outbox (aggregate_type, created_at, id);

-- Purga por retenção (o Conduit não apaga o que já publicou).
CREATE INDEX IF NOT EXISTS outbox_created_at_idx
    ON registry.outbox (created_at);

-- Purga sugerida (retenção por tempo; at-least-once exige idempotência no
-- consumidor pela coluna id / event_id do payload). Ajuste o intervalo à
-- necessidade de replay/auditoria. Exemplo: manter 30 dias.
-- DELETE FROM registry.outbox WHERE created_at < now() - INTERVAL '30 days';
