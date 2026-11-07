#!/usr/bin/env bash
set -euo pipefail

PROJECT_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ONTOLOGY_ROOT="${PROJECT_ROOT}/data/ontologies"
SOURCE_DIR="${ONTOLOGY_ROOT}/source"
DEPENDENCY_DIR="${ONTOLOGY_ROOT}/dependencies"
VIVO_REF="${VIVO_REF:-master}"

mkdir -p "${SOURCE_DIR}" "${DEPENDENCY_DIR}"

fetch() {
    local url="$1"
    local destination="$2"

    echo "Baixando ${url}"
    curl --fail --location --retry 3 --retry-delay 2 --silent --show-error \
        --output "${destination}.tmp" "${url}"
    mv "${destination}.tmp" "${destination}"
}

fetch "https://raw.githubusercontent.com/vivo-ontologies/vivo-ontology/${VIVO_REF}/vivo.owl" \
    "${SOURCE_DIR}/vivo.owl"
fetch "https://www.w3.org/2009/08/skos-reference/skos.rdf" \
    "${DEPENDENCY_DIR}/skos.rdf"
fetch "https://xmlns.com/foaf/spec/index.rdf" \
    "${DEPENDENCY_DIR}/foaf.rdf"
fetch "https://purl.org/ontology/bibo/bibo.owl" \
    "${DEPENDENCY_DIR}/bibo.ttl"
fetch "https://www.dublincore.org/specifications/dublin-core/dcmi-terms/dublin_core_terms.ttl" \
    "${DEPENDENCY_DIR}/dcterms.ttl"
fetch "https://purl.obolibrary.org/obo/bfo.owl" \
    "${DEPENDENCY_DIR}/bfo.owl"
fetch "https://purl.obolibrary.org/obo/iao.owl" \
    "${DEPENDENCY_DIR}/iao.owl"

(
    cd "${ONTOLOGY_ROOT}"
    sha256sum source/vivo.owl dependencies/* > SHA256SUMS
)

echo "Ontologias disponiveis em ${ONTOLOGY_ROOT}"
