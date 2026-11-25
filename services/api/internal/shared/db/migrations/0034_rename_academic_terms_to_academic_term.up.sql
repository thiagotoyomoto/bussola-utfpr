DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.tables
        WHERE table_schema = 'registry' AND table_name = 'academic_terms'
    ) AND NOT EXISTS (
        SELECT 1 FROM information_schema.tables
        WHERE table_schema = 'registry' AND table_name = 'academic_term'
    ) THEN
        ALTER TABLE registry."academic_terms" RENAME TO "academic_term";
    END IF;
END $$;
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_indexes
        WHERE schemaname = 'registry' AND indexname = 'academic_terms_organization_name_uidx'
    ) THEN
        IF EXISTS (
            SELECT 1 FROM pg_indexes
            WHERE schemaname = 'registry' AND indexname = 'academic_term_organization_name_uidx'
        ) THEN
            DROP INDEX registry."academic_terms_organization_name_uidx";
        ELSE
            ALTER INDEX registry."academic_terms_organization_name_uidx" RENAME TO academic_term_organization_name_uidx;
        END IF;
    END IF;
    IF EXISTS (
        SELECT 1 FROM pg_indexes
        WHERE schemaname = 'registry' AND indexname = 'academic_terms_organization_idx'
    ) THEN
        IF EXISTS (
            SELECT 1 FROM pg_indexes
            WHERE schemaname = 'registry' AND indexname = 'academic_term_organization_idx'
        ) THEN
            DROP INDEX registry."academic_terms_organization_idx";
        ELSE
            ALTER INDEX registry."academic_terms_organization_idx" RENAME TO academic_term_organization_idx;
        END IF;
    END IF;
END $$;
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_constraint c
        JOIN pg_class t ON t.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = t.relnamespace
        WHERE n.nspname = 'registry' AND t.relname = 'academic_term' AND c.conname = 'academic_terms_name_check'
    ) AND NOT EXISTS (
        SELECT 1 FROM pg_constraint c
        JOIN pg_class t ON t.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = t.relnamespace
        WHERE n.nspname = 'registry' AND t.relname = 'academic_term' AND c.conname = 'academic_term_name_check'
    ) THEN
        ALTER TABLE registry."academic_term" RENAME CONSTRAINT academic_terms_name_check TO academic_term_name_check;
    END IF;
    IF EXISTS (
        SELECT 1 FROM pg_constraint c
        JOIN pg_class t ON t.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = t.relnamespace
        WHERE n.nspname = 'registry' AND t.relname = 'academic_term' AND c.conname = 'academic_terms_period_check'
    ) AND NOT EXISTS (
        SELECT 1 FROM pg_constraint c
        JOIN pg_class t ON t.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = t.relnamespace
        WHERE n.nspname = 'registry' AND t.relname = 'academic_term' AND c.conname = 'academic_term_period_check'
    ) THEN
        ALTER TABLE registry."academic_term" RENAME CONSTRAINT academic_terms_period_check TO academic_term_period_check;
    END IF;
END $$;
