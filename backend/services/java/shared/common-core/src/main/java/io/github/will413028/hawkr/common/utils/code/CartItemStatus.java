package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum CartItemStatus implements CodeMeta {

    NORMAL("NORMAL", "0", "正常", "可編輯、可刪除"),
    LOCKED("LOCKED", "1", "鎖定中", "結帳鎖定中，禁止修改");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    CartItemStatus(String code, String value, String label, String description) {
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

    private static final Map<String, CartItemStatus> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(CartItemStatus::code, e -> e));

    private static final Map<String, CartItemStatus> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(CartItemStatus::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static CartItemStatus fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static CartItemStatus fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
