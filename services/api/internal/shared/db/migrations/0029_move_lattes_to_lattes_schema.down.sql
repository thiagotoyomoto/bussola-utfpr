-- Rollback da separação do schema `lattes`: devolve as tabelas para
-- `public`. Uso emergencial; o baseline standalone em
-- `internal/lattes/db/migrations` continua apontando para `lattes.*`.
ALTER TABLE IF EXISTS lattes."lattes_request" SET SCHEMA public;
ALTER TABLE IF EXISTS lattes."professor_lattes_identity" SET SCHEMA public;
ALTER TABLE IF EXISTS lattes."professor_lattes_curriculum" SET SCHEMA public;
ALTER TABLE IF EXISTS lattes."professor_lattes_curriculum_knowledge_areas" SET SCHEMA public;
ALTER TABLE IF EXISTS lattes."lattes_knowledge_areas" SET SCHEMA public;

DROP SCHEMA IF EXISTS lattes;
