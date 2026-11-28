ARG POSTGRES_IMAGE=postgres:18-trixie
FROM ${POSTGRES_IMAGE}

ARG PG_TEXTSEARCH_VERSION=1.6.0-1.pgdg13+1

RUN set -eux; \
    apt-get update; \
    apt-get install -y --no-install-recommends \
        "postgresql-18-pg-textsearch=${PG_TEXTSEARCH_VERSION}"; \
    rm -rf /var/lib/apt/lists/*

RUN set -eux; \
    test -f "/usr/lib/postgresql/18/lib/pg_textsearch.so"; \
    test -f "/usr/share/postgresql/18/extension/pg_textsearch.control"
