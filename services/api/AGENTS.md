# Bússola API

Este serviço tem como objetivo disponibilizar uma API REST para ser consumida pelo serviço `web`.

## Módulo `ids` (geração de IDs)

IDs de 64 bits (`BIGINT`), ordenáveis por tempo (TSID, epoch 2020-01-01,
node de 8 bits). Unicidade entre instâncias via claim de slot (`0–255`)
na tabela `ids.node_instance_claim`.

- Consumir somente `br.edu.utfpr.bussola_api.ids.api.IdGenerator`.
  Nunca importar `ids.infrastructure`/`ids.adapters` (o `ModulithStructureTest`
  barra). Cada módulo consumidor declara sua dependência de `ids` no próprio
  plano; o `ids` não conhece consumidores.
- `long nextId()`: thread-safe, não-bloqueante. Lança
  `NodeSlotNotClaimedException` (antes do claim) ou `NodeSlotLostException`
  (slot perdido/lease vencido, em recuperação). Quem chama deve tratar
  `NodeSlotLostException` como indisponibilidade temporária (retry/backoff),
  nunca assumir que o ID foi gerado.
- Nunca chamar `nextId()` em `@PostConstruct` de outro bean: o claim roda em
  `SmartInitializingSingleton`, depois de todos os singletons e antes do web
  server. Em runtime o claim já ocorreu.
- `bussola.ids.claim-enabled=false` só em teste local (node fixo `0`).
  Defaults: `heartbeat-interval=30s`, `stale-after=5m`, lease local = 2×
  heartbeat. Invariantes: `lease << staleAfter`; node perdido nunca é
  reusado (a recuperação reivindica outro slot com factory nova).
- Health `ids`: `UP` com o slot quando `ACTIVE`; `OUT_OF_SERVICE` em
  `PAUSED`/`LOST`/`RECLAIMING`. O grupo `readiness` inclui `ids`
  (pode responder 503 durante recuperação); `liveness` não inclui
  (blip transitório não reinicia a instância).

## Ver mais


