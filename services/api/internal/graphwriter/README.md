# graph-writer — operação

Consumidor do outbox via RabbitMQ que aplica os eventos de domínio no grafo
`urn:bussola:search` do Fuseki. Este README é o runbook operacional do
consumidor: consumo AMQP, DLQ, reconciliação, retenção, rotação de senha e lag.

O consumidor roda dentro do binário único da API (`cmd/api serve`); `backfill`
e `reconcile` são subcomandos do mesmo binário. O código fica no mesmo módulo
da API:

```text
services/api/cmd/api/               # binário único (serve|backfill|reconcile)
services/api/internal/graphwriter/  # consumidor AMQP, tradutor e reconciliador
services/api/internal/graph_events/  # envelope v1 dos eventos (contrato)
```

## Arquitetura em uma frase

A API grava a linha de domínio e o evento na **mesma transação** do Postgres (tabela `outbox`);
o CDC (Conduit) publica no exchange `cdc` do RabbitMQ e o `graph-writer`
consome as filas por agregado, dando ack só após aplicar SPARQL Update idempotente no Fuseki.
O reconciliador só reemite eventos — ele nunca escreve direto no Fuseki.

```text
Postgres (domínio + outbox) ──CDC──▶ RabbitMQ (cdc/bussola.*) ──AMQP/ack──▶ graph-writer ──SPARQL Update──▶ Fuseki
                                                                              │
                                                                              └─ tradutor (translator.go)
```

## Configuração

| Variável | Default | Uso |
|---|---|---|
| `DATABASE_URL` | montada de `DATABASE_DEFAULT_*` | conexão com o Postgres (backfill, reconcile e scheduler; o consumo contínuo usa o RabbitMQ) |
| `RABBITMQ_URL` | `amqp://guest:guest@localhost:5672/` | conexão AMQP (compose usa o usuário `graph-writer`, só leitura nas filas `bussola.*`) |
| `GRAPH_WRITER_QUEUES` | `bussola.graph-writer.registry.organization,bussola.graph-writer.registry.organizational_unit,bussola.graph-writer.registry.organizational_unit_type,bussola.graph-writer.registry.academic_term,bussola.graph-writer.registry.professor,bussola.graph-writer.registry.professor_availability,bussola.graph-writer.registry.tcc_theme,bussola.graph-writer.registry.course,bussola.graph-writer.lattes.professor_lattes_curriculum,bussola.graph-writer.lattes.professor_publication` | filas consumidas (uma por módulo/agregado; a fila é `bussola.graph-writer.<módulo>.<agregado>` com binding na routing key `bussola.<módulo>.<agregado>`) |
| `GRAPH_WRITER_PREFETCH` | `1` | mensagens não confirmadas por vez; 1 preserva a ordem estrita (global e por agregado) |
| `GRAPH_WRITER_MAX_ATTEMPTS` | `10` | falhas transitórias consecutivas toleradas antes de descartar para a DLQ |
| `FUSEKI_UPDATE_URL` | `http://localhost:3030/bussola/update` | endpoint de escrita; a URL de `/query` é derivada |
| `FUSEKI_USERNAME` | `service` | Basic Auth do Fuseki |
| `FUSEKI_SERVICE_PASSWORD` | — | obrigatória quando o usuário está definido |
| `FUSEKI_UPDATE_TIMEOUT` | `10s` | timeout de escrita/consulta |
| `SEARCH_GRAPH` | `urn:bussola:search` | grafo alvo do consumidor e default da reconciliação |

A observabilidade do consumidor (`/healthz`, `/metrics`) é servida pelo
próprio HTTP da API, sob `/internal/graph-writer` (ver Operação normal).

O lag fim a fim percebido pelo `GET /search/v1` é, na prática, o tempo de
propagação Postgres → CDC → fila + tempo de aplicação no Fuseki (milissegundos
em operação normal, sem polling). O prefetch 1 serializa o consumo: throughput
menor em troca de ordem garantida.

## Operação normal

O consumidor sobe junto com a API (`api serve`, o default sem argumentos):

```bash
# local (a partir de services/api)
go run ./cmd/api serve
# ou
go run ./cmd/api
```

Em produção o mesmo vale para a imagem `api`: o processo serve o HTTP e
consome as filas no mesmo binário (não há serviço separado).

