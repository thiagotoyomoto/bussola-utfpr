ALTER TABLE IF EXISTS registry."organization" SET SCHEMA public;
ALTER TABLE IF EXISTS registry."organizational_unit_type" SET SCHEMA public;
ALTER TABLE IF EXISTS registry."organizational_unit" SET SCHEMA public;
ALTER TABLE IF EXISTS registry."academic_terms" SET SCHEMA public;
ALTER TABLE IF EXISTS registry."professors" SET SCHEMA public;
ALTER TABLE IF EXISTS registry."professor_tcc_availability" SET SCHEMA public;
ALTER TABLE IF EXISTS registry."professor_tcc_themes" SET SCHEMA public;
ALTER TABLE IF EXISTS registry."knowledge_area" SET SCHEMA public;

DROP SCHEMA IF EXISTS registry;
