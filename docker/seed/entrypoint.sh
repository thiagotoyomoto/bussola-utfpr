#!/bin/sh
# Entrypoint da imagem de seed (docker/seed/Dockerfile).
#
# Roda a coleção `Bussola Seed` com o Bruno CLI, na ordem do `seq` dos
# requests.
#
#   BRUNO_ENV  environment da coleção (DEV | PRD; padrão DEV)
#   BASE_URL   sobrescreve o `baseUrl` do environment (ex.: http://api:8080/api)
#
# Argumentos extras são repassados ao `bru run` (ex.: --bail, --reporter-json).
set -eu

if [ -n "${BASE_URL:-}" ]; then
	set -- --env-var "baseUrl=${BASE_URL}" "$@"
fi

exec node /opt/bruno/node_modules/@usebruno/cli/bin/bru.js run . --env "${BRUNO_ENV:-DEV}" "$@"
