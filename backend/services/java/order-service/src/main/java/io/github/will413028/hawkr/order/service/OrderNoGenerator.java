package io.github.will413028.hawkr.order.service;

import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.TsidUtil;
import org.springframework.stereotype.Component;

@Component
public class OrderNoGenerator {
    private static final ObsLogger log = ObsLogger.forClass(OrderNoGenerator.class);
    private static final long MODULO = 1_000_000_000L;

    public String generateOrderNo() {
        long seq = TsidUtil.generate() % MODULO;
        String orderNo = "O" + String.format("%09d", seq);
        log.info("OrderNoGenerator.generate.success", "生成訂單編號", "orderNo", orderNo);
        return orderNo;
    }

}
