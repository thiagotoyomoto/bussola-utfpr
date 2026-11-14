-- Heartbeat do CDC (consumido pelo Conduit, ignorado no RabbitMQ).
--
-- Poroque existe: o replication slot logico so avanca quando o conector
-- consome e confirma registros. Com o banco idle (sem escritas), nada flui,
-- restart_lsn fica parado e o WAL acumula. O servico cdc-heartbeat faz UPDATE
-- desta tabela a cada HEARTBEAT_INTERVAL; esse UPDATE vira um record, o
-- Conduit o consome e confirma, e o slot avanca — reciclando o WAL antigo.
--
-- Schema proprio (`conduit`) para separar objetos de infra das tabelas de
-- dominio (que vivem em `public`). A tabela PRECISA estar no `tables` do
-- source (pipeline outbox.yaml, via search_path): writes em tabela fora da
-- publication nao geram records, logo nao movem o slot. O filtro
-- `drop-heartbeat` da pipeline descarta esses records antes do RabbitMQ
-- (mas ja confirmados, que e o que importa).
CREATE SCHEMA IF NOT EXISTS conduit;

CREATE TABLE IF NOT EXISTS conduit.heartbeat (
    id INTEGER PRIMARY KEY,
    ts TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT heartbeat_single_row CHECK (id = 1)
);

INSERT INTO conduit.heartbeat (id) VALUES (1) ON CONFLICT DO NOTHING;
