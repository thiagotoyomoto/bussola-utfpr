-- Recria o controle de sincronização por polling (apenas DDL; os dados
-- descartados pelo up NÃO são recuperados). Uso exclusivo para rollback
-- emergencial do cutover outbox.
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

CREATE INDEX IF NOT EXISTS graph_events_status_occurred_at_id_idx
    ON graph_events (status, occurred_at, id);

CREATE INDEX IF NOT EXISTS graph_events_claim_idx
    ON graph_events (occurred_at, id)
    WHERE status IN ('pending', 'processing');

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