Endpoints (na porta da API, default `8080`):

```bash
curl -s localhost:8080/internal/graph-writer/healthz | jq
curl -s localhost:8080/internal/graph-writer/metrics
```

`/internal/graph-writer/healthz` devolve `status`, `broker`
(`connected`/`disconnected`), contadores e `last_applied_at`; responde 503
com o broker fora. `/internal/graph-writer/metrics` expõe, entre outras:

- `graph_writer_events_delivered_total` (+ `redelivered_total`) — entregas
  recebidas do broker;
- `graph_writer_events_applied_total` — eventos aplicados no Fuseki com ack;
- `graph_writer_events_failed_total` (+ `rejected_total`) — descartes para
  a DLQ (falha determinística ou disjuntor de transitórias);
- `graph_writer_events_requeued_total` — devoluções com requeue;
- `graph_writer_broker_errors_total`, `graph_writer_broker_connected`;
- `graph_writer_last_applied_timestamp_seconds`.

Alertas sugeridos: `graph_writer_broker_connected == 0`; crescimento de
`rejected_total` (veneno chegando na DLQ); `last_applied` parado com filas
crescendo no RabbitMQ (consumidor lento ou Fuseki fora).

## Backfill inicial

O backfill hidrata um grafo a partir das tabelas ativas do Postgres. Ele não
grava no `outbox` e não propaga remoções lógicas; depois do cutover,
quem cuida disso é o consumidor + reconciliação.

Antes de aplicar o grafo, o backfill também percorre
`lattes.professor_lattes_curriculum.content`, reextrai as publicações com o
mesmo parser do `SaveCurriculum` e normaliza `lattes.professor_publication`
(replace por professor). Currículos antigos sem `title` estruturado usam o
fallback `title` = texto da citação e `details` = texto da citação. Em seguida
o agregado `professor_publication` é republicado como um
`ProfessorPublicationsUpserted` por professor, com a lista completa (inclusive
vazia) **das 5 categorias bibliográficas do grafo**, para o tradutor
materializar os nós `urn:bussola:publication:<uuid>`
tipados como `bibo:Document` e ligados por `brcris:hasPublication`. Rodar o
comando de novo é idempotente: o replace mantém a contagem de linhas e o
tradutor aplica `DELETE WHERE` + INSERT por professor.

```bash
cd services/api

# 1. grafo temporário (default)
go run ./cmd/api backfill

# 2. valide o grafo temporário com a fixture e o teste de integração
TEST_FUSEKI_URL='http://localhost:3030/bussola' \
FUSEKI_SERVICE_PASSWORD="$FUSEKI_SERVICE_PASSWORD" \
  go test ./internal/search/graph -run TestFusekiIntegration -count=1

# 3. só depois do aceite, hidrate o grafo de produção
go run ./cmd/api backfill --backfill-graph urn:bussola:search
```

O comando compara contagens por tipo (`--backfill-verify=true`, default) e
falha se o grafo divergir do Postgres. `--backfill-verify=false` existe apenas
para o caso de `/query` indisponível com `/update` respondendo. A verificação
inclui `professor_publication`: `lattes.professor_publication` filtrado às 5
categorias do grafo (Postgres) ×
nós `bibo:Document` ligados por `brcris:hasPublication` (grafo).

Para conferir as publicações materializadas no grafo alvo:

```sparql
PREFIX bibo:   <http://purl.org/ontology/bibo/>
PREFIX brcris: <https://brcris.ibict.br/ontology/>

SELECT (COUNT(DISTINCT ?pub) AS ?count) WHERE {
  GRAPH <urn:bussola:test-search> {
    ?professor brcris:hasPublication ?pub .
    ?pub a bibo:Document .
  }
}
```

Ao terminar a validação, apague o grafo temporário para não deixar dados de
teste no dataset:

```bash
curl -u "service:$FUSEKI_SERVICE_PASSWORD" -X DELETE \
  'http://localhost:3030/bussola/data?graph=urn:bussola:test-search'
```

## Reconciliação em 2 níveis

O reconciliador detecta divergências silenciosas (evento perdido, update não
aplicado, soft-delete não propagado) e, por padrão, **reemite** eventos de
reparo no `outbox`. Ele nunca escreve no Fuseki fora do tradutor e nunca
apaga órfãos automaticamente.

