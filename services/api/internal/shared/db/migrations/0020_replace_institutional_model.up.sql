-- Substitui o modelo institucional (`institutions`/`departments`) pelo
-- modelo organizacional (`organization`/`organizational_unit`).
--
-- O `golang-migrate` executa esta migração em uma única transação: se
-- qualquer passo falhar, nenhuma alteração é aplicada.
--
-- Os dados existentes são copiados antes da remoção das tabelas antigas,
-- preservando IDs, nomes, timestamps e remoção lógica. Instituições passam a
-- ser organizações do tipo `university` e departamentos passam a ser unidades
-- organizacionais do tipo raiz `Departamento`.

-- 1. Evolui a organização com o tipo fixo do sistema e a remoção lógica.
ALTER TABLE "organization"
    ADD COLUMN IF NOT EXISTS kind VARCHAR(30),
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

-- 2. Evolui a unidade organizacional com o tipo configurável e a remoção
--    lógica.
ALTER TABLE "organizational_unit"
    ADD COLUMN IF NOT EXISTS type_id UUID,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

-- 3. Catálogo de tipos de unidade organizacional por organização.
CREATE TABLE IF NOT EXISTS "organizational_unit_type" (
    id UUID PRIMARY KEY,

    organization_id UUID NOT NULL
        REFERENCES "organization" (id) ON DELETE RESTRICT,

    parent_type_id UUID,

    name VARCHAR(120) NOT NULL
        CONSTRAINT organizational_unit_type_name_check
        CHECK (btrim(name) <> ''),

    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ,

    CONSTRAINT organizational_unit_type_id_organization_uk
        UNIQUE (id, organization_id),

    CONSTRAINT organizational_unit_type_parent_fk
        FOREIGN KEY (parent_type_id, organization_id)
        REFERENCES "organizational_unit_type" (id, organization_id)
        ON DELETE RESTRICT,

    CONSTRAINT organizational_unit_type_not_self_parent
        CHECK (parent_type_id IS NULL OR parent_type_id <> id)
);

-- Nome ativo é único por organização, sem diferenciar maiúsculas/minúsculas.
CREATE UNIQUE INDEX IF NOT EXISTS organizational_unit_type_organization_name_uidx
    ON "organizational_unit_type" (organization_id, lower(name))
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS organizational_unit_type_organization_idx
    ON "organizational_unit_type" (organization_id)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS organizational_unit_type_parent_idx
    ON "organizational_unit_type" (parent_type_id)
    WHERE deleted_at IS NULL;

-- 4. Copia as instituições para as organizações.
INSERT INTO "organization" (
    id,
    name,
    acronym,
    description,
    created_at,
    updated_at,
    deleted_at,
    kind
)
SELECT
    i.id,
    i.name,
    NULL,
    NULL,
    i.created_at,
    i.updated_at,
    i.deleted_at,
    'university'
FROM "institutions" i
ON CONFLICT (id) DO NOTHING;

-- Colisões de ID compatíveis mantêm a linha preexistente de `organization`
-- conforme o `ON CONFLICT DO NOTHING` do plano. `deleted_at` só existe a
-- partir da 0020, então ele é sincronizado a partir de `institutions`; isso
-- recupera a remoção lógica no segundo `up` de um ciclo up/down/up, quando a
-- coluna foi removida pelo `down`. Nome, timestamps, `acronym` e `description`
-- da organização preexistente não são sobrescritos.
UPDATE "organization" o
SET deleted_at = i.deleted_at
FROM "institutions" i
WHERE o.id = i.id
  AND o.deleted_at IS DISTINCT FROM i.deleted_at;

-- Colisão de ID com nome ou timestamps divergentes perderia dados ao manter
-- apenas um dos lados; nesse caso a migração aborta e a transação reverte
-- tudo antes da remoção das tabelas antigas.
DO $$
DECLARE
    conflitos TEXT;
BEGIN
    SELECT string_agg(o.id::text, ', ' ORDER BY o.id)
    INTO conflitos
    FROM "institutions" i
    JOIN "organization" o
        ON o.id = i.id
    WHERE o.name IS DISTINCT FROM i.name
       OR o.created_at IS DISTINCT FROM i.created_at
       OR o.updated_at IS DISTINCT FROM i.updated_at;

    IF conflitos IS NOT NULL THEN
        RAISE EXCEPTION
            'colisão de ID entre institutions e organization com dados divergentes (IDs: %); a migração foi abortada para não perder dados',
            conflitos;
    END IF;
END
$$;

-- Organizações já existentes na migração 0019 também são classificadas como
-- universidade, pois o modelo anterior só representava instituições.
UPDATE "organization"
SET kind = 'university'
WHERE kind IS NULL;

ALTER TABLE "organization"
    ALTER COLUMN kind SET NOT NULL;

ALTER TABLE "organization"
    DROP CONSTRAINT IF EXISTS organization_kind_check;

ALTER TABLE "organization"
    ADD CONSTRAINT organization_kind_check
    CHECK (kind IN (
        'university',
        'research_center',
        'institute',
        'college',
        'other'
    ));

-- 5. Garante o tipo raiz `Departamento` em toda organização existente.
INSERT INTO "organizational_unit_type" (id, organization_id, name)
SELECT gen_random_uuid(), o.id, 'Departamento'
FROM "organization" o
WHERE NOT EXISTS (
    SELECT 1
    FROM "organizational_unit_type" t
    WHERE t.organization_id = o.id
      AND t.deleted_at IS NULL
      AND lower(t.name) = lower('Departamento')
);

