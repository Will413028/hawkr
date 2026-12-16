package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum ReportStatus implements CodeMeta {

    PENDING("PENDING", "PENDING", "待處理", "尚未有管理員處置，DB 預設值"),
    RESOLVED_HIDDEN("RESOLVED_HIDDEN", "RESOLVED_HIDDEN", "已隱藏", "處置為 `HIDE_TARGET`，被檢舉內容已下架"),
    RESOLVED_WARNED("RESOLVED_WARNED", "RESOLVED_WARNED", "已警告", "處置為 `WARN_USER`，內容保留"),
    RESOLVED_BANNED("RESOLVED_BANNED", "RESOLVED_BANNED", "已停權", "處置為 `BAN_USER`，被檢舉人帳號停權"),
    DISMISSED("DISMISSED", "DISMISSED", "已駁回", "處置為 `DISMISS`，檢舉不成立、內容保留"),
    APPEALED("APPEALED", "APPEALED", "申訴中", "已處置後被申訴重開（`AdminReopen`），等待覆核；與 PENDING 分開才分得出「沒人看過」與「看過但被質疑」");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    ReportStatus(String code, String value, String label, String description) {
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

    private static final Map<String, ReportStatus> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(ReportStatus::code, e -> e));

    private static final Map<String, ReportStatus> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(ReportStatus::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static ReportStatus fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static ReportStatus fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
