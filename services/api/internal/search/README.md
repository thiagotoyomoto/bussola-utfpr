# Módulo `search`

Busca pública e multicritério de docentes. O módulo consulta a visão
materializada `urn:bussola:search` no Fuseki e expõe `GET /search/v1` via
subrouters chi (`/search` -> `/v1`) no roteador compartilhado
(`internal/httpapi`).

O filtros textuais `publication.title` e `theme.name` são as exceções: o
módulo faz leituras no Postgres para ranquear professores por BM25
(`pg_textsearch` — `lattes.professor_publication` e
`registry.professor_tcc_themes`, respectivamente) e usa os IDs resultantes
como restrição no grafo. `professor.name` é filtrado direto no grafo, sem
BM25 (full text básico por tokens sobre o nome normalizado). Sem
`publication.title`/`theme.name`, a busca continua exclusivamente pelo grafo.

O módulo segue a arquitetura modular do serviço:

```text
search.go              # composição: Module, New, Mount, Routes (chi)
config.go              # Config, DefaultConfig, ConfigFromEnv, Validate
domain/
  entities.go          # Filters, Professor, Publication, Theme, Organization, KnowledgeArea, Page, Result
  errors.go            # ErrInvalidInput, ErrUnavailable, ErrTimeout
  ports.go             # Graph, PublicationTitleStore e ThemeNameStore (interfaces de consulta)
app/
  service.go           # validação e orquestração das portas (normalização em internal/graph_events)
graph/
  fuseki.go            # cliente HTTP SPARQL (POST, Basic Auth, timeout, limite de corpo)
  query.go             # builder das consultas (período, total, página, detalhes)
  result.go            # decoder do SPARQL Results JSON e agrupamento em Go
  integration_test.go  # teste opcional contra Fuseki real (TEST_FUSEKI_URL)
postgres/
  store.go             # leitura BM25 de lattes.professor_publication (filtro publication.title)
  theme_store.go       # leitura BM25 de registry.professor_tcc_themes (filtro theme.name)
transport/
  handler.go           # GET /search/v1/list e GET /search/v1/graph
```

O módulo não importa `registry` ou `lattes` e não acessa as demais tabelas do
domínio: lê apenas `lattes.professor_publication` (filtro `publication.title`)
e `registry.professor_tcc_themes` (filtro `theme.name`), via pool
compartilhado injetado em `New`, e mantém a busca de professores no grafo.

## Rotas

| Método | Rota | Autenticação | Retorno |
|---|---|---|---|
| `GET` | `/search/v1/list` | pública, sem sessão ou permissão (RF-05) | lista de professores (formato original) |
| `GET` | `/search/v1/graph` | pública, sem sessão ou permissão (RF-05) | nós + arestas (Reagraph) |
| `GET` | `/search/v1` | pública, sem sessão ou permissão (RF-05) | alias de `/list` |

As rotas são registradas com chi como subrouter versionado (`/search` -> `/v1`
-> `/list`, `/graph`), com `/` mantido como alias de `/list`.
`/search/v1/list` e `/search/v1/graph` aceitam os mesmos parâmetros e a mesma
semântica de filtros/paginação; muda só o formato de `data`.

### Parâmetros

