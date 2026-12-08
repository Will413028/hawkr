package io.github.will413028.hawkr.cart.scheduler;

import io.github.will413028.hawkr.cart.repository.CartItemRepository;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

@Component
public class UnlockExpiredItemsJob {
    private static final ObsLogger log = ObsLogger.forClass(UnlockExpiredItemsJob.class);
    private final CartItemRepository cartItemRepository;

    @Value("${cart.scheduler.unlock-expired.enabled:true}")
    private boolean enabled;

    public UnlockExpiredItemsJob(CartItemRepository cartItemRepository) {
        this.cartItemRepository = cartItemRepository;
    }

    @Scheduled(cron = "${cart.scheduler.unlock-expired.cron:0 */1 * * * ?}")
    public void execute() {
        if (!enabled) {
            return;
        }

        int count = cartItemRepository.unlockExpiredItems();
        if (count > 0) {
            log.info("UnlockExpiredItemsJob.execute.success",
                    "解鎖過期項目完成", "count", String.valueOf(count));
        }
    }
}
