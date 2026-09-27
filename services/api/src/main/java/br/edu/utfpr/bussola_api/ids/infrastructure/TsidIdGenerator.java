package br.edu.utfpr.bussola_api.ids.infrastructure;

import br.edu.utfpr.bussola_api.ids.api.IdGenerator;
import br.edu.utfpr.bussola_api.ids.api.NodeSlotLostException;
import br.edu.utfpr.bussola_api.ids.api.NodeSlotNotClaimedException;
import io.hypersistence.tsid.TSID;
import jakarta.annotation.PreDestroy;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.SmartInitializingSingleton;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.stereotype.Component;

@Component
class TsidIdGenerator implements IdGenerator, SmartInitializingSingleton {

  private static final Logger log = LoggerFactory.getLogger(TsidIdGenerator.class);

  enum State {
    BOOTSTRAPPING,
    ACTIVE,
    PAUSED,
    LOST,
    RECLAIMING
  }

  record Generation(int slot, TSID.Factory factory, long leaseDeadlineNanos) {}

  private volatile Generation generation;
  private volatile State state = State.BOOTSTRAPPING;

  private final IdsProperties properties;
  private final NodeInstanceClaimer claimer;

  @Autowired
  TsidIdGenerator(IdsProperties properties, NodeInstanceClaimer claimer) {
    this.properties = properties;
    this.claimer = claimer;
  }

  TsidIdGenerator(IdsProperties properties) {
    this(properties, null);
  }

  @Override
  public void afterSingletonsInstantiated() {
    if (!properties.claimEnabled()) {
      generation = new Generation(0, factoryForSlot(0), Long.MAX_VALUE);
      state = State.ACTIVE;
      return;
    }
    activateAndHeartbeat(claimer.claim());
  }

  @Override
  public long nextId() {
    Generation current = generation;
    if (current == null) {
      if (state == State.BOOTSTRAPPING) {
        throw new NodeSlotNotClaimedException("ids node slot not claimed yet");
      }
      throw new NodeSlotLostException("ids node slot lost, recovering");
    }
    if (System.nanoTime() > current.leaseDeadlineNanos()) {
      if (state == State.ACTIVE) {
        state = State.PAUSED;
        log.warn("ids node slot lease expired, generation paused");
      }
      throw new NodeSlotLostException("ids node slot lease expired");
    }
    return current.factory().generate().toLong();
  }

  @PreDestroy
  void shutdown() {
    if (!properties.claimEnabled()) {
      return;
    }
    Generation current = generation;
    if (current != null) {
      claimer.release(current.slot());
    } else {
      claimer.cancelRecovery();
    }
  }

  State state() {
    return state;
  }

  int currentSlot() {
    Generation current = generation;
    return current == null ? -1 : current.slot();
  }

  void onHeartbeatConfirmed(int slot) {
    Generation current = generation;
    if (current == null || current.slot() != slot) {
      return;
    }
    generation = new Generation(slot, current.factory(), System.nanoTime() + leaseNanos());
    if (state == State.PAUSED) {
      state = State.ACTIVE;
      log.warn("ids node slot lease renewed, generation resumed");
    }
  }

  void onSlotLost(int slot) {
    if (state != State.ACTIVE && state != State.PAUSED) {
      return;
    }
    state = State.LOST;
    generation = null;
    log.warn("ids lost node slot {}", slot);
    if (claimer.startRecovery(slot, this::onReclaimed)) {
      state = State.RECLAIMING;
    }
  }

  void onReclaimed(int slot) {
    activateAndHeartbeat(slot);
    log.warn("ids reclaimed node slot {}", slot);
  }

  private void activateAndHeartbeat(int slot) {
    generation = new Generation(slot, factoryForSlot(slot), System.nanoTime() + leaseNanos());
    state = State.ACTIVE;
    claimer.startHeartbeat(slot, this::onHeartbeatConfirmed, () -> onSlotLost(slot));
  }

  private long leaseNanos() {
    return properties.lease().toNanos();
  }

  static TSID.Factory factoryForSlot(int slot) {
    if (slot < 0 || slot > 255) {
      throw new IllegalArgumentException("ids slot must be between 0 and 255");
    }
    return TSID.Factory.newInstance256(slot);
  }
}
