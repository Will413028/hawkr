package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum ProcurementWishPoolPolicy implements CodeMeta {

    ALL_ACTIVE_SELLERS_V1("WISH_POOL_ALL_ACTIVE_SELLERS_V1", "WISH_POOL_ALL_ACTIVE_SELLERS_V1", "全站未停權賣家 v1", "Wish Pool 受眾政策 v1：全站所有未停權的賣家，無分類、地區或分級限制");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    ProcurementWishPoolPolicy(String code, String value, String label, String description) {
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

    private static final Map<String, ProcurementWishPoolPolicy> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(ProcurementWishPoolPolicy::code, e -> e));

    private static final Map<String, ProcurementWishPoolPolicy> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(ProcurementWishPoolPolicy::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static ProcurementWishPoolPolicy fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static ProcurementWishPoolPolicy fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
