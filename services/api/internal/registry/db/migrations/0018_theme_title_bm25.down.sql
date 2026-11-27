-- Desfaz a migração 0018: remove o índice BM25 e, somente quando esta migração
-- criou a extensão e não há outros objetos dependentes, remove também a
-- extensão `pg_textsearch`.
--
-- Dois critérios de segurança (mesmos da migração 0009 do lattes):
--   1. a extensão é preservada quando foi instalada fora desta migração (init
--      do container, provisionamento manual ou outra migração) — o `up` só
--      grava o marcador no comentário da extensão quando é quem a cria;
--   2. mesmo com o marcador, o `DROP EXTENSION` roda com a semântica RESTRICT
--      do Postgres: se qualquer outro objeto depender dela, o drop é abortado
--      (subtransação) e a extensão é mantida, em vez de arrastar dependentes.

DROP INDEX IF EXISTS registry.professor_tcc_themes_title_bm25_idx;

DO $$
DECLARE
    marker text;
BEGIN
    SELECT obj_description(e.oid, 'pg_extension')
      INTO marker
      FROM pg_extension e
     WHERE e.extname = 'pg_textsearch';

    IF marker IS NULL
       OR marker NOT LIKE '%created by registry migration 0018 (theme_title_bm25)' THEN
        RETURN;
    END IF;

    BEGIN
        DROP EXTENSION pg_textsearch;
    EXCEPTION
        WHEN dependent_objects_still_exist THEN
            RAISE NOTICE 'pg_textsearch preservada: há objetos dependentes';
    END;
END
$$;
