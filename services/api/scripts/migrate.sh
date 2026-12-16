#!/usr/bin/env bash
set -euo pipefail

# Chains de migration:
#   shared: internal/shared/db/migrations (tabelas fora dos módulos +
#           0028_move_auth_to_auth_schema + 0029_move_lattes_to_lattes_schema +
#           0030_create_knowledge_area + 0031_move_registry_to_registry_schema).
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
#   registry: internal/registry/db/migrations (baseline standalone do módulo
#           registry, schema `registry`, sem FKs para fora). Tabela de versão
#           registry.schema_migrations (dentro do schema do módulo; exige
#           x-migrations-table-quoted), para versionamento independente e
#           extração futura como microsserviço.
SHARED_PATH="internal/shared/db/migrations"
AUTH_PATH="internal/auth/db/migrations"
LATTES_PATH="internal/lattes/db/migrations"
REGISTRY_PATH="internal/registry/db/migrations"

scope=""

if [[ "${1:-}" == "auth" || "${1:-}" == "lattes" || "${1:-}" == "registry" || "${1:-}" == "shared" ]]; then
  scope="$1"
  shift
fi

if [[ "$#" -eq 0 ]]; then
  cat <<'EOF'
Uso: just api migrate [shared|auth|lattes|registry] <ação> [argumentos]
     just api migrate up  # aplica shared e depois auth, lattes e registry (ordem obrigatória)

Scopes:
  shared    chain principal (default quando a ação não é `up`)
  auth      baseline standalone do módulo `auth` (schema `auth`)
  lattes    baseline standalone do módulo `lattes` (schema `lattes`)
  registry  baseline standalone do módulo `registry` (schema `registry`)

Ações:
  up [N]         aplica todas ou N migrations
  down [N]       desfaz 1 ou N migrations (use -all para todas)
  version        mostra a versão atual
  force <versão> marca a versão (limpa dirty)
  goto <versão>  vai para a versão
  drop [-f]      apaga os objetos do banco (destrutivo)
  create <nome>  cria um par up/down no scope (default: shared)

Exemplos:
  just api migrate up                # shared up + auth up + lattes up + registry up (ordem certa p/ fresh DB)
  just api migrate version           # versão do shared
  just api migrate auth version      # versão do auth (via scope; prefira abaixo)
  just api migrate lattes version    # versão do lattes (via scope; prefira abaixo)
  just api migrate registry version  # versão do registry (via scope; prefira abaixo)

Cada chain tem justfile próprio (prefira para ações por chain):
  just api auth migrate <ação>       (ou `just auth migrate ...` em services/api)
  just api lattes migrate <ação>     (ou `just lattes migrate ...` em services/api)
  just api registry migrate <ação>   (ou `just registry migrate ...` em services/api)
  just api shared migrate <ação>

Para a ajuda completa do CLI: just api migrate -help
EOF
  exit 0
fi

migrate_bin="$(go env GOPATH)/bin/migrate"
if [[ ! -x "$migrate_bin" ]] && command -v migrate >/dev/null 2>&1; then
  migrate_bin="$(command -v migrate)"
fi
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

run_registry() {
  ensure_registry
  run_migrate "$REGISTRY_PATH" "&x-migrations-table=\"registry\".\"schema_migrations\"&x-migrations-table-quoted=1" "$@"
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

# Garante o schema `registry` e a tabela de versão do chain registry antes de
# qualquer comando que toca o banco (o driver do migrate não cria schema).
# CWD esperado: services/api (como nas receitas `just ... migrate ...`).
ensure_registry() {
  go run ./internal/registry/db/ensure
}
ensure_registry() {
  go run ./internal/registry/db/ensure
}

# `migrate create` precisa de tratamento próprio: o CLI cria arquivos no
# -dir informado (sequencial, .sql), sem tocar no banco — por isso não usa
# -path/-database aqui. O scope define a pasta.
if [[ "${1:-}" == "create" ]]; then
  if [[ "$scope" == "auth" ]]; then
    exec "$migrate_bin" create -seq -ext sql -dir "$AUTH_PATH" "${@:2}"
  elif [[ "$scope" == "lattes" ]]; then
    exec "$migrate_bin" create -seq -ext sql -dir "$LATTES_PATH" "${@:2}"
  elif [[ "$scope" == "registry" ]]; then
    exec "$migrate_bin" create -seq -ext sql -dir "$REGISTRY_PATH" "${@:2}"
  else
    exec "$migrate_bin" create -seq -ext sql -dir "$SHARED_PATH" "${@:2}"
  fi
fi

# `migrate up` sem scope aplica os quatro chains na ordem obrigatória:
# shared (move para auth.*, lattes.* e registry.*) e depois
# auth, lattes (inclui lattes.outbox) e
# registry (inclui registry.outbox), no-op idempotente via
# IF NOT EXISTS em bancos do monólito; criam tudo em um banco vazio do
# futuro microsserviço.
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
  "$migrate_bin" \
    -path "$LATTES_PATH" \
    -database "${base_dsn}&x-migrations-table=\"lattes\".\"schema_migrations\"&x-migrations-table-quoted=1" \
    "$@"
  ensure_registry
  exec "$migrate_bin" \
    -path "$REGISTRY_PATH" \
    -database "${base_dsn}&x-migrations-table=\"registry\".\"schema_migrations\"&x-migrations-table-quoted=1" \
    "$@"
fi

if [[ "$scope" == "auth" ]]; then
  run_auth "$@"
elif [[ "$scope" == "lattes" ]]; then
  run_lattes "$@"
elif [[ "$scope" == "registry" ]]; then
  run_registry "$@"
else
  run_shared "$@"
fi