| Nome | Tipo | Repetível | Obrigatório | Semântica |
|---|---|---|---|---|
| `knowledge_area` | UUID | sim | não | Área de conhecimento; valores repetidos são combinados com **OR** e cada área inclui suas descendentes. Máximo de 20 valores. |
| `available` | boolean | não | não | `true` filtra professores disponíveis no período considerado; `false` inclui disponibilidade falsa explícita **ou** ausência de registro no período; ausente não filtra. |
| `organization` | UUID | sim | não | Organização raiz; valores repetidos são combinados com **OR** e cada organização inclui todas as unidades descendentes. Máximo de 20 valores. |
| `organizational_unit` | UUID | sim | não | Unidade organizacional; valores repetidos são combinados com **OR** e cada unidade inclui suas descendentes. Máximo de 20 valores. |
| `publication.title` | texto | não | não | Texto aberto buscado no título das publicações do professor (BM25). Máximo de 200 caracteres; espaços nas pontas são ignorados. Ausente ou vazio não filtra. Mantém só docentes com match e ordena por relevância. O `publications[]` de cada docente traz só as publicações com match; docentes sem nenhuma publicação com match são excluídos. |
| `publication.year.min` | inteiro | não | não | Ano mínimo (inclusive) das publicações. Deve estar entre 1900 e o ano atual; espaços nas pontas são ignorados. Ausente ou vazio significa sem limite inferior. Quando só o `min` é informado, o `max` assume o ano atual. Mantém só docentes com ao menos uma publicação no intervalo e o `publications[]` traz só as publicações no intervalo (sem ano são descartadas). |
| `publication.year.max` | inteiro | não | não | Ano máximo (inclusive) das publicações. Deve estar entre 1900 e o ano atual; ausente ou vazio significa sem limite superior (sem `min`, sem filtro). Combinado em **AND** com os demais filtros. |
| `professor.name` | texto | não | não | Nome do docente (sem BM25): full text básico por tokens, case insensitive e ignorando acentos (mesma normalização do `bussola:normalizedName`). Máximo de 200 caracteres; espaços nas pontas são ignorados. Cada termo precisa aparecer no nome (`AND` de `CONTAINS` sobre o nome normalizado). Ausente ou vazio não filtra. |
| `professor.id` | UUID | não | não | Restringe a busca a um docente específico. Deve ser UUID canônico; ausente ou vazio não filtra. Combinado em **AND** com os demais filtros. |
| `theme.name` | texto | não | não | Texto aberto buscado no título dos temas de TCC (BM25). Máximo de 200 caracteres; espaços nas pontas são ignorados. Ausente ou vazio não filtra. Mantém só docentes com match e ordena por relevância. O `themes[]` de cada docente traz só os temas com match; docentes sem nenhum tema com match são excluídos. |
| `theme.count.min` | inteiro | não | não | Quantidade mínima (inclusive) de temas ofertados no período letivo. Inteiro `>= 0`; espaços nas pontas são ignorados. Ausente ou vazio significa sem limite inferior. A contagem considera os temas vinculados ao registro de disponibilidade (`bussola:forTccTheme`) e presentes em `bussola:hasTccTheme`. |
| `theme.count.max` | inteiro | não | não | Quantidade máxima (inclusive) de temas ofertados no período letivo. Inteiro `>= 0`; ausente ou vazio significa sem limite superior. Combinado em **AND** com `theme.count.min` (`min <= max`). |
| `sort` | texto | não | não | Campo de ordenação: `name` (nome normalizado), `theme_count` (quantidade de temas ofertados) ou `availability` (disponibilidade). Ausente mantém o comportamento padrão (relevância BM25 quando há `publication.title`/`theme.name`; senão nome). |
| `order` | texto | não | não | Direção da ordenação: `asc` (default) ou `desc`. Aplica-se ao campo/ordenação primária; o desempate continua por nome normalizado e IRI. Informar `order` sem `sort` ativa a ordenação explícita por nome. |
| `page` | inteiro | não | não | Página, começando em `1`. Default: `1`. |
| `page_size` | inteiro | não | não | Itens por página, entre `1` e `SEARCH_PAGE_SIZE_MAX`. Default: `20`. |

Regras de combinação e validação:

- Parâmetros diferentes são combinados com **AND**; `knowledge_area`,
  `organization` e `organizational_unit` repetidos são combinados com **OR**.
- `organization` e `organizational_unit` podem ser usados juntos: o professor precisa
  satisfazer as duas árvores.
- `knowledge_area`, `organization` e `organizational_unit` aceitam apenas UUIDs
  canônicos. IRIs, slugs, caminhos e texto livre retornam `400`.
- `publication.title` é texto livre (não precisa ser UUID) e é combinado em
  **AND** com os demais filtros. A busca é por termos do título indexado
  (`pg_textsearch`/BM25), não por substring/`LIKE`; só o título é considerado
  nesta versão (details, categoria, ano e DOI ficam fora de escopo). O Postgres
  devolve os IDs das publicações com match (`score < 0`) e o serviço filtra o
  `publications[]` do grafo por esses IDs, excluindo docentes que ficarem sem
  nenhuma publicação.
- Com `publication.title` ou `theme.name`, a ordenação passa a ser por
  relevância BM25 e o desempate é o mesmo da ordenação padrão (nome
  normalizado, depois IRI). Com os dois ativos, `publication.title` ordena
  antes de `theme.name`. A paginação e o `metadata.total` refletem o conjunto
  já filtrado e ordenado. `professor.name` mantém a ordenação padrão (nome
  normalizado), sem rank BM25.
- `theme.name` é texto livre (não precisa ser UUID) e é combinado em **AND**
  com os demais filtros, com a mesma semântica de match/filtragem do
  `publication.title`, mas sobre `registry.professor_tcc_themes(title)`.
- `publication.year.min`/`max` são combinados em **AND** com os demais
  filtros via SPARQL (`brcris:hasPublication` + `bussola:year` com `FILTER`):
  o professor precisa ter ao menos uma publicação com ano no intervalo, e o
  `publications[]` traz só as publicações no intervalo (sem ano são
  descartadas; docentes que ficarem sem nenhuma são excluídos).
