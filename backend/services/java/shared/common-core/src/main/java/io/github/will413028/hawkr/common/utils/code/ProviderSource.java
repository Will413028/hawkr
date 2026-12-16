package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum ProviderSource implements CodeMeta {

    PAYMENT("PAYMENT", "PAYMENT", "付款", "付款收單環節（PayUni 交易建立 / 授權 / 入帳）。同時帶出 `providerTradeNo`"),
    PAYMENT_REFUND("PAYMENT_REFUND", "PAYMENT_REFUND", "付款退款", "金流退款環節（PayUni 退款請求與結果）。同時帶出 `providerRefundNo`"),
    SHIPPING("SHIPPING", "SHIPPING", "物流", "物流環節（建單 / 叫件 / 配送狀態回拋）。同時帶出 `shipTradeNo`");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    ProviderSource(String code, String value, String label, String description) {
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

    private static final Map<String, ProviderSource> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(ProviderSource::code, e -> e));

    private static final Map<String, ProviderSource> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(ProviderSource::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static ProviderSource fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static ProviderSource fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
