-- Executado automaticamente pelo entrypoint do Postgres apenas na PRIMEIRA
-- inicializacao do cluster (diretorio de dados vazio). Se o volume
-- `postgresql-data` ja existir, aplique este script manualmente:
--
--   docker compose exec -T postgresql \
--     psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" < docker/postgres/init/10-monitoring.sql
--
-- Cria o usuario de monitoramento usado pelo postgres_exporter.
-- A senha precisa ser a mesma definida em docker/postgres-exporter/config.yaml.

CREATE ROLE exporter LOGIN PASSWORD 'change-me-exporter';
GRANT pg_monitor TO exporter;

-- Exemplo de segundo usuario, uma credencial por instancia/banco.
-- CREATE ROLE exporter_app LOGIN PASSWORD 'change-me-app';
-- GRANT pg_monitor TO exporter_app;

-- Habilita metricas por query (coletor stat_statements do exporter).
-- A biblioteca ja vem pre-carregada via docker/postgres/conf.d/10-pg_stat_statements.conf.
CREATE EXTENSION IF NOT EXISTS pg_stat_statements;
