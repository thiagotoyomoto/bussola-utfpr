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

CREATE INDEX IF NOT EXISTS outbox_aggregate_created_at_id_idx
    ON registry.outbox (aggregate_type, created_at, id);

CREATE INDEX IF NOT EXISTS outbox_created_at_idx
    ON registry.outbox (created_at);
