# Postgres 18 (Debian) com a extensao pg_textsearch (BM25, Timescale).
#
# A variante alpine (postgres:18-alpine) nao empacota a extensao e o pacote
# oficial do PGDG e compilado para a base Debian. A variante normal ja traz o
# repositorio apt.postgresql.org configurado (signed-by), entao a instalacao e
# um apt-get simples. Fixamos a suite (trixie) para casar com a versao do
# pacote (pgdg13) e evitar que uma troca de base quebre o build.
#
# O shared_preload_libraries que carrega a extensao fica em
# docker/postgres/conf.d/10-pg_stat_statements.conf (montado pelo compose).
ARG POSTGRES_IMAGE=postgres:18-trixie
FROM ${POSTGRES_IMAGE}

# Versao exata do pacote PGDG validada no projeto. Para atualizar, consulte
# https://apt.postgresql.org/pub/repos/apt/dists/trixie-pgdg/main/binary-amd64/Packages.gz
# (pacote postgresql-18-pg-textsearch) e reconstrua a imagem.
ARG PG_TEXTSEARCH_VERSION=1.6.0-1.pgdg13+1

RUN set -eux; \
    apt-get update; \
    apt-get install -y --no-install-recommends \
        "postgresql-18-pg-textsearch=${PG_TEXTSEARCH_VERSION}"; \
    rm -rf /var/lib/apt/lists/*

# Sanidade do build: o .so e o control file da extensao devem existir.
RUN set -eux; \
    test -f "/usr/lib/postgresql/18/lib/pg_textsearch.so"; \
    test -f "/usr/share/postgresql/18/extension/pg_textsearch.control"