- Parâmetros não repetíveis (`available`, `order`, `page`, `page_size`,
  `publication.title`, `publication.year.min`, `publication.year.max`,
  `professor.name`, `professor.id`, `sort`, `theme.count.min`, `theme.count.max`,
  `theme.name`) rejeitam repetição com `400`. A query é decodificada no
  transporte com `github.com/go-playground/form/v4`.
- Parâmetros desconhecidos são ignorados nesta versão.
- `page` deve ser `>= 1`; `page_size` deve estar entre `1` e
  `SEARCH_PAGE_SIZE_MAX`; `publication.title`, `professor.name` e
  `theme.name` devem ter no máximo 200 caracteres. `publication.year.min` e
  `publication.year.max` devem ser inteiros entre 1900 e o ano atual, com
  `min <= max`. `theme.count.min`/`max` devem ser inteiros `>= 0`, com
  `min <= max`. `sort` aceita `name`, `theme_count` ou `availability` e
  `order` aceita `asc` ou `desc`. Valores fora da faixa retornam `400`.

### Resposta `/list` (e `/` alias)

```http
HTTP/1.1 200 OK
Content-Type: application/json; charset=utf-8
```

```json
{
  "metadata": {
    "total": 1,
    "page": 1,
    "page_size": 20
  },
  "data": [
    {
      "id": "018f4f2a-3c1b-7d2e-9a4f-1b2c3d4e5f60",
      "name": "Maria Silva",
      "organizations": [
        {
          "id": "018f4f2a-3c1b-7d2e-9a4f-bbbbbbbbbbbb",
          "name": "Departamento de Informática",
          "institution_id": "018f4f2a-3c1b-7d2e-9a4f-000000000001",
          "institution_name": "Universidade Tecnológica Federal do Paraná"
        }
      ],
      "knowledge_areas": [
        {
          "id": "018f4f2a-3c1b-7d2e-9a4f-111111111111",
          "name": "Engenharia de Software",
          "path": "ciencias-exatas-e-da-terra/ciencia-da-computacao/engenharia-de-software"
        }
      ],
      "publications": [
        {
          "id": "018f4f2a-3c1b-7d2e-9a4f-a00000000001",
          "title": "Aprendizagem de máquina aplicada à educação",
          "details": "Estudo sobre modelos de aprendizagem de máquina no ensino.",
          "category": "Artigos completos publicados em periódicos",
          "year": 2024,
          "doi": "10.1000/bussola.2024.1"
        },
        {
          "id": "018f4f2a-3c1b-7d2e-9a4f-a00000000002",
          "title": "Dados abertos no setor público",
          "details": "Capítulo sobre transparência e dados abertos governamentais.",
          "category": "Capítulos de livros publicados",
          "year": null,
          "doi": null
        }
      ],
      "available": true,
      "availability": {
        "id": "018f4f2a-3c1b-7d2e-9a4f-555555555555",
        "academic_term_id": "018f4f2a-3c1b-7d2e-9a4f-333333333333",
        "status": "available",
        "available": true,
        "theme_ids": ["018f4f2a-3c1b-7d2e-9a4f-777777777777"]
      },
      "lattes_url": "http://lattes.cnpq.br/1234567890123456"
    }
  ]
}
```

Campos:

- `metadata.total`: total de professores distintos que satisfazem os filtros.
- `metadata.page` e `metadata.page_size`: paginação efetivamente usada.
- `data`: sempre um array; `[]` quando não há resultados (nunca `404`).
- `available`: `true`, `false` ou `null`. `null` significa que não há registro
  de disponibilidade no período considerado — por exemplo, um professor
  retornado por `available=false` que nunca registrou disponibilidade.
- `availability`: objeto com o registro do período de exibição (`id` do
  `urn:bussola:availability:<uuid>`, `academic_term_id`, `status` em
  `available|unavailable` derivado de `bussola:isAvailable`, `available` e
  `theme_ids` vinculados ao registro) ou `null` sem registro. `status`
  `unavailable` cobre tanto o indisponível explícito quanto o `not_informed`
  do cadastro, que o grafo materializa como `false`.
- `organizations`: lista para suportar mais de um vínculo; cada item traz a
  unidade (`id`/`name`) e a organização raiz
  (`institution_id`/`institution_name`).
- `knowledge_areas`: só áreas com relação direta (folhas). Se o docente
  está ligado à filha e à ancestral (ex.: Engenharia de Software e Ciência
  da Computação), só a mais específica é retornada. Com filtro
  `knowledge_area`, valem as selecionadas e suas descendentes (mesma
  semântica do filtro); áreas de outros ramos nem são buscadas. Sem filtro,
  todas as áreas diretas já podadas para folhas.
