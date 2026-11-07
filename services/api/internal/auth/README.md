# Módulo `auth`

Login OIDC com Google, desenhado para aceitar outros provedores sem mudar o
caso de uso.

## Rotas

| Método | Rota | Descrição |
|---|---|---|
| `GET` | `/auth/{provider}/login` | Gera `state`/`nonce`/PKCE e redireciona ao provedor |
| `GET` | `/auth/{provider}/callback` | Troca o `code`, valida o `id_token`, faz upsert e cria a sessão |
| `GET` | `/auth/me` | Retorna o usuário da sessão |
| `POST` | `/auth/logout` | Destrói a sessão |

Para Google: `/auth/google/login` e `/auth/google/callback`.

## Camadas

```text
domain/      User, Identity, erros e portas (interfaces)
app/         Service: Begin/Complete/CurrentUser/Logout (só depende de domain)
provider/    Registry + OIDC genérico (Google é configuração)
policy/      EmailDomains (@utfpr.edu.br e subdomínios)
session/     SessionManager com scs + pgxstore (tabela `sessions` no Postgres)
store/       UserRepository Postgres (users + user_identities)
transport/   Handlers HTTP, cookies e redirects
```

A dependência aponta sempre para dentro: `transport` → `app` → `domain`.
`provider`, `store` e `session` implementam portas de `domain`; `app` não conhece
nenhum deles.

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

A rota passa a ser `/auth/meu-idp/login`.

### Não-OIDC

Implemente `domain.Provider` e passe como argumento extra em `auth.New`:

```go
module, err := auth.New(ctx, cfg, users, sessions, meuProvider)
```

## Identidade

- `users` é a identidade local (`id`, `email`, `name`, `picture_url`).
- `user_identities` guarda o vínculo `(provider, provider_user_id)`.
- No Google, `provider_user_id` é o claim **`sub`**; o e-mail é apenas um
  snapshot e não serve como chave de login.

## Sessão

A sessão é server-side no Postgres, via `scs` + `pgxstore`:

- tabela `sessions(token, data, expiry)` (migration `0003_create_sessions`);
- `Lifetime` absoluto e `IdleTimeout` deslizante (default `8h`);
- `HashTokenInStore=true`: o banco guarda o SHA-256 do token, não o token puro;
- `Cookie.Persist=false`: cookie de navegador (sem `Expires`/`Max-Age`); o
  "lembrar de mim" fica para a fase de remember-me;
- `RenewToken` no login (anti-fixation) e `Destroy` no logout;
- o middleware `sessions.LoadAndSave` envolve o mux inteiro em `cmd/api`.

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

`APP_BASE_URL` não é mais lida do ambiente; é montada como
`HTTP_SCHEMA + "://" + HTTP_DOMAIN + ":" + HTTP_PORT + HTTP_PREFIX`.
O domínio de e-mail permitido é fixo em `utfpr.edu.br` no composition root.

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

## Limitações atuais

- O cookie de pending login (state/nonce/verifier) não é assinado; ele é
  `HttpOnly`, `SameSite=Lax`, curto (5 min) e `Secure` quando configurado.
- `POST /auth/logout` não tem CSRF token (impacto baixo, mas deve entrar no
  hardening).
- Testes de integração com Postgres real ainda não existem; `store` e `session`
  devem ser cobertos com Testcontainers.

## Migrations

As migrations ficam em `internal/shared/db/migrations` e são aplicadas
**separadamente** da aplicação; o `cmd/api` não executa migrations no boot.

> `just api migrate` sem argumentos lista as ações; com argumentos, executa o
> CLI `golang-migrate`.

```bash
just api migrate              # lista as ações
just api migrate up           # aplica migrations pendentes
just api migrate up 1         # aplica 1 migration
just api migrate down         # desfaz 1 migration
just api migrate down -all    # desfaz todas
just api migrate version      # versão atual
just api migrate force 3      # limpa estado dirty marcando versão 3
just api migrate goto 2       # vai para a versão 2
```

Para instalar o CLI:

```bash
go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@v4.20.1

"$(go env GOPATH)/bin/migrate" \
  -path internal/shared/db/migrations \
  -database "postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
  up
```

- Tabela de controle: `schema_migrations`.
- Para uma migration nova, adicione `NNNN_nome.up.sql` e `NNNN_nome.down.sql`
  em `migrations/`.
- Se uma migration falhar, a versão fica *dirty*; corrija e use
  `migrate force <versão>` se necessário.

O recipe usa o CLI `golang-migrate` instalado no `GOPATH`. Para instalá-lo:

```bash
go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@v4.20.1
```

- Tabela de controle: `schema_migrations`.
- Para uma migration nova, adicione `NNNN_nome.up.sql` e `NNNN_nome.down.sql`
  em `migrations/`.
- Se uma migration falhar, a versão fica *dirty*; corrija e use
  `migrate force <versão>` se necessário.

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
