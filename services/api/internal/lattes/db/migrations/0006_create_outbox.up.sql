-- Outbox transacional do módulo `lattes` (CDC Postgres -> RabbitMQ).
--
-- Cópia da tabela do chain shared (`0025_create_outbox`), isolada no schema
-- `lattes` para permitir a extração do módulo para um microsserviço próprio:
-- o módulo `lattes` publica somente aqui, nunca em `public.outbox`.
--
-- Cada escrita de domínio que precisa ser publicada no RabbitMQ grava, NA MESMA
-- TRANSAÇÃO, uma linha nesta tabela. O Conduit captura o INSERT via replicação
-- lógica (pgoutput, pipeline docker/conduit/pipelines/lattes-outbox.yaml) e
-- publica no exchange `cdc` (topic) com routing key
-- bussola.lattes.<aggregate_type>;
-- as filas fazem bind seletivo por binding key.
--
-- Colunas:
--   id             -> deduplicação/idempotência no consumidor
--   aggregate_type -> parte da routing key (bussola.lattes.<aggregate_type>)
--   aggregate_id   -> chave lógica do agregado
--   type           -> tipo do evento (ex.: ProfessorLattesIdentityUpserted)
--   payload        -> corpo da mensagem (envelope JSON, ex.: mesmo envelope v1 de
--                    internal/graph_events, sem o controle de claim/status)
--
-- Diferente de graph_events (polling + claim + status, consumida pelo
-- graph-writer), esta tabela NÃO tem status/lease nem occurred_at próprio: o
-- tempo do evento vive dentro do payload (envelope occurred_at) e o
-- carimbo de ingestão é created_at. O Conduit NÃO apaga linhas publicadas;
-- a retenção é por tempo (ver purga abaixo).
--
-- Regras de escrita:
--   - apenas INSERT pela aplicação; nunca UPDATE/DELETE direto (outbox é
--     append-only; UPDATE/DELETE quebram o contrato do CDC).
--   - aggregate_type em minúsculas (ex.: 'professor_lattes_identity'); o roteamento
--     é case-sensitive.
--   - aggregate_id como TEXT para acomodar UUID ou chaves compostas.
CREATE TABLE IF NOT EXISTS lattes.outbox (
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
    ON lattes.outbox (aggregate_type, created_at, id);

-- Purga por retenção (o Conduit não apaga o que já publicou).
CREATE INDEX IF NOT EXISTS outbox_created_at_idx
    ON lattes.outbox (created_at);

-- Purga sugerida (retenção por tempo; at-least-once exige idempotência no
-- consumidor pela coluna id / event_id do payload). Ajuste o intervalo à
-- necessidade de replay/auditoria. Exemplo: manter 30 dias.
-- DELETE FROM lattes.outbox WHERE created_at < now() - INTERVAL '30 days';
