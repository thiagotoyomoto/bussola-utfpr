-- Rollback da 0019: recria a coluna como era na 0007 (valores perdidos voltam 0).
ALTER TABLE registry."professor_tcc_availability"
    ADD COLUMN IF NOT EXISTS max_students INTEGER NOT NULL DEFAULT 0;

ALTER TABLE registry."professor_tcc_availability"
    DROP CONSTRAINT IF EXISTS professor_tcc_availability_max_students_check;

ALTER TABLE registry."professor_tcc_availability"
    ADD CONSTRAINT professor_tcc_availability_max_students_check
        CHECK (max_students >= 0);
