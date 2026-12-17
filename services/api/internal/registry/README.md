# Módulo `registry`

Cadastro de organizações, unidades organizacionais, tipos de unidade
organizacional, professores, disponibilidade para orientação de TCC, temas de
TCC e cursos.

## Modelo

O primeiro nível da estrutura é a própria **organização**, classificada por um
`kind` fixo definido pelo sistema. Os níveis seguintes são **unidades
organizacionais** hierárquicas, cujo tipo pertence a um catálogo configurável
por organização.

- `organization.kind` aceita os valores `university`, `research_center`,
  `institute`, `college` e `other`.
- O primeiro nível **não** é um tipo do catálogo. O catálogo começa nos tipos
  configuráveis imediatamente abaixo da organização.
- Organizações novas começam com o catálogo **vazio**. O primeiro tipo criado
  deve ser raiz, isto é, sem `parent_type_id`; os demais podem referenciar um
  tipo ativo da mesma organização.
- A hierarquia do catálogo é definida por `parent_type_id` (por exemplo,
  `Campus` → `Departamento` → `Curso`).
- A hierarquia das instâncias é definida por `organizational_unit.parent_id`.
  Quando `parent_id` é informado, o tipo da unidade-pai deve ser exatamente o
  `parent_type_id` do tipo da nova unidade. Sem `parent_id`, a unidade fica
  diretamente sob a organização e seu tipo deve ser raiz.
- O nível de um tipo é derivado da cadeia de `parent_type_id`: tipos raiz têm
  `level = 1`; cada filho tem `level = level do pai + 1`.
- **Cursos** (`vivo:Course`) não são unidades organizacionais: são entidade
  própria `registry.course` ligada à unidade ofertante via
  `organizational_unit_id` (a organização é derivada por `unit.organization_id`).
  O mesmo `name` pode repetir em unidades distintas (ex: `Eng. Computação` em
  CT e CP); a unicidade é `UNIQUE(organizational_unit_id, lower(name))`.
  `degree_level` em caixa alta (`UNDERGRADUATE|SPECIALIZATION|MASTER|DOCTORAL`,
  `brcris:degreeLevel`).

## Camadas

```text
domain/      entidades, erros e portas (Store)
app/         casos de uso e validação
store/       adapter Postgres (organization, organizational_unit,
             organizational_unit_type, academic_term, professors,
             professor_tcc_availability, professor_tcc_themes, course,
             knowledge_area)
consumer/    consumer AMQP da réplica de áreas do conhecimento do `lattes`
transport/   handlers HTTP
```

## Réplica de áreas do conhecimento

`knowledge_area` (migration `registry/0009`) é a cópia local dos nós de
`lattes.lattes_knowledge_areas`, sem FKs entre schemas. O `lattes` publica
cada nó como `KnowledgeAreaUpserted` (`aggregate_type knowledge_area`) em
`lattes.outbox`; o Conduit roteia `bussola.lattes.knowledge_area` para a fila
`bussola.registry.lattes.knowledge_area`, e `consumer/` grava com upsert por
`id` (redelivery seguro). `parent_id` é referência lógica sem constraint, para
tolerar entrega fora de ordem. Env: `RABBITMQ_URL` (mesmo do graph-writer),
`REGISTRY_KNOWLEDGE_AREA_QUEUE` (default da fila) e
`REGISTRY_KNOWLEDGE_AREA_ENABLED=false` para desligar.

## Migrations

As tabelas do módulo vivem no schema próprio `registry` (`registry.organization`,
`registry.organizational_unit`, `registry.organizational_unit_type`,
`registry.academic_term`, `registry.professors`,
`registry.professor_tcc_availability`, `registry.professor_tcc_themes`,
`registry.professor_user`, `registry.course`, `registry.knowledge_area`,
`registry.outbox`), sem FKs para fora do schema —
todas as FKs internas apontam para `registry.*`. Isso permite extrair o módulo
para um microsserviço próprio.

Dois chains, aplicados **separadamente** da aplicação (`cmd/api` não executa
migrations no boot):

- `internal/shared/db/migrations` (controle `schema_migrations`): chain
  principal; `0031_move_registry_to_registry_schema` cria o schema `registry`
  e move as tabelas de `public` (dados preservados).
