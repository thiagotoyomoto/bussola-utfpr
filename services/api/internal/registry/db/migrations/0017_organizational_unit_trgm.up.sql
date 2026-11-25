CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS unaccent;

-- Normalização para busca (caixa e acentos): espelha a normalização de
-- slugs do Go (minúsculas, sem acento). Declarada IMMUTABLE para permitir
-- índice; o dicionário do unaccent não muda em runtime.
CREATE OR REPLACE FUNCTION registry.normalized_search(value TEXT)
RETURNS TEXT LANGUAGE sql IMMUTABLE PARALLEL SAFE STRICT AS $$
  SELECT lower(public.unaccent(value))
$$;

CREATE INDEX IF NOT EXISTS organizational_unit_name_search_trgm_idx
    ON registry."organizational_unit" USING gin (registry.normalized_search(name) gin_trgm_ops);

CREATE INDEX IF NOT EXISTS organizational_unit_acronym_search_trgm_idx
    ON registry."organizational_unit" USING gin (registry.normalized_search(acronym) gin_trgm_ops);