- `themes`: só os temas de TCC vinculados ao `availability` do período de
  exibição (`theme_ids` do registro). Temas do professor fora do registro
  atual não são retornados; sem registro, a lista é `[]`.
- `publications`: publicações do professor materializadas no grafo como
  `urn:bussola:publication:<uuid>` (`bibo:Document`), sempre como array (`[]`
  quando não há publicação). Cada item traz `id`, `title`, `details`,
  `category`, `year` e `doi`; `year`/`doi` são `null` quando a tripla não
  existe.
- `lattes_url`: opcional; omitido quando não existe no grafo.

Ordenação: sem `sort` e sem `publication.title`/`theme.name`, é o nome
normalizado ascendente (`bussola:normalizedName`, com fallback para
`LCASE(foaf:name)`) e, como desempate estável, o IRI/UUID do professor. Isso
evita repetir ou pular registros na paginação quando há nomes iguais.

Com `publication.title`/`theme.name` e sem `sort`, a ordem primária é a
relevância BM25 do professor (menor score primeiro; professores com o mesmo
score compartilham o rank) e o desempate continua sendo nome normalizado e
IRI. O ranqueamento é resolvido uma única vez no Postgres, antes da consulta
ao grafo, e vale para todas as páginas: o `total` conta os docentes que passam
por todos os filtros e a página é recortada nessa ordem.

Com `sort` explícito:

- `sort=name`: ordena por `?sortName` (asc/desc), com desempate por IRI.
- `sort=theme_count`: ordena pela quantidade de temas ofertados no período
  letivo (mesma contagem de `theme.count.min`/`max`), com desempate por nome
  e IRI. `order=desc` coloca quem tem mais temas primeiro.
- `sort=availability`: ordena por disponibilidade no período letivo:
  disponível (`true`) > indisponível explícito (`false`) > sem registro. Com
  `order=desc` os disponíveis vêm primeiro; com `order=asc` os sem registro
  vêm primeiro. O desempate é nome normalizado e IRI.
- O `sort` explícito prevalece sobre a ordenação automática por relevância.

### Resposta `/graph` (Reagraph)

Mesmos `metadata` e filtros/paginação do `/list`; muda só o `data`:

```json
{
  "metadata": { "total": 1, "page": 1, "page_size": 20 },
  "data": {
    "nodes": [
      { "id": "018f4f2a-3c1b-7d2e-9a4f-1b2c3d4e5f60", "type": "professor", "label": "Maria Silva" },
      { "id": "018f4f2a-3c1b-7d2e-9a4f-bbbbbbbbbbbb", "type": "organizational_unit", "label": "DAINF" },
      { "id": "018f4f2a-3c1b-7d2e-9a4f-000000000001", "type": "organization", "label": "Universidade Tecnológica Federal do Paraná" },
      { "id": "018f4f2a-3c1b-7d2e-9a4f-111111111111", "type": "knowledge_area", "label": "Engenharia de Software" },
      { "id": "018f4f2a-3c1b-7d2e-9a4f-a00000000001", "type": "publication", "label": "Aprendizagem de máquina aplicada à educação" }
    ],
    "edges": [
      { "id": "018f4f2a-3c1b-7d2e-9a4f-1b2c3d4e5f60-018f4f2a-3c1b-7d2e-9a4f-bbbbbbbbbbbb", "source": "018f4f2a-3c1b-7d2e-9a4f-1b2c3d4e5f60", "target": "018f4f2a-3c1b-7d2e-9a4f-bbbbbbbbbbbb", "label": "facultyMemberIn" },
      { "id": "018f4f2a-3c1b-7d2e-9a4f-bbbbbbbbbbbb-018f4f2a-3c1b-7d2e-9a4f-000000000001", "source": "018f4f2a-3c1b-7d2e-9a4f-bbbbbbbbbbbb", "target": "018f4f2a-3c1b-7d2e-9a4f-000000000001", "label": "organizationalUnitOf" },
      { "id": "018f4f2a-3c1b-7d2e-9a4f-1b2c3d4e5f60-018f4f2a-3c1b-7d2e-9a4f-111111111111", "source": "018f4f2a-3c1b-7d2e-9a4f-1b2c3d4e5f60", "target": "018f4f2a-3c1b-7d2e-9a4f-111111111111", "label": "hasKnowledgeArea" },
      { "id": "018f4f2a-3c1b-7d2e-9a4f-1b2c3d4e5f60-018f4f2a-3c1b-7d2e-9a4f-a00000000001", "source": "018f4f2a-3c1b-7d2e-9a4f-1b2c3d4e5f60", "target": "018f4f2a-3c1b-7d2e-9a4f-a00000000001", "label": "hasPublication" }
    ]
  }
}
```

