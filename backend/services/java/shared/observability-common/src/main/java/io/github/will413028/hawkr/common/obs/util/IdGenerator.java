package io.github.will413028.hawkr.common.obs.util;

import java.util.UUID;

public final class IdGenerator {
    private IdGenerator() {
    }

    public static String uuidV4Lower() {
        return UUID.randomUUID().toString().toLowerCase();
    }
}
