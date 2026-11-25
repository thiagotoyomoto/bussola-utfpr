CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE INDEX IF NOT EXISTS knowledge_area_name_trgm_idx
    ON registry."knowledge_area" USING gin (name gin_trgm_ops);

CREATE INDEX IF NOT EXISTS knowledge_area_name_normalized_trgm_idx
    ON registry."knowledge_area" USING gin (name_normalized gin_trgm_ops);

CREATE INDEX IF NOT EXISTS knowledge_area_path_trgm_idx
    ON registry."knowledge_area" USING gin (path gin_trgm_ops);
