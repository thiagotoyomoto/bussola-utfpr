#!/usr/bin/env bash
set -euo pipefail

if [[ "$#" -eq 0 ]]; then
  cat <<'EOF'
Uso: just api migrate <ação> [argumentos]

Ações:
  up [N]         aplica todas ou N migrations
  down [N]       desfaz 1 ou N migrations (use -all para todas)
  version        mostra a versão atual
  force <versão> marca a versão (limpa dirty)
  goto <versão>  vai para a versão
  drop [-f]      apaga os objetos do banco (destrutivo)
  create <nome>  cria um par up/down

Para a ajuda completa do CLI: just api migrate -help
EOF
  exit 0
fi

migrate_bin="$(go env GOPATH)/bin/migrate"
if [[ ! -x "$migrate_bin" ]]; then
  echo "migrate não encontrado. Instale com:" >&2
  echo "  go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@v4.20.1" >&2
  exit 1
fi

dsn="postgres://${DATABASE_DEFAULT_USERNAME:-postgres}:${DATABASE_DEFAULT_PASSWORD:-postgres}@${DATABASE_DEFAULT_HOST:-localhost}:${DATABASE_DEFAULT_PORT:-5432}/${DATABASE_DEFAULT_DATABASE:-postgres}?sslmode=disable"

exec "$migrate_bin" \
  -path internal/shared/db/migrations \
  -database "$dsn" \
  "$@"
