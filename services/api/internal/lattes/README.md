# Módulo `lattes`

Busca de currículos e de IDs Lattes no CNPq com Playwright, através de uma
fila no RabbitMQ alimentada pelo outbox transacional (Conduit/CDC).

## Como funciona

1. Criar um professor no `registry` grava, na mesma transação, o professor, o
   evento `ProfessorCreated` e um pedido `identity` no `registry.outbox`. O
   Conduit publica a linha no exchange `cdc` com routing key
   `bussola.registry.lattes_identity_request` e o pedido aguarda na fila
   durável `bussola.lattes.search.identity`.
2. Um consumer por processo consome as filas `bussola.lattes.search.identity` e
   `bussola.lattes.search.curriculum` (`prefetch = 1`) e processa **uma
   mensagem por vez**. O scraping usa a **única** instância de Playwright do
   processo, que serializa as chamadas. O corpo da mensagem é o JSON do pedido
   (`IdentityRequest`/`CurriculumRequest`, o mesmo payload gravado no outbox).
3. Ao concluir uma `identity`, o consumer persiste a identidade (upsert
   idempotente) e enfileira automaticamente um `curriculum` no `lattes.outbox`,
   na mesma transação. O Conduit publica no exchange `cdc` com routing key
   `bussola.lattes.lattes_curriculum_request` e o pedido aguarda na fila
   `bussola.lattes.search.curriculum`. Se qualquer escrita falhar, a transação
   desfaz tudo e a mensagem volta para a fila (nack com requeue); o
   reprocessamento é seguro.
4. Ao concluir um currículo, as áreas de `research_areas` são normalizadas e
   gravadas em `lattes.lattes_knowledge_areas`, reaproveitando as que já existem pela
   chave (pai, nome normalizado), e o currículo é vinculado a todos os nós do
   caminho em `lattes.professor_lattes_curriculum_knowledge_areas`. As
   publicações de `publications` são normalizadas em
   `lattes.professor_publication` (replace por professor; sem `title`
   estruturado, o texto da citação vira `title` e `details`). O resultado e os
   eventos de grafo (`KnowledgeAreaUpserted`,
   `ProfessorLattesCurriculumUpserted` e `ProfessorPublicationsUpserted`) são
   gravados na mesma transação. O evento de publicações carrega só as 5
   categorias bibliográficas do grafo (trabalhos completos em anais,
   artigos completos em periódicos, artigos aceitos, capítulos e livros);
   as demais ficam só no banco.
5. Falhas permanentes (payload inválido, identidade não encontrada/ambígua,
   currículo não encontrado, erro de parsing) descartam a mensagem para a DLQ
   (`cdc.dlx` → `bussola.lattes.search.*.dlq`). Falhas transitórias (CNPq
   fora, banco indisponível) tentam de novo com backoff até
   `LATTES_MAX_ATTEMPTS` e depois caem na DLQ. Basta republicar para tentar de
   novo (ou reinserir via `EnqueueIdentity`/`EnqueueCurriculum`, que gravam no
   outbox pelo mesmo caminho).

## Topologia RabbitMQ

Declarada em `docker/rabbitmq/definitions.json` (import no boot; entidades já
existentes são preservadas):

- exchange `cdc` (topic, durable, já usado pelo CDC) e `cdc.dlx`;
- filas: `bussola.lattes.search.identity` e `bussola.lattes.search.curriculum`
  (ambas com `x-dead-letter-exchange: cdc.dlx`), mais as DLQs
  `bussola.lattes.search.identity.dlq` e `bussola.lattes.search.curriculum.dlq`;
- bindings no `cdc`: routing keys `bussola.registry.lattes_identity_request`
  (fila identity) e `bussola.lattes.lattes_curriculum_request` (fila
  curriculum), espelhados no `cdc.dlx` para as DLQs;
- usuário `lattes` (`change-me-lattes`): só consome `bussola.lattes.*`. Em dev
  (`guest`) tudo funciona sem ajuste; em prod, alinhe o password com o `.env`
  e use `LATTES_RABBITMQ_URL` com esse usuário.

## Tabelas

