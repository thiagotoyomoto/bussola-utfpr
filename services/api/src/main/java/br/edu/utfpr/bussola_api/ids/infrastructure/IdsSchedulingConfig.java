package br.edu.utfpr.bussola_api.ids.infrastructure;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.scheduling.concurrent.ThreadPoolTaskScheduler;

@Configuration(proxyBeanMethods = false)
class IdsSchedulingConfig {

  private static final Logger log = LoggerFactory.getLogger(IdsSchedulingConfig.class);

  @Bean
  @ConditionalOnProperty(
      name = "bussola.ids.claim-enabled",
      havingValue = "true",
      matchIfMissing = true)
  ThreadPoolTaskScheduler idsTaskScheduler() {
    ThreadPoolTaskScheduler scheduler = new ThreadPoolTaskScheduler();
    scheduler.setPoolSize(2);
    scheduler.setThreadNamePrefix("ids-heartbeat-");
    scheduler.setDaemon(true);
    scheduler.setRemoveOnCancelPolicy(true);
    scheduler.setWaitForTasksToCompleteOnShutdown(false);
    scheduler.setErrorHandler(t -> log.error("ids-heartbeat task failed", t));
    return scheduler;
  }
}
