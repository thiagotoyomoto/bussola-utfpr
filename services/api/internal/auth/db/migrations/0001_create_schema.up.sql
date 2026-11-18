-- Schema próprio do módulo `auth`. Todas as tabelas de autenticação
-- (users, user_identities, sessions, user_passwords, admin_api_keys,
-- casbin_rule) vivem aqui, sem FKs para fora do schema, para permitir a
-- extração futura para um microsserviço próprio.
CREATE SCHEMA IF NOT EXISTS auth;