Regras:

- Nós: `professor` (`id`, `type`, `label` com o nome completo), `organizational_unit` (`id`, `type`, `label` com o acrônimo, ex. `DAINF`, com fallback para o nome), `organization` (`id`, `type`, `label`), `knowledge_area` (`id`, `type`, `label`), `tcc_theme` (`id`, `type`, `label` com o título), `publication` (`id`, `type`, `label` com o título; sem título usa o ID) e `availability` (`id` do registro, `type`, `label` com o status `available|unavailable`). O acrônimo vem de `vivo:abbreviation`, materializado pelo graph-writer a partir do cadastro (a reconciliação converge os dados existentes). Nós não carregam FKs nem campos redundantes; as relações vão nas arestas.
- Arestas (`id = <source>-<target>`, deduplicadas): professor→unidade (`facultyMemberIn`, `bussola:facultyMemberIn`), unidade→organização (`organizationalUnitOf`, `bussola:organizationalUnitOf`), professor→área (`hasKnowledgeArea`, `bussola:hasKnowledgeArea`), professor→tema (`hasTccTheme`, `bussola:hasTccTheme`), professor→publicação (`hasPublication`, `brcris:hasPublication`) e professor→disponibilidade (`hasAvailability`, `vivo:relatedBy`). O objeto completo da disponibilidade (período e temas) e das publicações (`details`, `category`, `year`, `doi`) está no `/list`.
- Tudo que aparece nos filtros também aparece no grafo: cada `knowledge_area`, `organization` e `organizational_unit` filtrado vira um nó (com `label`/`name`/`path`/`abbreviation` resolvidos no Fuseki; sem `label` usa o próprio ID), mesmo sem resultados na página — exceto `organizational_unit` sem docentes interligados, que é omitido (a unidade entra somente quando há docente lotado nela ou em unidade descendente). Vínculos verificados no grafo ligam o resultado ao filtro: área da página→área selecionada (`broader`, `skos:broader`) e unidade da página→organização/unidade selecionada (`organizationalUnitOf`). Auto-vínculos são omitidos (o nó já está ligado por outra aresta).
- Só relação direta: ancestrais `skos:broader` das áreas da página NÃO são incluídos como nós extras; o `/graph` traz só `hasKnowledgeArea` direto (já podado para folhas) mais os vínculos com o filtro.
- Listas sempre presentes; `[]` quando vazio (nunca `null`/`404`).

### Erros

Corpo:

```json
{ "error": "mensagem" }
```

| Status | Quando |
|---|---|
| `400 Bad Request` | UUID, booleano, `page` ou `page_size` inválido; `publication.title` com mais de 200 caracteres; `publication.year.min`/`max` fora de 1900–ano atual ou `min > max`; `theme.count.min`/`max` inválido ou `min > max`; `sort`/`order` inválidos; parâmetro não repetível repetido; mais de 20 áreas/organizações/unidades. |
| `503 Service Unavailable` | Fuseki indisponível, credenciais inválidas, resposta malformada ou status 5xx do grafo; Postgres indisponível ou extensão/índice BM25 ausente na consulta de `publication.title`. |
| `504 Gateway Timeout` | Timeout da consulta SPARQL, do cliente HTTP ou da consulta BM25 no Postgres. |
| `500 Internal Server Error` | Erro inesperado ou consulta rejeitada pelo Fuseki por bug interno. |

Apenas erros de entrada expõem a mensagem detalhada; indisponibilidade,
timeout e erros inesperados devolvem a mensagem padrão do status HTTP.

## Exemplos `curl`

