-- A disponibilidade de orientação deixou de registrar o máximo de estudantes
-- (removido do domínio, da API, da ontologia e do grafo).
ALTER TABLE registry."professor_tcc_availability"
    DROP CONSTRAINT IF EXISTS professor_tcc_availability_max_students_check;

ALTER TABLE registry."professor_tcc_availability"
    DROP COLUMN IF EXISTS max_students;