| Nível | O que compara | Ação |
|---|---|---|
| (a) IDs | entidades ativas do Postgres × `SELECT DISTINCT ?s` por tipo no grafo | ausentes no grafo: reemite `*Created`/`*Upserted`; só no grafo: reporta órfão |
| (b) versão | `updated_at` do Postgres × `dcterms:modified` no grafo (para IDs em comum) | grafo anterior ao Postgres: reemite `*Updated`/`*Upserted` |

Detalhes do contrato:

- Agregados verificados: `organization`, `organizational_unit`,
  `academic_term`, `professor`, `professor_availability`, `tcc_theme`
  e `professor_lattes_curriculum`.
- O currículo Lattes é chaveado por `professor_id`, porque o
  grafo não cria nó próprio de currículo: o currículo materializa
  `bussola:hasKnowledgeArea` no nó do professor.
- Currículo sem áreas não tem marcador no grafo. Se o professor ainda tiver
  `hasKnowledgeArea`, o reconciliador trata como desatualizado e reemite o
  upsert para limpar as triplas remanescentes.
- `dcterms:modified` é compartilhado por mais de um agregado no nó do professor
  (professor e currículo). A comparação só marca desatualizado
  quando o grafo está **anterior** ao `updated_at`; um `modified` mais novo
  (escrito por outro agregado) não gera falso positivo.
- O currículo do Lattes usa `Upserted` nos dois casos; disponibilidade usa
  `ProfessorAvailabilityUpdated`.

### Uso manual

```bash
cd services/api

# Relatório + reparo não destrutivo (default)
go run ./cmd/api reconcile

# Somente leitura (não grava no outbox)
go run ./cmd/api reconcile --reconcile-repair=false

# Validar no grafo temporário antes do cutover
go run ./cmd/api reconcile \
  --reconcile-graph urn:bussola:test-search

# Emitir também as métricas Prometheus em stdout
go run ./cmd/api reconcile --reconcile-metrics

# Agendamento embutido (alternativa ao cron)
go run ./cmd/api reconcile --reconcile-interval 24h
```

Saída de log esperada por tipo:

```text
graph-writer: reconcile professor: postgres=120 grafo=119 faltantes=1 orfaos=0 desatualizados=0 lag=3h12m4s reparados=1
graph-writer: reconcile faltantes: 018f4f2a-...
graph-writer: reconcile grafo=urn:bussola:search concluido em 2026-11-09T12:00:00Z: agregados_divergentes=1 reparados=1
```

Depois de reparar, o evento entra no `outbox` e o consumidor AMQP o aplica
em segundos. Rode a reconciliação de novo após alguns segundos para confirmar
que o diff zerou. Com `--reconcile-metrics`, o relatório também
sai no formato Prometheus (`graph_writer_reconcile_*`), adequado ao textfile
collector do `node_exporter`.

### Agendamento (cron 1x/dia)

Exemplo de crontab do host, às 03:15, com o compose já de pé:

```cron
15 3 * * * cd /caminho/do/repo && docker compose run --rm api reconcile >> /var/log/bussola-reconcile.log 2>&1
```

Use `docker compose run --rm` (não `exec`) para criar um processo efêmero com
as mesmas variáveis do serviço. O comando sai com sucesso mesmo quando há
divergências — monitore as linhas `faltantes=`, `orfaos=` e
`desatualizados=` no log (ou as métricas `--reconcile-metrics`).

### Órfãos (nunca automático)

Órfão é um sujeito presente no grafo sem entidade ativa no Postgres. O
reconciliador **apenas reporta**; apagar triplas é destrutivo e exige decisão
humana. Procedimento seguro:

1. Confirme no Postgres que a entidade foi realmente removida (soft-delete) e
   que o evento `Deleted` correspondente passou pelo outbox (busque o
   `aggregate_id` na tabela `outbox` ou no log do consumidor).
2. Se o evento existe, reprocesse-o a partir da DLQ (ver DLQ abaixo) — o
   tradutor remove as triplas.
3. Se não existe, reemita um `Deleted` pela API/reconciliação (ou use o backfill
   para o tipo sem `Deleted`, como currículo) e valide no grafo
   temporário.
