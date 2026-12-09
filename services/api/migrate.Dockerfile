# syntax=docker/dockerfile:1

# Imagem de migrations: golang-migrate + as pastas de migrations de cada chain
# (shared, auth, lattes, registry) + os binários de bootstrap (`db/ensure`) que
# criam o schema e a tabela de versão dos chains por módulo.
#
# Build (contexto services/api):
#   docker build -f services/api/migrate.Dockerfile -t bussola-migrate services/api
#
# Uso:
#   docker run --rm --env-file .env bussola-migrate                  # up de todos os chains
#   docker run --rm --env-file .env bussola-migrate auth             # up só do auth
#   docker run --rm --env-file .env bussola-migrate lattes version   # ação no chain lattes
#   docker run --rm bussola-migrate help

ARG GO_VERSION=1.26
ARG ALPINE_VERSION=3.23
ARG MIGRATE_VERSION=v4.20.1

FROM docker.io/library/golang:${GO_VERSION}-alpine AS build
ARG MIGRATE_VERSION
WORKDIR /src
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOBIN=/out go install -trimpath -ldflags='-s -w' -tags 'postgres' \
        "github.com/golang-migrate/migrate/v4/cmd/migrate@${MIGRATE_VERSION}"
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY internal ./internal
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    set -eux; \
    for chain in auth lattes registry; do \
        CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' \
            -o "/out/ensure-${chain}" "./internal/${chain}/db/ensure"; \
    done

FROM docker.io/library/alpine:${ALPINE_VERSION} AS runtime
RUN set -eux; \
    apk add --no-cache ca-certificates tzdata; \
    addgroup -S -g 65532 nonroot; \
    adduser -S -D -H -u 65532 -G nonroot nonroot

COPY --link --from=build /out/ /usr/local/bin/
COPY --link internal/shared/db/migrations/ /migrations/shared/
COPY --link internal/auth/db/migrations/ /migrations/auth/
COPY --link internal/lattes/db/migrations/ /migrations/lattes/
COPY --link internal/registry/db/migrations/ /migrations/registry/
COPY --link --chmod=0755 scripts/migrate-entrypoint.sh /usr/local/bin/migrate-entrypoint

ENV MIGRATIONS_DIR=/migrations
USER nonroot
ENTRYPOINT ["/usr/local/bin/migrate-entrypoint"]
CMD ["all"]
