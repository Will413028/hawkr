package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum CommerceModel implements CodeMeta {

    SELLER_DIRECT("SELLER_DIRECT", "SELLER_DIRECT", "賣家直營", "賣家為收款主體與開票人。**既有全部訂單皆為本值**，收款走 payment 模組（賣家的收款帳戶）。撥款資格述詞對本值回 NOT_APPLICABLE——不是「不合格」，是不在撥款軸上"),
    PLATFORM_CONSIGNMENT("PLATFORM_CONSIGNMENT", "PLATFORM_CONSIGNMENT", "平台受託代銷", "平台以代理商戶收款、對買家開票，再結算撥付賣家。**必須帶 `consignment_agreement_version`**（`chk_orders_consignment_agreement`），且 `collection_model` 必須是 PLATFORM_AGENT_MERCHANT");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    CommerceModel(String code, String value, String label, String description) {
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

    private static final Map<String, CommerceModel> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(CommerceModel::code, e -> e));

    private static final Map<String, CommerceModel> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(CommerceModel::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static CommerceModel fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static CommerceModel fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
