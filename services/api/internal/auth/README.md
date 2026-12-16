# Módulo `auth`

Autenticação com duas entradas que compartilham a mesma sessão server-side:

- OIDC com Google (`/auth/v1/google/*`), desenhado para aceitar outros provedores
  sem mudar o caso de uso;
- e-mail e senha para contas **provisionadas por administrador**
  (`POST /auth/password/login`), sem auto-cadastro.

Endpoints autenticados aceitam cookie de sessão (`scs`) ou
`Authorization: Bearer <api_key>` (API Keys administrativas).

## Rotas

| Método | Rota | Autenticação | Descrição |
|---|---|---|---|
| `GET` | `/auth/v1/{provider}/login` | pública | Gera `state`/`nonce`/PKCE e redireciona ao provedor |
| `GET` | `/auth/v1/{provider}/callback` | pública | Troca o `code`, valida o `id_token`, faz upsert e cria a sessão |
| `POST` | `/auth/v1/password/login` | pública | Autentica conta local; `200` com o usuário ou `401` genérico |
| `GET` | `/auth/v1/me` | cookie ou Bearer | Retorna o usuário autenticado e suas roles ordenadas |
| `GET` | `/auth/v1/roles/me` | pública | Retorna as roles do usuário corrente; sem autenticação responde `guest` |
| `POST` | `/auth/v1/logout` | cookie | Destrói a sessão |
| `POST` | `/auth/v1/admin/api-key` | cookie ou Bearer | Emite uma API Key; o segredo aparece **uma única vez** |
| `GET` | `/auth/v1/admin/api-key` | cookie ou Bearer | Lista as keys do usuário, sem hash nem segredo |
| `DELETE` | `/auth/v1/admin/api-key/{id}` | cookie ou Bearer | Revoga (soft-delete) uma key do próprio usuário |
| `GET` | `/auth/v1/admin/roles?user_id=UUID` | admin | Lista as roles do usuário alvo, ordenadas |
| `POST` | `/auth/v1/admin/roles/grant` | admin | Concede uma role manual ou base ao usuário alvo |
| `POST` | `/auth/v1/admin/roles/revoke` | admin | Revoga uma role respeitando as invariantes |
| `POST` | `/auth/v1/admin/users` | admin | Cria usuário com senha e role inicial |

Para Google: `/auth/v1/google/login` e `/auth/v1/google/callback`.

`POST /auth/password/login` só é registrado quando `AUTH_PASSWORD_ENABLED=true`.
As rotas `/auth/v1/admin/api-key*` só existem quando o módulo recebe um
`domain.ApiKeyRepository` (no `cmd/api`, o store Postgres). Google continua
**obrigatório** nesta etapa: o módulo exige ao menos um provedor.

### Login com e-mail e senha

```http
POST /auth/password/login
Content-Type: application/json
Cache-Control: no-store

{"email":"admin@utfpr.edu.br","password":"<senha>"}
```

Sucesso (`200`) devolve o mesmo corpo mínimo de `/auth/v1/me` (incluindo as roles
ordenadas) e cria a sessão via `scs` (com `RenewToken` anti-fixation):

```json
{"id":"...","email":"admin@utfpr.edu.br","name":"Admin","roles":["admin","professor"]}
```

Falhas:

- `400` para JSON inválido, mais de um valor JSON no corpo, e-mail vazio ou
  senha vazia;
- `401` **genérico** (`{"error":"Unauthorized"}`) para e-mail inexistente,
  conta sem senha, senha incorreta ou e-mail fora da política. O motivo nunca é
  revelado e **nenhuma sessão é criada** na falha.

O e-mail é normalizado com `lower(trim(email))`; a política `@utfpr.edu.br`
(e subdomínios) continua valendo. Contas locais são criadas por administrador e
consideradas verificadas.

### Vínculo com o docente (`ProfessorLookup` / `ProfessorUserLinker`)

Usuários com role `professor` (inclusive via `tcc-professor`) têm o e-mail
institucional consultado no registry a cada login OIDC ou por senha. O auth
**não acessa as tabelas do registry** e não guarda o vínculo: usa as interfaces
`contracts.ProfessorLookup` e `contracts.ProfessorUserLinker`
(`internal/contracts`), implementadas pelo cliente HTTP `ProfessorHTTPClient`.

1. `GET /registry/v1/professor/by-email?email=...` localiza o docente ativo;
2. `POST /registry/v1/professor/{professor_id}/user` com
   `{"user_id":"..."}` grava o vínculo em `registry.professor_user`
   (propriedade do registry; `user_id` é UUID opaco sem FK cross-schema).