As tabelas do módulo vivem no schema próprio `lattes`
(`lattes.professor_lattes_identity`,
`lattes.professor_lattes_curriculum`, `lattes.lattes_knowledge_areas`,
`lattes.professor_lattes_curriculum_knowledge_areas`, `lattes.outbox`), sem
FKs para fora do schema — todas as FKs internas apontam para `lattes.*`, e
`professor_id` é referência lógica ao agregado de outro módulo (sem FK). Isso
permite extrair o módulo para um microsserviço próprio.

> A antiga fila `lattes.lattes_request` foi removida (migrations `0039` do
> shared e `0007` do lattes). Não há mais polling por `claim` nem `lease`.

- `lattes.professor_lattes_identity`: identidade resolvida, uma por professor
  (`lattes_10_id`, `lattes_16_id`, `lattes_url`).
- `lattes.professor_lattes_curriculum`: currículo completo extraído em `content JSONB`,
  uma linha por professor (upsert).
- `lattes.professor_publication`: publicações normalizadas do currículo
  (`category`, `title`, `details`, `year`, `doi`, `position`), uma lista por
  professor substituída a cada `SaveCurriculum` (migração `0008`). O `details`
  recebe o restante da citação; no fallback do parser antigo, `title` e
  `details` recebem o texto completo da citação.
- `lattes.professor_orientation`: orientações normalizadas do currículo
  (`type` em EN: `MASTER`, `PHD`, `SPECIALIZATION`, `UNDERGRAD`, `RESEARCH`,
  `POSTDOC`, `OTHER`; `status` em EN: `IN_PROGRESS`, `COMPLETED`; `details`
  com o texto integral da citação; `position`), uma lista por professor
  substituída a cada `SaveCurriculum` (migração `0010`). Sem CHECK em
  `type`/`status`; o mapeamento PT-BR -> EN acontece no parse do store.
- `lattes.lattes_knowledge_areas`: catálogo hierárquico normalizado das áreas
  informadas nos currículos (`name`, `name_normalized`, `parent_id`, `level`,
  `path`).
- `lattes.professor_lattes_curriculum_knowledge_areas`: vínculo do currículo com todos
  os nós do caminho de cada área (`professor_lattes_curriculum_id` e
  `lattes_knowledge_area_id`).
- `lattes.outbox`: outbox transacional do módulo (cópia isolada da `0025` do
  shared). A persistência do currículo grava o evento aqui, na mesma transação
  (a identidade é só persistida, sem evento); o
  Conduit (pipeline `lattes-outbox.yaml`) publica no exchange `cdc` com routing
  key `bussola.lattes.<aggregate_type>`. O módulo nunca escreve em
  `public.outbox`.

### Backfill de publicações

Currículos gravados antes da migração `0008` não têm linhas em
`lattes.professor_publication`. `go run ./cmd/api backfill`
reextrai as publicações do JSONB `content` com o mesmo parser do
`SaveCurriculum` (fallback `title` = texto da citação) e substitui as linhas
por professor; a operação é idempotente. Detalhes operacionais no
[README do graph-writer](../graphwriter/README.md).

### Backfill de orientações

Currículos gravados antes da migração `0010` não têm linhas em
`lattes.professor_orientation`. `go run ./cmd/api backfill` reextrai as
orientações do JSONB `content` com o mesmo parser do `SaveCurriculum`
(mapeamento PT-BR -> EN em `type`/`status`) e substitui as linhas por
professor; idempotente. Sem evento de grafo por enquanto.

Dois chains, aplicados **separadamente** da aplicação (`cmd/api` não executa
migrations no boot):

- `internal/shared/db/migrations` (controle `schema_migrations`): chain
  principal; `0029_move_lattes_to_lattes_schema` cria o schema `lattes` e move as
  tabelas de `public` (dados preservados); `0039_drop_lattes_request` remove a
  antiga fila.
- `internal/lattes/db/migrations` (controle `lattes.schema_migrations`, dentro do
  schema do módulo):
  baseline standalone do módulo (`0001` schema + tabelas com
  `CREATE TABLE IF NOT EXISTS lattes.*`, incluindo `lattes.outbox`;
  `0007_drop_lattes_request` remove a antiga fila;
  `0008_create_professor_publication` cria `lattes.professor_publication`). No
  monólito é idempotente (no-op após a 0029/0039); em um futuro microsserviço cria
  tudo do zero.
