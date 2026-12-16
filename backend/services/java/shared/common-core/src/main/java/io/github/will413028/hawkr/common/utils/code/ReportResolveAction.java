package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum ReportResolveAction implements CodeMeta {

    HIDE_TARGET("HIDE_TARGET", "HIDE_TARGET", "隱藏內容", "被檢舉內容下架（寫入 `hidden_at`），單子轉 `RESOLVED_HIDDEN`"),
    WARN_USER("WARN_USER", "WARN_USER", "警告使用者", "記錄警告、內容保留，單子轉 `RESOLVED_WARNED`"),
    BAN_USER("BAN_USER", "BAN_USER", "停權使用者", "停權被檢舉人帳號，單子轉 `RESOLVED_BANNED`"),
    DISMISS("DISMISS", "DISMISS", "駁回檢舉", "檢舉不成立、內容保留，單子轉 `DISMISSED`");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    ReportResolveAction(String code, String value, String label, String description) {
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

    private static final Map<String, ReportResolveAction> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(ReportResolveAction::code, e -> e));

    private static final Map<String, ReportResolveAction> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(ReportResolveAction::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static ReportResolveAction fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static ReportResolveAction fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
