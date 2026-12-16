package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum PayUniAuditDirection implements CodeMeta {

    OUTBOUND("OUTBOUND", "OUTBOUND", "出向", "我方 → PayUni 的 API 呼叫（含成功與各類失敗；由 payuni-java-client `onExchange` hook 或 ShipmentLabelService 手動補寫落庫）"),
    INBOUND("INBOUND", "INBOUND", "入向", "PayUni → 我方（webhook / return 導回）解密後的稽核紀錄");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    PayUniAuditDirection(String code, String value, String label, String description) {
        this.code = code;
        this.value = value;
        this.label = label;
        this.description = description;
    }

    @Override
    public String code() { return code; }

    @Override
    public String value() { return value; }

    @Override
    public String label() { return label; }

    @Override
    public String description() { return description; }

    private static final Map<String, PayUniAuditDirection> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(PayUniAuditDirection::code, e -> e));

    private static final Map<String, PayUniAuditDirection> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(PayUniAuditDirection::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static PayUniAuditDirection fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static PayUniAuditDirection fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
