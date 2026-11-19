CREATE SCHEMA IF NOT EXISTS registry;

ALTER TABLE IF EXISTS public."organization" SET SCHEMA registry;
ALTER TABLE IF EXISTS public."organizational_unit_type" SET SCHEMA registry;
ALTER TABLE IF EXISTS public."organizational_unit" SET SCHEMA registry;
ALTER TABLE IF EXISTS public."academic_terms" SET SCHEMA registry;
ALTER TABLE IF EXISTS public."professors" SET SCHEMA registry;
ALTER TABLE IF EXISTS public."professor_tcc_availability" SET SCHEMA registry;
ALTER TABLE IF EXISTS public."professor_tcc_themes" SET SCHEMA registry;
ALTER TABLE IF EXISTS public."knowledge_area" SET SCHEMA registry;
