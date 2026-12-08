package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum ShippingTemperature implements CodeMeta {

    AMBIENT("AMBIENT", "3201", "常溫", "常溫運送"),
    CHILLED("CHILLED", "3202", "冷藏", "冷藏運送"),
    FROZEN("FROZEN", "3203", "冷凍", "冷凍運送");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    ShippingTemperature(String code, String value, String label, String description) {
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

    private static final Map<String, ShippingTemperature> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(ShippingTemperature::code, e -> e));

    private static final Map<String, ShippingTemperature> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(ShippingTemperature::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static ShippingTemperature fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static ShippingTemperature fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