- O `just api migrate up` aplica os quatro chains na ordem obrigatória
  (shared, auth, lattes, registry).

> `just api migrate` sem argumentos lista as ações; com argumentos, executa o
> CLI `golang-migrate`.

```bash
just api migrate              # lista as ações
just api migrate up           # shared up + auth up + lattes up + registry up (ordem obrigatória)
just api shared migrate up 1  # aplica 1 migration do shared
just api lattes migrate up    # aplica pendências do lattes
just api lattes migrate version  # versão do chain lattes
just api migrate down         # desfaz 1 migration do shared
just api migrate force 3      # limpa estado dirty marcando versão 3 (shared)
```

Para instalar o CLI:

```bash
go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@v4.20.1

"$(go env GOPATH)/bin/migrate" \
  -path internal/shared/db/migrations \
  -database "postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
  up
"$(go env GOPATH)/bin/migrate" \
  -path internal/lattes/db/migrations \
  -database "postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable&x-migrations-table=\"lattes\".\"schema_migrations\"&x-migrations-table-quoted=1" \
  up
```

- Tabelas de controle: `schema_migrations` (shared, no `public`) e
  `lattes.schema_migrations` (lattes, dentro do schema do módulo — não compartilhada).
- Antes de qualquer comando do chain lattes (exceto `create`), o bootstrap
  `go run ./db/ensure` garante o schema e a tabela de versão.
- Para uma migration nova do módulo, adicione `NNNN_nome.up.sql` e
  `NNNN_nome.down.sql` em `internal/lattes/db/migrations/` (ou use
  `just api lattes migrate create <nome>` dentro do módulo); para tabelas fora
  do módulo, em `internal/shared/db/migrations/`.
- Se uma migration falhar, a versão fica *dirty*; corrija e use
  `migrate [shared|auth|lattes|registry] force <versão>` se necessário.

## Payloads

O corpo da mensagem é o JSON do pedido (o mesmo `payload` da linha do outbox).

`identity` (outbox `registry.outbox`, routing key `bussola.registry.lattes_identity_request`):

```json
{
  "professor_id": "018f4d2e-1c3a-7b2d-8e9f-0123456789ab",
  "full_name": "Rita Cristina Galarraga Berardi",
  "institution": "Universidade Tecnológica Federal do Paraná"
}
```

`curriculum` (outbox `lattes.outbox`, routing key `bussola.lattes.lattes_curriculum_request`):

```json
{
  "professor_id": "018f4d2e-1c3a-7b2d-8e9f-0123456789ab",
  "full_name": "Rita Cristina Galarraga Berardi",
  "lattes_id_10": "K1234567A8",
  "lattes_id_16": "2860342167270413",
  "lattes_url": "http://lattes.cnpq.br/2860342167270413"
}
```

Em `curriculum`, é obrigatório informar pelo menos um dos IDs ou a
`lattes_url`. Com apenas o ID de 16 dígitos (ou a URL canônica), o scraper
resolve o ID de 10 pelo redirect do perfil público.

## Enfileirar

```go
outboxID, err := lattesModule.EnqueueIdentity(ctx, domain.IdentityRequest{
    ProfessorID: professorID,
    FullName:    "Rita Cristina Galarraga Berardi",
    Institution: "Universidade Tecnológica Federal do Paraná",
})
```

```go
outboxID, err := lattesModule.EnqueueCurriculum(ctx, domain.CurriculumRequest{
    ProfessorID: professorID,
    LattesID10:  "K1234567A8",
})
```

`Enqueue*` grava no outbox pelo mesmo caminho do fluxo automático
(identidade no `registry.outbox`, currículo no `lattes.outbox`); o Conduit
publica no `cdc` em seguida. Manual via SQL, se o RabbitMQ estiver fora:

