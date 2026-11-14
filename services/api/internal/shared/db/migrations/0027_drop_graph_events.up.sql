-- Remove o controle de sincronização por polling (graph_events): o outbox
-- (0025) é agora a única fonte de eventos e o graph-writer consome do
-- RabbitMQ com ack/DLQ no broker.
--
-- ATENÇÃO (cutover): aplicar somente com a fila drenada (lag 0 no /healthz
-- do worker antigo) e o consumidor AMQP já rodando. Eventos pendentes
-- descartados aqui são recuperados pela reconciliação (snapshot x grafo +
-- reparo via POST /internal/reconcile/repair), que reemite pelo outbox.
DROP TABLE IF EXISTS graph_event_errors;
DROP TABLE IF EXISTS graph_events;
