# Módulo `lattes`

Busca de currículos e de IDs Lattes no CNPq com Playwright, através de uma
fila no Postgres.

## Como funciona

1. Outro módulo enfileira uma requisição (`identity` ou `curriculum`) chamando
   `EnqueueIdentity`/`EnqueueCurriculum`. A linha nasce em `lattes.lattes_request` com
   status `pending`.
2. Um worker por processo dispara um claim a cada `LATTES_POLL_INTERVAL`,
   **sem esperar** a conclusão do processamento anterior. O processamento roda
   em uma goroutine própria; o claim usa `FOR UPDATE SKIP LOCKED` e grava
   `status = 'processing'` + `lease_until`.
3. O scraping usa a **única** instância de Playwright do processo, que
   serializa as chamadas. Se o worker cair no meio, o lease expira e outra
   instância pode retomar a requisição.
4. Ao concluir uma `identity`, o worker grava a identidade, conclui a
   requisição e enfileira automaticamente um `curriculum` com os IDs e a URL
   resolvidos, tudo na mesma transação. Se o enfileiramento falhar, a
   identidade não é concluída.
5. O resultado e a mudança para `done` são gravados na mesma transação. Ao
   concluir um currículo, as áreas de `research_areas` são normalizadas e
   gravadas em `lattes.lattes_knowledge_areas`, reaproveitando as que já existem pela
   chave (pai, nome normalizado), e o currículo é vinculado a todos os nós do
   caminho em `lattes.professor_lattes_curriculum_knowledge_areas`. Falhas viram
   `failed` e o erro é anexado ao `payload` (`error`, `failed_at`).

Status: `pending` → `processing` → `done` | `failed`.

## Tabelas

As tabelas do módulo vivem no schema próprio `lattes`
(`lattes.lattes_request`, `lattes.professor_lattes_identity`,
`lattes.professor_lattes_curriculum`, `lattes.lattes_knowledge_areas`,
`lattes.professor_lattes_curriculum_knowledge_areas`, `lattes.outbox`), sem
FKs para fora do schema — todas as FKs internas apontam para `lattes.*`, e
`professor_id` é referência lógica ao agregado de outro módulo (sem FK). Isso
permite extrair o módulo para um microsserviço próprio.

- `lattes.lattes_request`: fila (`id`, `type`, `payload`, `status`, `lease_until`
  nulo enquanto pendente, `created_at`, `updated_at`).
- `lattes.professor_lattes_identity`: identidade resolvida, uma por professor
  (`lattes_10_id`, `lattes_16_id`, `lattes_url`).
- `lattes.professor_lattes_curriculum`: currículo completo extraído em `content JSONB`,
  uma linha por professor (upsert).
- `lattes.lattes_knowledge_areas`: catálogo hierárquico normalizado das áreas
  informadas nos currículos (`name`, `name_normalized`, `parent_id`, `level`,
  `path`).
- `lattes.professor_lattes_curriculum_knowledge_areas`: vínculo do currículo com todos
  os nós do caminho de cada área (`professor_lattes_curriculum_id` e
  `lattes_knowledge_area_id`).
- `lattes.outbox`: outbox transacional do módulo (cópia isolada da `0025` do
  shared). A conclusão do currículo grava o evento aqui, na mesma transação
  (a identidade é só persistida, sem evento); o
  Conduit (pipeline `lattes-outbox.yaml`) publica no exchange `cdc` com routing
  key `bussola.lattes.<aggregate_type>`. O módulo nunca escreve em
  `public.outbox`.

Dois chains, aplicados **separadamente** da aplicação (`cmd/api` não executa
migrations no boot):

- `internal/shared/db/migrations` (controle `schema_migrations`): chain
  principal; `0029_move_lattes_to_lattes_schema` cria o schema `lattes` e move as
  tabelas de `public` (dados preservados).
- `internal/lattes/db/migrations` (controle `lattes.schema_migrations`, dentro do
  schema do módulo):
  baseline standalone do módulo (`0001` schema + `0002..0006` tabelas com
  `CREATE TABLE IF NOT EXISTS lattes.*`, incluindo `lattes.outbox`). No
  monólito é idempotente (no-op após a 0029); em um futuro microsserviço cria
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

`identity`:

```json
{
  "professor_id": "018f4d2e-1c3a-7b2d-8e9f-0123456789ab",
  "full_name": "Rita Cristina Galarraga Berardi",
  "institution": "Universidade Tecnológica Federal do Paraná"
}
```

`curriculum`:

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
requestID, err := lattesModule.EnqueueIdentity(ctx, domain.IdentityRequest{
    ProfessorID: professorID,
    FullName:    "Rita Cristina Galarraga Berardi",
    Institution: "Universidade Tecnológica Federal do Paraná",
})
```

```go
requestID, err := lattesModule.EnqueueCurriculum(ctx, domain.CurriculumRequest{
    ProfessorID: professorID,
    LattesID10:  "K1234567A8",
})
```

## Scraping

- Busca de identidade: formulário do `buscatextual` (nome + filtro de
  instituição), links `javascript:abreDetalhe('ID10')`, detalhe do currículo
  (`preview.do` + popup `abreCV()`) e extração do `h2.nome` e do ID de 16
  dígitos.
- Currículo: `preview.do?id={ID10}` + `abreCV()`; o HTML é convertido no JSON
  estruturado do `tcc-ideas/scripts/extract_lattes.py` (identification, education,
  research_lines, research_areas, projects, publications).
- Imagens, fontes e mídia são bloqueadas para acelerar as páginas.
- O parser foi testado contra fixtures reais do Lattes em
  `scraper/testdata/`.

## Uma única instância de Playwright

`scraper.Browser` é a dona exclusiva do `Playwright` e do `Browser` no
processo. Toda chamada passa por `Do`, que serializa o acesso com um mutex,
então nunca há dois browsers nem duas buscas simultâneas no CNPq. O driver e o
Chromium sobem de forma preguiçosa, na primeira requisição.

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
| `LATTES_POLL_INTERVAL` | `10s` |
| `LATTES_LEASE_DURATION` | `10m` |
| `LATTES_HEADLESS` | `true` |
| `LATTES_CHROMIUM_PATH` | `BUSSOLA_LATTES_CHROMIUM_PATH` |
| `LATTES_PAGE_TIMEOUT` | `60s` |
| `LATTES_PAGE_SETTLE` | `4s` |
| `LATTES_SEARCH_PAGE_URL` | `https://buscatextual.cnpq.br/buscatextual/busca.do?metodo=apresentar` |
| `LATTES_PREVIEW_URL_TEMPLATE` | `http://buscatextual.cnpq.br/buscatextual/preview.do?metodo=apresentar&id={lattesId}` |
| `LATTES_PROFILE_URL_TEMPLATE` | `http://lattes.cnpq.br/{lattesId}` |
| `LATTES_MAX_HITS` | `30` |
| `LATTES_INCLUDE_MASTERS` | `true` |

O claim é disparado a cada `LATTES_POLL_INTERVAL`, independentemente de o
processamento anterior ter terminado. Como o Playwright é serializado, buscas
que chegam enquanto outra está em andamento ficam na fila do mutex do browser.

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

- Falha de scraping vira `failed` (sem retry automático); basta enfileirar de
  novo.
- O parser é uma porta do script Python e depende do template atual do Lattes.
  Seções ausentes viram listas vazias; só HTML vazio falha.
- Uma requisição que exceda `LATTES_LEASE_DURATION` pode ser retomada por outro
  worker. O default (10 min) é folgado para o timeout de página (60 s).
