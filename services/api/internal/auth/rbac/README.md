# Pacote `rbac`

Infraestrutura RBAC do Bússola com [Casbin v2](https://github.com/casbin/casbin)
persistida no Postgres (schema `auth`, tabela `auth.casbin_rule`).

Esta etapa entrega a fundação (construção do `Enforcer`, carregamento de
policies, gestão de roles e porta `Authorizer`), a atribuição automática de
`student`/`professor` no login, a gestão manual por `admin` e o middleware
`transport.RequireRole`. Nenhuma rota de negócio passa a chamar `Enforce`
ainda.

## Modelo

`model.conf` é embutido no binário com `go:embed` e validado a cada
`NewEnforcer`:

```ini
[request_definition]
r = sub, obj, act

[policy_definition]
p = sub, obj, act

[role_definition]
g = _, _

[policy_effect]
e = some(where (p.eft == allow))

[matchers]
m = g(r.sub, p.sub) && r.obj == p.obj && r.act == p.act
```

As roles são armazenadas como grouping policies (`g`). O **subject do Casbin é
sempre `auth.users.id.String()`** (UUID estável), nunca o e-mail: o e-mail pode mudar
de classe (`student` ↔ `professor`) sem alterar a identidade.

Roles conhecidas: `guest`, `student`, `professor`, `tcc-professor`,
`coordinator` e `admin`. `guest` representa a ausência de usuário autenticado e
**não é persistida**.

## Atribuição de roles

No login (OIDC ou senha local), `BaseRoleForEmail` normaliza o e-mail com
`lower(trim)` e aplica a heurística:

- `alunos.utfpr.edu.br` e subdomínios (`foo.alunos.utfpr.edu.br`) → `student`;
- demais domínios institucionais válidos (`utfpr.edu.br` e subdomínios fora de
  `alunos.*`) → `professor`.

`EnsureBaseRole` garante a base e remove a base oposta (`student` ↔
`professor`); roles manuais nunca são tocadas. `tcc-professor`, `coordinator` e
`admin` são concedidas manualmente via `/auth/v1/admin/roles/*` (exigem `admin`).

Invariantes da gestão manual:

- `tcc-professor` sempre acumula `professor` (grant implica os dois);
- revogar `professor` com `tcc-professor` ativo retorna `400`;
- a última role base (`student`/`professor`) não pode ser revogada;
- `coordinator` e `admin` acumulam com a base, sem substituí-la;
- `guest` não é atribuível nem persistida.

## Middleware HTTP

`transport.RequireRole(role)` reutiliza o `authenticate` (Bearer antes de
sessão) e devolve `401` sem autenticação ou `403` sem a role. Ele é aplicado
somente aos endpoints `/auth/v1/admin/roles/*`. As rotas de `registry`, `lattes`,
`search` e `/auth/v1/admin/api-key*` permanecem sem `Enforce`, preservando o
comportamento anterior. O helper é o ponto de evolução para uma matriz
`p, role, obj, act` futura.

## Criação da tabela `auth.casbin_rule` — decisão

A tabela é criada pelo baseline versionado
`internal/auth/db/migrations/0007_create_casbin_rule.up.sql` (e movida para
bancos existentes por `shared/0028_move_auth_to_auth_schema`), com DDL
idêntico ao do antigo `gtoxlili/pgx-adapter` para não divergir do histórico:

- `id INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY`;
- `ptype TEXT NOT NULL`;
- `v0`…`v5 TEXT NOT NULL`;
- índice único `uk_casbin_rule (ptype, v0, v1, v2, v3, v4, v5)`.

Escolhemos a migration como fonte de verdade porque ambientes de produção podem
restringir DDL ao usuário da aplicação. O adapter próprio (`adapter.go`)
**não executa CREATE TABLE**: ele opera sobre `auth.casbin_rule` com SQL
schema-qualificado e sanitizado, usando `ON CONFLICT DO NOTHING` nas escritas
para idempotência sob concorrência.

```bash
just api migrate up
```

## Uso

```go
enforcer, err := rbac.NewEnforcer(ctx, pool) // mesmo pool da API
if err != nil {
    return err
}

subject := user.ID.String()
_ = enforcer.Grant(ctx, subject, rbac.RoleStudent)
roles, _ := enforcer.RolesFor(ctx, subject)
ok, _ := enforcer.HasRole(ctx, subject, rbac.RoleStudent)
_ = enforcer.Revoke(ctx, subject, rbac.RoleStudent)
```

`Grant` e `Revoke` são idempotentes. `AutoSave` está habilitado: cada alteração
é persistida imediatamente na tabela `auth.casbin_rule` e sobrevive a um novo
`NewEnforcer`/`LoadPolicy`.

## Concorrência

O pacote usa `casbin.SyncedEnforcer`, que protege leituras e escritas em memória
com `sync.RWMutex`. O adapter grava com `ON CONFLICT DO NOTHING`, portanto
concessões concorrentes da mesma role convergem para uma única linha.

## Compatibilidade com as colunas fixas do adapter

O schema exige que **toda** regra tenha exatamente 6 campos (`v0..v5`). O modelo deste
projeto, porém, usa 3 campos em `p` (`sub, obj, act`) e 2 em `g` (`_, _`). Para
não divergir do schema `v0..v5` versionado na migration, `policyAdapter`
(`adapter.go`) implementa o SQL diretamente sobre `auth.casbin_rule` e:

- preenche as colunas restantes com string vazia ao gravar (`Grant`, `Revoke`,
  `SavePolicy`);
- recorta a linha lida para a quantidade de campos do modelo ao carregar
  (`LoadPolicy`), para que `HasGroupingPolicy`/`GetRolesForUser` continuem
  consistentes após um reload.

O schema do banco permanece exatamente o da migration; a
normalização ocorre apenas no limite Go ↔ banco.

## Bootstrap do primeiro `admin`

Em banco zerado ninguém consegue chamar os endpoints `/auth/v1/admin/roles/*`.
`AUTH_ADMIN_EMAILS` (lista separada por vírgula) é lida no boot de `cmd/api` e,
para cada e-mail **já existente** em `auth.users`, garante `g, <auth.users.id>, admin` de
forma idempotente. E-mails ausentes apenas aparecem no log: o bootstrap nunca
cria usuários. E-mails fora dos domínios permitidos são recusados antes de
qualquer consulta.

A alternativa de emergência, sem reiniciar a API, é criar a conta local com
`cmd/auth-passwd` e inserir a grouping policy via `psql`:

```sql
INSERT INTO auth.casbin_rule (ptype, v0, v1, v2, v3, v4, v5)
VALUES ('g', '<uuid-do-usuario>', 'admin', '', '', '', '')
ON CONFLICT DO NOTHING;
```

O subject é `auth.users.id.String()`, nunca o e-mail. Reinicie a API para recarregar
o `Enforcer` em memória.

Para auditar as grouping policies:

```bash
psql "$DATABASE_URL" -c "SELECT * FROM auth.casbin_rule WHERE ptype = 'g' ORDER BY v0, v1;"
```

As colunas `v2..v5` ficam vazias nesta etapa; a DDL completa é `id`, `ptype` e
`v0..v5`, com índice único em `(ptype, v0..v5)`.

## Testes de integração

Precisam de um Postgres com as migrations aplicadas. O teste trunca
`auth.casbin_rule` e fica desligado sem `TEST_DB_DSN`:

```bash
TEST_DB_DSN='postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable' \
    go test ./internal/auth/rbac -run TestPostgres
```
