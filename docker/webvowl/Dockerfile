# syntax=docker/dockerfile:1.4
#
# WebVOWL + OWL2VOWL (conversor /convert) num único Tomcat, com a ontologia do
# Bússola (ontology.rdf) pré-convertida e carregada por padrão.
#
# Baseado no docker/Dockerfile oficial do WebVOWL
# (https://github.com/visualdataweb/webvowl#run-using-docker). Diferenças:
#   - o código do WebVOWL também é clonado no build (não vendorizamos o repo);
#   - os dois repositórios ficam fixados por commit (reprodutível);
#   - o ontology.rdf é convertido para VOWL-JSON no build (OWL2VOWL standalone)
#     e vira data/bussola.json, ontologia padrão e 1º item do menu "Ontology".
#
# Build (contexto = raiz do repo, por causa do ontology.rdf):
#   docker build -f docker/webvowl/Dockerfile -t bussola-webvowl .
#   docker run --rm -p 8090:8080 bussola-webvowl   # http://localhost:8090

ARG TOMCAT_IMAGE=9.0.118
ARG MAVEN_IMAGE=3.9.16-eclipse-temurin-8-noble
ARG NODE_IMAGE=12-alpine
ARG WEBVOWL_GIT_URL=https://github.com/VisualDataWeb/WebVOWL.git
ARG WEBVOWL_GIT_REF=28e7dd9540622e8cb723dc000824b5eef5ae775f
ARG OWL2VOWL_GIT_URL=https://github.com/VisualDataWeb/OWL2VOWL.git
ARG OWL2VOWL_GIT_REF=c6331c4c79b0034b8537a11cccd1a6587cedb0b9

# --- Fontes (git fetch por commit/branch/tag) ---
FROM docker.io/alpine/git:latest AS sources
ARG WEBVOWL_GIT_URL
ARG WEBVOWL_GIT_REF
ARG OWL2VOWL_GIT_URL
ARG OWL2VOWL_GIT_REF

RUN set -eu; \
    fetch() { \
        mkdir -p "$1" && cd "$1" \
        && git init -q \
        && git remote add origin "$2" \
        && git fetch -q --depth 1 origin "$3" \
        && git checkout -q FETCH_HEAD \
        && rm -rf .git; \
    }; \
    fetch /src/webvowl "${WEBVOWL_GIT_URL}" "${WEBVOWL_GIT_REF}"; \
    fetch /src/owl2vowl "${OWL2VOWL_GIT_URL}" "${OWL2VOWL_GIT_REF}"

# --- OWL2VOWL: WAR (servidor /convert) + JAR standalone (conversão no build) ---
FROM docker.io/library/maven:${MAVEN_IMAGE} AS owl2vowl-builder

WORKDIR /build/owl2vowl
COPY --from=sources /src/owl2vowl ./

RUN --mount=type=cache,target=/root/.m2 \
    mvn -B -q package -P war-release -DskipTests \
    && cp target/owl2vowl.war /build/owl2vowl.war \
    && mvn -B -q clean package -P standalone-release -DskipTests \
    && cp target/*-shaded.jar /build/owl2vowl.jar

# Converte a ontologia do Bússola para o formato que o WebVOWL lê.
COPY ontology.rdf /build/ontology.rdf
RUN java -jar /build/owl2vowl.jar -file /build/ontology.rdf -output /build/bussola.json \
    && test -s /build/bussola.json

# --- WebVOWL (Grunt/Webpack -> deploy/) ---
FROM docker.io/library/node:${NODE_IMAGE} AS webvowl-builder

WORKDIR /build/webvowl
COPY --from=sources /src/webvowl ./
COPY --from=owl2vowl-builder /build/bussola.json ./src/app/data/bussola.json

# Bússola como ontologia padrão e primeiro item do menu "Ontology".
RUN sed -i 's/var DEFAULT_JSON_NAME = "foaf";/var DEFAULT_JSON_NAME = "bussola";/' src/app/js/loadingModule.js \
    && grep -q 'DEFAULT_JSON_NAME = "bussola"' src/app/js/loadingModule.js \
    && sed -i 's|<li><a href="#foaf" id="foaf">|<li><a href="#bussola" id="bussola">Ontologia Bússola (UTFPR)</a></li>&|' src/index.html \
    && grep -q 'id="bussola"' src/index.html \
    && npm install --ignore-scripts \
    && npm run release

# --- Explode o WAR (jar só existe no JDK) ---
FROM docker.io/library/tomcat:${TOMCAT_IMAGE}-jdk8-temurin-noble AS owl2vowl-expand

RUN mkdir -p /expand
COPY --from=owl2vowl-builder /build/owl2vowl.war /tmp/owl2vowl.war
RUN cd /expand && jar xf /tmp/owl2vowl.war

# --- Runtime ---
FROM docker.io/library/tomcat:${TOMCAT_IMAGE}-jre8-temurin-noble AS runtime

LABEL org.opencontainers.image.title="bussola-webvowl" \
      org.opencontainers.image.description="WebVOWL + OWL2VOWL com a ontologia do Bússola pré-carregada"

RUN apt-get update \
    && apt-get install -y --no-install-recommends curl \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd -r tomcat --gid=999 \
    && useradd -r -g tomcat --uid=999 --home-dir="${CATALINA_HOME}" tomcat \
    && rm -rf "${CATALINA_HOME}/webapps/"* \
    && mkdir -p "${CATALINA_HOME}/webapps/ROOT" \
    && chown -R tomcat:tomcat "${CATALINA_HOME}"

# Mesma ordem do upstream: primeiro o conversor, depois o front por cima.
COPY --from=owl2vowl-expand --chown=tomcat:tomcat /expand/ ${CATALINA_HOME}/webapps/ROOT/
COPY --from=webvowl-builder --chown=tomcat:tomcat /build/webvowl/deploy/ ${CATALINA_HOME}/webapps/ROOT/

USER tomcat

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=90s --retries=3 \
    CMD curl -f http://127.0.0.1:8080/serverTimeStamp || exit 1

CMD ["catalina.sh", "run"]