- `404` (`contracts.ErrProfessorNotFound`) na busca não bloqueia o login: o
  usuário continua sem vínculo.
- Conflito de vínculo (`409` → `contracts.ErrProfessorUserConflict`) ou outras
  falhas abortam o login sem criar sessão.
- Apenas e-mails de `utfpr.edu.br`/subdomínios fazem a busca; contas padrão de
  desenvolvimento (`@bussolautfpr.com.br`) são ignoradas.

A URL interna do registry é configurável por `REGISTRY_API_URL`; vazio usa
`http://127.0.0.1:<HTTP_PORT>`.

### API Keys administrativas

As keys são destinadas a usuários de e-mail/senha, que por convenção de uso são
`admin` e costumam ser acessados por outras interfaces, não pelo login do
front-end. O vínculo é apenas `auth.admin_api_keys.user_id -> auth.users(id)`;
**não há
constraint de perfil no banco nem escopos por key** — a key herda o acesso do
usuário dono.

Criação (`POST /auth/admin/api-key`, `201`):

```json
{"name":"integracao","description":"opcional","expires_at":null}
```

- `name` é obrigatório (trim; vazio → `400`);
- `description` e `expires_at` aceitam `null`; sem `expires_at` a key não expira;
- a resposta inclui `token` (formato `bussola_<base64url>`), exibido **somente
  nessa resposta**;
- o banco guarda apenas o SHA-256 (`token_hash`) e um prefixo curto
  (`token_prefix`) para identificação;
- somente contas locais com senha podem emitir keys; usuário autenticado apenas
  por Google recebe `403`.

Listagem (`GET /auth/admin/api-key`, `200`):

```json
{"api_keys":[{"id":"...","name":"integracao","description":"opcional","token_prefix":"bussola_ab12cd34","expires_at":null,"revoked_at":null,"created_at":"...","last_used_at":null}]}
```

A listagem inclui revogadas (histórico) e **nunca** expõe `token_hash` nem o
segredo. Revogação (`DELETE /auth/admin/api-key/{id}`, `204`) é idempotente e
só atinge keys do próprio usuário; key de outro dono ou inexistente responde
`404`.

O middleware de autenticação tenta `Authorization: Bearer` **antes** do cookie.
Se o cabeçalho estiver presente, ele precisa ser uma key válida: key
desconhecida, expirada (`expires_at` no passado) ou revogada
(`revoked_at` preenchido) responde `401` genérico, **sem fallback** para o
cookie. `last_used_at` é atualizado no uso bem-sucedido.

## Roles e RBAC (Casbin)

As roles do Bússola vivem no Casbin, persistidas na tabela `auth.casbin_rule` do
Postgres (baseline `internal/auth/db/migrations/0007_create_casbin_rule`,
movida para o schema por `shared/0028`), e **não** na tabela `auth.users`. O
subject de toda grouping policy é sempre `auth.users.id.String()` (UUID estável),
nunca o e-mail.

| Role | Origem | Persistida? |
|---|---|---|
| `guest` | ausência de sessão/Bearer válido | **não** |
| `student` | auto no 1º login se sem roles (`alunos.utfpr.edu.br`), depois manual | sim (`g, <uuid>, student`) |
| `professor` | auto no 1º login se sem roles (`utfpr.edu.br`), depois manual | sim (`g, <uuid>, professor`) |
| `tcc-professor` | gestão manual por `admin` | sim |
| `coordinator` | gestão manual por `admin` | sim |
| `admin` | gestão manual por `admin` ou `AUTH_ADMIN_EMAILS` | sim |

### Atribuição inicial no login

No login (Google/OIDC ou senha local), se o usuário não tiver nenhuma role em
`auth.casbin_rule`, a base é derivada do domínio (`alunos.utfpr.edu.br` →
`student`, demais `utfpr.edu.br` → `professor`) e concedida via `Grant`.

Se o usuário já tiver qualquer role, o login não altera nada: edições manuais
via `/auth/v1/admin/roles/*` ou `psql` persistem. `guest` nunca é gravada em
`auth.casbin_rule`.

### Contrato de `/auth/v1/me` e `/auth/v1/roles/me`

`GET /auth/me` (cookie ou Bearer) devolve os campos existentes mais `roles`, um
array **ordenado lexicograficamente**:

```json
{
  "id": "00000000-0000-0000-0000-000000000001",
  "email": "aluno@alunos.utfpr.edu.br",
  "name": "Aluno",
  "picture_url": "https://...",
  "roles": ["student"]
}
```

