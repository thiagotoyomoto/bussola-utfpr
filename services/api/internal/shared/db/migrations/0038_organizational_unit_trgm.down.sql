DROP INDEX IF EXISTS registry.organizational_unit_acronym_search_trgm_idx;
DROP INDEX IF EXISTS registry.organizational_unit_name_search_trgm_idx;
DROP FUNCTION IF EXISTS registry.normalized_search(TEXT);