- `internal/registry/db/migrations` (controle `registry.schema_migrations`,
  dentro do schema do módulo):
  baseline standalone do módulo (`0001` schema + `0002..0010` tabelas com
  `CREATE TABLE IF NOT EXISTS registry.*`, incluindo `registry.outbox`). No
  monólito é idempotente (no-op após a 0031); em um futuro microsserviço cria
  tudo do zero.

Cada escrita de domínio do registry publica o evento em `registry.outbox` na
mesma transação; o Conduit (pipeline `registry-outbox.yaml`) publica no
exchange `cdc` com routing key `bussola.registry.<aggregate_type>`, e o
graph-writer consome as filas `bussola.graph-writer.registry.<aggregate_type>`.

> `just api migrate` sem argumentos lista as ações; com argumentos, executa o
> CLI `golang-migrate`.

```bash
just api migrate                 # lista as ações
just api migrate up              # shared up + auth up + lattes up + registry up (ordem obrigatória)
just api registry migrate up    # aplica pendências do registry
just api registry migrate version  # versão do chain registry
just api migrate down            # desfaz 1 migration do shared
just api migrate force 3         # limpa estado dirty marcando versão 3 (shared)
```

- Tabelas de controle: `schema_migrations` (shared, no `public`) e
  `registry.schema_migrations` (registry, dentro do schema do módulo — não compartilhada).
- Antes de qualquer comando do chain registry (exceto `create`), o bootstrap
  `go run ./db/ensure` garante o schema e a tabela de versão.
- Para uma migration nova do módulo, adicione `NNNN_nome.up.sql` e
  `NNNN_nome.down.sql` em `internal/registry/db/migrations/` (ou use
  `just api registry migrate create <nome>` dentro do módulo); para tabelas fora
  do módulo, em `internal/shared/db/migrations/`.
- Se uma migration falhar, a versão fica *dirty*; corrija e use
  `migrate [shared|auth|lattes|registry] force <versão>` se necessário.

## Endpoints

| Método | Rota | Descrição |
| --- | --- | --- |
| `GET` | `/registry/v1/organization` | Lista organizações ativas |
| `GET` | `/registry/v1/organization/{organization_id}` | Busca uma organização |
| `POST` | `/registry/v1/organization` | Cria uma organização |
| `PATCH` | `/registry/v1/organization/{organization_id}` | Atualiza uma organização |
| `GET` | `/registry/v1/organization/{organization_id}/organizational-unit-type` | Lista o catálogo de tipos |
| `POST` | `/registry/v1/organization/{organization_id}/organizational-unit-type` | Cria um tipo |
| `DELETE` | `/registry/v1/organization/{organization_id}/organizational-unit-type/{organizational_unit_type_id}` | Remove um tipo (soft delete) |
| `GET` | `/registry/v1/organization/{organization_id}/organizational-unit?q=&page=&page_size=` | Lista unidades; `q` filtra por nome ou sigla (substring + fuzzy); sem `page` retorna tudo |
| `GET` | `/registry/v1/organization/{organization_id}/organizational-unit/{organizational_unit_id}` | Busca uma unidade |
| `POST` | `/registry/v1/organization/{organization_id}/organizational-unit` | Cria uma unidade |
| `PATCH` | `/registry/v1/organization/{organization_id}/organizational-unit/{organizational_unit_id}` | Atualiza uma unidade |
| `GET` | `/registry/v1/organization/{organization_id}/academic-term` | Lista períodos letivos |
| `GET` | `/registry/v1/organization/{organization_id}/academic-term/{academic_term_id}` | Busca um período letivo |
| `POST` | `/registry/v1/organization/{organization_id}/academic-term` | Cria um período letivo |
| `PATCH` | `/registry/v1/organization/{organization_id}/academic-term/{academic_term_id}` | Atualiza um período letivo |
| `GET` | `/registry/v1/professor` | Lista professores |
| `GET` | `/registry/v1/professor/{professor_id}` | Busca um professor |
| `POST` | `/registry/v1/professor` | Cria um professor |
| `PATCH` | `/registry/v1/professor/{professor_id}` | Atualiza um professor |
| `DELETE` | `/registry/v1/professor/{professor_id}` | Remove um professor (soft delete) |
| `GET` | `/registry/v1/professor/by-user` | Busca o professor vinculado ao usuário autenticado (`professor_user`; 404 sem vínculo) |
| `POST` | `/registry/v1/professor/{professor_id}/user` | Vincula um usuário do auth ao professor (`professor_user`) |
| `GET` | `/registry/v1/professor/{professor_id}/theme` | Lista temas do professor |
| `GET` | `/registry/v1/professor/{professor_id}/theme/{theme_id}` | Busca um tema |
| `POST` | `/registry/v1/professor/{professor_id}/theme` | Cria um tema |
| `PATCH` | `/registry/v1/professor/{professor_id}/theme/{theme_id}` | Atualiza um tema |
| `GET` | `/registry/v1/professor/{professor_id}/publication?q=&category=&year_min=&year_max=&page=&page_size=` | Lista publicações do docente com filtros e paginação no servidor |
| `GET` | `/registry/v1/organization/{organization_id}/organizational-unit/{organizational_unit_id}/course` | Lista cursos da unidade |
| `GET` | `/registry/v1/organization/{organization_id}/organizational-unit/{organizational_unit_id}/course/{course_id}` | Busca um curso |
| `POST` | `/registry/v1/organization/{organization_id}/organizational-unit/{organizational_unit_id}/course` | Cria um curso |
| `PATCH` | `/registry/v1/organization/{organization_id}/organizational-unit/{organizational_unit_id}/course/{course_id}` | Atualiza um curso |
| `DELETE` | `/registry/v1/organization/{organization_id}/organizational-unit/{organizational_unit_id}/course/{course_id}` | Remove um curso (soft delete) |
| `GET` | `/registry/v1/knowledge-area?q=&page=&page_size=` | Lista áreas; `q` filtra por texto ou caminho `grande-area/area/...` |

