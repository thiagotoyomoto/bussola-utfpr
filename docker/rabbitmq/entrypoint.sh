#!/bin/sh
set -eu

: "${RABBITMQ_ADMIN_USER:?RABBITMQ_ADMIN_USER não definido}"
: "${RABBITMQ_ADMIN_PASSWORD:?RABBITMQ_ADMIN_PASSWORD não definido}"
: "${CONDUIT_RABBITMQ_PASSWORD:?CONDUIT_RABBITMQ_PASSWORD não definido}"
: "${GRAPH_WRITER_RABBITMQ_PASSWORD:?GRAPH_WRITER_RABBITMQ_PASSWORD não definido}"
: "${LATTES_RABBITMQ_PASSWORD:?LATTES_RABBITMQ_PASSWORD não definido}"

template=/etc/rabbitmq/definitions.template.json
target=/etc/rabbitmq/definitions.json

umask 077
jq \
  --arg admin_user "$RABBITMQ_ADMIN_USER" \
  --arg admin_pass "$RABBITMQ_ADMIN_PASSWORD" \
  --arg conduit_pass "$CONDUIT_RABBITMQ_PASSWORD" \
  --arg graph_writer_pass "$GRAPH_WRITER_RABBITMQ_PASSWORD" \
  --arg lattes_pass "$LATTES_RABBITMQ_PASSWORD" \
  --arg guest_enabled "${RABBITMQ_GUEST_ENABLED:-false}" \
  '
  .users = [
    {name: $admin_user,    password: $admin_pass,        tags: "administrator"},
    {name: "conduit",      password: $conduit_pass,      tags: "management"},
    {name: "graph-writer", password: $graph_writer_pass, tags: "management"},
    {name: "lattes",       password: $lattes_pass,       tags: "management"}
  ]
  | .permissions = [
    {user: $admin_user,    vhost: "/", configure: ".*", write: ".*", read: ".*"},
    {user: "conduit",      vhost: "/", configure: "^$", write: ".*", read: "^$"},
    {user: "graph-writer", vhost: "/", configure: "^$", write: "^$",
     read: "^bussola\\.graph-writer\\..*|^bussola\\.registry\\.lattes\\.knowledge_area$"},
    {user: "lattes",       vhost: "/", configure: "^$", write: "^$",
     read: "^bussola\\.lattes\\..*"}
  ]
  | if $guest_enabled == "true" then
      .users += [{name: "guest", password: "guest", tags: "administrator"}]
      | .permissions += [{user: "guest", vhost: "/", configure: ".*", write: ".*", read: ".*"}]
    else . end
  ' "$template" > "$target"

if [ "$(id -u)" = 0 ]; then
  chown rabbitmq:rabbitmq "$target"
fi

exec docker-entrypoint.sh "$@"
