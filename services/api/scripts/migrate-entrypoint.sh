#!/bin/sh
# Entrypoint da imagem de migrations (migrate.Dockerfile).
#
# Espelha scripts/migrate.sh, mas sem Go nem `just`: usa o binário `migrate`
# e os bootstraps `ensure-<chain>` compilados na imagem.
#
# Conexão via DATABASE_DEFAULT_HOST/PORT/DATABASE/USERNAME/PASSWORD
# (mesmas variáveis da API e dos `db/ensure`).
set -eu

MIGRATIONS_DIR="${MIGRATIONS_DIR:-/migrations}"

usage() {
	cat <<'EOF'
Uso: <imagem> [all | shared | auth | lattes | registry] [ação] [argumentos]

  (sem argumentos) | all   aplica `up` em todos os chains, na ordem
                           obrigatória: shared, auth, lattes, registry
  <chain>                  aplica `up` só no chain
  <chain> <ação> [args]    roda a ação do golang-migrate no chain

Ações: up [N] | down [N|-all] | version | force <versão> | goto <versão> | drop [-f]

Variáveis: DATABASE_DEFAULT_HOST, DATABASE_DEFAULT_PORT,
           DATABASE_DEFAULT_DATABASE, DATABASE_DEFAULT_USERNAME,
           DATABASE_DEFAULT_PASSWORD
EOF
}

# Percent-encode de todos os bytes: válido em userinfo/path de URL e seguro
# para senhas com caracteres especiais.
urlencode() {
	printf '%s' "$1" | od -An -v -tx1 | tr -d ' \n' | sed 's/../%&/g'
}

base_dsn="postgres://$(urlencode "${DATABASE_DEFAULT_USERNAME:-postgres}"):$(urlencode "${DATABASE_DEFAULT_PASSWORD:-postgres}")@${DATABASE_DEFAULT_HOST:-localhost}:${DATABASE_DEFAULT_PORT:-5432}/$(urlencode "${DATABASE_DEFAULT_DATABASE:-postgres}")?sslmode=disable"

# Roda o migrate num chain. Os chains por módulo guardam a versão em
# <schema>.schema_migrations e precisam do bootstrap (o driver do migrate
# não cria schema; o do auth também move o estado legado).
run_chain() {
	chain="$1"
	shift
	case "$chain" in
		shared)
			dsn="$base_dsn"
			;;
		auth | lattes | registry)
			"ensure-${chain}"
			dsn="${base_dsn}&x-migrations-table=\"${chain}\".\"schema_migrations\"&x-migrations-table-quoted=1"
			;;
	esac
	echo ">> ${chain}: migrate $*" >&2
	migrate -path "${MIGRATIONS_DIR}/${chain}" -database "$dsn" "$@"
}

scope="${1:-all}"
[ "$#" -gt 0 ] && shift

case "$scope" in
	-h | --help | help)
		usage
		;;
	all)
		if [ "$#" -gt 0 ]; then
			echo "erro: \`all\` só aplica up; para outras ações informe o chain" >&2
			exit 2
		fi
		for chain in shared auth lattes registry; do
			run_chain "$chain" up
		done
		;;
	shared | auth | lattes | registry)
		[ "$#" -eq 0 ] && set -- up
		if [ "$1" = "create" ]; then
			echo "erro: \`create\` não é suportado na imagem; use \`just api migrate ...\`" >&2
			exit 2
		fi
		run_chain "$scope" "$@"
		;;
	*)
		echo "erro: chain desconhecido: ${scope}" >&2
		usage >&2
		exit 2
		;;
esac
