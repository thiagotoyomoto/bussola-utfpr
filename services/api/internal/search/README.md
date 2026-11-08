# Módulo `search`

Busca pública e multicritério de docentes, consultando a visão materializada
`urn:bussola:search` no Fuseki.

## Rota

| Método | Rota | Descrição |
|---|---|---|
| `GET` | `/search` | Busca docentes por nome, área de conhecimento, disponibilidade, instituição e organização |

A rota é pública, sem autenticação (RF-05) e devolve
`{ "metadata": { "total", "page", "page_size" }, "data": [...] }`. O contrato
completo de parâmetros, resposta e erros será documentado nas próximas tasks.

## Estrutura

```text
search.go              # composição: Module, New, Register
config.go              # Config, DefaultConfig, ConfigFromEnv, Validate
domain/
  entities.go          # Filters, Professor, Organization, KnowledgeArea, Page, Result
  errors.go            # ErrInvalidInput, ErrUnavailable, ErrTimeout
  ports.go             # Graph (interface de consulta)
graph/                 # adapter Fuseki (task 04)
app/                   # normalização e caso de uso (task 05)
transport/             # handler HTTP GET /search (task 06)
```

O módulo não acessa o Postgres e não importa `registry` ou `lattes`. A
integração acontece exclusivamente pelo grafo.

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
inválida (URL, timeout, paginação, grafo, período ou credencial ausente). O
módulo não faz ping no Fuseki durante a inicialização: se o grafo estiver fora
do ar, a API sobe normalmente e `/search` responde `503`.

## Estado atual

Esqueleto da task 02. A rota já está registrada e devolve `200` com
`metadata` padrão e `data: []`; a implementação do cliente Fuseki, da
normalização/caso de uso e do parse dos filtros fica para as tasks seguintes.
