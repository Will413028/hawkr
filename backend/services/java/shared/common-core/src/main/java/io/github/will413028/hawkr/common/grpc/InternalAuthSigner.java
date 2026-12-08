package io.github.will413028.hawkr.common.grpc;

import javax.crypto.Mac;
import javax.crypto.spec.SecretKeySpec;
import java.nio.charset.StandardCharsets;
import java.security.SecureRandom;
import java.util.Base64;
import java.util.HexFormat;

public final class InternalAuthSigner {
    private static final SecureRandom RANDOM = new SecureRandom();

    private InternalAuthSigner() {}

    public static String canonical(String serviceName, String ts, String nonce, String accountIdOrEmpty) {
        return serviceName + "\n" + ts + "\n" + nonce + "\n" + accountIdOrEmpty;
    }

    public static String sign(String secret, String canonical) {
        try {
            Mac mac = Mac.getInstance("HmacSHA256");
            mac.init(new SecretKeySpec(secret.getBytes(StandardCharsets.UTF_8), "HmacSHA256"));
            byte[] raw = mac.doFinal(canonical.getBytes(StandardCharsets.UTF_8));
            return Base64.getEncoder().encodeToString(raw);
        } catch (Exception e) {
            throw new IllegalStateException("HMAC-SHA256 簽章失敗", e);
        }
    }

    public static String newNonce() {
        byte[] b = new byte[16];
        RANDOM.nextBytes(b);
        return HexFormat.of().formatHex(b);
    }

    public static String currentTs() {
        return Long.toString(System.currentTimeMillis() / 1000L);
    }
}