```sql
INSERT INTO registry.outbox (id, aggregate_type, aggregate_id, type, payload)
VALUES (gen_random_uuid(), 'lattes_identity_request', '<professor_id>',
        'LattesIdentityRequested',
        '{"professor_id":"<professor_id>","full_name":"<nome>","institution":"<ies>"}');
```

## Scraping

- Busca de identidade: formulário do `buscatextual` (nome + filtro de
  instituição), links `javascript:abreDetalhe('ID10')`, detalhe do currículo
  (`preview.do` + popup `abreCV()`) e extração do `h2.nome` e do ID de 16
  dígitos.
- Currículo: `preview.do?id={ID10}` + `abreCV()`; o HTML é convertido no JSON
  estruturado do `tcc-ideas/scripts/extract_lattes.py` (identification, education,
  research_lines, research_areas, projects, publications) mais `orientations`
  (versão raw: `status`, `category`, `text` da seção `Orientacoes`; sem
  normalização — a separação em tabela própria é uma task futura).
- Imagens, fontes e mídia são bloqueadas para acelerar as páginas.
- O parser foi testado contra fixtures reais do Lattes em
  `scraper/testdata/`.

## Uma única instância de Playwright

`scraper.Browser` é a dona exclusiva do `Playwright` e do `Browser` no
processo. Toda chamada passa por `Do`, que serializa o acesso com um mutex,
então nunca há dois browsers nem duas buscas simultâneas no CNPq. O driver e o
Chromium sobem de forma preguiçosa, na primeira requisição. Como o consumer usa
`prefetch = 1` e processa uma mensagem por vez, nunca há contenção além do
mutex do browser.

Instale o driver uma vez:

```bash
just api playwright-install
```

O script baixa o pacote `playwright-core` do npm e monta o diretório esperado
pelo `playwright-go` (`~/.cache/ms-playwright-go/1.60.0`). O Chromium não é
baixado por padrão: o caminho vem de `LATTES_CHROMIUM_PATH` ou de
`BUSSOLA_LATTES_CHROMIUM_PATH` (definido no `devenv.nix`). Para tentar baixar o
Chromium empacotado, use `PLAYWRIGHT_INSTALL_BROWSER=1 just api playwright-install`.

## Configuração

| Variável | Default |
|---|---|
| `LATTES_ENABLED` | `true` |
| `LATTES_RABBITMQ_URL` | `amqp://guest:guest@localhost:5672/` |
| `LATTES_IDENTITY_QUEUE` | `bussola.lattes.search.identity` |
| `LATTES_CURRICULUM_QUEUE` | `bussola.lattes.search.curriculum` |
| `LATTES_PREFETCH` | `1` |
| `LATTES_MAX_ATTEMPTS` | `10` |
| `LATTES_HEADLESS` | `true` |
| `LATTES_CHROMIUM_PATH` | `BUSSOLA_LATTES_CHROMIUM_PATH` |
| `LATTES_PAGE_TIMEOUT` | `60s` |
| `LATTES_PAGE_SETTLE` | `4s` |
| `LATTES_SEARCH_PAGE_URL` | `https://buscatextual.cnpq.br/buscatextual/busca.do?metodo=apresentar` |
| `LATTES_PREVIEW_URL_TEMPLATE` | `http://buscatextual.cnpq.br/buscatextual/preview.do?metodo=apresentar&id={lattesId}` |
| `LATTES_PROFILE_URL_TEMPLATE` | `http://lattes.cnpq.br/{lattesId}` |
| `LATTES_MAX_HITS` | `30` |
| `LATTES_INCLUDE_MASTERS` | `true` |

## Testes

`go test ./...` executa os testes unitários. Os testes de persistência do
`store` precisam de um Postgres com as migrations aplicadas e só rodam quando
`TEST_DB_DSN` está definido:

```bash
TEST_DB_DSN='postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable' \
  go test ./internal/lattes/store -run TestPostgres
```

As tabelas do módulo Lattes no banco informado são limpas (`TRUNCATE`) pelos
testes.

## Limitações atuais

- Falhas permanentes caem na DLQ sem retry automático; basta republicar.
- O parser é uma porta do script Python e depende do template atual do Lattes.
  Seções ausentes viram listas vazias; só HTML vazio falha.
