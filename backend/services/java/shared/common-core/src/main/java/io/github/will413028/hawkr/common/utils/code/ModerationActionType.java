package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum ModerationActionType implements CodeMeta {

    AUTO_REJECT("AUTO_REJECT", "AUTO_REJECT", "系統自動下架", "沒有檢舉單的系統處置（路徑 D），`report_id` 為 NULL。**本期無 emitter**，見上方說明"),
    HIDE_TARGET("HIDE_TARGET", "HIDE_TARGET", "隱藏內容", "對應 `ReportResolveAction.HIDE_TARGET`"),
    WARN_USER("WARN_USER", "WARN_USER", "警告使用者", "對應 `ReportResolveAction.WARN_USER`"),
    BAN_USER("BAN_USER", "BAN_USER", "停權使用者", "對應 `ReportResolveAction.BAN_USER`"),
    DISMISS("DISMISS", "DISMISS", "駁回檢舉", "對應 `ReportResolveAction.DISMISS`"),
    REOPEN("REOPEN", "REOPEN", "重開申訴", "被處置者申訴後由管理員重開，檢舉單轉 `APPEALED`；不是終態裁決，故不存在於 `ReportResolveAction`");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    ModerationActionType(String code, String value, String label, String description) {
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

    private static final Map<String, ModerationActionType> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(ModerationActionType::code, e -> e));

    private static final Map<String, ModerationActionType> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(ModerationActionType::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static ModerationActionType fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static ModerationActionType fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
