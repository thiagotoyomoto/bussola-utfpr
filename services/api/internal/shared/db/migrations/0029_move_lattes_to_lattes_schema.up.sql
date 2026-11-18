-- Separa as tabelas do módulo `lattes` em schema próprio (`lattes`), sem
-- nenhuma FK para fora do schema. Todas as FKs internas passam a apontar
-- para `lattes.*`; não havia FKs cruzadas com tabelas de outros módulos
-- (professor_id é apenas referência lógica, sem constraint), então nenhum
-- constraint precisa ser removido além da requalificação do schema.
--
-- Isso permite extrair o módulo para um microsserviço próprio no futuro:
-- o baseline standalone vive em `internal/lattes/db/migrations` e recria
-- estas mesmas tabelas com `CREATE TABLE IF NOT EXISTS lattes.*`.
--
-- Ordem de aplicação (ver scripts/migrate.sh): primeiro o chain shared
-- (0001..0029), depois os chains auth e lattes (idempotentes via
-- IF NOT EXISTS). Neste ponto as tabelas ainda estão em `public` (criadas
-- por 0011/0012/0013/0015), então o ALTER move os dados.
CREATE SCHEMA IF NOT EXISTS lattes;

ALTER TABLE IF EXISTS public."lattes_request" SET SCHEMA lattes;
ALTER TABLE IF EXISTS public."professor_lattes_identity" SET SCHEMA lattes;
ALTER TABLE IF EXISTS public."professor_lattes_curriculum" SET SCHEMA lattes;
ALTER TABLE IF EXISTS public."lattes_knowledge_areas" SET SCHEMA lattes;
ALTER TABLE IF EXISTS public."professor_lattes_curriculum_knowledge_areas" SET SCHEMA lattes;
