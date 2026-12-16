ALTER TABLE IF EXISTS registry."professors"
    ADD COLUMN IF NOT EXISTS email TEXT;

ALTER TABLE IF EXISTS registry."professors"
    DROP CONSTRAINT IF EXISTS professors_email_not_blank;

ALTER TABLE IF EXISTS registry."professors"
    ADD CONSTRAINT professors_email_not_blank
    CHECK (email IS NULL OR btrim(email) <> '');

CREATE UNIQUE INDEX IF NOT EXISTS professors_email_uidx
    ON registry."professors" (lower(btrim(email)))
    WHERE email IS NOT NULL AND deleted_at IS NULL;
