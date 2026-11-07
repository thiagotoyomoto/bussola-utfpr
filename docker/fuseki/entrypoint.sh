#!/bin/sh
set -eu

DATA_DIR="${FUSEKI_DATA_DIR:-/fuseki/databases/bussola}"
MARKER="${DATA_DIR}/.ontologies-loaded"
ONTOLOGY_DIGEST="$(cat /opt/ontologies.sha256)"

mkdir -p "$DATA_DIR"

# Carrega apenas arquivos RDF; README/checksums/etc. sao ignorados.
set --
while IFS= read -r file; do
    [ -n "$file" ] || continue
    set -- "$@" "$file"
done <<EOF
$(find /opt/ontologies -type f \
    \( -name '*.owl' -o -name '*.rdf' -o -name '*.ttl' \
       -o -name '*.nt' -o -name '*.nq' -o -name '*.trig' \) \
    | sort)
EOF

if [ ! -f "$MARKER" ] || [ "$(cat "$MARKER" 2>/dev/null || true)" != "$ONTOLOGY_DIGEST" ]; then
    # Um carregamento que falha pode deixar o TDB2 parcial e inutil.
    # O diretorio e descartavel ate o marcador ser escrito com sucesso.
    find "$DATA_DIR" -mindepth 1 -maxdepth 1 -exec rm -rf {} +

    if [ "$#" -eq 0 ]; then
        echo "AVISO: nenhuma ontologia encontrada em /opt/ontologies; subindo dataset vazio." >&2
    else
        /opt/jena/bin/tdb2.tdbloader --loc="$DATA_DIR" "$@"
    fi
    printf '%s\n' "$ONTOLOGY_DIGEST" > "$MARKER"
fi

# Gera o shiro.ini com as senhas vindas do ambiente. Fica em /tmp (tmpfs,
# apenas memoria) para nao persistir segredos no volume de dados.
SHIRO_FILE="${TMPDIR:-/tmp}/shiro.ini"
escape_sed_replacement() {
    printf '%s' "$1" | sed 's/[&\\|]/\\&/g'
}
sed \
    -e "s|@FUSEKI_ADMIN_PASSWORD@|$(escape_sed_replacement "${FUSEKI_ADMIN_PASSWORD:-change-me-admin}")|g" \
    -e "s|@FUSEKI_SERVICE_PASSWORD@|$(escape_sed_replacement "${FUSEKI_SERVICE_PASSWORD:-change-me-service}")|g" \
    /opt/fuseki-shiro.ini.template > "$SHIRO_FILE"
chmod 600 "$SHIRO_FILE"

exec /opt/fuseki/fuseki-server \
    --port=3030 \
    --tdb2 \
    --update \
    --shiro="$SHIRO_FILE" \
    --loc="$DATA_DIR" \
    /bussola