`GET /auth/roles/me` é público: sem autenticação responde `200` com
`{"roles":["guest"]}`; autenticado devolve as roles persistidas, também
ordenadas. Sempre devolve lista não nula.

### Gestão manual (`/auth/v1/admin/roles/*`)

Todas as rotas exigem um chamador com `admin` (cookie ou Bearer). Sem
autenticação → `401`; autenticado sem `admin` → `403`; corpo inválido, role
desconhecida/`guest` ou violação de invariante → `400`; usuário alvo
inexistente → `404`.

```http
GET /auth/admin/roles?user_id=00000000-0000-0000-0000-000000000001
```

```http
POST /auth/admin/roles/grant
Content-Type: application/json

{"user_id":"00000000-0000-0000-0000-000000000001","role":"tcc-professor"}
```

```http
POST /auth/admin/roles/revoke
Content-Type: application/json

{"user_id":"00000000-0000-0000-0000-000000000001","role":"coordinator"}
```

As duas operações devolvem `200` com `{"user_id":"...","roles":[...]}` já
ordenado. Invariantes aplicadas pelo caso de uso:

- conceder `tcc-professor` garante também `professor`;
- revogar `professor` enquanto `tcc-professor` existir retorna `400`;
- nunca é possível revogar a última role base (`student`/`professor`);
- `coordinator` e `admin` são independentes e acumulam com a base;
- revogar role ausente é no-op idempotente.

