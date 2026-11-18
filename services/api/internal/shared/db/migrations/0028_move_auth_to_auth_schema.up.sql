-- Separa as tabelas do módulo `auth` em schema próprio (`auth`), sem
-- nenhuma FK para fora do schema. Todas as FKs internas passam a apontar
-- para `auth.users`; não havia FKs cruzadas com tabelas de outros módulos
-- (verificado em 0001/0002/0021/0022), então nenhum constraint precisa ser
-- removido além da requalificação do schema.
--
-- Isso permite extrair o módulo para um microsserviço próprio no futuro:
-- o baseline standalone vive em `internal/auth/db/migrations` e recria
-- estas mesmas tabelas com `CREATE TABLE IF NOT EXISTS auth.*`.
--
-- Ordem de aplicação (ver scripts/migrate.sh): primeiro o chain shared
-- (0001..0028), depois o chain auth (0001..0007, idempotente via
-- IF NOT EXISTS). Neste ponto as tabelas ainda estão em `public` (criadas
-- por 0001/0002/0003/0021/0022/0023), então o ALTER move os dados.
CREATE SCHEMA IF NOT EXISTS auth;

ALTER TABLE IF EXISTS public."users" SET SCHEMA auth;
ALTER TABLE IF EXISTS public.user_identities SET SCHEMA auth;
ALTER TABLE IF EXISTS public.sessions SET SCHEMA auth;
ALTER TABLE IF EXISTS public."user_passwords" SET SCHEMA auth;
ALTER TABLE IF EXISTS public."admin_api_keys" SET SCHEMA auth;
ALTER TABLE IF EXISTS public.casbin_rule SET SCHEMA auth;
