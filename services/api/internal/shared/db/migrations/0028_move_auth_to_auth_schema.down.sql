-- Rollback da separação do schema `auth`: devolve as tabelas para
-- `public`. Uso emergencial; o baseline standalone em
-- `internal/auth/db/migrations` continua apontando para `auth.*`.
ALTER TABLE IF EXISTS auth."users" SET SCHEMA public;
ALTER TABLE IF EXISTS auth.user_identities SET SCHEMA public;
ALTER TABLE IF EXISTS auth.sessions SET SCHEMA public;
ALTER TABLE IF EXISTS auth."user_passwords" SET SCHEMA public;
ALTER TABLE IF EXISTS auth."admin_api_keys" SET SCHEMA public;
ALTER TABLE IF EXISTS auth.casbin_rule SET SCHEMA public;

DROP SCHEMA IF EXISTS auth;
