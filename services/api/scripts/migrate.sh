#!/usr/bin/env bash
set -euo pipefail

# Chains de migration:
#   shared: internal/shared/db/migrations (tabelas fora dos módulos auth/lattes +
#           0028_move_auth_to_auth_schema + 0029_move_lattes_to_lattes_schema +
#           0030_create_knowledge_area).
#           Tabela de versão padrão.
#   auth:   internal/auth/db/migrations (baseline standalone do módulo auth,
#           schema `auth`, sem FKs para fora). Tabela de versão
#           auth.schema_migrations (dentro do schema do módulo; exige
#           x-migrations-table-quoted), para versionamento independente e
#           extração futura como microsserviço.
#   lattes: internal/lattes/db/migrations (baseline standalone do módulo lattes,
#           schema `lattes`, sem FKs para fora). Tabela de versão
#           lattes.schema_migrations (dentro do schema do módulo; exige
#           x-migrations-table-quoted), para versionamento independente e
#           extração futura como microsserviço.
SHARED_PATH="internal/shared/db/migrations"
AUTH_PATH="internal/auth/db/migrations"
LATTES_PATH="internal/lattes/db/migrations"

scope=""

if [[ "${1:-}" == "auth" || "${1:-}" == "lattes" || "${1:-}" == "shared" ]]; then
  scope="$1"
  shift
fi

if [[ "$#" -eq 0 ]]; then
  cat <<'EOF'
Uso: just api migrate [shared|auth|lattes] <ação> [argumentos]
     just api migrate up  # aplica shared e depois auth e lattes (ordem obrigatória)

Scopes:
  shared  chain principal (default quando a ação não é `up`)
  auth    baseline standalone do módulo `auth` (schema `auth`)
  lattes  baseline standalone do módulo `lattes` (schema `lattes`)

Ações:
  up [N]         aplica todas ou N migrations
  down [N]       desfaz 1 ou N migrations (use -all para todas)
  version        mostra a versão atual
  force <versão> marca a versão (limpa dirty)
  goto <versão>  vai para a versão
  drop [-f]      apaga os objetos do banco (destrutivo)
  create <nome>  cria um par up/down no scope (default: shared)

Exemplos:
  just api migrate up              # shared up + auth up + lattes up (ordem certa p/ fresh DB)
  just api migrate version         # versão do shared
  just api migrate auth version    # versão do auth (via scope; prefira abaixo)
  just api migrate lattes version  # versão do lattes (via scope; prefira abaixo)

Cada chain tem justfile próprio (prefira para ações por chain):
  just api auth migrate <ação>     (ou `just auth migrate ...` em services/api)
  just api lattes migrate <ação>   (ou `just lattes migrate ...` em services/api)
  just api shared migrate <ação>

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

base_dsn="postgres://${DATABASE_DEFAULT_USERNAME:-postgres}:${DATABASE_DEFAULT_PASSWORD:-postgres}@${DATABASE_DEFAULT_HOST:-localhost}:${DATABASE_DEFAULT_PORT:-5432}/${DATABASE_DEFAULT_DATABASE:-postgres}?sslmode=disable"

run_migrate() {
  local path="$1"
  local table_param="$2"
  shift 2
  local dsn="${base_dsn}${table_param}"
  exec "$migrate_bin" \
    -path "$path" \
    -database "$dsn" \
    "$@"
}

run_shared() {
  run_migrate "$SHARED_PATH" "" "$@"
}

run_auth() {
  ensure_auth
  run_migrate "$AUTH_PATH" "&x-migrations-table=\"auth\".\"schema_migrations\"&x-migrations-table-quoted=1" "$@"
}

run_lattes() {
  ensure_lattes
  run_migrate "$LATTES_PATH" "&x-migrations-table=\"lattes\".\"schema_migrations\"&x-migrations-table-quoted=1" "$@"
}

# Garante o schema `auth` e a tabela de versão do chain auth antes de qualquer
# comando que toca o banco (o driver do migrate não cria schema), e move o
# estado legado de public.auth_schema_migrations, uma única vez.
# CWD esperado: services/api (como nas receitas `just ... migrate ...`).
ensure_auth() {
  go run ./internal/auth/db/ensure
}

# Garante o schema `lattes` e a tabela de versão do chain lattes antes de
# qualquer comando que toca o banco (o driver do migrate não cria schema).
# CWD esperado: services/api (como nas receitas `just ... migrate ...`).
ensure_lattes() {
  go run ./internal/lattes/db/ensure
}

# `migrate create` precisa de tratamento próprio: o CLI cria arquivos no
# -dir informado (sequencial, .sql), sem tocar no banco — por isso não usa
# -path/-database aqui. O scope define a pasta.
if [[ "${1:-}" == "create" ]]; then
  if [[ "$scope" == "auth" ]]; then
    exec "$migrate_bin" create -seq -ext sql -dir "$AUTH_PATH" "${@:2}"
  elif [[ "$scope" == "lattes" ]]; then
    exec "$migrate_bin" create -seq -ext sql -dir "$LATTES_PATH" "${@:2}"
  else
    exec "$migrate_bin" create -seq -ext sql -dir "$SHARED_PATH" "${@:2}"
  fi
fi

# `migrate up` sem scope aplica os três chains na ordem obrigatória:
# shared (0001..0029, move para auth.* e lattes.*) e depois auth (0001..0007) e
# lattes (0001..0006, inclui lattes.outbox), no-op idempotente via IF NOT EXISTS
# em bancos do monólito; criam tudo em um banco vazio do futuro microsserviço.
if [[ -z "$scope" && "${1:-}" == "up" ]]; then
  "$migrate_bin" \
    -path "$SHARED_PATH" \
    -database "$base_dsn" \
    "$@"
  ensure_auth
  "$migrate_bin" \
    -path "$AUTH_PATH" \
    -database "${base_dsn}&x-migrations-table=\"auth\".\"schema_migrations\"&x-migrations-table-quoted=1" \
    "$@"
  ensure_lattes
  exec "$migrate_bin" \
    -path "$LATTES_PATH" \
    -database "${base_dsn}&x-migrations-table=\"lattes\".\"schema_migrations\"&x-migrations-table-quoted=1" \
    "$@"
fi

if [[ "$scope" == "auth" ]]; then
  run_auth "$@"
elif [[ "$scope" == "lattes" ]]; then
  run_lattes "$@"
else
  run_shared "$@"
fi
