package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum ShippingArea implements CodeMeta {

    MAIN_ISLAND("MAIN_ISLAND", "3401", "本島", "台灣本島"),
    OFFSHORE_ISLAND("OFFSHORE_ISLAND", "3402", "離島", "離島地區");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    ShippingArea(String code, String value, String label, String description) {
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

    private static final Map<String, ShippingArea> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(ShippingArea::code, e -> e));

    private static final Map<String, ShippingArea> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(ShippingArea::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static ShippingArea fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static ShippingArea fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