O primeiro `admin` em banco vazio vem de `AUTH_ADMIN_EMAILS` (seção
[Bootstrap do primeiro `admin`](#bootstrap-do-primeiro-admin-auth_admin_emails)).
`guest` não é atribuível.

### Criação de usuário (`POST /auth/v1/admin/users`)

Exige `admin` (cookie ou Bearer). Sem autenticação → `401`; sem `admin` → `403`.

```http
POST /auth/v1/admin/users
Content-Type: application/json

{"name":"Novo Aluno","email":"novo@alunos.utfpr.edu.br","password":"<12+ caracteres>","role":"student"}
```

Sucesso (`201`):

```json
{"user_id":"...","email":"novo@alunos.utfpr.edu.br","name":"Novo Aluno","roles":["student"]}
```

Regras: e-mail `lower(trim)` dentro de `@utfpr.edu.br`; senha com mínimo de 12
runas (mesma regra do `cmd/auth-passwd`); `role` em
`student|professor|tcc-professor|coordinator|admin` (`guest` → `400`);
`tcc-professor` implica `professor`. E-mail já existente → `409`; corpo inválido
→ `400`. A conta local é criada em `auth.users` + `auth.user_passwords` e já sai
com a role concedida em `auth.casbin_rule`, pronta para `POST /auth/v1/password/login`.

### `model.conf`, `auth.casbin_rule` e auditoria

O modelo RBAC é embutido no binário (`internal/auth/rbac/model.conf`) e usa
estas definições:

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

A tabela `auth.casbin_rule` tem `ptype` e as colunas fixas `v0..v5` (todas `TEXT NOT
NULL`):

| Coluna | Conteúdo nesta etapa |
|---|---|
| `ptype` | `'g'` para grouping policy (roles); `'p'` para policy de recurso/ação (ainda vazia) |
| `v0` | `auth.users.id.String()` |
| `v1` | role (`student`, `professor`, `tcc-professor`, `coordinator`, `admin`) |
| `v2`..`v5` | string vazia (reservadas para `obj`/`act` do modelo `p`) |

Para auditar as roles concedidas:

```bash
psql "$DATABASE_URL" -c "SELECT * FROM auth.casbin_rule WHERE ptype = 'g' ORDER BY v0, v1;"
```

Exemplo de saída:

```text
 id | ptype |                  v0                  |       v1       | v2 | v3 | v4 | v5
----+-------+--------------------------------------+----------------+----+----+----+----
  1 | g     | 00000000-0000-0000-0000-000000000001 | admin          |    |    |    |
  2 | g     | 00000000-0000-0000-0000-000000000001 | professor      |    |    |    |
  3 | g     | 00000000-0000-0000-0000-000000000002 | student        |    |    |    |
```

### Middleware `Authenticate` / `RequireRole`

`auth.Module.Authenticate()` expõe o middleware de autenticação (Bearer antes do
cookie) para rotas de outros módulos; além do usuário do domínio do auth, ele
propaga `contracts.AuthenticatedUser` no contexto (usado pelo registry em
`GET /registry/v1/professor/by-user`).

### Middleware `RequireRole`

`transport.RequireRole(role)` compõe o `authenticate` existente (Bearer antes
da sessão) com a checagem `HasRole` do `Authorizer`: `401` sem autenticação,
`403` sem a role. Nesta etapa ele é aplicado **somente** a
`/auth/v1/admin/roles/*`; `registry`, `lattes`, `search` e
`/auth/v1/admin/api-key*` continuam sem `Enforce`, preservando os status atuais. O
helper fica como ponto de evolução para uma matriz `p, role, obj, act` futura.

## Camadas

```text
domain/      User, Identity, ApiKey, erros e portas (interfaces)
app/         Service (login OIDC/senha) e ApiKeyService (Bearer/gestão)
provider/    Registry + OIDC genérico (Google é configuração)
policy/      EmailDomains (@utfpr.edu.br e subdomínios)
rbac/        Enforcer Casbin + Authorizer (roles em auth.casbin_rule)
hash/        Argon2id (PHC) atrás de domain.PasswordHasher
provision/   Provisionamento administrativo de contas locais
session/     SessionManager com scs + pgxstore (tabela `auth.sessions`)
store/       Postgres: auth.users, auth.user_identities, auth.user_passwords e auth.admin_api_keys
transport/   Handlers HTTP, middleware Bearer, cookies e redirects
```

A dependência aponta sempre para dentro: `transport` → `app` → `domain`.
`provider`, `hash`, `provision`, `store` e `session` implementam portas de
`domain`; `app` não conhece nenhum deles.

## Como adicionar outro provedor

### OIDC

Basta acrescentar outro `auth.ProviderConfig` em `auth.Config.Providers`:

```go
{
    Name:     "meu-idp",
    Issuer:   "https://idp.example.com",
    ClientID: "...",
    Scopes:   []string{"openid", "email", "profile"},
}
```

A rota passa a ser `/auth/v1/meu-idp/login`.

### Não-OIDC

Implemente `domain.Provider` e passe como argumento extra em `auth.New`:

```go
module, err := auth.New(ctx, cfg, users, sessions, meuProvider)
```

## Identidade

- `auth.users` é a identidade local (`id`, `email`, `name`, `picture_url`).
- `auth.user_identities` guarda o vínculo `(provider, provider_user_id)` do OIDC.
- `auth.user_passwords` guarda o hash Argon2id de contas locais (1:1 com `auth.users`).
  Contas Google simplesmente não têm linha nessa tabela.
- No Google, `provider_user_id` é o claim **`sub`**; o e-mail é apenas um
  snapshot e não serve como chave de login.
- `auth.admin_api_keys` guarda as API Keys (`token_hash`, `token_prefix`,
  `expires_at`, `revoked_at`, `last_used_at`), ligadas por FK a `auth.users`.

## Senhas

- Algoritmo Argon2id com parâmetros OWASP por padrão: memória 64 MiB (`65536`
  KiB), 3 iterações, paralelismo 4, salt de 16 bytes e chave de 32 bytes.
- O hash é persistido no formato PHC
  (`$argon2id$v=19$m=65536,t=3,p=4$<salt>$<key>`); a verificação usa
  `crypto/subtle` e devolve um erro genérico.
- A senha em claro existe apenas em memória durante o provisionamento/login e
  nunca é logada.
- Complexidade mínima no provisionamento: **12 caracteres** (runas).

## Sessão

A sessão é server-side no Postgres, via `scs` + `pgxstore`:

- tabela `auth.sessions(token, data, expiry)` (baseline `internal/auth/db/migrations/0004`,
  movida por `shared/0028`);
- `Lifetime` absoluto e `IdleTimeout` deslizante (default `8h`);
- `HashTokenInStore=true`: o banco guarda o SHA-256 do token, não o token puro;
- `Cookie.Persist=false`: cookie de navegador (sem `Expires`/`Max-Age`); o
  "lembrar de mim" fica para a fase de remember-me;
- `RenewToken` no login (anti-fixation) e `Destroy` no logout;
- o middleware `sessions.LoadAndSave` envolve o mux inteiro em `cmd/api`;
- login Google e login por senha compartilham a mesma sessão/cookie.

O `pgxstore` mantém um goroutine de limpeza de sessões expiradas (5 min);
`SCS.Close()` o encerra no shutdown.

## Variáveis de ambiente (`cmd/api`)

| Variável | Default |
|---|---|
| `HTTP_SCHEMA` | `http` |
| `HTTP_DOMAIN` | `localhost` |
| `HTTP_PORT` | `8080` |
| `HTTP_PREFIX` | vazio (se preenchido, deve começar com `/`, ex.: `/api/v1`) |
| `DATABASE_DEFAULT_HOST` | `localhost` |
| `DATABASE_DEFAULT_PORT` | `5432` |
| `DATABASE_DEFAULT_DATABASE` | `postgres` |
| `DATABASE_DEFAULT_USERNAME` | `postgres` |
| `DATABASE_DEFAULT_PASSWORD` | `postgres` |
| `AUTH_SESSION_TTL` | `8h` |
| `AUTH_SESSION_IDLE_TIMEOUT` | igual a `AUTH_SESSION_TTL` |
| `AUTH_SESSION_COOKIE_NAME` | `bussola_session` |
| `AUTH_SESSION_COOKIE_SECURE` | `false` |
| `AUTH_PROVIDER_GOOGLE_CLIENT_ID` | obrigatório |
| `AUTH_PROVIDER_GOOGLE_CLIENT_SECRET` | obrigatório |
| `AUTH_POST_LOGIN_URL` | `/` (destino do navegador após login Google; em dev cross-origin aponte para o front, ex.: `http://localhost:5173/`) |
| `AUTH_POST_ERROR_URL` | `/login` (destino após erro no callback; em dev aponte para o front, ex.: `http://localhost:5173/login`) |
| `AUTH_PASSWORD_ENABLED` | `true` |
| `AUTH_PASSWORD_ARGON2_MEMORY` | `65536` (KiB; 64 MiB) |
| `AUTH_PASSWORD_ARGON2_TIME` | `3` (iterações) |
| `AUTH_PASSWORD_ARGON2_THREADS` | `4` (paralelismo) |
| `AUTH_ADMIN_EMAILS` | vazio (lista separada por vírgula) |
| `REGISTRY_API_URL` | vazio (usa `http://127.0.0.1:<HTTP_PORT>`; URL interna da API do registry para o `ProfessorLookup`) |
| `DEFAULT_USERS_CREATION_ENABLED` | `false` |

Observações:

- `AUTH_PROVIDER_GOOGLE_CLIENT_ID`/`SECRET` continuam **obrigatórios** mesmo com
  o login por senha habilitado.
- O `cmd/api` lê os `AUTH_PASSWORD_ARGON2_*` ao montar o hasher; a verificação
  usa os parâmetros gravados no próprio hash PHC. O provisionamento
  (`cmd/auth-passwd`) grava com os defaults OWASP. Mudar as variáveis não
  invalida hashes existentes.
- `APP_BASE_URL` não é mais lida do ambiente; é montada como
  `HTTP_SCHEMA + "://" + HTTP_DOMAIN + ":" + HTTP_PORT + HTTP_PREFIX`.
- O domínio de e-mail permitido é fixo em `utfpr.edu.br` no composition root.

### Arquivo `.env`

O `just` carrega o `.env` da raiz do repositório automaticamente e exporta as
variáveis para os recipes. Para subir a API:

```bash
just api run
```

O recipe executa `cd services/api && go run ./cmd/api`. Para rodar sem `just`,
exporte o `.env` no shell antes:

```bash
set -a
. ./.env
set +a
cd services/api && go run ./cmd/api
```

## Provisionamento administrativo

Não existe auto-cadastro: contas de e-mail/senha são criadas ou atualizadas por
um administrador com o comando `cmd/auth-passwd` (recipe `passwd`).

```bash
# interativo: pede a senha sem eco e confirma
just api passwd admin@utfpr.edu.br

# define também o nome exibido
just api passwd admin@utfpr.edu.br "Admin"

# automação: a primeira linha do STDIN é a senha
printf '%s\n' "$SENHA" | just api passwd admin@utfpr.edu.br
```

Comportamento:

- o e-mail é obrigatório, normalizado para minúsculas e validado contra a
  política `utfpr.edu.br`;
- a senha é sempre lida do STDIN (nunca por flag), deve ter no mínimo 12
  caracteres e não é logada;
- se o usuário não existir, ele é criado; se existir, o hash é atualizado. A
  operação é idempotente;
- contas locais são consideradas verificadas e, por convenção de uso, são
  `admin`; não há tabela/constraint de perfil nesta etapa;
- uso direto: `go run ./cmd/auth-passwd --email <email> [--name <nome>] [--dsn <dsn>]`.
  Sem `--dsn`, o comando usa `DATABASE_URL` ou `DATABASE_DEFAULT_*`.

### Bootstrap do primeiro `admin` (`AUTH_ADMIN_EMAILS`)

Em um banco novo ninguém possui `admin`, então os endpoints de gestão manual
ficam inacessíveis. O boot resolve esse deadlock com a variável
`AUTH_ADMIN_EMAILS`: uma lista separada por vírgula, normalizada com
`lower(trim)`, com entradas vazias e duplicatas ignoradas.

```bash
AUTH_ADMIN_EMAILS='admin@utfpr.edu.br, coordenacao@utfpr.edu.br' just api run
```

Para cada e-mail configurado o boot:

1. recusa e-mails fora de `utfpr.edu.br`/subdomínios (mesma política do login);
2. busca a conta existente em `auth.users` por e-mail canônico;
3. se existir, garante `g, <auth.users.id>, admin` de forma idempotente e registra
   a concessão no log;
4. se não existir, apenas registra no log — **nenhum usuário é criado**.

O bootstrap não derruba a API por e-mail ausente ou falha de concessão; o
problema fica visível no log com o e-mail afetado, sem hashes ou tokens. Rodar
o boot novamente não duplica linhas em `auth.casbin_rule`.

### Usuários padrão (`DEFAULT_USERS_CREATION_ENABLED`)

Quando `DEFAULT_USERS_CREATION_ENABLED=true`, o boot cria — de forma idempotente
e apenas se o e-mail ainda não existir — uma conta local com senha para cada
role atribuível (`student`, `professor`, `tcc-professor`, `coordinator` e
`admin`). O e-mail segue `<role>@bussolautfpr.com.br` e a senha é o próprio nome
da role em minúsculas. `tcc-professor` também recebe `professor`; `guest` não é
uma conta real e não é criado. Usuários já existentes não têm senha nem roles
alteradas. O domínio `bussolautfpr.com.br` é aceito pelo login por senha.

### Alternativa de emergência (`cmd/auth-passwd` + `psql`)

Se for necessário conceder `admin` sem reiniciar a API ou sem usar
`AUTH_ADMIN_EMAILS`:

```bash
# 1. cria/atualiza a conta local (senha lida do STDIN, nunca logada)
just api passwd admin@utfpr.edu.br

# 2. lê o UUID canônico da conta
psql "$DATABASE_URL" -c "SELECT id, email FROM auth.\"users\" WHERE lower(email) = 'admin@utfpr.edu.br';"

# 3. concede admin diretamente na grouping policy (idempotente)
psql "$DATABASE_URL" -c "
INSERT INTO auth.casbin_rule (ptype, v0, v1, v2, v3, v4, v5)
VALUES ('g', '<uuid-do-usuario>', 'admin', '', '', '', '')
ON CONFLICT DO NOTHING;
"
```

O `subject` do Casbin é sempre o UUID (`auth.users.id`), nunca o e-mail. Depois de
um grant manual, reinicie a API (ou aguarde um novo `LoadPolicy`) para que o
`Enforcer` em memória reflita a linha. Para auditar:

```bash
psql "$DATABASE_URL" -c "SELECT * FROM auth.casbin_rule WHERE ptype = 'g' ORDER BY v0, v1;"
```

## Verificação fim a fim (`curl`)

Pré-requisitos: Postgres no ar, migrations aplicadas e API rodando.

```bash
podman-compose up -d postgresql      # ou docker compose up -d postgresql
just api migrate up                   # aplica até a 0023
just api passwd admin@utfpr.edu.br    # informe uma senha com 12+ caracteres
just api run                          # em outro terminal
```

Nos comandos abaixo, ajuste `API`, `EMAIL` e a senha:

```bash
API=http://localhost:8080
EMAIL=admin@utfpr.edu.br
COOKIE=/tmp/bussola.cookies
```

### AC1 — login por senha + `/auth/v1/me` com cookie

```bash
curl -i -c "$COOKIE" \
  -H 'Content-Type: application/json' \
  -d "{\"email\":\"$EMAIL\",\"password\":\"<senha>\"}" \
  "$API/auth/v1/password/login"          # 200 + Set-Cookie: bussola_session

curl -i -b "$COOKIE" "$API/auth/v1/me"   # 200 com id/email/name
```

### AC2 — credencial inválida retorna `401` genérico

```bash
# senha errada
curl -sS -o /dev/null -w '%{http_code}\n' \
  -H 'Content-Type: application/json' \
  -d "{\"email\":\"$EMAIL\",\"password\":\"errada\"}" \
  "$API/auth/v1/password/login"          # 401

# e-mail inexistente: mesma resposta, sem enumerar
curl -sS -o /dev/null -w '%{http_code}\n' \
  -H 'Content-Type: application/json' \
  -d '{"email":"nao-existe@utfpr.edu.br","password":"errada"}' \
  "$API/auth/v1/password/login"          # 401
```

Confirme também que a falha não cria sessão (nenhum `Set-Cookie` de sessão na
resposta).

### AC8/AC9 — Bearer válido, inválido, expirado e revogado

```bash
KEY_JSON=$(curl -sS -b "$COOKIE" \
  -H 'Content-Type: application/json' \
  -d '{"name":"teste-e2e","description":"verificação"}' \
  "$API/auth/v1/admin/api-key")
TOKEN=$(printf '%s' "$KEY_JSON" | jq -r .token)
KEY_ID=$(printf '%s' "$KEY_JSON" | jq -r .id)

# AC8: Bearer válido sem cookie
curl -i -H "Authorization: Bearer $TOKEN" "$API/auth/v1/me"   # 200

# AC9: token desconhecido
curl -sS -o /dev/null -w '%{http_code}\n' \
  -H 'Authorization: Bearer bussola_invalida' "$API/auth/v1/me"  # 401

# AC9: token expirado (a criação aceita expires_at no passado)
EXPIRED_JSON=$(curl -sS -b "$COOKIE" \
  -H 'Content-Type: application/json' \
  -d '{"name":"expirada","expires_at":"2020-01-01T00:00:00Z"}' \
  "$API/auth/v1/admin/api-key")
EXPIRED_TOKEN=$(printf '%s' "$EXPIRED_JSON" | jq -r .token)
curl -sS -o /dev/null -w '%{http_code}\n' \
  -H "Authorization: Bearer $EXPIRED_TOKEN" "$API/auth/v1/me"   # 401

# listagem não expõe hash/segredo
curl -sS -b "$COOKIE" "$API/auth/v1/admin/api-key" | jq

# AC9: revogada (soft-delete) deixa de autenticar
curl -i -X DELETE -b "$COOKIE" "$API/auth/v1/admin/api-key/$KEY_ID"  # 204
curl -sS -o /dev/null -w '%{http_code}\n' \
  -H "Authorization: Bearer $TOKEN" "$API/auth/v1/me"                 # 401
```

### Logout

```bash
curl -i -X POST -b "$COOKIE" -c "$COOKIE" "$API/auth/v1/logout"  # 204
curl -sS -o /dev/null -w '%{http_code}\n' -b "$COOKIE" "$API/auth/v1/me"  # 401
```

### AC3 — Google inalterado

```bash
curl -sS -D - -o /dev/null "$API/auth/v1/google/login" | grep -i '^location:'
# 302 para https://accounts.google.com/... e Set-Cookie: bussola_oauth=...
```

O callback continua exigindo o cookie de pending e o `state`; nenhuma rota
Google foi alterada.

### AC6/AC7 — escopo e testes

```bash
git status --porcelain services/web   # saída vazia
just api test
just api test-race
```

Há ainda testes de integração opcionais do store de API Keys, desligados por
padrão e que **truncam as tabelas de auth**; use um banco dedicado:

```bash
TEST_DB_DSN='postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable' \
  go test ./internal/auth/store -run TestPostgres
```

### Cobertura dos critérios

| Critério | Como verificar |
|---|---|
| AC1 | login por senha `200` + `/auth/v1/me` com cookie `200` |
| AC2 | senha errada e e-mail inexistente retornam `401` idênticos e sem sessão |
| AC3 | `/auth/v1/google/login` continua redirecionando ao Google com pending cookie |
| AC4 | banco guarda apenas hash Argon2id em `auth.user_passwords`; respostas/logs sem senha |
| AC5 | não há rota pública de criação de conta; só `cmd/auth-passwd` |
| AC6 | `git status --porcelain services/web` vazio |
| AC7 | `just api test` e `just api test-race` verdes |
| AC8 | `/auth/v1/me` com `Authorization: Bearer` e sem cookie retorna `200` |
| AC9 | Bearer desconhecido/expirado/revogado retorna `401` |
| AC10 | `POST /auth/admin/api-key` exige `name`, aceita `null`, devolve `token` uma vez |
| AC11 | múltiplas keys por usuário; listagem sem hash/segredo |
| AC12 | schema de `auth.admin_api_keys` tem só FK `user_id -> auth.users(id)`, sem constraint de `admin` |

## Limitações desta etapa

- **Sem auto-cadastro**: não existe endpoint público de criação de conta; apenas
  provisionamento administrativo.
- **Sem recuperação/redefinição de senha** por e-mail, token ou perguntas.
- **Sem troca de senha pelo usuário logado**; a senha só muda via
  provisionamento administrativo.
- **Sem lockout progressivo, rate-limit dedicado, CAPTCHA ou 2FA/MFA**, e sem
  expiração forçada de senha.
- O fluxo Google/OIDC permanece obrigatório e inalterado.
- API Keys não têm escopos/permissões granulares nem rotação automática; a key
  herda o acesso do usuário dono.
- O RBAC desta etapa não aplica `Enforce(obj, act)` às rotas de negócio
  (`registry`, `lattes`, `search` e `/auth/v1/admin/api-key*`). A gestão de roles
  em `/auth/v1/admin/roles/*` é a única checagem nova; a matriz `p, role, obj, act`
  permanece vazia para um plano futuro.
- A emissão de keys é restrita a contas locais com senha; usuários apenas
  Google recebem `403` ao tentar criar.
- Inalterado nesta etapa (hardening pré-existente): o cookie de pending login
  (state/nonce/verifier) não é assinado; ele é `HttpOnly`, `SameSite=Lax`,
  curto (5 min) e `Secure` quando configurado. `POST /auth/logout` também não
  tem CSRF token (impacto baixo, mas deve entrar no hardening).

## Migrations

As tabelas do módulo vivem no schema próprio `auth` (`auth.users`,
`auth.user_identities`, `auth.sessions`, `auth.user_passwords`,
`auth.admin_api_keys`, `auth.casbin_rule`), sem FKs para fora do schema —
todas as FKs internas apontam para `auth.users`, e `auth.casbin_rule.v0`
guarda `auth.users.id` como texto (referência lógica, sem FK). Isso permite
extrair o módulo para um microsserviço próprio.

Dois chains, aplicados **separadamente** da aplicação (`cmd/api` não executa
migrations no boot):

- `internal/shared/db/migrations` (controle `schema_migrations`): chain
  principal; `0028_move_auth_to_auth_schema` cria o schema `auth` e move as
  tabelas de `public` (dados preservados).
- `internal/auth/db/migrations` (controle `auth.schema_migrations`, dentro do
  schema do módulo):
  baseline standalone do módulo (`0001` schema + `0002..0007` tabelas com
  `CREATE TABLE IF NOT EXISTS auth.*`). No monólito é idempotente (no-op
  após a 0028); em um futuro microsserviço cria tudo do zero.

> `just api migrate` sem argumentos lista as ações; com argumentos, executa o
> CLI `golang-migrate`.

```bash
just api migrate              # lista as ações
just api migrate up           # shared up + auth up (ordem obrigatória)
just api shared migrate up 1  # aplica 1 migration do shared
just api auth migrate up       # aplica pendências do auth
just api auth migrate version  # versão do chain auth
just api migrate down         # desfaz 1 migration do shared
just api migrate force 3       # limpa estado dirty marcando versão 3 (shared)
```

Para instalar o CLI:

```bash
go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@v4.20.1

"$(go env GOPATH)/bin/migrate" \
  -path internal/shared/db/migrations \
  -database "postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
  up
"$(go env GOPATH)/bin/migrate" \
  -path internal/auth/db/migrations \
  -database "postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable&x-migrations-table=\"auth\".\"schema_migrations\"&x-migrations-table-quoted=1" \
  up
```

- Tabelas de controle: `schema_migrations` (shared, no `public`) e
  `auth.schema_migrations` (auth, dentro do schema do módulo — não compartilhada).
- Antes de qualquer comando do chain auth (exceto `create`), o bootstrap
  `go run ./db/ensure` garante o schema e a tabela de versão e move o estado
  legado de `public.auth_schema_migrations`, uma única vez.
- Para uma migration nova do módulo, adicione `NNNN_nome.up.sql` e
  `NNNN_nome.down.sql` em `internal/auth/db/migrations/` (ou use
  `just api auth migrate create <nome>` dentro do módulo); para tabelas fora
  do módulo, em `internal/shared/db/migrations/`.
- Se uma migration falhar, a versão fica *dirty*; corrija e use
  `migrate [shared|auth] force <versão>` se necessário.

## Desenvolvimento

```bash
just api run    # go run ./cmd/api
just api dev    # hot reload com air
just api build  # binário estático em bin/api
just api test
just api test-race
```

O `just api dev` usa o `.air.toml` em `services/api`: ele compila `./cmd/api`
para `tmp/api`, observa arquivos `.go` e reinicia o processo a cada alteração.
`air` está disponível no `devenv.nix` (`pkgs.air`).

## Testes

```bash
# da raiz do repo
just api test

# ou diretamente
cd services/api
go test ./internal/auth/...
go test -race ./internal/auth/...
```
