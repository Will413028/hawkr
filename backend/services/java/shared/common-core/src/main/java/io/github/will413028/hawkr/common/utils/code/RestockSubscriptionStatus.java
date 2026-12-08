package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum RestockSubscriptionStatus implements CodeMeta {

    ACTIVE("ACTIVE", "9501", "活躍中", "已訂閱，等待補貨事件；唯一可被 fan-out consumer 通知的狀態"),
    NOTIFIED("NOTIFIED", "9502", "已通知", "補貨 fan-out 已寫 inbox 並推 FCM；one-shot 機制下不再參與後續通知；終態（保留審計）"),
    CANCELLED("CANCELLED", "9503", "已取消", "買家主動取消訂閱；終態（保留審計）");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    RestockSubscriptionStatus(String code, String value, String label, String description) {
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

    private static final Map<String, RestockSubscriptionStatus> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(RestockSubscriptionStatus::code, e -> e));

    private static final Map<String, RestockSubscriptionStatus> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(RestockSubscriptionStatus::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static RestockSubscriptionStatus fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static RestockSubscriptionStatus fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
