package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum DelegationEventType implements CodeMeta {

    DELEGATION_OPERATION_COMPLETED("DELEGATION_OPERATION_COMPLETED", "DELEGATION_OPERATION_COMPLETED", "代行寫入完成", "Routing key `delegation.operation.completed`；稽核列 confirm 為 SUCCEEDED 且 notify_seller 為 true 後由 outbox 發出；notification-service consume 後以站內訊息通知賣家（inbox 加 App 推播，push_mode 為 visible；平台無 Email 通道），以 audit_log_id 保冪等");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    DelegationEventType(String code, String value, String label, String description) {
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

    private static final Map<String, DelegationEventType> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(DelegationEventType::code, e -> e));

    private static final Map<String, DelegationEventType> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(DelegationEventType::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static DelegationEventType fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static DelegationEventType fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
