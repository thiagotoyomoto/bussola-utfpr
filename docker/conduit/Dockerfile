# Conduit + conector RabbitMQ standalone.
#
# O conector Postgres e builtin (ja vem no binario). O RabbitMQ vive em
# conduitio-labs, como plugin standalone: binario separado que o Conduit
# carrega do diretorio apontado por -connectors.path (ver command no compose).
# A convencao e binario `conduit-connector-<nome>` referenciado como
# `standalone:<nome>` na pipeline.
#
# Versoes pinadas (out/2026, ambas ativas):
#   Conduit v0.21.2 | conduit-connector-rabbitmq v0.4.1
# Checksums: saida de `sha256sum` dos assets do GitHub release.
# Trocar RABBITMQ_CONNECTOR_VERSION exige atualizar os SHAs abaixo.
ARG CONDUIT_VERSION=v0.21.2
ARG RABBITMQ_CONNECTOR_VERSION=v0.4.1

FROM alpine:3 AS fetch
ARG TARGETARCH
ARG RABBITMQ_CONNECTOR_VERSION
RUN set -eux; \
  apk add --no-cache curl tar; \
  case "${TARGETARCH}" in \
    amd64) SUFFIX="x86_64"; SHA="f2550385974618f7be0703afc5db32fc58ab7ecd55544e348b8d1c0976d2e11c" ;; \
    arm64) SUFFIX="arm64"; SHA="e596efbd415813687a65434a359e08de50c9dd5f776e9b97a6e5d409db5c1979" ;; \
    *) echo "arch nao suportada: ${TARGETARCH}"; exit 1 ;; \
  esac; \
  VER="$(echo "${RABBITMQ_CONNECTOR_VERSION}" | sed 's/^v//')"; \
  curl -fsSL -o /tmp/rmq.tar.gz \
    "https://github.com/conduitio-labs/conduit-connector-rabbitmq/releases/download/${RABBITMQ_CONNECTOR_VERSION}/conduit-connector-rabbitmq_${VER}_Linux_${SUFFIX}.tar.gz"; \
  echo "${SHA}  /tmp/rmq.tar.gz" | sha256sum -c -; \
  mkdir -p /connectors; \
  tar -xzf /tmp/rmq.tar.gz -C /connectors; \
  chmod 755 /connectors/*; \
  ls -la /connectors

FROM conduit.docker.scarf.sh/conduitio/conduit:${CONDUIT_VERSION}
COPY --from=fetch /connectors /connectors
