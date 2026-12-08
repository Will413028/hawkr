package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum SellerWorkspaceEventType implements CodeMeta {

    SELLER_ORDER_UPDATED("SELLER_ORDER_UPDATED", "SELLER_ORDER_UPDATED", "賣家訂單狀態更新", "Routing key `seller.order.updated`；order-service 所有 order 狀態 commit 後發布，gateway SSE 推賣家訂單管理頁刷新"),
    SELLER_AFTER_SALE_UPDATED("SELLER_AFTER_SALE_UPDATED", "SELLER_AFTER_SALE_UPDATED", "賣家售後狀態更新", "Routing key `seller.after_sale.updated`；aftersales-service case 狀態流轉後發布，gateway SSE 推賣家售後列表刷新");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    SellerWorkspaceEventType(String code, String value, String label, String description) {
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

    private static final Map<String, SellerWorkspaceEventType> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(SellerWorkspaceEventType::code, e -> e));

    private static final Map<String, SellerWorkspaceEventType> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(SellerWorkspaceEventType::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static SellerWorkspaceEventType fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static SellerWorkspaceEventType fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
