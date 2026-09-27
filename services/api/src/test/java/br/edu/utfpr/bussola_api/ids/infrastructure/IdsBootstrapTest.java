package br.edu.utfpr.bussola_api.ids.infrastructure;

import static org.assertj.core.api.Assertions.assertThat;

import java.time.Duration;
import org.junit.jupiter.api.Test;
import org.springframework.boot.autoconfigure.AutoConfigurations;
import org.springframework.boot.test.context.runner.ApplicationContextRunner;
import org.springframework.scheduling.concurrent.ThreadPoolTaskScheduler;
import org.springframework.transaction.PlatformTransactionManager;
import org.springframework.transaction.TransactionDefinition;
import org.springframework.transaction.support.AbstractPlatformTransactionManager;
import org.springframework.transaction.support.DefaultTransactionStatus;

class IdsBootstrapTest {

  private static ApplicationContextRunner runner() {
    return new ApplicationContextRunner()
        .withConfiguration(AutoConfigurations.of(IdsClaimConfig.class, IdsSchedulingConfig.class))
        .withBean(PlatformTransactionManager.class, IdsBootstrapTest::transactionManager);
  }

  @Test
  void emptyYamlKeepsAllDefaultsAndSchedulesHeartbeat() {
    runner()
        .run(
            context -> {
              assertThat(context).hasSingleBean(IdsProperties.class);
              IdsProperties properties = context.getBean(IdsProperties.class);
              assertThat(properties.claimEnabled()).isTrue();
              assertThat(properties.heartbeatInterval()).isEqualTo(Duration.ofSeconds(30));
              assertThat(properties.staleAfter()).isEqualTo(Duration.ofMinutes(5));
              assertThat(context).hasSingleBean(ThreadPoolTaskScheduler.class);
            });
  }

  private static PlatformTransactionManager transactionManager() {
    return new AbstractPlatformTransactionManager() {
      @Override
      protected Object doGetTransaction() {
        return new Object();
      }

      @Override
      protected void doBegin(Object transaction, TransactionDefinition definition) {}

      @Override
      protected void doCommit(DefaultTransactionStatus status) {}

      @Override
      protected void doRollback(DefaultTransactionStatus status) {}
    };
  }
}
