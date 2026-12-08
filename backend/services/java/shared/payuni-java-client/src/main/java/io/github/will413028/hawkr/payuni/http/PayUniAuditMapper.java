package io.github.will413028.hawkr.payuni.http;

import java.util.LinkedHashMap;
import java.util.Map;
import java.util.Set;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import java.util.stream.Collectors;

public final class PayUniAuditMapper {
    private PayUniAuditMapper() {
    }

    private static final String[] TRADE_NO_KEYS = {"MerTradeNo", "ShipTradeNo"};
    private static final String[] REFUND_NO_KEYS = {"RefundNo", "MerRefundNo"};

    private static final Set<String> CREDENTIAL_KEYS_LOWER = Set.of(
            "customertoken", "hash", "hashinfo", "token",
            "cardno", "card", "cvc", "cvv", "pan");

    private static final Pattern HTML_CREDENTIAL_INPUT = Pattern.compile(
            "(name\\s*=\\s*['\"](?:" + CREDENTIAL_KEYS_LOWER.stream()
                    .map(Pattern::quote).collect(Collectors.joining("|"))
                    + ")['\"]\\s+value\\s*=\\s*['\"])([^'\"]*)(['\"])",
            Pattern.CASE_INSENSITIVE);

    public static PayUniAuditRecord toAuditRecord(PayUniExchangeContext ctx) {
        Map<String, String> req = ctx.getRequestParams();
        String merId = req != null && req.get("MerID") != null && !req.get("MerID").isBlank()
                ? req.get("MerID") : ctx.getMerId();
        return new PayUniAuditRecord(
                clamp(firstNonBlank(req, TRADE_NO_KEYS), 32),
                clamp(firstNonBlank(req, REFUND_NO_KEYS), 32),
                clamp(merId, 20),
                clamp(ctx.getPath(), 100),
                maskCredentials(req),
                maskHtmlCredentials(ctx.getRawResponseBody()),
                maskCredentials(ctx.getDecryptedPayload()),
                clamp(ctx.getOuterStatus(), 20),
                ctx.getOuterMessage(),
                clamp(ctx.getErrorCode(), 50),
                ctx.getErrorMessage(),
                ctx.getHttpStatus(),
                ctx.getDurationMs()
        );
    }

    public static void applyTo(PayUniAuditRecord record, PayUniAuditLogRow row) {
        row.setTradeNo(record.tradeNo());
        row.setRefundNo(record.refundNo());
        row.setMerId(record.merId());
        row.setApiPath(record.apiPath());
        row.setRequestParams(record.requestParams());
        row.setResponseRaw(record.responseRaw());
        row.setResponseDecrypted(record.responseDecrypted());
        row.setOuterStatus(record.outerStatus());
        row.setOuterMessage(record.outerMessage());
        row.setErrorCode(record.errorCode());
        row.setErrorMessage(record.errorMessage());
        row.setHttpStatus(record.httpStatus());
        row.setDurationMs(record.durationMs());
    }

    public static Map<String, Object> maskCredentials(Map<String, String> source) {
        if (source == null) {
            return null;
        }
        Map<String, Object> masked = new LinkedHashMap<>(source.size());
        for (Map.Entry<String, String> e : source.entrySet()) {
            String key = e.getKey();
            String value = e.getValue();
            if (key != null && CREDENTIAL_KEYS_LOWER.contains(key.toLowerCase())) {
                masked.put(key, mask(value));
            } else {
                masked.put(key, value);
            }
        }
        return masked;
    }

    public static String maskHtmlCredentials(String html) {
        if (html == null || html.isEmpty()) {
            return html;
        }
        Matcher m = HTML_CREDENTIAL_INPUT.matcher(html);
        if (!m.find()) {
            return html;
        }
        StringBuilder sb = new StringBuilder();
        do {
            m.appendReplacement(sb, Matcher.quoteReplacement(m.group(1) + mask(m.group(2)) + m.group(3)));
        } while (m.find());
        m.appendTail(sb);
        return sb.toString();
    }

    static String mask(String value) {
        if (value == null || value.isEmpty()) {
            return value;
        }
        int len = value.length();
        if (len <= 8) {
            return "*".repeat(len);
        }
        return value.substring(0, 2) + "*".repeat(len - 4) + value.substring(len - 2);
    }

    public static String clamp(String value, int maxLen) {
        if (value == null || value.length() <= maxLen) {
            return value;
        }
        return value.substring(0, maxLen);
    }

    private static String firstNonBlank(Map<String, String> params, String[] keys) {
        if (params == null) {
            return null;
        }
        for (String key : keys) {
            String v = params.get(key);
            if (v != null && !v.isBlank()) {
                return v;
            }
        }
        return null;
    }
}
