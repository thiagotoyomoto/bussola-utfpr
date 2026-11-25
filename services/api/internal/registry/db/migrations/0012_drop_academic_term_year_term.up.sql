ALTER TABLE IF EXISTS registry."academic_terms" DROP CONSTRAINT IF EXISTS academic_terms_year_check;
ALTER TABLE IF EXISTS registry."academic_terms" DROP CONSTRAINT IF EXISTS academic_terms_term_check;
ALTER TABLE IF EXISTS registry."academic_terms" DROP COLUMN IF EXISTS year;
ALTER TABLE IF EXISTS registry."academic_terms" DROP COLUMN IF EXISTS term;
DROP INDEX IF EXISTS registry."academic_terms_organization_year_term_uidx";
DROP INDEX IF EXISTS registry."academic_terms_organization_year_term_idx";
ALTER TABLE IF EXISTS registry."academic_term" DROP CONSTRAINT IF EXISTS academic_terms_year_check;
ALTER TABLE IF EXISTS registry."academic_term" DROP CONSTRAINT IF EXISTS academic_terms_term_check;
ALTER TABLE IF EXISTS registry."academic_term" DROP CONSTRAINT IF EXISTS academic_term_year_check;
ALTER TABLE IF EXISTS registry."academic_term" DROP CONSTRAINT IF EXISTS academic_term_term_check;
ALTER TABLE IF EXISTS registry."academic_term" DROP COLUMN IF EXISTS year;
ALTER TABLE IF EXISTS registry."academic_term" DROP COLUMN IF EXISTS term;
CREATE UNIQUE INDEX IF NOT EXISTS academic_term_organization_name_uidx
    ON registry."academic_term" (organization_id, name)
    WHERE deleted_at IS NULL;
