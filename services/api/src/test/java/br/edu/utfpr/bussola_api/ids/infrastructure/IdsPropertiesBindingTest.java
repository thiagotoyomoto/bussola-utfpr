package br.edu.utfpr.bussola_api.ids.infrastructure;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import java.time.Duration;
import org.junit.jupiter.api.Test;
import org.springframework.boot.context.properties.bind.Binder;
import org.springframework.boot.context.properties.source.ConfigurationPropertySources;
import org.springframework.mock.env.MockPropertySource;

class IdsPropertiesBindingTest {

  private static IdsProperties bind(String... pairs) {
    MockPropertySource source = new MockPropertySource();
    for (String pair : pairs) {
      int separator = pair.indexOf('=');
      source.withProperty(pair.substring(0, separator), pair.substring(separator + 1));
    }
    return new Binder(ConfigurationPropertySources.from(source))
        .bind("bussola.ids", IdsProperties.class)
        .orElseThrow(() -> new IllegalStateException("bussola.ids binding failed"));
  }

  @Test
  void partialYamlKeepsRemainingDefaults() {
    IdsProperties properties = bind("bussola.ids.claim-enabled=false");

    assertThat(properties.claimEnabled()).isFalse();
    assertThat(properties.heartbeatInterval()).isEqualTo(Duration.ofSeconds(30));
    assertThat(properties.staleAfter()).isEqualTo(Duration.ofMinutes(5));
  }

  @Test
  void rejectsNonPositiveHeartbeat() {
    assertThatThrownBy(() -> new IdsProperties(true, Duration.ZERO, Duration.ofMinutes(5)))
        .isInstanceOf(IllegalArgumentException.class);
  }

  @Test
  void rejectsStaleAfterNotGreaterThanLease() {
    assertThatThrownBy(() -> new IdsProperties(true, Duration.ofSeconds(30), Duration.ofSeconds(60)))
        .isInstanceOf(IllegalArgumentException.class);
    assertThatThrownBy(() -> new IdsProperties(true, Duration.ofSeconds(30), Duration.ofSeconds(30)))
        .isInstanceOf(IllegalArgumentException.class);
  }

  @Test
  void leaseIsTwiceTheHeartbeat() {
    IdsProperties properties = new IdsProperties(true, Duration.ofSeconds(30), Duration.ofMinutes(5));

    assertThat(properties.lease()).isEqualTo(Duration.ofSeconds(60));
  }
}
