package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum ShippingType implements CodeMeta {

    HOME_DELIVERY("HOME_DELIVERY", "3652", "宅配到府", "宅配 / 黑貓等到府配送"),
    MERCHANT_DELIVERY("MERCHANT_DELIVERY", "3654", "商家自送", "商家自有配送流程，對應運送方式 3005（RFQ 訂單的站外業者自行出貨）");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    ShippingType(String code, String value, String label, String description) {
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

    private static final Map<String, ShippingType> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(ShippingType::code, e -> e));

    private static final Map<String, ShippingType> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(ShippingType::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static ShippingType fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static ShippingType fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
