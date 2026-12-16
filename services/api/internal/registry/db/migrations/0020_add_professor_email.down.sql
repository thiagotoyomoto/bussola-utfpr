DROP INDEX IF EXISTS registry.professors_email_uidx;

ALTER TABLE IF EXISTS registry."professors"
    DROP COLUMN IF EXISTS email;
