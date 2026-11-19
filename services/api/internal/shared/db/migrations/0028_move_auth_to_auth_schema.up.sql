CREATE SCHEMA IF NOT EXISTS auth;

ALTER TABLE IF EXISTS public."users" SET SCHEMA auth;
ALTER TABLE IF EXISTS public.user_identities SET SCHEMA auth;
ALTER TABLE IF EXISTS public.sessions SET SCHEMA auth;
ALTER TABLE IF EXISTS public."user_passwords" SET SCHEMA auth;
ALTER TABLE IF EXISTS public."admin_api_keys" SET SCHEMA auth;
ALTER TABLE IF EXISTS public.casbin_rule SET SCHEMA auth;
