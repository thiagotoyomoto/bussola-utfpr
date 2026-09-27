package br.edu.utfpr.bussola_api.ids.infrastructure;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import br.edu.utfpr.bussola_api.ids.api.IdGenerator;
import br.edu.utfpr.bussola_api.ids.infrastructure.adapters.NodeInstanceClaimStore;
import java.time.Duration;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.List;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicBoolean;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.ObjectProvider;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.core.env.Environment;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.scheduling.concurrent.ThreadPoolTaskScheduler;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.springframework.transaction.support.TransactionTemplate;
import org.testcontainers.junit.jupiter.Container;
import org.testcontainers.junit.jupiter.Testcontainers;
import org.testcontainers.postgresql.PostgreSQLContainer;

@Testcontainers(disabledWithoutDocker = true)
@SpringBootTest(
    properties = {
      "bussola.ids.claim-enabled=true",
      "bussola.ids.heartbeat-interval=1s",
      "bussola.ids.stale-after=10s"
    })
class NodeInstanceClaimTest {

  @Container
  static PostgreSQLContainer postgres = new PostgreSQLContainer("postgres:18-alpine");

  @DynamicPropertySource
  static void database(DynamicPropertyRegistry registry) {
    registry.add("spring.datasource.url", postgres::getJdbcUrl);
    registry.add("spring.datasource.username", postgres::getUsername);
    registry.add("spring.datasource.password", postgres::getPassword);
  }

  @Autowired NodeInstanceClaimer claimer;
  @Autowired NodeInstanceClaimStore store;
  @Autowired JdbcClient jdbc;
  @Autowired IdGenerator idGenerator;
  @Autowired TransactionTemplate transactions;
  @Autowired IdsProperties properties;
  @Autowired Environment environment;
  @Autowired ObjectProvider<ThreadPoolTaskScheduler> schedulers;

  @Test
  void bootClaimsSlotAndGeneratesIds() {
    Set<Long> ids = new HashSet<>();
    for (int i = 0; i < 100; i++) {
      ids.add(idGenerator.nextId());
    }
    assertThat(ids).hasSize(100);

    Integer owned =
        jdbc
            .sql("SELECT count(*) FROM ids.node_instance_claim WHERE owner LIKE 'bussola-api:%'")
            .query(Integer.class)
            .single();
    assertThat(owned).isGreaterThanOrEqualTo(1);
  }

  @Test
  void parallelClaimsGetDistinctSlots() throws Exception {
    NodeInstanceClaimer other =
        new NodeInstanceClaimer(store, transactions, properties, schedulers, environment);

    ExecutorService pool = Executors.newFixedThreadPool(2);
    try {
      List<Future<Integer>> futures = new ArrayList<>();
      futures.add(pool.submit(claimer::claim));
      futures.add(pool.submit(other::claim));
      Set<Integer> slots = new HashSet<>();
      for (Future<Integer> future : futures) {
        slots.add(future.get(30, TimeUnit.SECONDS));
      }

      assertThat(slots).hasSize(2);
      for (int slot : slots) {
        claimer.release(slot);
      }
    } finally {
      pool.shutdownNow();
    }
  }

  @Test
  void fullTableThrowsNoNodeSlotAvailable() {
    occupyAllFreeSlots();
    try {
      assertThatThrownBy(claimer::claim).isInstanceOf(NoNodeSlotAvailableException.class);
    } finally {
      jdbc.sql("UPDATE ids.node_instance_claim SET owner = NULL WHERE owner = 'test-full'").update();
    }
  }

  @Test
  void staleSlotTakeover() {
    int victim = claimer.claim();
    jdbc
        .sql("UPDATE ids.node_instance_claim SET heartbeat_at = now() - interval '1 hour' WHERE slot = :slot")
        .param("slot", victim)
        .update();
    occupyAllFreeSlots();
    NodeInstanceClaimer taker =
        new NodeInstanceClaimer(store, transactions, properties, schedulers, environment);
    try {
      assertThat(taker.claim()).isEqualTo(victim);
    } finally {
      taker.release(victim);
      jdbc.sql("UPDATE ids.node_instance_claim SET owner = NULL WHERE owner = 'test-full'").update();
    }
  }

  @Test
  void stolenSlotTriggersOnSlotLost() throws Exception {
    NodeInstanceClaimer watched =
        new NodeInstanceClaimer(store, transactions, properties, schedulers, environment);
    int slot = watched.claim();
    try {
      jdbc
          .sql("UPDATE ids.node_instance_claim SET owner = 'thief' WHERE slot = :slot")
          .param("slot", slot)
          .update();
      AtomicBoolean lost = new AtomicBoolean(false);
      watched.startHeartbeat(slot, confirmed -> {}, () -> lost.set(true));

      awaitTrue(lost, Duration.ofSeconds(15));

      assertThat(lost.get()).isTrue();
    } finally {
      jdbc.sql("UPDATE ids.node_instance_claim SET owner = NULL WHERE owner = 'thief'").update();
      watched.release(slot);
    }
  }

  @Test
  void releaseMakesSlotReusable() {
    int slot = claimer.claim();
    claimer.release(slot);

    Integer freed =
        jdbc
            .sql("SELECT count(*) FROM ids.node_instance_claim WHERE slot = :slot AND owner IS NULL")
            .param("slot", slot)
            .query(Integer.class)
            .single();

    assertThat(freed).isEqualTo(1);
    int again = claimer.claim();
    try {
      assertThat(idGenerator.nextId()).isNotZero();
    } finally {
      claimer.release(again);
    }
  }

  private void occupyAllFreeSlots() {
    jdbc
        .sql(
            "UPDATE ids.node_instance_claim SET owner = 'test-full', claimed_at = now(), heartbeat_at = now() WHERE owner IS NULL")
        .update();
  }

  private static void awaitTrue(AtomicBoolean flag, Duration timeout) throws InterruptedException {
    long deadline = System.nanoTime() + timeout.toNanos();
    while (!flag.get() && System.nanoTime() < deadline) {
      Thread.sleep(50);
    }
  }

  @Test
  void concurrentGenerationStaysUnique() throws Exception {
    Set<Long> ids = ConcurrentHashMap.newKeySet();
    ExecutorService pool = Executors.newFixedThreadPool(4);
    try {
      List<Future<?>> futures = new ArrayList<>();
      for (int t = 0; t < 4; t++) {
        futures.add(
            pool.submit(
                () -> {
                  for (int i = 0; i < 2_500; i++) {
                    ids.add(idGenerator.nextId());
                  }
                }));
      }
      for (Future<?> future : futures) {
        future.get(30, TimeUnit.SECONDS);
      }
    } finally {
      pool.shutdownNow();
    }

    assertThat(ids).hasSize(10_000);
  }
}
