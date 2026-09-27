package br.edu.utfpr.bussola_api.ids.infrastructure;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import br.edu.utfpr.bussola_api.ids.api.NodeSlotNotClaimedException;
import io.hypersistence.tsid.TSID;
import java.time.Duration;
import java.util.ArrayList;
import java.util.List;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.TimeUnit;
import org.junit.jupiter.api.Test;

class TsidIdGeneratorTest {

  private static IdsProperties disabledClaim() {
    return new IdsProperties(false, Duration.ofSeconds(30), Duration.ofMinutes(5));
  }

  @Test
  void nextIdBeforeClaimThrows() {
    TsidIdGenerator generator = new TsidIdGenerator(disabledClaim());

    assertThatThrownBy(generator::nextId).isInstanceOf(NodeSlotNotClaimedException.class);
  }

  @Test
  void generatesUniqueIdsAcrossThreads() throws Exception {
    TsidIdGenerator generator = new TsidIdGenerator(disabledClaim());
    generator.afterSingletonsInstantiated();

    int threads = 8;
    int perThread = 10_000;
    Set<Long> ids = ConcurrentHashMap.newKeySet();
    ExecutorService pool = Executors.newFixedThreadPool(threads);
    try {
      List<Future<?>> futures = new ArrayList<>();
      for (int t = 0; t < threads; t++) {
        futures.add(
            pool.submit(
                () -> {
                  for (int i = 0; i < perThread; i++) {
                    ids.add(generator.nextId());
                  }
                }));
      }
      for (Future<?> future : futures) {
        future.get(60, TimeUnit.SECONDS);
      }
    } finally {
      pool.shutdownNow();
    }

    assertThat(ids).hasSize(threads * perThread);
  }

  @Test
  void idsAreNonDecreasingWithinInstance() {
    TsidIdGenerator generator = new TsidIdGenerator(disabledClaim());
    generator.afterSingletonsInstantiated();

    long previous = generator.nextId();
    for (int i = 0; i < 10_000; i++) {
      long current = generator.nextId();
      assertThat(current).isGreaterThanOrEqualTo(previous);
      previous = current;
    }
  }

  @Test
  void rejectsSlotOutside0To255() {
    assertThatThrownBy(() -> TsidIdGenerator.factoryForSlot(256))
        .isInstanceOf(IllegalArgumentException.class);
    assertThatThrownBy(() -> TsidIdGenerator.factoryForSlot(-1))
        .isInstanceOf(IllegalArgumentException.class);
  }

  @Test
  void shutdownWithClaimOffDoesNothing() {
    TsidIdGenerator generator = new TsidIdGenerator(disabledClaim());
    generator.afterSingletonsInstantiated();

    generator.shutdown();

    assertThat(generator.nextId()).isNotZero();
  }
}
