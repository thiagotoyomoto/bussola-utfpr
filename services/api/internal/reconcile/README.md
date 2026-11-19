# reconcile — lado "esperado" da reconciliação (dono do banco)

Endpoints internos (Bearer admin, via `RequireRole("admin")`):

- `GET /internal/reconcile/snapshot?aggregate=<tipo>` → 200
  `{"aggregate": ..., "events": [...]}` com os eventos de snapshot do
  agregado (mesmo formato do BackfillStore: id, aggregate_type,
  aggregate_id, event_type, payload inline, occurred_at).
- `POST /internal/reconcile/repair`
  `{"aggregate": ..., "key": "<uuid>", "event_type": ...}` → 201 com o
  evento reemitido na outbox do módulo dono (`registry.outbox` para agregados do
  `registry`, `lattes.outbox` para os do `lattes`; novo id, `occurred_at`
  novo, dados preservados do Postgres). 400 para agregado/chave/evento
  inválidos (inclusive `event_type` que não pertence ao agregado), 404 para
  chave ausente ou inativa. O consumidor AMQP aplica a partir daí.

Agregados (na ordem de dependência do grafo): `organization`,
`organizational_unit`, `academic_term`, `professor`,
`professor_availability`, `tcc_theme`, `professor_lattes_identity`,
`professor_lattes_curriculum`. No Lattes, `key` é o `professor_id`
(mesma convenção do diff).

O SQL espelha o backfill (`backfill_postgres.go` do graph-writer) e precisa
evoluir junto com ele. O reparo alimenta o consumidor AMQP via outbox do
módulo dono do agregado.
