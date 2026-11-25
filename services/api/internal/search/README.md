# Módulo `search`

Busca pública e multicritério de docentes. O módulo consulta a visão
materializada `urn:bussola:search` no Fuseki e expõe `GET /search/v1` via
subrouters chi (`/search` -> `/v1`) no roteador compartilhado
(`internal/httpapi`).

O módulo segue a arquitetura modular do serviço:

```text
search.go              # composição: Module, New, Mount, Routes (chi)
config.go              # Config, DefaultConfig, ConfigFromEnv, Validate
domain/
  entities.go          # Filters, Professor, Organization, KnowledgeArea, Page, Result
  errors.go            # ErrInvalidInput, ErrUnavailable, ErrTimeout
  ports.go             # Graph (interface de consulta)
app/
  service.go           # validação e orquestração da porta Graph (normalização em internal/graph_events)
graph/
  fuseki.go            # cliente HTTP SPARQL (POST, Basic Auth, timeout, limite de corpo)
  query.go             # builder das consultas (período, total, página, detalhes)
  result.go            # decoder do SPARQL Results JSON e agrupamento em Go
  integration_test.go  # teste opcional contra Fuseki real (TEST_FUSEKI_URL)
transport/
  handler.go           # GET /search/v1/list e GET /search/v1/graph
```

O módulo não acessa o Postgres e não importa `registry` ou `lattes`. A
integração acontece exclusivamente pelo grafo.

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
| `page` | inteiro | não | não | Página, começando em `1`. Default: `1`. |
| `page_size` | inteiro | não | não | Itens por página, entre `1` e `SEARCH_PAGE_SIZE_MAX`. Default: `20`. |

Regras de combinação e validação:

- Parâmetros diferentes são combinados com **AND**; `knowledge_area`,
  `organization` e `organizational_unit` repetidos são combinados com **OR**.
- `organization` e `organizational_unit` podem ser usados juntos: o professor precisa
  satisfazer as duas árvores.
- `knowledge_area`, `organization` e `organizational_unit` aceitam apenas UUIDs
  canônicos. IRIs, slugs, caminhos e texto livre retornam `400`.
- Parâmetros não repetíveis (`available`,
  `page`, `page_size`) rejeitam repetição com `400`.
- Parâmetros desconhecidos são ignorados nesta versão.
- `page` deve ser `>= 1`; `page_size` deve estar entre `1` e
  `SEARCH_PAGE_SIZE_MAX`. Valores fora da faixa retornam `400`.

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
      "available": true,
      "max_students": 3,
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
- `max_students`: `null` quando não há disponibilidade registrada.
- `availability`: objeto com o registro do período de exibição (`id` do
  `urn:bussola:availability:<uuid>`, `academic_term_id`, `status` em
  `available|unavailable` derivado de `bussola:isAvailable`, `available` e
  `theme_ids` vinculados ao registro) ou `null` sem registro. `status`
  `unavailable` cobre tanto o indisponível explícito quanto o `not_informed`
  do cadastro, que o grafo materializa como `false`.
- `organizations`: lista para suportar mais de um vínculo; cada item traz a
  unidade (`id`/`name`) e a organização raiz
  (`institution_id`/`institution_name`).
- `knowledge_areas`: áreas vinculadas ao professor. Com filtro `knowledge_area`,
  só as áreas selecionadas e suas descendentes (mesma semântica do filtro);
  áreas de outros ramos nem são buscadas. Sem filtro, todas as áreas do
  professor. Os ancestrais aparecem como nós no grafo de filtros (`/graph`).
- `themes`: só os temas de TCC vinculados ao `availability` do período de
  exibição (`theme_ids` do registro). Temas do professor fora do registro
  atual não são retornados; sem registro, a lista é `[]`.
- `lattes_url`: opcional; omitido quando não existe no grafo.

