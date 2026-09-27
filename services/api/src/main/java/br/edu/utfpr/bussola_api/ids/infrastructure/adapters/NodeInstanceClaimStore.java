package br.edu.utfpr.bussola_api.ids.infrastructure.adapters;

import java.util.Optional;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.stereotype.Component;

@Component
public class NodeInstanceClaimStore {

  private final JdbcClient jdbc;

  NodeInstanceClaimStore(JdbcClient jdbc) {
    this.jdbc = jdbc;
  }

  public Optional<Integer> findFreeSlotForUpdate() {
    return jdbc
        .sql(
            """
            SELECT slot FROM ids.node_instance_claim
             WHERE owner IS NULL
             ORDER BY slot LIMIT 1
             FOR UPDATE SKIP LOCKED""")
        .query(Integer.class)
        .optional();
  }

  public Optional<Integer> findStaleSlotForUpdate(long staleAfterMs) {
    return jdbc
        .sql(
            """
            SELECT slot FROM ids.node_instance_claim
             WHERE owner IS NOT NULL
               AND heartbeat_at < now() - (:staleAfterMs * interval '1 millisecond')
             ORDER BY heartbeat_at LIMIT 1
             FOR UPDATE SKIP LOCKED""")
        .param("staleAfterMs", staleAfterMs)
        .query(Integer.class)
        .optional();
  }

  public int claimSlot(int slot, String owner, long staleAfterMs) {
    return jdbc
        .sql(
            """
            UPDATE ids.node_instance_claim
               SET owner = :owner, claimed_at = now(), heartbeat_at = now()
             WHERE slot = :slot
               AND (owner IS NULL
                    OR heartbeat_at < now() - (:staleAfterMs * interval '1 millisecond'))""")
        .param("slot", slot)
        .param("owner", owner)
        .param("staleAfterMs", staleAfterMs)
        .update();
  }

  public int heartbeat(int slot, String owner) {
    return jdbc
        .sql(
            """
            UPDATE ids.node_instance_claim
               SET heartbeat_at = now()
             WHERE slot = :slot AND owner = :owner""")
        .param("slot", slot)
        .param("owner", owner)
        .update();
  }

  public int release(int slot, String owner) {
    return jdbc
        .sql(
            """
            UPDATE ids.node_instance_claim
               SET owner = NULL
             WHERE slot = :slot AND owner = :owner""")
        .param("slot", slot)
        .param("owner", owner)
        .update();
  }
}
