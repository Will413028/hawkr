package io.github.will413028.hawkr.common.grpc;

public final class InternalAuthConfig {
    public static final String MODE_OFF = "off";
    public static final String MODE_PERMISSIVE = "permissive";
    public static final String MODE_ENFORCING = "enforcing";

    private static final long DEFAULT_TS_WINDOW_SECONDS = 300L;

    private static volatile String mode = MODE_PERMISSIVE;
    private static volatile String secret = "";
    private static volatile String secretPrev = "";
    private static volatile long tsWindowSeconds = DEFAULT_TS_WINDOW_SECONDS;

    private InternalAuthConfig() {}

    public static void configure(String mode, String secret, String secretPrev, long tsWindowSeconds) {
        InternalAuthConfig.mode = normalizeMode(mode);
        InternalAuthConfig.secret = secret == null ? "" : secret;
        InternalAuthConfig.secretPrev = secretPrev == null ? "" : secretPrev;
        InternalAuthConfig.tsWindowSeconds = tsWindowSeconds > 0 ? tsWindowSeconds : DEFAULT_TS_WINDOW_SECONDS;
    }

    private static String normalizeMode(String m) {
        if (m == null) {
            return MODE_PERMISSIVE;
        }
        String v = m.trim().toLowerCase();
        return switch (v) {
            case MODE_OFF, MODE_PERMISSIVE, MODE_ENFORCING -> v;
            default -> MODE_PERMISSIVE;
        };
    }

    public static String mode() {
        return mode;
    }

    public static String secret() {
        return secret;
    }

    public static String secretPrev() {
        return secretPrev;
    }

    public static long tsWindowSeconds() {
        return tsWindowSeconds;
    }

    public static boolean isOff() {
        return MODE_OFF.equals(mode);
    }

    public static boolean isEnforcing() {
        return MODE_ENFORCING.equals(mode);
    }

    public static boolean hasSecret() {
        return secret != null && !secret.isEmpty();
    }
}
