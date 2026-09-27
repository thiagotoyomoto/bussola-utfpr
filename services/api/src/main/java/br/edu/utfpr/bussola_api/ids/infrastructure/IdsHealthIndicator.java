package br.edu.utfpr.bussola_api.ids.infrastructure;

import org.springframework.boot.health.contributor.Health;
import org.springframework.boot.health.contributor.HealthIndicator;
import org.springframework.stereotype.Component;

@Component
class IdsHealthIndicator implements HealthIndicator {

  private final TsidIdGenerator generator;

  IdsHealthIndicator(TsidIdGenerator generator) {
    this.generator = generator;
  }

  @Override
  public Health health() {
    if (generator.state() == TsidIdGenerator.State.ACTIVE) {
      return Health.up().withDetail("slot", generator.currentSlot()).build();
    }
    return Health.outOfService().withDetail("state", generator.state().name()).build();
  }
}
