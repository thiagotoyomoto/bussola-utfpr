CREATE SCHEMA IF NOT EXISTS conduit;

CREATE TABLE IF NOT EXISTS conduit.heartbeat (
    id INTEGER PRIMARY KEY,
    ts TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT heartbeat_single_row CHECK (id = 1)
);

INSERT INTO conduit.heartbeat (id) VALUES (1) ON CONFLICT DO NOTHING;
