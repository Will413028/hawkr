package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum OrderCancelByRole implements CodeMeta {

    SYSTEM("SYSTEM", "SYSTEM", "系統", "系統排程自動取消（payment timeout / shipment timeout）"),
    SELLER("SELLER", "SELLER", "賣家", "賣家透過售後申請取消（aftersales SellerCancel）"),
    BUYER("BUYER", "BUYER", "買家", "買家自願取消未付款訂單");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    OrderCancelByRole(String code, String value, String label, String description) {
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

    private static final Map<String, OrderCancelByRole> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(OrderCancelByRole::code, e -> e));

    private static final Map<String, OrderCancelByRole> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(OrderCancelByRole::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static OrderCancelByRole fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static OrderCancelByRole fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