```bash
# Múltiplas áreas (OR) — vale para /list e /graph
curl --get 'http://localhost:8080/search/v1/list' \
  --data-urlencode 'knowledge_area=018f4f2a-3c1b-7d2e-9a4f-111111111111' \
  --data-urlencode 'knowledge_area=018f4f2a-3c1b-7d2e-9a4f-222222222222'

# Grafo pronto para o Reagraph
curl --get 'http://localhost:8080/search/v1/graph' \
  --data-urlencode 'knowledge_area=018f4f2a-3c1b-7d2e-9a4f-111111111111'

# Somente professores disponíveis
curl --get 'http://localhost:8080/search/v1' --data-urlencode 'available=true'

# Professores indisponíveis ou sem registro no período
curl --get 'http://localhost:8080/search/v1' --data-urlencode 'available=false'

# Organização + unidades (OR) + paginação
curl --get 'http://localhost:8080/search/v1' \
  --data-urlencode 'organization=018f4f2a-3c1b-7d2e-9a4f-000000000001' \
  --data-urlencode 'organizational_unit=018f4f2a-3c1b-7d2e-9a4f-aaaaaaaaaaaa' \
  --data-urlencode 'organizational_unit=018f4f2a-3c1b-7d2e-9a4f-bbbbbbbbbbbb' \
  --data-urlencode 'page=1' \
  --data-urlencode 'page_size=20'

# Docentes com match no título de publicação (BM25, ordem por relevância)
curl --get 'http://localhost:8080/search/v1/list' \
  --data-urlencode 'publication.title=dados abertos'

# Docentes com publicação no intervalo de anos (SPARQL, AND com os demais filtros)
curl --get 'http://localhost:8080/search/v1/list' \
  --data-urlencode 'publication.year.min=2020' \
  --data-urlencode 'publication.year.max=2024'

# Só o mínimo: o máximo assume o ano atual
curl --get 'http://localhost:8080/search/v1/list' \
  --data-urlencode 'publication.year.min=2020'

# Título de publicação + área + disponíveis (AND) + paginação
curl --get 'http://localhost:8080/search/v1' \
  --data-urlencode 'publication.title=aprendizagem de máquina' \
  --data-urlencode 'knowledge_area=018f4f2a-3c1b-7d2e-9a4f-111111111111' \
  --data-urlencode 'available=true' \
  --data-urlencode 'page=1' \
  --data-urlencode 'page_size=20'

# Grafo com nós publication e arestas hasPublication
curl --get 'http://localhost:8080/search/v1/graph' \
  --data-urlencode 'publication.title=dados abertos'

# Nome do docente (sem BM25, case insensitive, ignora acentos)
curl --get 'http://localhost:8080/search/v1/list' \
  --data-urlencode 'professor.name=Maria Silva'

# Nome do tema (BM25, ordem por relevância)
curl --get 'http://localhost:8080/search/v1/list' \
  --data-urlencode 'theme.name=busca semantica'

# Filtros ricos da gestão: nome, quantidade de temas e disponibilidade
curl --get 'http://localhost:8080/search/v1/list' \
  --data-urlencode 'professor.name=Maria Silva' \
  --data-urlencode 'theme.count.min=1' \
  --data-urlencode 'theme.count.max=3' \
  --data-urlencode 'available=true'

# Ordenação por quantidade de temas (decrescente) e paginação
curl --get 'http://localhost:8080/search/v1/list' \
  --data-urlencode 'sort=theme_count' \
  --data-urlencode 'order=desc' \
  --data-urlencode 'page=1' \
  --data-urlencode 'page_size=20'

# Ordenação por disponibilidade (disponíveis primeiro)
curl --get 'http://localhost:8080/search/v1/list' \
  --data-urlencode 'sort=availability' \
  --data-urlencode 'order=desc'
```

## Configuração

| Variável | Default | Obrigatória |
|---|---|---|
| `SEARCH_FUSEKI_QUERY_URL` | `http://localhost:3030/bussola/query` | não |
| `SEARCH_FUSEKI_USERNAME` | `service` | não |
| `FUSEKI_SERVICE_PASSWORD` | vazio | sim quando `SEARCH_FUSEKI_USERNAME` não for vazio |
| `SEARCH_GRAPH` | `urn:bussola:search` | não |
| `SEARCH_TIMEOUT` | `5s` | não |
| `SEARCH_PAGE_SIZE_DEFAULT` | `20` | não |
| `SEARCH_PAGE_SIZE_MAX` | `100` | não |
| `SEARCH_ACADEMIC_TERM` | vazio | não |
| `SEARCH_PUBLICATION_TITLE_TIMEOUT` | `3s` | não |
| `SEARCH_PUBLICATION_TITLE_MAX_MATCHES` | `200` | não |
| `SEARCH_THEME_NAME_TIMEOUT` | `3s` | não |
| `SEARCH_THEME_NAME_MAX_MATCHES` | `200` | não |

`ConfigFromEnv` falha no boot apenas para configuração estruturalmente
inválida: URL inválida, timeout `<= 0`, paginação fora da faixa, grafo fora do
prefixo `urn:bussola:`, período que não seja UUID ou credencial ausente quando
`SEARCH_FUSEKI_USERNAME` está definido. O módulo **não** faz ping no Fuseki no
boot: uma indisponibilidade do grafo não impede a API de subir e é devolvida
como `503` em `/search/v1`. A consulta BM25 é executada sob demanda: se o
Postgres ou o índice estiverem indisponíveis, `publication.title` responde
`503`; um módulo montado sem pool também responde `503` quando o filtro é
usado.

