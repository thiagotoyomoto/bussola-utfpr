-- Catálogo hierárquico das áreas do conhecimento extraídas dos currículos
-- Lattes.
--
-- A identidade de um nó é o caminho completo de nomes normalizados desde a
-- raiz. O índice único (parent_id, name_normalized) garante que o mesmo nome
-- só exista uma vez sob o mesmo pai; como o pai é resolvido pelo mesmo
-- critério, a hierarquia inteira precisa coincidir.
--
-- O nível é a posição do termo no caminho informado pelo Lattes. Termos vazios
-- são ignorados e os demais são compactados na ordem em que aparecem.
--
-- O path é a concatenação dos nomes normalizados, separados por '/', por
-- exemplo:
--   ciencias-exatas-e-da-terra/ciencia-da-computacao/engenharia-de-software
--
-- Tabelas isoladas no schema `lattes`; todas as FKs são internas ao schema,
-- sem referências para fora (para permitir a extração do módulo).
CREATE TABLE IF NOT EXISTS lattes.lattes_knowledge_areas (
    id              UUID PRIMARY KEY,
    name            TEXT NOT NULL,
    name_normalized TEXT NOT NULL,
    parent_id       UUID REFERENCES lattes.lattes_knowledge_areas (id)
                    DEFERRABLE INITIALLY DEFERRED,

    -- 1 = primeiro termo do caminho, 2 = segundo, e assim por diante.
    level SMALLINT NOT NULL,

    -- Nomes normalizados da raiz até este nó, unidos por '/'.
    path TEXT NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ,

    CONSTRAINT lattes_knowledge_areas_name_check
        CHECK (btrim(name) <> ''),
    CONSTRAINT lattes_knowledge_areas_name_normalized_format
        CHECK (name_normalized ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    CONSTRAINT lattes_knowledge_areas_level_check
        CHECK (level BETWEEN 1 AND 4),
    CONSTRAINT lattes_knowledge_areas_path_format
        CHECK (path ~ '^[a-z0-9]+(-[a-z0-9]+)*(/[a-z0-9]+(-[a-z0-9]+)*){0,3}$'),
    CONSTRAINT lattes_knowledge_areas_path_level_check
        CHECK (array_length(string_to_array(path, '/'), 1) = level),
    CONSTRAINT lattes_knowledge_areas_path_name_check
        CHECK (split_part(path, '/', level) = name_normalized),
    CONSTRAINT lattes_knowledge_areas_parent_check
        CHECK (
            (level = 1 AND parent_id IS NULL)
            OR (level > 1 AND parent_id IS NOT NULL)
        ),
    CONSTRAINT lattes_knowledge_areas_parent_name_unique
        UNIQUE (parent_id, name_normalized),
    CONSTRAINT lattes_knowledge_areas_path_unique
        UNIQUE (path)
);

CREATE UNIQUE INDEX IF NOT EXISTS lattes_knowledge_areas_root_name_uidx
    ON lattes.lattes_knowledge_areas (name_normalized)
    WHERE parent_id IS NULL;

CREATE INDEX IF NOT EXISTS lattes_knowledge_areas_level_name_idx
    ON lattes.lattes_knowledge_areas (level, name_normalized);

CREATE INDEX IF NOT EXISTS lattes_knowledge_areas_parent_idx
    ON lattes.lattes_knowledge_areas (parent_id);

CREATE INDEX IF NOT EXISTS lattes_knowledge_areas_path_pattern_idx
    ON lattes.lattes_knowledge_areas (path text_pattern_ops);

-- Vínculo entre o currículo Lattes e todos os nós do caminho de cada área
-- informada (grande área, área, subárea, especialidade). FKs internas ao
-- schema `lattes`.
CREATE TABLE IF NOT EXISTS lattes.professor_lattes_curriculum_knowledge_areas (
    professor_lattes_curriculum_id UUID NOT NULL
        REFERENCES lattes.professor_lattes_curriculum (id) ON DELETE CASCADE,
    lattes_knowledge_area_id       UUID NOT NULL
        REFERENCES lattes.lattes_knowledge_areas (id),
    created_at                     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at                     TIMESTAMPTZ,
    PRIMARY KEY (professor_lattes_curriculum_id, lattes_knowledge_area_id)
);

CREATE INDEX IF NOT EXISTS professor_lattes_curriculum_knowledge_areas_area_idx
    ON lattes.professor_lattes_curriculum_knowledge_areas (lattes_knowledge_area_id);
