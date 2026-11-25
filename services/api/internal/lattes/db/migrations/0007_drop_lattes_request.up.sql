-- A fila de busca do Lattes saiu do Postgres (tabela lattes_request) para o
-- RabbitMQ via outbox transacional (Conduit publica o outbox no exchange
-- `cdc`; filas bussola.lattes.search.identity e
-- bussola.lattes.search.curriculum). A tabela não é mais lida nem escrita.
DROP TABLE IF EXISTS lattes.lattes_request;
