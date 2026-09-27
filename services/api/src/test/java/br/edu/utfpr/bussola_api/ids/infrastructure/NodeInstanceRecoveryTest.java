package br.edu.utfpr.bussola_api.ids.infrastructure;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import br.edu.utfpr.bussola_api.ids.api.NodeSlotLostException;
import br.edu.utfpr.bussola_api.ids.infrastructure.adapters.NodeInstanceClaimStore;
import br.edu.utfpr.bussola_api.ids.infrastructure.TsidIdGenerator.State;
import java.time.Duration;
import java.util.concurrent.Future;
import java.util.function.BooleanSupplier;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.ObjectProvider;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.health.contributor.Status;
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
class NodeInstanceRecoveryTest {

  @Container
  static PostgreSQLContainer postgres = new PostgreSQLContainer("postgres:18-alpine");

  @DynamicPropertySource
  static void database(DynamicPropertyRegistry registry) {
    registry.add("spring.datasource.url", postgres::getJdbcUrl);
    registry.add("spring.datasource.username", postgres::getUsername);
    registry.add("spring.datasource.password", postgres::getPassword);
  }

  @Autowired TsidIdGenerator generator;
  @Autowired NodeInstanceClaimer claimer;
  @Autowired NodeInstanceClaimStore store;
  @Autowired JdbcClient jdbc;
  @Autowired IdsProperties properties;
  @Autowired TransactionTemplate transactions;
  @Autowired Environment environment;
  @Autowired ObjectProvider<ThreadPoolTaskScheduler> schedulers;
  @Autowired ThreadPoolTaskScheduler scheduler;

  @Test
  void blipPausesAndRenewsSameSlot() throws Exception {
    int slot = generator.currentSlot();
    assertThat(slot).isGreaterThanOrEqualTo(0);

    Future<?> block1 = scheduler.submit(() -> sleepMs(4_000));
    Future<?> block2 = scheduler.submit(() -> sleepMs(4_000));
    try {
      awaitTrue(() -> throwsLost(generator), Duration.ofSeconds(10));
      assertThat(generator.state()).isEqualTo(State.PAUSED);

      long start = System.nanoTime();
      assertThatThrownBy(generator::nextId).isInstanceOf(NodeSlotLostException.class);
      assertThat(System.nanoTime() - start).isLessThan(Duration.ofMillis(500).toNanos());

      block1.get(10, java.util.concurrent.TimeUnit.SECONDS);
      block2.get(10, java.util.concurrent.TimeUnit.SECONDS);
    } finally {
      block1.cancel(true);
      block2.cancel(true);
    }

    awaitTrue(() -> works(generator), Duration.ofSeconds(10));
    assertThat(generator.currentSlot()).isEqualTo(slot);
    assertThat(generator.state()).isEqualTo(State.ACTIVE);
  }

  @Test
  void lossReclaimsDifferentSlot() throws Exception {
    NodeInstanceClaimer watcher =
        new NodeInstanceClaimer(store, transactions, properties, schedulers, environment);
    TsidIdGenerator watched = new TsidIdGenerator(properties, watcher);
    watched.afterSingletonsInstantiated();
    int lostSlot = watched.currentSlot();
    long before = watched.nextId();
    assertThat(new IdsHealthIndicator(watched).health().getStatus()).isEqualTo(Status.UP);

    steal(lostSlot);
    try {
      awaitTrue(() -> throwsLost(watched), Duration.ofSeconds(10));

      long start = System.nanoTime();
      assertThatThrownBy(watched::nextId).isInstanceOf(NodeSlotLostException.class);
      assertThat(System.nanoTime() - start).isLessThan(Duration.ofMillis(500).toNanos());

      awaitTrue(() -> works(watched), Duration.ofSeconds(15));
      assertThat(watched.currentSlot()).isNotEqualTo(lostSlot);
      assertThat(watched.state()).isEqualTo(State.ACTIVE);
      assertThat(watched.nextId()).isGreaterThan(before);
      assertThat(new IdsHealthIndicator(watched).health().getStatus()).isEqualTo(Status.UP);
    } finally {
      watched.shutdown();
      jdbc.sql("UPDATE ids.node_instance_claim SET owner = NULL WHERE owner = 'thief'").update();
    }
    assertThat(slotIsFree(lostSlot)).isTrue();
  }

