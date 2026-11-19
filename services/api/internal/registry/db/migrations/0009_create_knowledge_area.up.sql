-- Réplica local das áreas do conhecimento publicadas pelo módulo `lattes`.
--
-- Cada nó de `lattes.lattes_knowledge_areas` é publicado como evento
-- `KnowledgeAreaUpserted` (aggregate_type `knowledge_area`) e consumido
-- desta fila pelo registry, que grava aqui uma cópia desnormalizada para
-- consulta local sem acoplamento de leitura ao schema `lattes`.
--
-- `id` é o mesmo UUID do agregado de origem: o consumo faz upsert por `id`
-- (redelivery idempotente). `parent_id` é referência lógica interna ao
-- próprio `knowledge_area` (SEM FK, para tolerar entrega fora de ordem).
CREATE TABLE IF NOT EXISTS registry."knowledge_area" (
    id              UUID PRIMARY KEY,
    name            TEXT NOT NULL,
    name_normalized TEXT NOT NULL,
    parent_id       UUID,

    -- 1 = primeiro termo do caminho, 2 = segundo, e assim por diante.
    level SMALLINT NOT NULL,

    -- Nomes normalizados da raiz até este nó, unidos por '/'.
    path TEXT NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ,

    CONSTRAINT knowledge_area_name_check
        CHECK (btrim(name) <> ''),
    CONSTRAINT knowledge_area_name_normalized_format
        CHECK (name_normalized ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    CONSTRAINT knowledge_area_level_check
        CHECK (level BETWEEN 1 AND 4),
    CONSTRAINT knowledge_area_path_format
        CHECK (path ~ '^[a-z0-9]+(-[a-z0-9]+)*(/[a-z0-9]+(-[a-z0-9]+)*){0,3}$'),
    CONSTRAINT knowledge_area_path_level_check
        CHECK (array_length(string_to_array(path, '/'), 1) = level),
    CONSTRAINT knowledge_area_path_name_check
        CHECK (split_part(path, '/', level) = name_normalized),
    CONSTRAINT knowledge_area_parent_check
        CHECK (
            (level = 1 AND parent_id IS NULL)
            OR (level > 1 AND parent_id IS NOT NULL)
        ),
    CONSTRAINT knowledge_area_parent_name_unique
        UNIQUE (parent_id, name_normalized),
    CONSTRAINT knowledge_area_path_unique
        UNIQUE (path)
);

CREATE UNIQUE INDEX IF NOT EXISTS knowledge_area_root_name_uidx
    ON registry."knowledge_area" (name_normalized)
    WHERE parent_id IS NULL;

CREATE INDEX IF NOT EXISTS knowledge_area_level_name_idx
    ON registry."knowledge_area" (level, name_normalized);

CREATE INDEX IF NOT EXISTS knowledge_area_parent_idx
    ON registry."knowledge_area" (parent_id);

CREATE INDEX IF NOT EXISTS knowledge_area_path_pattern_idx
    ON registry."knowledge_area" (path text_pattern_ops);