-- 6. Copia os departamentos para as unidades organizacionais.
--
-- O modelo antigo não tinha FK de `departments.institution_id`; se houver
-- departamento órfão, a migração falha em vez de descartar o registro.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM "departments" d
        LEFT JOIN "organization" o
            ON o.id = d.institution_id
        WHERE o.id IS NULL
    ) THEN
        RAISE EXCEPTION
            'departments contém institution_id sem organization correspondente';
    END IF;
END
$$;

INSERT INTO "organizational_unit" (
    id,
    organization_id,
    parent_id,
    type_id,
    name,
    acronym,
    description,
    created_at,
    updated_at,
    deleted_at
)
SELECT
    d.id,
    d.institution_id,
    NULL,
    t.id,
    d.name,
    NULL,
    NULL,
    d.created_at,
    d.updated_at,
    d.deleted_at
FROM "departments" d
JOIN "organization" o
    ON o.id = d.institution_id
JOIN LATERAL (
    SELECT t.id
    FROM "organizational_unit_type" t
    WHERE t.organization_id = d.institution_id
      AND t.deleted_at IS NULL
      AND lower(t.name) = lower('Departamento')
    ORDER BY t.created_at, t.id
    LIMIT 1
) t ON TRUE
ON CONFLICT (id) DO NOTHING;

-- Mesma regra das organizações: em colisão de ID compatível, a unidade
-- preexistente da 0019 é preservada (inclusive `parent_id`, `acronym` e
-- `description`) e apenas `deleted_at`, que não existia na 0019, é
-- sincronizado a partir de `departments`.
UPDATE "organizational_unit" u
SET deleted_at = d.deleted_at
FROM "departments" d
WHERE u.id = d.id
  AND u.deleted_at IS DISTINCT FROM d.deleted_at;

-- Colisão de ID com nome ou timestamps divergentes também aborta: manter a
-- unidade preexistente faria o professor apontar para dados diferentes do
-- departamento antigo.
DO $$
DECLARE
    conflitos TEXT;
BEGIN
    SELECT string_agg(u.id::text, ', ' ORDER BY u.id)
    INTO conflitos
    FROM "departments" d
    JOIN "organizational_unit" u
        ON u.id = d.id
    WHERE u.name IS DISTINCT FROM d.name
       OR u.created_at IS DISTINCT FROM d.created_at
       OR u.updated_at IS DISTINCT FROM d.updated_at;

    IF conflitos IS NOT NULL THEN
        RAISE EXCEPTION
            'colisão de ID entre departments e organizational_unit com dados divergentes (IDs: %); a migração foi abortada para não perder dados nem vincular professores à organização errada',
            conflitos;
    END IF;
END
$$;

-- O mesmo ID não pode ser departamento de uma organização e unidade de
-- outra. Esse caso aborta mesmo que nome e timestamps coincidam, pois aceitar
-- a colisão religaria professores à organização incorreta.
DO $$
DECLARE
    conflitos TEXT;
BEGIN
    SELECT string_agg(u.id::text, ', ' ORDER BY u.id)
    INTO conflitos
    FROM "departments" d
    JOIN "organizational_unit" u
        ON u.id = d.id
    WHERE u.organization_id IS DISTINCT FROM d.institution_id;

    IF conflitos IS NOT NULL THEN
        RAISE EXCEPTION
            'colisão de ID entre departments e organizational_unit de organizações diferentes (IDs: %); a migração foi abortada para não vincular professores à organização errada',
            conflitos;
    END IF;
END
$$;

-- Unidades que já existiam na migração 0019 passam a usar o tipo padrão da
-- própria organização.
UPDATE "organizational_unit" u
SET type_id = t.id
FROM "organizational_unit_type" t
WHERE u.type_id IS NULL
  AND t.organization_id = u.organization_id
  AND t.deleted_at IS NULL
  AND lower(t.name) = lower('Departamento');

ALTER TABLE "organizational_unit"
    ALTER COLUMN type_id SET NOT NULL;

ALTER TABLE "organizational_unit"
    DROP CONSTRAINT IF EXISTS organizational_unit_type_fk;

ALTER TABLE "organizational_unit"
    ADD CONSTRAINT organizational_unit_type_fk
    FOREIGN KEY (type_id, organization_id)
    REFERENCES "organizational_unit_type" (id, organization_id)
    ON DELETE RESTRICT;

CREATE INDEX IF NOT EXISTS idx_organizational_unit_type
    ON "organizational_unit" (type_id);

-- 7. Períodos letivos passam a referenciar a organização.
ALTER TABLE "academic_terms"
    DROP CONSTRAINT IF EXISTS academic_terms_institution_id_fkey;

ALTER TABLE "academic_terms"
    RENAME COLUMN institution_id TO organization_id;

ALTER INDEX IF EXISTS academic_terms_institution_year_term_uidx
    RENAME TO academic_terms_organization_year_term_uidx;

ALTER INDEX IF EXISTS academic_terms_institution_idx
    RENAME TO academic_terms_organization_idx;

ALTER TABLE "academic_terms"
    ADD CONSTRAINT academic_terms_organization_id_fkey
    FOREIGN KEY (organization_id)
    REFERENCES "organization" (id)
    ON DELETE CASCADE;

-- 8. Professores passam a referenciar a unidade organizacional.
ALTER TABLE "professors"
    RENAME COLUMN department_id TO organizational_unit_id;

ALTER TABLE "professors"
    ADD CONSTRAINT professors_organizational_unit_id_fkey
    FOREIGN KEY (organizational_unit_id)
    REFERENCES "organizational_unit" (id)
    ON DELETE RESTRICT;

-- 9. Remove o modelo antigo somente depois de copiar e religar os dados.
DROP TABLE IF EXISTS "departments";
DROP TABLE IF EXISTS "institutions";
