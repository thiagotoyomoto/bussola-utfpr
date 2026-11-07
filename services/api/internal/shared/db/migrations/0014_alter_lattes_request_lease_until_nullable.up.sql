-- O lease só existe enquanto a requisição está em processamento.
-- Requisições pendentes podem ficar sem lease (NULL).
ALTER TABLE "lattes_request"
    ALTER COLUMN lease_until DROP NOT NULL;
