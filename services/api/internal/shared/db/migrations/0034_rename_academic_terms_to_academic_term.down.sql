ALTER TABLE IF EXISTS registry."academic_term" RENAME TO "academic_terms";
ALTER INDEX IF EXISTS registry."academic_term_organization_name_uidx" RENAME TO academic_terms_organization_name_uidx;
ALTER INDEX IF EXISTS registry."academic_term_organization_idx" RENAME TO academic_terms_organization_idx;
ALTER TABLE registry."academic_terms" RENAME CONSTRAINT academic_term_name_check TO academic_terms_name_check;
ALTER TABLE registry."academic_terms" RENAME CONSTRAINT academic_term_period_check TO academic_terms_period_check;
