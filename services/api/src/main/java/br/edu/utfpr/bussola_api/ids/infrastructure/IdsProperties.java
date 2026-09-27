package br.edu.utfpr.bussola_api.ids.infrastructure;

import java.time.Duration;
import org.springframework.boot.context.properties.ConfigurationProperties;
import org.springframework.boot.context.properties.bind.DefaultValue;

@ConfigurationProperties("bussola.ids")
public record IdsProperties(
    @DefaultValue("true") boolean claimEnabled,
    @DefaultValue("30s") Duration heartbeatInterval,
    @DefaultValue("5m") Duration staleAfter) {

  public IdsProperties {
    if (heartbeatInterval == null || heartbeatInterval.isZero() || heartbeatInterval.isNegative()) {
      throw new IllegalArgumentException("bussola.ids.heartbeat-interval deve ser > 0");
    }
    Duration lease = heartbeatInterval.multipliedBy(2);
    if (staleAfter == null || staleAfter.compareTo(lease) <= 0) {
      throw new IllegalArgumentException("bussola.ids.stale-after deve ser > 2x heartbeat-interval");
    }
  }

  public Duration lease() {
    return heartbeatInterval.multipliedBy(2);
  }
}