Ordenação: nome normalizado ascendente (`bussola:normalizedName`, com fallback
para `LCASE(foaf:name)`) e, como desempate estável, o IRI/UUID do professor.
Isso evita repetir ou pular registros na paginação quando há nomes iguais.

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
      { "id": "018f4f2a-3c1b-7d2e-9a4f-111111111111", "type": "knowledge_area", "label": "Engenharia de Software" }
    ],
    "edges": [
      { "id": "018f4f2a-3c1b-7d2e-9a4f-1b2c3d4e5f60-018f4f2a-3c1b-7d2e-9a4f-bbbbbbbbbbbb", "source": "018f4f2a-3c1b-7d2e-9a4f-1b2c3d4e5f60", "target": "018f4f2a-3c1b-7d2e-9a4f-bbbbbbbbbbbb", "label": "facultyMemberIn" },
      { "id": "018f4f2a-3c1b-7d2e-9a4f-bbbbbbbbbbbb-018f4f2a-3c1b-7d2e-9a4f-000000000001", "source": "018f4f2a-3c1b-7d2e-9a4f-bbbbbbbbbbbb", "target": "018f4f2a-3c1b-7d2e-9a4f-000000000001", "label": "organizationalUnitOf" },
      { "id": "018f4f2a-3c1b-7d2e-9a4f-1b2c3d4e5f60-018f4f2a-3c1b-7d2e-9a4f-111111111111", "source": "018f4f2a-3c1b-7d2e-9a4f-1b2c3d4e5f60", "target": "018f4f2a-3c1b-7d2e-9a4f-111111111111", "label": "hasKnowledgeArea" }
    ]
  }
}
```

Regras:

- Nós: `professor` (`id`, `type`, `label` com o nome completo), `organizational_unit` (`id`, `type`, `label` com o acrônimo, ex. `DAINF`, com fallback para o nome), `organization` (`id`, `type`, `label`), `knowledge_area` (`id`, `type`, `label`), `tcc_theme` (`id`, `type`, `label` com o título) e `availability` (`id` do registro, `type`, `label` com o status `available|unavailable`). O acrônimo vem de `vivo:abbreviation`, materializado pelo graph-writer a partir do cadastro (a reconciliação converge os dados existentes). Nós não carregam FKs nem campos redundantes; as relações vão nas arestas.
- Arestas (`id = <source>-<target>`, deduplicadas): professor→unidade (`facultyMemberIn`, `bussola:facultyMemberIn`), unidade→organização (`organizationalUnitOf`, `bussola:organizationalUnitOf`), professor→área (`hasKnowledgeArea`, `bussola:hasKnowledgeArea`), professor→tema (`subject`, `dcterms:subject`) e professor→disponibilidade (`hasAvailability`, `vivo:relatedBy`). O objeto completo da disponibilidade (período e temas) está no `/list`.
- Tudo que aparece nos filtros também aparece no grafo: cada `knowledge_area`, `organization` e `organizational_unit` filtrado vira um nó (com `label`/`name`/`path`/`abbreviation` resolvidos no Fuseki; sem `label` usa o próprio ID), mesmo sem resultados na página. Vínculos verificados no grafo ligam o resultado ao filtro: área da página→área selecionada (`broader`, `skos:broader`) e unidade da página→organização/unidade selecionada (`organizationalUnitOf`). Auto-vínculos são omitidos (o nó já está ligado por outra aresta).
- Ancestrais de áreas: cada área da página tem seus ancestrais `skos:broader` incluídos como nós `knowledge_area`, com arestas diretas `broader` para o pai (`Computação` acima de `Sistemas de Informação`, e assim por diante até a raiz). Nós da página não são duplicados.
- Listas sempre presentes; `[]` quando vazio (nunca `null`/`404`).

### Erros

Corpo:

```json
{ "error": "mensagem" }
```

| Status | Quando |
|---|---|
| `400 Bad Request` | UUID, booleano, `page` ou `page_size` inválido; parâmetro não repetível repetido; mais de 20 áreas/organizações/unidades. |
| `503 Service Unavailable` | Fuseki indisponível, credenciais inválidas, resposta malformada ou status 5xx do grafo. |
| `504 Gateway Timeout` | Timeout da consulta SPARQL ou do cliente HTTP. |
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

`ConfigFromEnv` falha no boot apenas para configuração estruturalmente
inválida: URL inválida, timeout `<= 0`, paginação fora da faixa, grafo fora do
prefixo `urn:bussola:`, período que não seja UUID ou credencial ausente quando
`SEARCH_FUSEKI_USERNAME` está definido. O módulo **não** faz ping no Fuseki no
boot: uma indisponibilidade do grafo não impede a API de subir e é devolvida
como `503` em `/search/v1`.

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
```

A hierarquia organizacional usa `bussola:organizationalUnitOf` (filho → pai) e
é percorrida com o caminho de propriedade `bussola:organizationalUnitOf*`. A
hierarquia de áreas usa `skos:broader` e é percorrida com
`skos:broader* ?areaSelecionada`: a área selecionada inclui suas descendentes.
A disponibilidade usa `bussola:AdvisingAvailability`,
`bussola:forAcademicTerm`, `bussola:isAvailable` e `bussola:maxStudents`; os
detalhes trazem `?availability` (IRI do registro), `?term` (período de
exibição) e `?availabilityTheme` (temas via `dcterms:subject` do registro).

Estratégia de consulta (até quatro idas ao Fuseki):

1. resolução do período letivo (quando não há override);
2. total de professores distintos;
3. IRIs da página, ordenados por nome;
4. detalhes da página via `VALUES ?professor`, agrupados em Go.

A query de `available=false` usa `FILTER NOT EXISTS` para o registro
verdadeiro, incluindo professores sem registro. O adapter não faz retry e
limita a resposta do Fuseki a 10 MiB.

### Fixture e teste de integração

A fixture `data/examples/search.ttl` cobre organização raiz, dois níveis de
unidades, três professores, duas áreas (uma filha da outra), dois períodos
letivos, um professor sem disponibilidade e Lattes URL presente/ausente. Ela
deve ser carregada **somente** em um grafo temporário (nunca em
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

## Testes

```bash
cd services/api

go test ./...
go test -race ./...
go vet ./...
```

Os testes unitários cobrem validação de filtros e
paginação, estrutura das consultas SPARQL, decoder do
SPARQL Results JSON, cliente Fuseki com `httptest` (Basic Auth, status, timeout,
cancelamento e limite de corpo) e o handler HTTP.

## Limitações e próximos passos

- **Materialização:** a visão `urn:bussola:search` é produzida por um pipeline
  externo, fora do escopo deste módulo. Sem ele, o endpoint fica vazio em
  produção; a fixture cobre apenas desenvolvimento e testes.
- **Nome sem acento na ordenação:** dados antigos sem `bussola:normalizedName`
  usam o fallback `LCASE(foaf:name)` na ordenação. A visão materializada deve
  preencher o campo.
- **Cache e rate limiting:** não implementados no MVP. O endpoint é público e
  deve ser reavaliado após medição de carga e abuso.
- **Busca textual livre, semântica, embeddings, BM25 e re-ranking**
  (RF-06/RF-07) e métricas/histórico de consultas (RF-10/RF-11) estão fora do
  escopo desta entrega.
- **Múltiplos vínculos e múltiplos períodos vigentes:** a resposta já suporta
  listas de organizações e áreas; o filtro considera todos os períodos vigentes
  e a exibição usa o mais recente. A regra de produto ainda deve ser validada.
- **Readiness:** `/readyz` continua verificando apenas o Postgres. Uma checagem
  do Fuseki pode ser adicionada depois sem alterar o contrato HTTP.