  @Test
  void reclaimWaitsWithBackoffWithoutSlots() throws Exception {
    NodeInstanceClaimer watcher =
        new NodeInstanceClaimer(store, transactions, properties, schedulers, environment);
    TsidIdGenerator watched = new TsidIdGenerator(properties, watcher);
    watched.afterSingletonsInstantiated();
    int lostSlot = watched.currentSlot();
    occupyAllFreeSlots();
    steal(lostSlot);
    try {
      awaitState(watched, State.RECLAIMING, Duration.ofSeconds(10));
      assertThat(new IdsHealthIndicator(watched).health().getStatus())
          .isEqualTo(Status.OUT_OF_SERVICE);

      int before = watcher.recoveryAttempts();
      Thread.sleep(4_000);
      int after = watcher.recoveryAttempts();
      assertThat(after).isGreaterThan(before);
      assertThat(after - before).isLessThanOrEqualTo(4);
      assertThatThrownBy(watched::nextId).isInstanceOf(NodeSlotLostException.class);

      jdbc.sql("UPDATE ids.node_instance_claim SET owner = NULL WHERE owner = 'test-full'").update();
      awaitTrue(() -> works(watched), Duration.ofSeconds(15));
      assertThat(watched.state()).isEqualTo(State.ACTIVE);
      assertThat(watched.currentSlot()).isNotEqualTo(lostSlot);
    } finally {
      watched.shutdown();
      jdbc.sql("UPDATE ids.node_instance_claim SET owner = NULL WHERE owner = 'thief'").update();
      jdbc.sql("UPDATE ids.node_instance_claim SET owner = NULL WHERE owner = 'test-full'").update();
    }
  }

  private void steal(int slot) {
    jdbc
        .sql("UPDATE ids.node_instance_claim SET owner = 'thief' WHERE slot = :slot")
        .param("slot", slot)
        .update();
  }

  private void occupyAllFreeSlots() {
    jdbc
        .sql(
            "UPDATE ids.node_instance_claim SET owner = 'test-full', claimed_at = now(), heartbeat_at = now() WHERE owner IS NULL")
        .update();
  }

  private boolean slotIsFree(int slot) {
    return jdbc
            .sql("SELECT count(*) FROM ids.node_instance_claim WHERE slot = :slot AND owner IS NULL")
            .param("slot", slot)
            .query(Integer.class)
            .single()
        == 1;
  }

  private static boolean throwsLost(TsidIdGenerator generator) {
    try {
      generator.nextId();
      return false;
    } catch (NodeSlotLostException e) {
      return true;
    }
  }

  private static boolean works(TsidIdGenerator generator) {
    try {
      generator.nextId();
      return true;
    } catch (RuntimeException e) {
      return false;
    }
  }

  private static void awaitTrue(BooleanSupplier condition, Duration timeout)
      throws InterruptedException {
    long deadline = System.nanoTime() + timeout.toNanos();
    while (!condition.getAsBoolean() && System.nanoTime() < deadline) {
      Thread.sleep(50);
    }
    assertThat(condition.getAsBoolean()).isTrue();
  }

  private static void awaitState(TsidIdGenerator generator, State state, Duration timeout)
      throws InterruptedException {
    long deadline = System.nanoTime() + timeout.toNanos();
    while (generator.state() != state && System.nanoTime() < deadline) {
      Thread.sleep(50);
    }
    assertThat(generator.state()).isEqualTo(state);
  }

  private static void sleepMs(long ms) {
    try {
      Thread.sleep(ms);
    } catch (InterruptedException e) {
      Thread.currentThread().interrupt();
      throw new IllegalStateException(e);
    }
  }
}
