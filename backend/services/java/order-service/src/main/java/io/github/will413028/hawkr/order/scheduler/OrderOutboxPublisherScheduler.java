package io.github.will413028.hawkr.order.scheduler;

import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.DateTimeUtils;
import io.github.will413028.hawkr.order.entity.OrderOutboxEntity;
import io.github.will413028.hawkr.order.mq.OrderOutboxPublisher;
import io.github.will413028.hawkr.order.repository.OrderOutboxMapper;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

import java.time.LocalDateTime;
import java.util.List;

@Component
public class OrderOutboxPublisherScheduler {
    private static final ObsLogger log = ObsLogger.forClass(OrderOutboxPublisherScheduler.class);
    private static final int BATCH_SIZE = 50;
    private static final int MAX_RETRIES = 10;

    static final long CLAIM_LEASE_SEC = 60L;

    private final OrderOutboxMapper outboxMapper;
    private final OrderOutboxPublisher publisher;

    public OrderOutboxPublisherScheduler(OrderOutboxMapper outboxMapper, OrderOutboxPublisher publisher) {
        this.outboxMapper = outboxMapper;
        this.publisher = publisher;
    }

    @Scheduled(fixedDelayString = "${hawkr.order.outbox-publish-interval-ms:5000}")
    public void publishPendingEvents() {
        LocalDateTime now = DateTimeUtils.nowUtc();
        List<OrderOutboxEntity> events = outboxMapper.findDispatchable(now, BATCH_SIZE);
        if (events.isEmpty()) {
            return;
        }

        log.info("OrderOutboxPublisherScheduler.poll.found", "待派送 outbox 事件 count=" + events.size());

        for (OrderOutboxEntity event : events) {
            int retry = event.getRetryCount() == null ? 0 : event.getRetryCount();
            if (retry >= MAX_RETRIES) {
                markDead(event);
                continue;
            }
            int claimed = outboxMapper.claimForDispatch(
                    event.getId(), DateTimeUtils.nowUtc().plusSeconds(CLAIM_LEASE_SEC), now);
            if (claimed == 0) {
                continue;
            }
            publisher.publish(event);
        }
    }

    private void markDead(OrderOutboxEntity event) {
        outboxMapper.markDeadGuarded(event.getId());
        log.error("OrderOutboxPublisherScheduler.markDead",
                "outbox 事件超過重試上限標 DEAD id=" + event.getId() + " routing_key=" + event.getRoutingKey(),
                "orderNo", event.getAggregateId());
    }
}
