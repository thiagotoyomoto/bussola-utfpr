-- Desfaz a migração 0020, voltando ao modelo institucional deixado pela
-- migração 0019.
--
-- O `golang-migrate` executa esta migração em uma única transação.
--
-- Os dados que o modelo antigo consegue representar também são copiados:
-- organizações voltam a ser instituições e unidades organizacionais voltam a
-- ser departamentos, preservando IDs, nomes, timestamps e remoção lógica.
--
-- As tabelas `organization` e `organizational_unit` da migração 0019 não são
-- esvaziadas: seus registros e atributos preexistentes (incluindo `parent_id`,
-- `acronym` e `description`) permanecem intactos. Apenas as colunas,
-- constraints, índices e o catálogo de tipos introduzidos pela 0020 são
-- removidos. O catálogo de tipos e o `kind` não existem na 0019 e se perdem
-- no rollback; a hierarquia das unidades continua em `parent_id`.

-- 1. Restaura a referência de professores ao departamento.
ALTER TABLE "professors"
    DROP CONSTRAINT IF EXISTS professors_organizational_unit_id_fkey;

ALTER TABLE "professors"
    RENAME COLUMN organizational_unit_id TO department_id;

-- 2. Restaura a referência de períodos letivos à instituição.
ALTER TABLE "academic_terms"
    DROP CONSTRAINT IF EXISTS academic_terms_organization_id_fkey;

ALTER INDEX IF EXISTS academic_terms_organization_year_term_uidx
    RENAME TO academic_terms_institution_year_term_uidx;

ALTER INDEX IF EXISTS academic_terms_organization_idx
    RENAME TO academic_terms_institution_idx;

ALTER TABLE "academic_terms"
    RENAME COLUMN organization_id TO institution_id;

-- 3. Recria e repovoa as tabelas do modelo antigo.
CREATE TABLE IF NOT EXISTS "institutions" (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ
);

INSERT INTO "institutions" (
    id,
    name,
    created_at,
    updated_at,
    deleted_at
)
SELECT
    id,
    name,
    created_at,
    updated_at,
    deleted_at
FROM "organization"
ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS "departments" (
    id UUID PRIMARY KEY,
    institution_id UUID NOT NULL,
    name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ
);

INSERT INTO "departments" (
    id,
    institution_id,
    name,
    created_at,
    updated_at,
    deleted_at
)
SELECT
    id,
    organization_id,
    name,
    created_at,
    updated_at,
    deleted_at
FROM "organizational_unit"
ON CONFLICT (id) DO NOTHING;

ALTER TABLE "academic_terms"
    DROP CONSTRAINT IF EXISTS academic_terms_institution_id_fkey;

ALTER TABLE "academic_terms"
    ADD CONSTRAINT academic_terms_institution_id_fkey
    FOREIGN KEY (institution_id)
    REFERENCES "institutions" (id)
    ON DELETE CASCADE;

-- 4. Remove apenas o que a migração 0020 introduziu no modelo organizacional,
--    preservando as tabelas, os registros e os atributos da migração 0019.
--    Os tipos de unidade não existem na 0019 e são removidos.
ALTER TABLE "organizational_unit"
    DROP CONSTRAINT IF EXISTS organizational_unit_type_fk;

DROP INDEX IF EXISTS idx_organizational_unit_type;

ALTER TABLE "organizational_unit"
    DROP COLUMN IF EXISTS type_id;

ALTER TABLE "organizational_unit"
    DROP COLUMN IF EXISTS deleted_at;

DROP INDEX IF EXISTS organizational_unit_type_organization_name_uidx;
DROP INDEX IF EXISTS organizational_unit_type_organization_idx;
DROP INDEX IF EXISTS organizational_unit_type_parent_idx;

DROP TABLE IF EXISTS "organizational_unit_type";

ALTER TABLE "organization"
    DROP COLUMN IF EXISTS kind;

ALTER TABLE "organization"
    DROP COLUMN IF EXISTS deleted_at;