4. Só em último caso remova as triplas manualmente no Fuseki, com o grafo e os
   IRIs anotados no chamado.

## Retenção e purga do `outbox`

O outbox é append-only e o Conduit nunca apaga o que já publicou:
a tabela cresce com o volume de escritas. A purga é operacional e deve ser
feita em lotes, fora do horário de pico. Só purgue o que já foi aplicado no
grafo (confira o reconcile antes) — linhas purgadas não têm replay pelo CDC.

```sql
-- Quanto há (mais antigo ainda não aplicado, se houver)
SELECT count(*), min(created_at), max(created_at)
  FROM outbox;

-- Purga de eventos com mais de 30 dias, em lotes de 10 mil
DELETE FROM outbox
 WHERE id IN (
   SELECT id
     FROM outbox
    WHERE created_at < now() - interval '30 days'
    LIMIT 10000
 );
```

Repita até `DELETE 0` e rode `VACUUM (ANALYZE) outbox;`.

Regras:

- Nunca purgue o que ainda não foi aplicado: rode `reconcile
  --reconcile-repair=false` antes e confirme diff zerado.
- Retenção sugerida de 30 a 90 dias (janela de replay/auditoria).
- DLQs (`bussola.*.dlq`) têm retenção própria: revise antes de purgar;
  sugestão de 90 dias após a última investigação.

## Reprocessamento da DLQ

Falhas determinísticas (envelope inválido, tradução) e o disjuntor de
transitórias descartam a mensagem sem requeue: o broker a roteia pela
`x-dead-letter-exchange` para a DLQ do contexto
(`bussola.*.dlq`), preservando routing key, headers
(`x-death` conta as tentativas) e corpo originais.

Inspecione a DLQ pelo management UI (`http://localhost:15672`) ou:

```bash
rabbitmqadmin get queue=bussola.graph-writer.registry.professor.dlq ackmode=ack_requeue_false count=10
```

- Causa transitória real (Fuseki fora, timeout, senha errada): republicar o
  corpo na exchange `cdc` com a mesma routing key recoloca o evento no fluxo
  (Get com requeue ou shovel da DLQ para `cdc` resolve).
- Payload inválido ou bug de tradutor: corrija o dado no Postgres (a API
  emite um evento novo na próxima escrita) ou o código, e só então
  republicue/descarte a mensagem da DLQ. Não edite o payload à mão.
- Disjuntor (`descartando para DLQ` no log com `N vezes consecutivas`): indica
  veneno que falhava pelo caminho transitório — investigue o Fuseki antes de
  republicar em massa.

Após o reprocessamento, acompanhe `/internal/graph-writer/metrics`
(`rejected_total` parado, `applied_total` avançando) e rode `reconcile` para
confirmar que o diff zerou.

## Rotação de senha do Fuseki

A senha do usuário `service` é compartilhada entre Fuseki, `graph-writer` e
API (`FUSEKI_SERVICE_PASSWORD`). O `docker/fuseki/entrypoint.sh` gera o
`shiro.ini` em `/tmp` a cada start; a senha não fica no volume de dados.

Procedimento:

1. Atualize `FUSEKI_SERVICE_PASSWORD` no `.env` (ou no cofre/secret do
   ambiente).
2. Recrie o Fuseki para regenerar o `shiro.ini`:
   `docker compose up -d --force-recreate fuseki`.
3. Recrie os consumidores para pegar a nova variável:
   `docker compose up -d --force-recreate api`.
4. Valide: `curl -u service:"$NOVA_SENHA" .../bussola/query` e
   `curl -s localhost:8080/internal/graph-writer/healthz`.
5. Confirme no `/internal/graph-writer/metrics` que `graph_writer_broker_errors_total` parou de
   crescer e que `applied_total` voltou a avançar.

Durante a janela entre os passos 2 e 3, as escritas no grafo falham e voltam
para a fila com requeue — nenhum evento é perdido, mas o lag aumenta. Faça
a rotação em janela curta e monitore `requeued_total`.

## Validação fim a fim (round-trip)

Pré-requisitos: Postgres e Fuseki de pé, migrações aplicadas, API rodando
(com o consumidor embutido), e `SEARCH_GRAPH=urn:bussola:search`.