`SEARCH_PUBLICATION_TITLE_TIMEOUT` limita a consulta BM25 no Postgres.
`SEARCH_PUBLICATION_TITLE_MAX_MATCHES` limita quantos professores entram na
restrição `VALUES` do SPARQL; se houver mais matches, os mais relevantes são
mantidos. O índice e a extensão são criados pela migração `0009` do módulo
`lattes` (ver `docker/postgres/README.md`).

`SEARCH_THEME_NAME_TIMEOUT` e `SEARCH_THEME_NAME_MAX_MATCHES` têm a mesma
semântica para `theme.name`. O índice BM25 é criado pela migração `0018` do
módulo `registry` (`professor_tcc_themes_title_bm25_idx`). Sem o índice ou sem
pool, `theme.name` responde `503`, como `publication.title`; `professor.name`
não usa o Postgres e continua funcionando.

`FUSEKI_SERVICE_PASSWORD` é reaproveitada do container Fuseki para não manter o
mesmo segredo em duas variáveis. O `.env.example` traz um valor de exemplo
(`change-me-service`) para desenvolvimento.

`SEARCH_ACADEMIC_TERM` (UUID de `urn:bussola:academic-term:<uuid>`) sobrepõe a
resolução automática do período letivo. Sem override, o adapter usa o(s)
período(s) vigente(s) — comparando o instante atual com
`vivo:start`/`vivo:end` — e, se não houver nenhum, o período com `vivo:end`
mais recente. A consulta usa um literal
`xsd:dateTime` derivado de um relógio injetável, não `NOW()`.

## Contrato do grafo

O módulo consulta exclusivamente a visão materializada:

```text
urn:bussola:search
```

IRIs canônicos (UUID da entidade como sufixo):

```text
urn:bussola:professor:<uuid>
urn:bussola:organization:<uuid>
urn:bussola:organizational-unit:<uuid>
urn:bussola:knowledge-area:<uuid>
urn:bussola:academic-term:<uuid>
urn:bussola:availability:<uuid>
urn:bussola:publication:<uuid>
```

As publicações são nós `bibo:Document` ligados ao professor por
`brcris:hasPublication`, com `rdfs:label` (título), `skos:definition`
(details), `bussola:category`, `bussola:year` e `bibo:doi` (os três últimos
opcionais). A consulta usa a tipagem base `bibo:Document`, que cobre as
subclasses BIBO materializadas para a categoria.

A hierarquia organizacional usa `bussola:organizationalUnitOf` (filho → pai) e
é percorrida com o caminho de propriedade `bussola:organizationalUnitOf*`. A
hierarquia de áreas usa `skos:broader` e é percorrida com
`skos:broader* ?areaSelecionada`: a área selecionada inclui suas descendentes.
A disponibilidade usa `bussola:AdvisingAvailability`,
`bussola:forAcademicTerm` e `bussola:isAvailable`; os
detalhes trazem `?availability` (IRI do registro), `?term` (período de
exibição) e `?availabilityTheme` (temas via `bussola:forTccTheme` do registro).

Estratégia de consulta (período + total + página + 5 detalhes divididos,
precedidas de uma consulta BM25 quando há `publication.title`):

1. com `publication.title`, uma consulta ao Postgres resolve o texto em
   professores ordenados por BM25 (`lattes.professor_publication`, índice
   `professor_publication_title_bm25_idx`). Os IDs viram `VALUES
   (?professor ?publicationRank)` na consulta ao grafo; sem match, o `/list`
   retorna vazio sem consultar o Fuseki e o `/graph` só resolve os nós dos
   filtros de entidade, se houver;
2. resolução do período letivo (quando não há override);
3. total de professores distintos (com `publication.year.min`/`max`, o `WHERE`
   exige `?professor brcris:hasPublication ?yearPublication .
   ?yearPublication bussola:year ?yearValue` com `FILTER(?yearValue >= min)` e
   `FILTER(?yearValue <= max)`);
4. IRIs da página, ordenados por nome, por relevância BM25
   (`?publicationRank`/`?themeRank`) ou pelo campo de `sort`
   (`?themeCount`/`?availabilityRank`, calculados em subconsultas `OPTIONAL`
   quando o filtro ou a ordenação correspondente está ativo);
5. detalhes da página em 5 consultas `VALUES ?professor` separadas
   (core, áreas, temas, disponibilidade, publicações), agrupadas em Go e com
   `publications[]` filtrado em Go para o intervalo de anos.
   A divisão elimina o produto cartesiano da consulta única (áreas × temas ×
   publicações), que com ~100 publicações por professor gerava ~6 MB para
   1 professor e ~18 MB para 5, estourando o limite de 10 MiB e devolvendo
   503. Publicações são fatiadas em lotes de 20 professores.

