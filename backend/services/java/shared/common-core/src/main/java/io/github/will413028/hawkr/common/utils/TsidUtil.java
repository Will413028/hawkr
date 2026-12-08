package io.github.will413028.hawkr.common.utils;

import com.github.f4b6a3.tsid.TsidCreator;
import com.github.f4b6a3.tsid.TsidFactory;

public class TsidUtil {
    private static volatile TsidFactory factory;
    private static volatile boolean initialized = false;

    public static synchronized void init(int nodeIdBase, int podIndex) {
        if (initialized) {
            throw new IllegalStateException("TsidUtil 已經初始化，不可重複初始化");
        }

        int nodeId = nodeIdBase + podIndex;

        if (nodeId < 0 || nodeId > 1023) {
            throw new IllegalArgumentException(
                String.format("Node ID 必須在 0-1023 範圍內，當前值：%d (base=%d + pod=%d)",
                    nodeId, nodeIdBase, podIndex)
            );
        }

        factory = TsidFactory.builder()
            .withNodeBits(10)
            .withNode(nodeId)
            .build();

        initialized = true;
    }

    public static Long generate() {
        if (!initialized) {
            throw new IllegalStateException(
                "TsidUtil 尚未初始化，請先呼叫 TsidUtil.init(nodeIdBase, podIndex)"
            );
        }
        return factory.create().toLong();
    }

    public static Long generateDefault() {
        return TsidCreator.getTsid().toLong();
    }

    public static boolean isInitialized() {
        return initialized;
    }

    static synchronized void reset() {
        factory = null;
        initialized = false;
    }
}
