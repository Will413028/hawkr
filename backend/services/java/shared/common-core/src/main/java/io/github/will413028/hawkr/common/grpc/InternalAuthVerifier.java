package io.github.will413028.hawkr.common.grpc;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;

public final class InternalAuthVerifier {
    private InternalAuthVerifier() {}

    public static boolean verify(String serviceName, String ts, String nonce,
                                 String accountIdOrEmpty, String sigBase64) {
        if (sigBase64 == null || sigBase64.isBlank()) {
            return false;
        }
        if (!InternalAuthConfig.hasSecret()) {
            return false;
        }
        if (ts == null || ts.isBlank()) {
            return false;
        }
        long tsVal;
        try {
            tsVal = Long.parseLong(ts.trim());
        } catch (NumberFormatException e) {
            return false;
        }
        long now = System.currentTimeMillis() / 1000L;
        if (Math.abs(now - tsVal) > InternalAuthConfig.tsWindowSeconds()) {
            return false;
        }

        String canonical = InternalAuthSigner.canonical(
                serviceName,
                ts.trim(),
                nonce == null ? "" : nonce,
                accountIdOrEmpty == null ? "" : accountIdOrEmpty);

        if (matches(InternalAuthConfig.secret(), canonical, sigBase64)) {
            return true;
        }
        String prev = InternalAuthConfig.secretPrev();
        return prev != null && !prev.isEmpty() && matches(prev, canonical, sigBase64);
    }

    private static boolean matches(String secret, String canonical, String sigBase64) {
        String expected = InternalAuthSigner.sign(secret, canonical);
        return MessageDigest.isEqual(
                expected.getBytes(StandardCharsets.UTF_8),
                sigBase64.getBytes(StandardCharsets.UTF_8));
    }
}
