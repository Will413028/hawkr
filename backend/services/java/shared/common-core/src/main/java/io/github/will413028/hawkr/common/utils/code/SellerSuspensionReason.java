package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum SellerSuspensionReason implements CodeMeta {

    POLICY_VIOLATION("POLICY_VIOLATION", "9601", "違反平台規範", "賣家行為違反平台使用規範"),
    REPEATED_WARNING_IGNORED("REPEATED_WARNING_IGNORED", "9602", "屢勸不改", "已多次警告仍未改善"),
    OTHER("OTHER", "9603", "其他", "其他停權原因，搭配 admin 備註顯示");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    SellerSuspensionReason(String code, String value, String label, String description) {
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

    private static final Map<String, SellerSuspensionReason> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(SellerSuspensionReason::code, e -> e));

    private static final Map<String, SellerSuspensionReason> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(SellerSuspensionReason::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static SellerSuspensionReason fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static SellerSuspensionReason fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
