-- Índice BM25 (pg_textsearch) sobre o título das publicações do Lattes.
--
-- Sintaxe validada com pg_textsearch 1.6.0 / PostgreSQL 18 (ver
-- docker/postgres/README.md): access method `bm25`, com `text_config`
-- obrigatório (`portuguese`, o mesmo stemmer usado nas consultas). `k1`/`b`
-- ficam nos defaults. Só `title` é indexado nesta entrega; `details` e demais
-- campos ficam fora de escopo.
--
-- A extensão pode já existir (init do container, provisionamento manual ou
-- outra migração); por isso só é criada quando ausente. Quando esta migração é
-- quem a cria, deixa um marcador no comentário da extensão para o `down` saber
-- que pode removê-la (ver 0009_publication_title_bm25.down.sql). O
-- `CREATE EXTENSION` exige privilégio de superusuário (ou equivalente); se o
-- usuário das migrações não tiver, a migração falha de forma explícita — nesse
-- caso instale a extensão no init do container/banco.

DO $$
DECLARE
    ext_comment text;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'pg_textsearch') THEN
        CREATE EXTENSION pg_textsearch;

        -- Anexa o marcador ao comentário padrão da extensão (não o substitui).
        SELECT obj_description(oid, 'pg_extension')
          INTO ext_comment
          FROM pg_extension
         WHERE extname = 'pg_textsearch';
        EXECUTE format(
            'COMMENT ON EXTENSION pg_textsearch IS %L',
            concat_ws(E'\n', ext_comment,
                'created by lattes migration 0009 (publication_title_bm25)')
        );
    END IF;
END
$$;

CREATE INDEX IF NOT EXISTS professor_publication_title_bm25_idx
    ON lattes.professor_publication
    USING bm25 (title)
    WITH (text_config = 'portuguese', k1 = 1.2, b = 0.75);
