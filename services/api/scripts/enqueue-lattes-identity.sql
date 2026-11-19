-- Enfileira uma requisição de identidade Lattes para cada professor ativo.
--
-- Uso (a partir de services/api):
--   psql "postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" \
--        -f scripts/enqueue-lattes-identity.sql
--
-- Ou, se DATABASE_URL estiver definida:
--   psql "$DATABASE_URL" -f scripts/enqueue-lattes-identity.sql
--
-- O payload segue o formato de domain.IdentityRequest:
--   {"professor_id": "...", "full_name": "...", "institution": "..."}
--
-- Não é necessário enfileirar currículos aqui: ao concluir cada identity, o
-- módulo Lattes enfileira automaticamente o curriculum com os IDs resolvidos.
--
-- A carga é idempotente: não enfileira de novo professores que já têm a
-- identidade resolvida nem os que já possuem requisição de identidade
-- pendente/em processamento. Requisições 'failed' são enfileiradas de novo.
--
-- Para enfileirar todos os professores independentemente do estado, remova os
-- dois blocos NOT EXISTS abaixo.

BEGIN;

INSERT INTO lattes.lattes_request (id, type, payload, status, lease_until, created_at)
SELECT gen_random_uuid(),
       'identity',
       jsonb_build_object(
           'professor_id', p.id,
           'full_name', p.full_name,
           'institution', i.name
       ),
       'pending',
       NULL,
       now()
  FROM registry."professors" p
  JOIN "departments" d ON d.id = p.department_id
  JOIN "institutions" i ON i.id = d.institution_id
 WHERE p.deleted_at IS NULL
   AND d.deleted_at IS NULL
   AND i.deleted_at IS NULL
   AND NOT EXISTS (
       SELECT 1
         FROM lattes.professor_lattes_identity pli
        WHERE pli.professor_id = p.id
   )
   AND NOT EXISTS (
       SELECT 1
         FROM lattes.lattes_request lr
        WHERE lr.type = 'identity'
          AND lr.status IN ('pending', 'processing')
          AND lr.payload->>'professor_id' = p.id::text
   );

COMMIT;

SELECT count(*) AS pending_identity_requests
  FROM lattes.lattes_request
 WHERE type = 'identity'
   AND status = 'pending';