1. Crie professor + disponibilidade + tema via API e complete o currículo pelo
   worker Lattes (ou use o backfill para hidratar).
2. Confira as triplas no grafo:

```sparql
PREFIX bussola: <https://bussola.utfpr.edu.br/ontology/>
PREFIX vivo:    <http://vivoweb.org/ontology/core#>
PREFIX foaf:    <http://xmlns.com/foaf/0.1/>
PREFIX dcterms: <http://purl.org/dc/terms/>
PREFIX bibo:    <http://purl.org/ontology/bibo/>
PREFIX brcris:  <https://brcris.ibict.br/ontology/>
PREFIX rdfs:    <http://www.w3.org/2000/01/rdf-schema#>

SELECT * WHERE {
  GRAPH <urn:bussola:search> {
    ?p a vivo:FacultyMember ;
       foaf:name ?name ;
       bussola:normalizedName ?normalized ;
       bussola:facultyMemberIn ?unit ;
       dcterms:modified ?modified .
    OPTIONAL { ?p bussola:hasKnowledgeArea ?area }
    OPTIONAL { ?p bussola:lattesURL ?lattes }
    OPTIONAL { ?p vivo:relatedBy ?availability .
               ?availability a bussola:AdvisingAvailability ;
                             bussola:forAcademicTerm ?term ;
                             bussola:isAvailable ?available ;
                             bussola:maxStudents ?max }
    OPTIONAL { ?p dcterms:subject ?theme .
               ?theme a bussola:TccTheme ; bussola:isActive ?active }
    OPTIONAL { ?p brcris:hasPublication ?publication .
               ?publication a bibo:Document ; rdfs:label ?publicationLabel }
  }
} LIMIT 10
```

As publicações vêm do agregado `professor_publication`: cada item vira um nó
`urn:bussola:publication:<uuid>` (`bibo:Document`, com subclasse BIBO quando a
categoria é mapeada), ligado ao professor por `brcris:hasPublication` e com
`rdfs:label` = título, `skos:definition` = detalhes, `bussola:category`,
`bussola:year` e `bibo:doi` quando presentes.

3. Valide `GET /search/v1` com os filtros:

```bash
curl --get 'http://localhost:8080/search/v1' \
  --data-urlencode 'name=<nome>' \
  --data-urlencode 'available=true' \
  --data-urlencode 'organization=<uuid-da-unidade>' \
  --data-urlencode 'knowledge_area=<uuid-da-area>'
```

4. Faça update (renomear, trocar `available`/`max_students`) e confirme que o
   grafo muda em segundos (propagação CDC + aplicação).
5. Faça soft-delete e confirme que o professor some de `available=true` e
   continua retornando em `available=false` pelo `FILTER NOT EXISTS` de
   `internal/search/graph/query.go`.
6. Antes do cutover, rode o teste de integração do contrato de busca:

```bash
cd services/api
TEST_FUSEKI_URL='http://localhost:3030/bussola' \
FUSEKI_SERVICE_PASSWORD="$FUSEKI_SERVICE_PASSWORD" \
  go test ./internal/search/graph -run TestFusekiIntegration -count=1
```

## Troubleshooting rápido

| Sintoma | Verificação |
|---|---|
| `/search/v1` vazio ou desatualizado | `/internal/graph-writer/healthz`: `broker`, `last_applied_at`; profundidade das filas no RabbitMQ; depois `reconcile --reconcile-repair=false` |
| `rejected_total` crescendo | DLQ do agregado (`bussola.*.dlq`); credenciais do Fuseki; payload inválido |
| consumo parado com filas crescendo | `broker_connected` no `/internal/graph-writer/metrics`; conectividade com o RabbitMQ; credenciais do usuário `graph-writer` |
| `broker_errors_total` subindo | `RABBITMQ_URL`, disponibilidade do RabbitMQ, permissões do usuário `graph-writer` |
| Reconciliação acusa muitos órfãos | soft-deletes não propagados ou backfill de outro ambiente; **não apague automaticamente** |
| Reconciliação acusa muitos desatualizados | consumidor parado/atrasado; verifique `broker_connected` e a profundidade das filas |
| Senha do Fuseki rejeitada | `FUSEKI_SERVICE_PASSWORD` divergente entre os containers; recrie Fuseki + consumidores |
