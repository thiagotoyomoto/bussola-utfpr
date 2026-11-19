UPDATE "lattes_request"
   SET lease_until = now()
 WHERE lease_until IS NULL;

ALTER TABLE "lattes_request"
    ALTER COLUMN lease_until SET NOT NULL;
