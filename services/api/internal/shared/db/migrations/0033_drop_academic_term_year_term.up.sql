DROP INDEX IF EXISTS registry."academic_terms_organization_year_term_uidx";
DROP INDEX IF EXISTS registry."academic_terms_organization_year_term_idx";
ALTER TABLE registry."academic_terms"
    DROP CONSTRAINT IF EXISTS academic_terms_year_check;
ALTER TABLE registry."academic_terms"
    DROP CONSTRAINT IF EXISTS academic_terms_term_check;
ALTER TABLE registry."academic_terms"
    DROP COLUMN IF EXISTS year;
ALTER TABLE registry."academic_terms"
    DROP COLUMN IF EXISTS term;
CREATE UNIQUE INDEX IF NOT EXISTS academic_terms_organization_name_uidx
    ON registry."academic_terms" (organization_id, name)
    WHERE deleted_at IS NULL;
