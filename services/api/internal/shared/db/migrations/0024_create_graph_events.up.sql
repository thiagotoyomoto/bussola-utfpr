-- Eventos de domínio para sincronizar o Postgres com o grafo (Fuseki/Jena).
--
-- Cada escrita de domínio que pertença à ontologia grava, na MESMA transação,
-- uma linha nesta tabela. O serviço graph-writer consome por polling, faz claim
-- com FOR UPDATE SKIP LOCKED + lease_until e aplica as triplas no grafo
-- urn:bussola:search. A tabela é apenas controle de sincronização: não é fila
-- de mensageria nem padrão Outbox.
--
-- event_type: <Aggregate><Created|Updated|Deleted> (ex.: ProfessorCreated).
-- O agregado e o contrato completo vivem no payload JSONB.
--
-- IDs são UUIDv7 (função nativa do Postgres 18), ordenáveis por tempo, o mesmo
-- formato gerado pela aplicação (internal/shared/id). As colunas mantêm default
-- para permitir inspeção/manual e não depender do chamador.
--
-- Retenção: linhas com status 'done' podem ser purgadas após N dias; linhas
-- 'failed' ficam retidas para reprocessamento/DLQ manual. A purga não faz parte
-- do MVP: por ora, manter todo o histórico.
CREATE TABLE IF NOT EXISTS graph_events (
    id UUID PRIMARY KEY DEFAULT uuidv7(),

    event_type TEXT NOT NULL,

    payload JSONB NOT NULL,

    occurred_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    status TEXT NOT NULL DEFAULT 'pending',
    lease_until TIMESTAMPTZ,
    retry_count INTEGER NOT NULL DEFAULT 0,

    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ,

    CONSTRAINT graph_events_status_check
        CHECK (status IN ('pending', 'processing', 'done', 'failed'))
);

-- Apoia consultas por status (monitoramento/backfill) e a ordenação do claim.
CREATE INDEX IF NOT EXISTS graph_events_status_occurred_at_id_idx
    ON graph_events (status, occurred_at, id);

-- Claim do graph-writer: pendentes + leases expirados, em ordem de ocorrência.
CREATE INDEX IF NOT EXISTS graph_events_claim_idx
    ON graph_events (occurred_at, id)
    WHERE status IN ('pending', 'processing');

-- Histórico de erros de processamento do graph-writer.
--
-- Cada falha gera uma linha aqui, preservando o rastro das tentativas sem
-- inflar a tabela de controle (graph_events). O ON DELETE CASCADE acompanha a
-- retenção/purga de eventos concluídos ou antigos.
CREATE TABLE IF NOT EXISTS graph_event_errors (
    id UUID PRIMARY KEY DEFAULT uuidv7(),

    graph_event_id UUID NOT NULL
        REFERENCES graph_events (id) ON DELETE CASCADE,

    error TEXT NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS graph_event_errors_graph_event_id_idx
    ON graph_event_errors (graph_event_id);
