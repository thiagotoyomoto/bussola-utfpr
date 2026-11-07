FROM docker.io/eclipse-temurin:21-jre-alpine

# Versoes fixadas do Apache Jena/Fuseki. Para trocar, reconstrua a imagem
# (podman-compose build fuseki); mantenha FUSEKI_VERSION e JENA_VERSION iguais.
ARG FUSEKI_VERSION=6.2.0
ARG JENA_VERSION=6.2.0

ENV FUSEKI_HOME=/opt/fuseki \
    JENA_HOME=/opt/jena \
    FUSEKI_DATA_DIR=/fuseki/databases/bussola \
    HOME=/tmp \
    JAVA_TOOL_OPTIONS="-XX:MaxRAMPercentage=75.0 -Djava.io.tmpdir=/tmp"

# Usuario sem privilegio e ferramentas apenas de build (curl/tar/gzip).
RUN addgroup -S -g 10001 fuseki \
    && adduser -S -D -H -u 10001 -G fuseki fuseki \
    && apk add --no-cache ca-certificates \
    && apk add --no-cache --virtual .download-dependencies curl tar gzip \
    && mkdir -p /opt /fuseki/databases /fuseki/run /tmp \
    && mkdir -p /opt/ontologies/source /opt/ontologies/dependencies \
    # Fuseki (servidor SPARQL) com verificacao de checksum SHA-512.
    && curl --fail --location --retry 3 --silent --show-error \
        "https://dlcdn.apache.org/jena/binaries/apache-jena-fuseki-${FUSEKI_VERSION}.tar.gz" \
        --output "/tmp/apache-jena-fuseki-${FUSEKI_VERSION}.tar.gz" \
    && curl --fail --location --retry 3 --silent --show-error \
        "https://downloads.apache.org/jena/binaries/apache-jena-fuseki-${FUSEKI_VERSION}.tar.gz.sha512" \
        --output "/tmp/apache-jena-fuseki-${FUSEKI_VERSION}.tar.gz.sha512" \
    && (cd /tmp && sha512sum -c "apache-jena-fuseki-${FUSEKI_VERSION}.tar.gz.sha512") \
    && tar --extract --gzip --file "/tmp/apache-jena-fuseki-${FUSEKI_VERSION}.tar.gz" --directory /opt \
    && mv "/opt/apache-jena-fuseki-${FUSEKI_VERSION}" "${FUSEKI_HOME}" \
    # Apache Jena (traz o tdb2.tdbloader usado pelo entrypoint).
    && curl --fail --location --retry 3 --silent --show-error \
        "https://dlcdn.apache.org/jena/binaries/apache-jena-${JENA_VERSION}.tar.gz" \
        --output "/tmp/apache-jena-${JENA_VERSION}.tar.gz" \
    && curl --fail --location --retry 3 --silent --show-error \
        "https://downloads.apache.org/jena/binaries/apache-jena-${JENA_VERSION}.tar.gz.sha512" \
        --output "/tmp/apache-jena-${JENA_VERSION}.tar.gz.sha512" \
    && (cd /tmp && sha512sum -c "apache-jena-${JENA_VERSION}.tar.gz.sha512") \
    && tar --extract --gzip --file "/tmp/apache-jena-${JENA_VERSION}.tar.gz" --directory /opt \
    && mv "/opt/apache-jena-${JENA_VERSION}" "${JENA_HOME}" \
    && rm -f /tmp/apache-jena-*.tar.gz /tmp/apache-jena-*.sha512 \
    && apk del .download-dependencies \
    && chown -R fuseki:fuseki /fuseki /tmp \
    && chmod -R a+rX "${FUSEKI_HOME}" "${JENA_HOME}" \
    && chmod 0755 "${FUSEKI_HOME}/fuseki-server" "${JENA_HOME}/bin/tdb2.tdbloader"

# Ontologias carregadas no primeiro start: as dependencias baixadas por
# scripts/download_vivo_ontologies.sh (data/ontologies) + a ontologia BrCris
# versionada na raiz do repositorio.
COPY --chown=fuseki:fuseki data/ontologies /opt/ontologies
COPY --chown=fuseki:fuseki ontology.rdf /opt/ontologies/source/brcris.rdf
COPY --chown=fuseki:fuseki docker/fuseki/entrypoint.sh /usr/local/bin/fuseki-entrypoint
# Shiro: template com as senhas de admin e de servico (substituidas no start).
COPY --chown=fuseki:fuseki docker/fuseki/shiro.ini.template /opt/fuseki-shiro.ini.template

# Digest do conjunto de ontologias: o entrypoint o compara com o marcador no
# volume TDB2 para decidir se precisa (re)carregar.
RUN find /opt/ontologies -type f -print0 \
        | sort -z \
        | xargs -0 sha256sum \
        | sha256sum \
        | cut -d ' ' -f 1 > /opt/ontologies.sha256 \
    && chmod 0444 /opt/ontologies.sha256 \
    && chmod 0755 /usr/local/bin/fuseki-entrypoint \
    && chmod 0444 /opt/fuseki-shiro.ini.template \
    && find /opt/ontologies -type f -exec chmod 0444 {} + \
    && chown -R root:root /opt/ontologies \
    && chmod 0555 /opt/ontologies /opt/ontologies/source /opt/ontologies/dependencies

USER fuseki:fuseki
WORKDIR /fuseki

EXPOSE 3030

ENTRYPOINT ["/usr/local/bin/fuseki-entrypoint"]
