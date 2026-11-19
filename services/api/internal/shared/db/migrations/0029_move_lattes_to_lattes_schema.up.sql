CREATE SCHEMA IF NOT EXISTS lattes;

ALTER TABLE IF EXISTS public."lattes_request" SET SCHEMA lattes;
ALTER TABLE IF EXISTS public."professor_lattes_identity" SET SCHEMA lattes;
ALTER TABLE IF EXISTS public."professor_lattes_curriculum" SET SCHEMA lattes;
ALTER TABLE IF EXISTS public."lattes_knowledge_areas" SET SCHEMA lattes;
ALTER TABLE IF EXISTS public."professor_lattes_curriculum_knowledge_areas" SET SCHEMA lattes;
