ARG FUSEKI_VERSION=6.3.0
ARG JENA_VERSION=6.3.0
ARG VIVO_REF=master

FROM docker.io/library/alpine:3 AS downloads
ARG FUSEKI_VERSION
ARG JENA_VERSION
ARG VIVO_REF

RUN apk add --no-cache curl tar gzip

WORKDIR /downloads

RUN curl --fail --location --retry 3 --silent --show-error \
        "https://dlcdn.apache.org/jena/binaries/apache-jena-fuseki-${FUSEKI_VERSION}.tar.gz" \
        --output "apache-jena-fuseki-${FUSEKI_VERSION}.tar.gz" \
    && curl --fail --location --retry 3 --silent --show-error \
        "https://downloads.apache.org/jena/binaries/apache-jena-fuseki-${FUSEKI_VERSION}.tar.gz.sha512" \
        --output "apache-jena-fuseki-${FUSEKI_VERSION}.tar.gz.sha512" \
    && sha512sum -c "apache-jena-fuseki-${FUSEKI_VERSION}.tar.gz.sha512" \
    && mkdir -p /dist/opt \
    && tar --extract --gzip --file "apache-jena-fuseki-${FUSEKI_VERSION}.tar.gz" --directory /dist/opt \
    && mv "/dist/opt/apache-jena-fuseki-${FUSEKI_VERSION}" /dist/opt/fuseki \
    && curl --fail --location --retry 3 --silent --show-error \
        "https://dlcdn.apache.org/jena/binaries/apache-jena-${JENA_VERSION}.tar.gz" \
        --output "apache-jena-${JENA_VERSION}.tar.gz" \
    && curl --fail --location --retry 3 --silent --show-error \
        "https://downloads.apache.org/jena/binaries/apache-jena-${JENA_VERSION}.tar.gz.sha512" \
        --output "apache-jena-${JENA_VERSION}.tar.gz.sha512" \
    && sha512sum -c "apache-jena-${JENA_VERSION}.tar.gz.sha512" \
    && tar --extract --gzip --file "apache-jena-${JENA_VERSION}.tar.gz" --directory /dist/opt \
    && mv "/dist/opt/apache-jena-${JENA_VERSION}" /dist/opt/jena \
    && rm -f apache-jena-*.tar.gz apache-jena-*.sha512

COPY ontology.rdf /repo/ontology.rdf
RUN mkdir -p /repo/data/ontologies/source /repo/data/ontologies/dependencies \
    && curl --fail --location --retry 3 --retry-delay 2 --silent --show-error \
        --output /repo/data/ontologies/source/vivo.owl.tmp \
        "https://raw.githubusercontent.com/vivo-ontologies/vivo-ontology/${VIVO_REF}/vivo.owl" \
    && mv /repo/data/ontologies/source/vivo.owl.tmp /repo/data/ontologies/source/vivo.owl \
    && curl --fail --location --retry 3 --retry-delay 2 --silent --show-error \
        --output /repo/data/ontologies/dependencies/skos.rdf.tmp \
        "https://www.w3.org/2009/08/skos-reference/skos.rdf" \
    && mv /repo/data/ontologies/dependencies/skos.rdf.tmp /repo/data/ontologies/dependencies/skos.rdf \
    && curl --fail --location --retry 3 --retry-delay 2 --silent --show-error \
        --output /repo/data/ontologies/dependencies/foaf.rdf.tmp \
        "https://xmlns.com/foaf/spec/index.rdf" \
    && mv /repo/data/ontologies/dependencies/foaf.rdf.tmp /repo/data/ontologies/dependencies/foaf.rdf \
    && curl --fail --location --retry 3 --retry-delay 2 --silent --show-error \
        --output /repo/data/ontologies/dependencies/bibo.ttl.tmp \
        "https://purl.org/ontology/bibo/bibo.owl" \
    && mv /repo/data/ontologies/dependencies/bibo.ttl.tmp /repo/data/ontologies/dependencies/bibo.ttl \
    && curl --fail --location --retry 3 --retry-delay 2 --silent --show-error \
        --output /repo/data/ontologies/dependencies/dcterms.ttl.tmp \
        "https://www.dublincore.org/specifications/dublin-core/dcmi-terms/dublin_core_terms.ttl" \
    && mv /repo/data/ontologies/dependencies/dcterms.ttl.tmp /repo/data/ontologies/dependencies/dcterms.ttl \
    && curl --fail --location --retry 3 --retry-delay 2 --silent --show-error \
        --output /repo/data/ontologies/dependencies/bfo.owl.tmp \
        "https://purl.obolibrary.org/obo/bfo.owl" \
    && mv /repo/data/ontologies/dependencies/bfo.owl.tmp /repo/data/ontologies/dependencies/bfo.owl \
    && curl --fail --location --retry 3 --retry-delay 2 --silent --show-error \
        --output /repo/data/ontologies/dependencies/iao.owl.tmp \
        "https://purl.obolibrary.org/obo/iao.owl" \
    && mv /repo/data/ontologies/dependencies/iao.owl.tmp /repo/data/ontologies/dependencies/iao.owl \
    && cp /repo/ontology.rdf /repo/data/ontologies/source/brcris.rdf \
    && rm /repo/ontology.rdf \
    && (cd /repo/data/ontologies && sha256sum source/* dependencies/* > SHA256SUMS)

FROM docker.io/eclipse-temurin:21-jre-alpine

ENV FUSEKI_HOME=/opt/fuseki \
    JENA_HOME=/opt/jena \
    FUSEKI_DATA_DIR=/fuseki/databases/bussola \
    HOME=/tmp \
    JAVA_TOOL_OPTIONS="-XX:MaxRAMPercentage=75.0 -Djava.io.tmpdir=/tmp"

RUN addgroup -S -g 10001 fuseki \
    && adduser -S -D -H -u 10001 -G fuseki fuseki \
    && apk add --no-cache ca-certificates \
    && mkdir -p /opt /fuseki/databases /fuseki/run /tmp \
    && chown -R fuseki:fuseki /fuseki /tmp

COPY --from=downloads /dist/opt/fuseki /opt/fuseki
COPY --from=downloads /dist/opt/jena /opt/jena
COPY --from=downloads --chown=fuseki:fuseki /repo/data/ontologies /opt/ontologies
COPY --chown=fuseki:fuseki docker/fuseki/entrypoint.sh /usr/local/bin/fuseki-entrypoint
COPY --chown=fuseki:fuseki docker/fuseki/shiro.ini.template /opt/fuseki-shiro.ini.template

RUN chmod -R a+rX "${FUSEKI_HOME}" "${JENA_HOME}" \
    && chmod 0755 "${FUSEKI_HOME}/fuseki-server" "${JENA_HOME}/bin/tdb2.tdbloader" \
    && find /opt/ontologies -type f -print0 \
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
