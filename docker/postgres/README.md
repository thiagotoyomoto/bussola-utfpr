# Postgres do projeto (pg_textsearch / BM25)

O serviço `postgresql` do `compose.yaml` usa uma imagem própria
(`docker/postgres/Dockerfile`) baseada em `postgres:18-trixie`, em vez da
variante alpine, porque a extensão [`pg_textsearch`](https://github.com/timescale/pg_textsearch)
(Timescale, ranking BM25) é distribuída pelo repositório PGDG como pacote
Debian (`postgresql-18-pg-textsearch`). A variante alpine não empacota a
extensão.

## Imagem

O `Dockerfile`:

- parte de `postgres:18-trixie` (a variante normal já vem com o repositório
  `apt.postgresql.org` configurado);
- instala `postgresql-18-pg-textsearch`, fixado em `1.6.0-1.pgdg13+1`
  (`ARG PG_TEXTSEARCH_VERSION`), versão validada neste projeto;
- confere no build que `pg_textsearch.so` e `pg_textsearch.control` existem.

Para atualizar a extensão, troque `PG_TEXTSEARCH_VERSION` no `Dockerfile`
(consulte a lista do PGDG em
`https://apt.postgresql.org/pub/repos/apt/dists/trixie-pgdg/main/binary-amd64/Packages.gz`,
pacote `postgresql-18-pg-textsearch`) e reconstrua:

```sh
podman-compose build postgresql   # ou: docker compose build postgresql
podman-compose up -d postgresql   # ou: docker compose up -d postgresql
```

## Preload

`pg_textsearch` precisa estar em `shared_preload_libraries` (exige restart do
servidor). A diretiva fica em
[`conf.d/10-pg_stat_statements.conf`](conf.d/10-pg_stat_statements.conf) e lista
as duas bibliotecas:

```conf
shared_preload_libraries = 'pg_stat_statements,pg_textsearch'
```

Mantenha as duas juntas: `conf.d` é lido em ordem alfabética e a última
atribuição de `shared_preload_libraries` vence.

## Habilitar a extensão

Em cada banco que for usar BM25 (o `POSTGRES_DB`, por padrão `postgres`):

```sql
CREATE EXTENSION IF NOT EXISTS pg_textsearch;
SELECT extname, extversion FROM pg_extension WHERE extname = 'pg_textsearch';
```

A migração `0009` do módulo `lattes` (plano `search-publications`) faz esse
`CREATE EXTENSION` e cria o índice BM25 da tabela de publicações. Para validar
a imagem antes da migração, rode o comando acima manualmente.

## Sintaxe validada (pg_textsearch 1.6.0)

Validado em 2026-11-26 com PostgreSQL 18.7 na imagem deste diretório.

### Índice

`text_config` é obrigatório e aponta para uma configuração de busca textual do
Postgres. `k1` e `b` são opcionais (defaults `1.2` e `0.75`).

```sql
CREATE INDEX professor_publication_title_bm25_idx
ON lattes.professor_publication
USING bm25 (title)
WITH (text_config = 'portuguese', k1 = 1.2, b = 0.75);
```

- O access method é `bm25`; o índice é criado sobre a coluna de texto.
- Para títulos em português, `text_config = 'portuguese'` (o stemmer é o do
  Postgres, igual ao usado na consulta). Ajuste o valor na migração se o
  projeto preferir `simple`/`english`.
- Crie o índice depois da carga inicial (build é mais barato em lote).

### Consulta e ranking

O operador é `<@>`; ele devolve o **score BM25 negativo**, então `ORDER BY`
ascendente coloca os mais relevantes primeiro (`LIMIT` usa top-k).

```sql
SELECT id, professor_id, title
FROM lattes.professor_publication
WHERE title <@> 'computação gênero' < 0
ORDER BY title <@> 'computação gênero'
LIMIT 20;
```

Pontos confirmados na versão instalada:

- Linhas sem nenhum termo da consulta recebem score `0`; por isso o filtro
  `WHERE title <@> ... < 0` é necessário para retornar **somente** matches.
  Com esse filtro o plano continua sendo `Index Scan using ...` do índice BM25
  (`Filter: (... <@> ...) < 0`), confirmado com `EXPLAIN`.
- Para nomear o índice explicitamente (necessário em PL/pgSQL, índices
  parciais e consultas preparadas/dinâmicas), use `to_bm25query(texto, indice)`:

  ```sql
  SELECT id, title <@> to_bm25query('computação gênero', 'professor_publication_title_bm25_idx') AS score
  FROM lattes.professor_publication
  WHERE title <@> to_bm25query('computação gênero', 'professor_publication_title_bm25_idx') < 0
  ORDER BY title <@> to_bm25query('computação gênero', 'professor_publication_title_bm25_idx')
  LIMIT 20;
  ```

- Em tabelas pequenas o planner pode preferir `Seq Scan` com score avulso
  (standalone scoring); para conferir o índice em desenvolvimento use
  `SET enable_seqscan = off;` antes do `EXPLAIN`.
- O filtro textual é por termos do `text_config`; não é `ILIKE`/substring.
  Para comportamento booleano (`@@ to_tsquery`) o `default_text_search_config`
  da sessão precisa casar com o `text_config` do índice.

Exemplo de validação executado com os 111 títulos reais da tabela (tabela
temporária de teste, sem tocar na tabela de produção):

```text
score                | título
-9.029638290405273   | Dados Abertos Conectados e a Tomada de Decisão
-9.029638290405273   | Dados Abertos Conectados na Tomada de Decisão
-7.02643346786499    | Garantindo a Qualidade de Dados na Fusão de Dados Conectados: ...
```

Consulta usada: `ORDER BY title <@> 'dados abertos conectados'` com
`WHERE title <@> 'dados abertos conectados' < 0`, `LIMIT 5`.

## Troca de imagem e dados existentes

O volume `postgresql-data` é montado em `/var/lib/postgresql` e o `PGDATA` é
`/var/lib/postgresql/18/docker` tanto na imagem alpine quanto na Debian. Os
dados de desenvolvimento são preservados ao recriar o container com a nova
imagem — **não** remova o volume:

```sh
podman-compose up -d --build postgresql
# nunca: podman-compose down -v  /  podman volume rm bussola_postgresql-data
```

O `docker/postgres/postgresql.conf` e o `conf.d/` vão copiados para dentro da
imagem (`/etc/postgresql/`, ver `Dockerfile`), por isso a tag da imagem
corresponde ao config testado e não há bind mount desses arquivos
(ver `compose.yaml`). Só o `init/` continua montado
(`/docker-entrypoint-initdb.d`).
