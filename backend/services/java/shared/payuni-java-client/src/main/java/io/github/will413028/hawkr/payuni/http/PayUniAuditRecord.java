package io.github.will413028.hawkr.payuni.http;

import java.util.Map;

public record PayUniAuditRecord(
        String tradeNo,
        String refundNo,
        String merId,
        String apiPath,
        Map<String, Object> requestParams,
        String responseRaw,
        Map<String, Object> responseDecrypted,
        String outerStatus,
        String outerMessage,
        String errorCode,
        String errorMessage,
        Integer httpStatus,
        Long durationMs
) {
}
