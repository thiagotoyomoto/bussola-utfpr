-- Separa as tabelas do módulo `registry` em schema próprio (`registry`),
-- sem nenhuma FK para fora do schema. Todas as FKs internas passam a apontar
-- para `registry.*`; não havia FKs cruzadas com tabelas de outros módulos,
-- então nenhum constraint precisa ser removido além da requalificação do
-- schema.
--
-- Isso permite extrair o módulo para um microsserviço próprio no futuro:
-- o baseline standalone vive em `internal/registry/db/migrations` e recria
-- estas mesmas tabelas com `CREATE TABLE IF NOT EXISTS registry.*`.
--
-- Ordem de aplicação (ver scripts/migrate.sh): primeiro o chain shared
-- (0001..0031), depois os chains auth, lattes e registry (idempotentes via
-- IF NOT EXISTS). Neste ponto as tabelas ainda estão em `public` (criadas
-- por 0016/0017/0018/0019/0020/0030), então o ALTER move os dados.
CREATE SCHEMA IF NOT EXISTS registry;

ALTER TABLE IF EXISTS public."organization" SET SCHEMA registry;
ALTER TABLE IF EXISTS public."organizational_unit_type" SET SCHEMA registry;
ALTER TABLE IF EXISTS public."organizational_unit" SET SCHEMA registry;
ALTER TABLE IF EXISTS public."academic_terms" SET SCHEMA registry;
ALTER TABLE IF EXISTS public."professors" SET SCHEMA registry;
ALTER TABLE IF EXISTS public."professor_tcc_availability" SET SCHEMA registry;
ALTER TABLE IF EXISTS public."professor_tcc_themes" SET SCHEMA registry;
ALTER TABLE IF EXISTS public."knowledge_area" SET SCHEMA registry;