### Publicações do docente

`GET /registry/v1/professor/{professor_id}/publication` lista as publicações
persistidas em `lattes.professor_publication` para o docente (leitura
cross-schema, sem escrita) com paginação e filtros no servidor:

- `q` (opcional, máx. 200 caracteres, não repetível): busca por substring no
  título, insensível a caixa e acentos (`registry.normalized_search`).
- `category` (opcional, máx. 255 caracteres, repetível): igualdade exata com
  a categoria da publicação; valores repetidos são combinados com **OR**.
- `year_min`/`year_max` (opcionais, não repetíveis): limites inclusivos do
  ano (1900–2100). Ausente ou vazio significa sem limite; `year_min` não pode
  ser maior que `year_max`.
- `page`/`page_size`: mesmas regras das demais listagens (`page >= 1`,
  `page_size` entre 1 e 100; default 1/20).

Resposta (`200 OK`):

```json
{
  "meta": { "page": 1, "page_size": 10, "total": 3 },
  "total_publications": 76,
  "filters": {
    "categories": ["Artigos completos publicados em periódicos"],
    "years": [2025, 2024, 2020]
  },
  "data": [
    {
      "id": "…",
      "professor_id": "…",
      "category": "Artigos completos publicados em periódicos",
      "title": "Dados abertos",
      "details": "…",
      "year": 2024,
      "doi": "http://dx.doi.org/…",
      "created_at": "2026-12-16T12:00:00Z"
    }
  ]
}
```

`meta.total` é o total que satisfaz os filtros atuais; `total_publications` é
o total de publicações do docente sem filtro; `filters` traz as opções
distintas de categoria e ano (essas em ordem decrescente) para os filtros.
Docente inexistente/removido retorna `404`.

### Áreas de conhecimento

`GET /registry/v1/knowledge-area` aceita `q` opcional (máx. 100
caracteres, não repetível): texto livre ou caminho hierárquico parcial
(`ciencias-exatas-e-da-terra/ciencia-da-computacao`). A busca é
insensível a caixa e acentos, usa `pg_trgm` (`name`, `name_normalized`,
`path`) e ordena exato → descendentes → prefixo. Sem `q`, lista tudo
ordenado por `path`. `page`/`page_size` seguem as mesmas regras das
demais listagens.

### Organizações

Campos do contrato:

