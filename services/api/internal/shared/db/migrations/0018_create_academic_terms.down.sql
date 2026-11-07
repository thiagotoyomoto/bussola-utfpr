DROP INDEX IF EXISTS "professor_tcc_availability_professor_term_uidx";

-- Mantém apenas a disponibilidade mais recente de cada professor antes de
-- restaurar a unicidade antiga.
DELETE FROM "professor_tcc_availability" a
 USING "professor_tcc_availability" b
 WHERE a.professor_id = b.professor_id
   AND (a.created_at, a.id) < (b.created_at, b.id);

ALTER TABLE "professor_tcc_availability"
    DROP COLUMN IF EXISTS academic_term_id;

ALTER TABLE "professor_tcc_availability"
    ADD CONSTRAINT professor_tcc_availability_professor_id_key
    UNIQUE (professor_id);

DROP INDEX IF EXISTS "academic_terms_institution_idx";
DROP INDEX IF EXISTS "academic_terms_institution_year_term_uidx";
DROP TABLE IF EXISTS "academic_terms";
