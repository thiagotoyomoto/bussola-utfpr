ARG POSTGRES_IMAGE=postgres:18-trixie
FROM ${POSTGRES_IMAGE}

ARG PG_TEXTSEARCH_VERSION=1.6.0+dfsg-2.pgdg13+1

RUN set -eux; \
    apt-get update; \
    apt-get install -y --no-install-recommends \
        "postgresql-18-pg-textsearch=${PG_TEXTSEARCH_VERSION}"; \
    rm -rf /var/lib/apt/lists/*

RUN set -eux; \
    test -f "/usr/lib/postgresql/18/lib/pg_textsearch.so"; \
    test -f "/usr/share/postgresql/18/extension/pg_textsearch.control"

# Config versionado junto da imagem (dispensa bind mount e garante que a tag
# corresponde ao config testado). O `config_file` passado no compose aponta
# para este caminho.
COPY postgresql.conf /etc/postgresql/postgresql.conf
COPY conf.d/ /etc/postgresql/conf.d/

RUN set -eux; \
    test -f "/etc/postgresql/postgresql.conf"; \
    test -f "/etc/postgresql/conf.d/10-pg_stat_statements.conf"; \
    test -f "/etc/postgresql/conf.d/20-logical-replication.conf"
