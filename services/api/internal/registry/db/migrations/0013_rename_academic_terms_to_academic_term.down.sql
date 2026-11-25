DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.tables
        WHERE table_schema = 'registry' AND table_name = 'academic_term'
    ) AND NOT EXISTS (
        SELECT 1 FROM information_schema.tables
        WHERE table_schema = 'registry' AND table_name = 'academic_terms'
    ) THEN
        ALTER TABLE registry."academic_term" RENAME TO "academic_terms";
    END IF;
END $$;
ALTER INDEX IF EXISTS registry."academic_term_organization_name_uidx" RENAME TO academic_terms_organization_name_uidx;
ALTER INDEX IF EXISTS registry."academic_term_organization_idx" RENAME TO academic_terms_organization_idx;
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_constraint c
        JOIN pg_class t ON t.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = t.relnamespace
        WHERE n.nspname = 'registry' AND t.relname = 'academic_terms' AND c.conname = 'academic_term_name_check'
    ) THEN
        ALTER TABLE registry."academic_terms" RENAME CONSTRAINT academic_term_name_check TO academic_terms_name_check;
    END IF;
    IF EXISTS (
        SELECT 1 FROM pg_constraint c
        JOIN pg_class t ON t.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = t.relnamespace
        WHERE n.nspname = 'registry' AND t.relname = 'academic_terms' AND c.conname = 'academic_term_period_check'
    ) THEN
        ALTER TABLE registry."academic_terms" RENAME CONSTRAINT academic_term_period_check TO academic_terms_period_check;
    END IF;
END $$;
