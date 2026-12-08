package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum RefundSource implements CodeMeta {

    AFTERSALE_CASE("AFTERSALE_CASE", "AFTERSALE_CASE", "售後案件退款", "AfterSalesRefundEventHandler.handleRefundCompleted（僅 duplicate == false 分支）"),
    SELLER_CANCEL("SELLER_CANCEL", "SELLER_CANCEL", "賣家取消訂單", "AfterSalesEventConsumer.onCancelCompleted 新抽的 tx handler"),
    AUTO_REFUND("AUTO_REFUND", "AUTO_REFUND", "系統自動退款", "AutoRefundTxHandler.completeAutoRefund");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    RefundSource(String code, String value, String label, String description) {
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

    private static final Map<String, RefundSource> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(RefundSource::code, e -> e));

    private static final Map<String, RefundSource> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(RefundSource::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static RefundSource fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static RefundSource fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
