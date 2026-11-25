DROP INDEX IF EXISTS registry."academic_terms_organization_name_uidx";
ALTER TABLE registry."academic_terms"
    ADD COLUMN IF NOT EXISTS year INTEGER;
ALTER TABLE registry."academic_terms"
    ADD COLUMN IF NOT EXISTS term SMALLINT;
ALTER TABLE registry."academic_terms"
    DROP CONSTRAINT IF EXISTS academic_terms_year_check;
ALTER TABLE registry."academic_terms"
    ADD CONSTRAINT academic_terms_year_check
    CHECK (year BETWEEN 1900 AND 9999);
ALTER TABLE registry."academic_terms"
    DROP CONSTRAINT IF EXISTS academic_terms_term_check;
ALTER TABLE registry."academic_terms"
    ADD CONSTRAINT academic_terms_term_check
    CHECK (term BETWEEN 1 AND 4);
CREATE UNIQUE INDEX IF NOT EXISTS academic_terms_organization_year_term_uidx
    ON registry."academic_terms" (organization_id, year, term)
    WHERE deleted_at IS NULL;
