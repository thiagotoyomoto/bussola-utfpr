DROP INDEX IF EXISTS registry."academic_terms_organization_name_uidx";
DROP INDEX IF EXISTS registry."academic_term_organization_name_uidx";
ALTER TABLE IF EXISTS registry."academic_terms"
    ADD COLUMN IF NOT EXISTS year INTEGER;
ALTER TABLE IF EXISTS registry."academic_terms"
    ADD COLUMN IF NOT EXISTS term SMALLINT;
ALTER TABLE IF EXISTS registry."academic_term"
    ADD COLUMN IF NOT EXISTS year INTEGER;
ALTER TABLE IF EXISTS registry."academic_term"
    ADD COLUMN IF NOT EXISTS term SMALLINT;
