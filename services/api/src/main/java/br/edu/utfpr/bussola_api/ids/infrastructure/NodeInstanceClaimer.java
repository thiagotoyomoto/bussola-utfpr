package br.edu.utfpr.bussola_api.ids.infrastructure;

import br.edu.utfpr.bussola_api.ids.infrastructure.adapters.NodeInstanceClaimStore;
import java.time.Instant;
import java.util.Optional;
import java.util.UUID;
import java.util.concurrent.ScheduledFuture;
import java.util.concurrent.ThreadLocalRandom;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicReference;
import java.util.function.IntConsumer;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.ObjectProvider;
import org.springframework.core.env.Environment;
import org.springframework.scheduling.concurrent.ThreadPoolTaskScheduler;
import org.springframework.stereotype.Component;
import org.springframework.transaction.support.TransactionTemplate;

@Component
class NodeInstanceClaimer {

  private static final Logger log = LoggerFactory.getLogger(NodeInstanceClaimer.class);
  private static final long RECOVERY_INITIAL_DELAY_MS = 1_000;
  private static final long RECOVERY_MAX_DELAY_MS = 30_000;
  private static final long RECOVERY_JITTER_MS = 500;

  private final NodeInstanceClaimStore store;
  private final TransactionTemplate transactions;
  private final IdsProperties properties;
  private final ObjectProvider<ThreadPoolTaskScheduler> schedulers;
  private final String owner;
  private final AtomicReference<ScheduledFuture<?>> heartbeat = new AtomicReference<>();
  private final AtomicReference<ScheduledFuture<?>> recovery = new AtomicReference<>();
  private final AtomicBoolean lost = new AtomicBoolean(false);
  private final AtomicBoolean recovering = new AtomicBoolean(false);
  private final AtomicInteger recoveryAttempts = new AtomicInteger(0);

  NodeInstanceClaimer(
      NodeInstanceClaimStore store,
      TransactionTemplate transactions,
      IdsProperties properties,
      ObjectProvider<ThreadPoolTaskScheduler> schedulers,
      Environment environment) {
    this.store = store;
    this.transactions = transactions;
    this.properties = properties;
    this.schedulers = schedulers;
    this.owner =
        environment.getProperty("spring.application.name", "bussola-api") + ":" + UUID.randomUUID();
  }

  int claim() {
    Integer slot = tryClaimOnce();
    if (slot == null) {
      throw new NoNodeSlotAvailableException("ids found no free or stale node slot");
    }
    log.info("ids claimed node slot {} as {}", slot, owner);
    return slot;
  }

  void startHeartbeat(int slot, IntConsumer onConfirmed, Runnable onLost) {
    lost.set(false);
    ThreadPoolTaskScheduler scheduler = schedulers.getObject();
    ScheduledFuture<?> future =
        scheduler.scheduleWithFixedDelay(
            () -> tick(slot, onConfirmed, onLost), properties.heartbeatInterval());
    heartbeat.set(future);
  }

  boolean startRecovery(int lostSlot, IntConsumer onReclaimed) {
    if (!recovering.compareAndSet(false, true)) {
      return false;
    }
    try {
      ScheduledFuture<?> future =
          schedulers.getObject().schedule(() -> recover(lostSlot, onReclaimed), Instant.now());
      recovery.set(future);
      return true;
    } catch (RuntimeException e) {
      recovering.set(false);
      throw e;
    }
  }

  void release(int slot) {
    cancelHeartbeat();
    cancelRecovery();
    try {
      store.release(slot, owner);
      log.info("ids released node slot {} from {}", slot, owner);
    } catch (RuntimeException e) {
      log.warn("ids failed to release node slot {}, stale takeover will reclaim it", slot, e);
    }
  }

  void cancelRecovery() {
    recovering.set(false);
    ScheduledFuture<?> future = recovery.getAndSet(null);
    if (future != null) {
      future.cancel(true);
    }
  }

  int recoveryAttempts() {
    return recoveryAttempts.get();
  }

  private Integer tryClaimOnce() {
    return transactions.execute(
        status -> {
          Optional<Integer> free = store.findFreeSlotForUpdate();
          if (free.isPresent() && store.claimSlot(free.get(), owner, staleAfterMs()) == 1) {
            return free.get();
          }
          Optional<Integer> stale = store.findStaleSlotForUpdate(staleAfterMs());
          if (stale.isPresent() && store.claimSlot(stale.get(), owner, staleAfterMs()) == 1) {
            return stale.get();
          }
          return null;
        });
  }

  private void tick(int slot, IntConsumer onConfirmed, Runnable onLost) {
    try {
      if (store.heartbeat(slot, owner) == 1) {
        onConfirmed.accept(slot);
        log.debug("ids heartbeat renewed node slot {}", slot);
        return;
      }
      if (lost.compareAndSet(false, true)) {
        log.warn("ids lost node slot {}, another instance claimed it", slot);
        cancelHeartbeat();
        onLost.run();
      }
    } catch (RuntimeException e) {
      log.warn("ids heartbeat failed for node slot {}, will retry", slot, e);
    }
  }

  private void recover(int lostSlot, IntConsumer onReclaimed) {
    long delayMs = RECOVERY_INITIAL_DELAY_MS;
    try {
      while (recovering.get()) {
        recoveryAttempts.incrementAndGet();
        try {
          Integer slot = tryClaimOnce();
          if (slot != null) {
            if (slot == lostSlot) {
              store.release(slot, owner);
              log.warn("ids drew its lost slot {}, released it and backing off", slot);
            } else {
              log.warn("ids reclaimed node slot {}", slot);
              recovering.set(false);
              onReclaimed.accept(slot);
              return;
            }
          }
        } catch (RuntimeException e) {
          log.warn("ids recovery attempt failed, backing off", e);
        }
        Thread.sleep(delayMs + ThreadLocalRandom.current().nextLong(RECOVERY_JITTER_MS));
        delayMs = Math.min(delayMs * 2, RECOVERY_MAX_DELAY_MS);
      }
    } catch (InterruptedException e) {
      Thread.currentThread().interrupt();
    } finally {
      recovering.set(false);
    }
  }

  private void cancelHeartbeat() {
    ScheduledFuture<?> future = heartbeat.getAndSet(null);
    if (future != null) {
      future.cancel(false);
    }
  }

  private long staleAfterMs() {
    return properties.staleAfter().toMillis();
  }
}
