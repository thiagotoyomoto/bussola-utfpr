# syntax=docker/dockerfile:1

# Imagem de seed: Bruno CLI + a coleção `bruno/Bussola Seed`.
#
# Build (contexto na raiz do repositório):
#   docker build -f docker/seed/Dockerfile -t bussola-seed .
#
# Uso:
#   docker run --rm -e BASE_URL=http://api:8080/api bussola-seed
#   docker run --rm -e BRUNO_ENV=PRD bussola-seed            # baseUrl do environment
#   docker run --rm -e BASE_URL=... bussola-seed --bail       # args extras do `bru run`
#
# Multi-stage: o build instala e poda o CLI com npm; o runtime é um Alpine com
# o pacote `nodejs` (sem npm, yarn e corepack, com ICU e libs do sistema: ~65 MB
# contra ~120 MB do binário da imagem oficial) e o node_modules já podado.
# NODE_VERSION acompanha o major do `nodejs` do Alpine (3.23: Node 24 LTS).

ARG NODE_VERSION=24
ARG ALPINE_VERSION=3.23
ARG BRUNO_CLI_VERSION=4.4.0

FROM docker.io/library/node:${NODE_VERSION}-alpine${ALPINE_VERSION} AS build
ARG BRUNO_CLI_VERSION
WORKDIR /opt/bruno
# Poda do node_modules (de ~290 MB para ~110 MB), validada rodando a coleção:
# - pacotes que o `bru run` de requests HTTP não carrega: cofres de segredo
#   (@azure, @1password), gRPC, TypeSpec e tipagens (@types);
# - builds ESM e tipagens duplicadas (o CLI é CommonJS e carrega só o CJS);
# - docs, source maps, tipagens .d.ts e suítes de teste dos pacotes.
# Mantidos: jscodeshift/@babel/recast (exigidos no load do CLI) e @faker-js
# (variáveis dinâmicas {{$random*}}).
RUN --mount=type=cache,target=/root/.npm \
    set -eux; \
    npm install --omit=dev --omit=optional --no-audit --no-fund --no-package-lock \
        "@usebruno/cli@${BRUNO_CLI_VERSION}"; \
    rm -rf package.json \
        node_modules/@azure node_modules/@1password node_modules/@typespec \
        node_modules/@grpc node_modules/grpc-js-reflection-client node_modules/@types; \
    find node_modules -depth \( \
        \( -type d \( -path '*/dist/esm' -o -path '*/dist/*/esm' -o -name dist-es -o -name dist-types \
            -o -name test -o -name tests -o -name __tests__ -o -name .github \) \) \
        -o \( -type f \( -iname '*.md' -o -iname '*.markdown' -o -name '*.map' \
            -o -name '*.d.ts' -o -name '*.d.mts' -o -name '*.d.cts' \
            -o -iname 'CHANGELOG*' -o -iname '.eslintrc*' -o -name '.npmignore' \) \) \
    \) -exec rm -rf {} +; \
    du -sh node_modules; \
    node node_modules/@usebruno/cli/bin/bru.js --version

FROM docker.io/library/alpine:${ALPINE_VERSION} AS runtime
RUN set -eux; \
    apk add --no-cache nodejs ca-certificates tzdata; \
    addgroup -S -g 65532 nonroot; \
    adduser -S -D -h /home/nonroot -u 65532 -G nonroot nonroot

COPY --link --from=build /opt/bruno/node_modules /opt/bruno/node_modules
COPY --link ["bruno/Bussola Seed/", "/seed/"]
COPY --link --chmod=0755 docker/seed/entrypoint.sh /usr/local/bin/seed-entrypoint

ENV BRUNO_ENV=DEV \
    NODE_ENV=production
WORKDIR /seed
USER nonroot
ENTRYPOINT ["/usr/local/bin/seed-entrypoint"]
