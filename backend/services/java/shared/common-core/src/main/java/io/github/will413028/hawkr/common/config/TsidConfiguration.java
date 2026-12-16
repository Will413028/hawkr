package io.github.will413028.hawkr.common.config;

import io.github.will413028.hawkr.common.utils.TsidUtil;
import jakarta.annotation.PostConstruct;
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Configuration;

@Slf4j
@Configuration
@ConditionalOnProperty(
    prefix = "hawkr.tsid",
    name = "enabled",
    havingValue = "true",
    matchIfMissing = true
)
public class TsidConfiguration {
    @Value("${hawkr.tsid.node-id-base:0}")
    private int nodeIdBase;

    @Value("${hawkr.tsid.pod-index:${POD_INDEX:0}}")
    private int podIndex;

    @PostConstruct
    public void init() {
        if (TsidUtil.isInitialized()) {
            log.warn("TsidUtil 已經初始化，跳過重複初始化");
            return;
        }

        try {
            TsidUtil.init(nodeIdBase, podIndex);
            int actualNodeId = nodeIdBase + podIndex;
            log.info("✅ TsidUtil 初始化成功 - Node ID: {} (base={}, pod={})",
                actualNodeId, nodeIdBase, podIndex);
        } catch (Exception e) {
            log.error("❌ TsidUtil 初始化失敗", e);
            throw new IllegalStateException("TSID 初始化失敗，服務無法啟動", e);
        }
    }
}
