package io.github.will413028.hawkr.order;

import java.util.UUID;

public final class TestIds {
    private TestIds() {
    }

    public static UUID id(long n) {
        return new UUID(0x0192f3a47b1c7d2eL, 0x8f3a000000000000L | n);
    }
}