A query de `available=false` usa `FILTER NOT EXISTS` para o registro
verdadeiro, incluindo professores sem registro. O adapter não faz retry e
limita a resposta do Fuseki a 10 MiB.

### Fixture e teste de integração

A fixture `data/examples/search.ttl` cobre organização raiz, dois níveis de
unidades, três professores, duas áreas (uma filha da outra), dois períodos
letivos, um professor sem disponibilidade, Lattes URL presente/ausente e três
publicações (duas de um professor, uma de outro, com ano/DOI presente e
ausente). Ela deve ser carregada **somente** em um grafo temporário (nunca em
`urn:bussola:search`):

```bash
curl --fail --silent --show-error \
  -u "service:${FUSEKI_SERVICE_PASSWORD}" \
  -X PUT \
  -H "Content-Type: text/turtle" \
  --data-binary @data/examples/search.ttl \
  "http://localhost:3030/bussola/data?graph=urn:bussola:test-search"

curl --fail --silent --show-error \
  -u "service:${FUSEKI_SERVICE_PASSWORD}" \
  -X DELETE \
  "http://localhost:3030/bussola/data?graph=urn:bussola:test-search"
```

O teste de integração é opcional e é pulado sem `TEST_FUSEKI_URL`. Ele carrega
a fixture via Graph Store Protocol no grafo `urn:bussola:test-search`, fixa o
período `2026/2` e remove o grafo ao final:

```bash
cd services/api

TEST_FUSEKI_URL='http://localhost:3030/bussola' \
  FUSEKI_SERVICE_PASSWORD='change-me-service' \
  go test ./internal/search/graph -run TestFusekiIntegration -v
```

As credenciais podem ser informadas por `TEST_FUSEKI_USERNAME`/
`TEST_FUSEKI_PASSWORD` ou, por fallback, `SEARCH_FUSEKI_USERNAME`/
`FUSEKI_SERVICE_PASSWORD`. Sem senha, o teste tenta acesso anônimo e é pulado
se o Fuseki exigir autenticação.

O store BM25 também tem teste opcional contra Postgres real, pulado sem
`TEST_DB_DSN` (a extensão `pg_textsearch` precisa estar instalada no banco):

```bash
cd services/api

TEST_DB_DSN='postgres://postgres:postgres@localhost:5432/postgres' \
  go test ./internal/search/postgres -v
```

## Testes

```bash
cd services/api

go test ./...
go test -race ./...
go vet ./...
```

Os testes unitários cobrem validação de filtros (incluindo o limite de 200
caracteres de `publication.title`) e paginação, resolução BM25 → professores
com fakes, estrutura das consultas SPARQL (ordenação por rank e `VALUES` de
professores), decoder do SPARQL Results JSON (incluindo publicações), cliente
Fuseki com `httptest` (Basic Auth, status, timeout, cancelamento e limite de
corpo) e o handler HTTP. Os testes com banco cobrem match, agrupamento por
professor, ranking, limite, texto vazio e injeção/quoting.

## Limitações e próximos passos

- **Materialização:** a visão `urn:bussola:search` é produzida por um pipeline
  externo, fora do escopo deste módulo. Sem ele, o endpoint fica vazio em
  produção; a fixture cobre apenas desenvolvimento e testes.
- **Nome sem acento na ordenação:** dados antigos sem `bussola:normalizedName`
  usam o fallback `LCASE(foaf:name)` na ordenação. A visão materializada deve
  preencher o campo.
- **Cache e rate limiting:** não implementados no MVP. O endpoint é público e
  deve ser reavaliado após medição de carga e abuso.
- **Busca textual limitada ao título da publicação:** `publication.title` usa
  BM25 sobre `lattes.professor_publication(title)`; details, categoria, ano,
  DOI, busca semântica, embeddings e re-ranking (RF-06/RF-07) e
  métricas/histórico de consultas (RF-10/RF-11) ficam fora desta entrega.
- **Dependência de infraestrutura para BM25:** a imagem do Postgres precisa
  incluir `pg_textsearch` e a migração `0009` precisa ter criado a extensão e o
  índice. Sem isso, `publication.title` falha com `503`; sem o filtro, a busca
  continua funcionando.
- **Múltiplos vínculos e múltiplos períodos vigentes:** a resposta já suporta
  listas de organizações e áreas; o filtro considera todos os períodos vigentes
  e a exibição usa o mais recente. A regra de produto ainda deve ser validada.
- **Readiness:** `/readyz` continua verificando apenas o Postgres. Uma checagem
  do Fuseki pode ser adicionada depois sem alterar o contrato HTTP.