- `kind` (obrigatório): um dos valores fixos listados em [Modelo](#modelo);
- `name` (obrigatório): normalizado com `trim`, não pode ficar vazio;
- `acronym` (opcional): normalizado com `trim`, no máximo 60 caracteres;
- `description` (opcional): normalizada com `trim`.

Exemplo de criação:

```json
{
  "kind": "university",
  "name": "Universidade Tecnológica Federal do Paraná",
  "acronym": "UTFPR",
  "description": "Instituição federal de ensino superior"
}
```

Resposta (`201 Created`, com `Location: /organization/{organization_id}`):

```json
{
  "id": "0190f3a4-7b2c-7d1e-8f00-112233445566",
  "kind": "university",
  "name": "Universidade Tecnológica Federal do Paraná",
  "acronym": "UTFPR",
  "description": "Instituição federal de ensino superior",
  "created_at": "2026-11-07T12:00:00Z",
  "updated_at": null
}
```

O `PATCH` exige ao menos um campo e aceita `kind`, `name`, `acronym` e
`description`; `kind` e `name`, quando informados, seguem as mesmas validações da
criação. O `GET /registry/v1/organization` lista apenas organizações ativas.

### Tipos de unidade organizacional

O catálogo é sempre consultado no contexto de uma organização. O `GET` devolve
um objeto com `organization_id`, `organization_kind` e `items`, e não uma lista
direta.

```json
{
  "organization_id": "0190f3a4-7b2c-7d1e-8f00-112233445566",
  "organization_kind": "university",
  "items": [
    {
      "id": "0190f3a4-7b2c-7d1e-8f00-112233445567",
      "organization_id": "0190f3a4-7b2c-7d1e-8f00-112233445566",
      "name": "Campus",
      "parent_type_id": null,
      "level": 1,
      "created_at": "2026-11-07T12:00:00Z",
      "updated_at": null
    },
    {
      "id": "0190f3a4-7b2c-7d1e-8f00-112233445568",
      "organization_id": "0190f3a4-7b2c-7d1e-8f00-112233445566",
      "name": "Departamento",
      "parent_type_id": "0190f3a4-7b2c-7d1e-8f00-112233445567",
      "level": 2,
      "created_at": "2026-11-07T12:00:00Z",
      "updated_at": null
    }
  ]
}
```

Regras do contrato:

- `items` é sempre uma lista; quando não há tipos ativos, retorna `[]`.
- Apenas tipos ativos (`deleted_at IS NULL`) da organização são listados.
- `level` é calculado pela cadeia de `parent_type_id`; a ordenação é por
  `level`, `name` e `id`.
- `POST` recebe `{"name":"...","parent_type_id":"..."}`. `parent_type_id` é
  opcional; quando omitido, o tipo é raiz.
- `name` é obrigatório, normalizado com `trim`, com no máximo 120 caracteres.
- Nomes ativos são únicos por organização, sem diferenciar maiúsculas e
  minúsculas. O mesmo nome é permitido em organizações diferentes.
- `POST` responde `201 Created` com `Location:
  /organization/{organization_id}/organizational-unit-type/{id}`.
- `DELETE` não recebe corpo e responde `204 No Content` em sucesso.

Criação de um tipo raiz (`Campus`):

```bash
ORG_ID=0190f3a4-7b2c-7d1e-8f00-112233445566

curl -i -X POST "http://localhost:8080/registry/v1/organization/$ORG_ID/organizational-unit-type" \
  -H 'Content-Type: application/json' \
  -d '{"name":"Campus"}'
```

Criação de um tipo filho (`Departamento` com pai `Campus`):

```bash
CAMPUS_TYPE_ID=0190f3a4-7b2c-7d1e-8f00-112233445567

curl -i -X POST "http://localhost:8080/registry/v1/organization/$ORG_ID/organizational-unit-type" \
  -H 'Content-Type: application/json' \
  -d '{"name":"Departamento","parent_type_id":"'"$CAMPUS_TYPE_ID"'"}'
```

Listagem do catálogo:

```bash
curl "http://localhost:8080/registry/v1/organization/$ORG_ID/organizational-unit-type"
```

Exclusão de um tipo sem unidades e sem filhos ativos:

```bash
# ID de um tipo independente dos exemplos anteriores, sem unidades e sem filhos.
UNUSED_TYPE_ID=0190f3a4-7b2c-7d1e-8f00-112233445571

curl -i -X DELETE \
  "http://localhost:8080/registry/v1/organization/$ORG_ID/organizational-unit-type/$UNUSED_TYPE_ID"
```

A exclusão é **soft delete**: grava `deleted_at`/`updated_at`, o tipo deixa de
aparecer na listagem e não pode mais ser usado como pai. Não há endpoint de
restauração. A exclusão é bloqueada com `409 Conflict` quando o tipo está em uso
por unidade ativa ou possui tipo-filho ativo. A migração cria o tipo raiz
`Departamento` apenas para organizações já existentes; organizações criadas pela
API começam sem tipos e precisam do primeiro tipo raiz criado manualmente.

### Unidades organizacionais

Campos do contrato:

- `type_id` (obrigatório na criação): tipo ativo do catálogo da organização;
- `parent_id` (opcional): unidade-pai da mesma organização;
- `name` (obrigatório): normalizado com `trim`;
- `acronym` (opcional): normalizado com `trim`, no máximo 60 caracteres;
- `description` (opcional): normalizada com `trim`.

Exemplo de criação:

```json
{
  "type_id": "0190f3a4-7b2c-7d1e-8f00-112233445568",
  "parent_id": "0190f3a4-7b2c-7d1e-8f00-112233445569",
  "name": "Departamento de Informática",
  "acronym": "DAINF",
  "description": "Departamento vinculado ao Campus Curitiba"
}
```

Resposta (`GET`, `POST` e `PATCH` de unidade):

```json
{
  "id": "0190f3a4-7b2c-7d1e-8f00-112233445570",
  "organization_id": "0190f3a4-7b2c-7d1e-8f00-112233445566",
  "parent_id": "0190f3a4-7b2c-7d1e-8f00-112233445569",
  "type": {
    "id": "0190f3a4-7b2c-7d1e-8f00-112233445568",
    "name": "Departamento"
  },
  "name": "Departamento de Informática",
  "acronym": "DAINF",
  "description": "Departamento vinculado ao Campus Curitiba",
  "created_at": "2026-11-07T12:00:00Z",
  "updated_at": null
}
```

Regras do contrato:

- `type_id` inexistente, removido ou de outra organização retorna `404 Not
  Found`.
- Quando `parent_id` é informado, a unidade-pai precisa existir na mesma
  organização e seu `type_id` deve ser igual ao `parent_type_id` do tipo da nova
  unidade; caso contrário, retorna `400 Bad Request`.
- Quando `parent_id` é omitido, o tipo da nova unidade deve ser raiz
  (`parent_type_id` nulo); caso contrário, retorna `400 Bad Request`.
- O `PATCH` desta entrega altera apenas `name`. `type_id` e `parent_id` são
  imutáveis depois da criação e não há endpoint para mover uma unidade na
  hierarquia.
- `GET .../organizational-unit` aceita `q` opcional (máx. 100 caracteres,
  não repetível): filtra por **nome ou sigla**, insensível a caixa e
  acentos (`dainf` casa `DAINF`, `informatica` casa `Informática`), via
  `pg_trgm`. Casa substring contígua; ordena sigla exata → nome exato →
  prefixos → resto; sem `q`, lista tudo ordenado por `name`.
- Paginação opcional: `page` (≥ 1, default 1) e `page_size` (1–100,
  default 20) seguem as mesmas regras do `knowledge-area`. Sem `page`
  nem `page_size`, retorna todas as unidades (comportamento original,
  sem `LIMIT`). A ordem inclui o `id` como desempate para páginas
  estáveis no scroll infinito.

### Períodos letivos (`AcademicTerm`)

| Método | Rota | Descrição |
| --- | --- | --- |
| `GET` | `/registry/v1/organization/{organization_id}/academic-term` | Lista períodos letivos |
| `GET` | `/registry/v1/organization/{organization_id}/academic-term/{academic_term_id}` | Busca um período |
| `POST` | `/registry/v1/organization/{organization_id}/academic-term` | Cria um período letivo |
| `PATCH` | `/registry/v1/organization/{organization_id}/academic-term/{academic_term_id}` | Atualiza um período letivo |

O vínculo passa a ser `organization_id` (antes `institution_id`). Exemplo de
criação:

```json
{
  "name": "2026.1",
  "starts_on": "2026-03-01",
  "ends_on": "2026-07-15"
}
```

`name` carrega o rótulo do período (`2026.1`), `starts_on` e `ends_on`
usam o formato `AAAA-MM-DD` e `ends_on` deve ser posterior a `starts_on`.

### Professores

| Método | Rota | Descrição |
| --- | --- | --- |
| `GET` | `/registry/v1/professor` | Lista professores |
| `GET` | `/registry/v1/professor/by-email?email=` | Busca professor ativo pelo e-mail institucional (contrato `ProfessorLookup`) |
| `GET` | `/registry/v1/professor/by-user` | Autenticado (cookie/Bearer): busca o professor vinculado ao usuário atual |
| `GET` | `/registry/v1/professor/{professor_id}` | Busca um professor |
| `POST` | `/registry/v1/professor` | Cria um professor |
| `PATCH` | `/registry/v1/professor/{professor_id}` | Atualiza um professor |
| `DELETE` | `/registry/v1/professor/{professor_id}` | Remove um professor (soft delete) |
| `GET` | `/registry/v1/professor/by-user` | Busca o professor vinculado ao usuário autenticado (`professor_user`; 404 sem vínculo) |
| `POST` | `/registry/v1/professor/{professor_id}/user` | Vincula um usuário do auth ao professor (`professor_user`) |

Exemplo de criação:

```json
{
  "organizational_unit_id": "0190f3a4-7b2c-7d1e-8f00-112233445569",
  "full_name": "Nome Completo",
  "email": "docente@utfpr.edu.br"
}
```

A requisição e a resposta usam `organizational_unit_id`. `email` é obrigatório
na criação e no `PATCH` quando informado: é normalizado com `trim` e
minúsculas, validado como e-mail institucional (`utfpr.edu.br` ou subdomínio)
e único entre docentes ativos (`lower(btrim(email))`). `PATCH` sem `email`
mantém o valor atual; `email` vazio é rejeitado (`400`).

`GET /registry/v1/professor/by-email?email=docente@utfpr.edu.br` responde
`200` com o docente (mesmo contrato de resposta de `GET /professor/{id}`),
`400` para e-mail ausente/inválido ou `404` quando não há docente ativo com o
e-mail. O auth usa essa rota via contrato compartilhado `ProfessorLookup`
(`internal/contracts`) ao autenticar usuários com role `professor`.

`GET /registry/v1/professor/by-user` exige autenticação (cookie de sessão ou
Bearer, middleware do auth aplicado pelo `cmd/api`). O `user_id` vem do usuário
autenticado no contexto, nunca de query/path; sem vínculo ativo em
`registry.professor_user` responde `404`; com vínculo retorna o docente no
mesmo formato de `GET /professor/{id}`.

`POST /registry/v1/professor/{professor_id}/user` recebe `{"user_id":"UUID"}`
e grava o vínculo 1:1 em `registry.professor_user` (`professor_id` PK/FK para
`registry.professors`, `user_id` único, `created_at`, `updated_at`; sem FK para
`auth.users`). É idempotente para o mesmo par; professor inexistente/removido →
`404`; professor ou usuário já vinculado a outro registro → `409`; sucesso →
`204`. O vínculo é criado pelo auth via `contracts.ProfessorUserLinker`, mas
persistido e validado inteiramente no registry.
`POST /registry/v1/professor` cria o professor e, na mesma transação, grava um
pedido `identity` no `registry.outbox` (`aggregate_type
lattes_identity_request`, `type LattesIdentityRequested`) com `professor_id`,
`full_name` e `institution` (nome da organização da unidade). O Conduit publica
a linha no exchange `cdc` (routing key
`bussola.registry.lattes_identity_request`) e o consumer do Lattes resolve o
currículo sem etapa manual.
A disponibilidade é única por par **professor + período letivo**,
permitindo manter o histórico por semestre. A resposta do professor expõe
`availability` como lista no modelo novo (`id`, `academic_term` com o objeto
do período — `id`, `name`, `starts_on`, `ends_on`, sem `organization_id` —,
`status` em `available|unavailable|not_informed`, `theme_ids`, vinda de
`professor_availability`) — o mesmo que alimenta o grafo e o `/search`.
`professor_id` não aparece na resposta (já está no path). `availability` é `[]` quando o professor não tem registros. Para criar ou
atualizar uma disponibilidade, envie
o `academic_term_id` correspondente no `PATCH /registry/v1/professor/{professor_id}`;
`academic_term_id` é obrigatório dentro de `availability`.

### Temas de TCC

| Método | Rota | Descrição |
| --- | --- | --- |
| `GET` | `/registry/v1/professor/{professor_id}/theme` | Lista temas do professor |
| `GET` | `/registry/v1/professor/{professor_id}/theme/{theme_id}` | Busca um tema |
| `POST` | `/registry/v1/professor/{professor_id}/theme` | Cria um tema |
| `PATCH` | `/registry/v1/professor/{professor_id}/theme/{theme_id}` | Atualiza um tema |
| `GET` | `/registry/v1/professor/{professor_id}/publication?q=&category=&year_min=&year_max=&page=&page_size=` | Lista publicações do docente com filtros e paginação no servidor |

Os temas continuam vinculados ao professor. `POST` exige `title`; `description`
é opcional e `active` é opcional na criação. Em ambos os campos de texto, os
valores são normalizados com `trim`. O `PATCH` exige ao menos um campo entre
`title`, `description` e `active`.

### Cursos

| Método | Rota | Descrição |
| --- | --- | --- |
| `GET` | `/registry/v1/organization/{organization_id}/organizational-unit/{organizational_unit_id}/course` | Lista cursos da unidade |
| `GET` | `/registry/v1/organization/{organization_id}/organizational-unit/{organizational_unit_id}/course/{course_id}` | Busca um curso |
| `POST` | `/registry/v1/organization/{organization_id}/organizational-unit/{organizational_unit_id}/course` | Cria um curso |
| `PATCH` | `/registry/v1/organization/{organization_id}/organizational-unit/{organizational_unit_id}/course/{course_id}` | Atualiza um curso |
| `DELETE` | `/registry/v1/organization/{organization_id}/organizational-unit/{organizational_unit_id}/course/{course_id}` | Remove um curso (soft delete) |

Exemplo de criação (graduação):

```json
{
  "name": "Engenharia de Computação",
  "acronym": "EC",
  "description": "Bacharelado do Campus Curitiba",
  "degree_level": "UNDERGRADUATE",
  "active": true
}
```

Exemplo de criação (pós):

```json
{
  "name": "Mestrado em Computação Aplicada",
  "degree_level": "MASTER"
}
```

Regras: `name` e `degree_level` obrigatórios; `degree_level` em
`UNDERGRADUATE|SPECIALIZATION|MASTER|DOCTORAL` (`brcris:degreeLevel`);
`DELETE` responde `204` e publica `CourseDeleted`. No grafo, `vivo:Course` com
`rdfs:label` + `brcris:degreeLevel` + `vivo:abbreviation` + vínculo à unidade.

## Normalização e validação

- Todos os campos de texto (`name`, `acronym`, `description`, `full_name`,
  `title`, `notes`) são normalizados com `trim` antes da persistência.
- Campos obrigatórios não podem ficar vazios após o `trim`.
- Limites de tamanho: `name` de organização e de unidade com até 255
  caracteres; `acronym` com até 60; `name` de tipo com até 120.
- `kind` de organização é validado contra a lista fixa
  `university`, `research_center`, `institute`, `college`, `other`.
- UUIDs inválidos em corpo ou caminho retornam `400 Bad Request`.

## Validação manual em banco descartável

O módulo `registry` não possui testes de integração automatizados do store: a
cobertura em `go test` usa fakes em `app` e `transport`. O projeto tem o
convencional `TEST_DB_DSN` apenas no módulo `lattes`; para o `registry`, use um
banco descartável com os passos abaixo.

### Migração e cópia de dados

```bash
export DATABASE_DEFAULT_DATABASE=bussola_registry_validation

just api migrate up 19    # modelo antigo (institutions/departments)
# insira instituições, departamentos, professores e períodos letivos de teste
just api migrate up       # aplica a 0020
just api migrate down 1   # volta à 0019
just api migrate up       # reaplica a 0020
```

Após o `up`, as tabelas antigas não devem existir e os dados precisam estar
religados ao novo modelo:

```sql
SELECT to_regclass('public.institutions'), to_regclass('public.departments');
-- esperado: NULL | NULL

SELECT id, kind, name FROM "organization" ORDER BY name;
-- esperado: kind = 'university' para as instituições copiadas

SELECT u.id, u.organization_id, u.name, u.type_id
  FROM "organizational_unit" u
 ORDER BY u.name;
-- esperado: departamentos copiados e unidades da 0019 com type_id preenchido
--           pelo tipo raiz "Departamento" da própria organização

SELECT id, organizational_unit_id FROM "professors" ORDER BY id;
SELECT id, organization_id FROM "academic_term" ORDER BY id;
-- esperado: referências preenchidas com os IDs copiados
```

### API e regras de negócio

Com a API apontando para o mesmo banco
(`DATABASE_DEFAULT_DATABASE=bussola_registry_validation just api run`):

```bash
BASE=http://localhost:8080

# Os IDs abaixo são os `id` retornados nos corpos/Location das criações.
ORG_ID=${ORG_ID:?defina o id retornado por POST /registry/v1/organization}
CAMPUS_TYPE_ID=${CAMPUS_TYPE_ID:?defina o id retornado pelo POST do tipo Campus}
CAMPUS_UNIT_ID=${CAMPUS_UNIT_ID:?defina o id retornado pelo POST da unidade}

# Organização e catálogo (organizações novas começam com items: []).
curl -s "$BASE/registry/v1/organization"

# POST de tipo raiz: espera 201 + Location.
curl -i -X POST "$BASE/registry/v1/organization/$ORG_ID/organizational-unit-type" \
  -H 'Content-Type: application/json' -d '{"name":"Campus"}'

# POST de tipo filho: espera 201.
curl -i -X POST "$BASE/registry/v1/organization/$ORG_ID/organizational-unit-type" \
  -H 'Content-Type: application/json' \
  -d '{"name":"Departamento","parent_type_id":"'"$CAMPUS_TYPE_ID"'"}'

# Nome duplicado na mesma organização: espera 409.
curl -i -X POST "$BASE/registry/v1/organization/$ORG_ID/organizational-unit-type" \
  -H 'Content-Type: application/json' -d '{"name":"campus"}'

# GET do catálogo: itens ativos, ordenados por level e name, com level correto.
curl -s "$BASE/registry/v1/organization/$ORG_ID/organizational-unit-type"

# Unidade do tipo raiz (sem parent_id).
curl -i -X POST "$BASE/registry/v1/organization/$ORG_ID/organizational-unit" \
  -H 'Content-Type: application/json' \
  -d '{"type_id":"'"$CAMPUS_TYPE_ID"'","name":"Campus Curitiba"}'

# Combinação inconsistente: unidade raiz com parent_id de outra unidade
# existente. O tipo raiz não tem parent_type_id: espera 400.
curl -i -X POST "$BASE/registry/v1/organization/$ORG_ID/organizational-unit" \
  -H 'Content-Type: application/json' \
  -d '{"type_id":"'"$CAMPUS_TYPE_ID"'","parent_id":"'"$CAMPUS_UNIT_ID"'","name":"Inválida"}'

# Listagem de unidades.
curl -s "$BASE/registry/v1/organization/$ORG_ID/organizational-unit"

# Tipo em uso por unidade ativa: espera 409 e o tipo continua na listagem.
curl -i -X DELETE \
  "$BASE/registry/v1/organization/$ORG_ID/organizational-unit-type/$CAMPUS_TYPE_ID"

# Tipo com filho ativo: crie um raiz "Centro" e um filho "Laboratório" e use o
# id de "Centro" em ANOTHER_PARENT_TYPE_ID; espera 409.
curl -i -X DELETE \
  "$BASE/registry/v1/organization/$ORG_ID/organizational-unit-type/$ANOTHER_PARENT_TYPE_ID"

# Tipo sem unidades nem filhos: use em UNUSED_TYPE_ID um tipo criado só para
# este teste; espera 204 e o tipo some do GET do catálogo.
curl -i -X DELETE \
  "$BASE/registry/v1/organization/$ORG_ID/organizational-unit-type/$UNUSED_TYPE_ID"
```

Por fim, confirme a idempotência do importador (não deve criar duplicatas):

```bash
DATABASE_DEFAULT_DATABASE=bussola_registry_validation just api import-utfpr-staff
DATABASE_DEFAULT_DATABASE=bussola_registry_validation just api import-utfpr-staff
```

## Erros

- `400 Bad Request`: JSON inválido, UUID inválido, nome vazio, `kind`
  desconhecido, `parent_type_id` inválido, `type_id` ausente ou combinação
  inconsistente de `parent_id` com o tipo.
- `404 Not Found`: organização inexistente; tipo inexistente, removido ou de
  outra organização; período letivo, unidade, professor ou tema inexistente.
- `409 Conflict`: nome de tipo duplicado na mesma organização; tipo em uso por
  unidade ativa; tipo com tipo-filho ativo; violação de unicidade ou de chave
  estrangeira no fluxo correspondente.
- `500 Internal Server Error`: falhas inesperadas.
