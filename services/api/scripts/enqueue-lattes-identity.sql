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
