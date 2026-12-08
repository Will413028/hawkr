package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum DelegationAuthorizationAction implements CodeMeta {

    GRANT("GRANT", "GRANT", "開通授權", "該店此前沒有任何授權列，首次建立"),
    REINSTATE("REINSTATE", "REINSTATE", "重新開通授權", "對已撤回的授權列復權；`uq_sda_store` 一店終生一列，復權是 UPDATE 同一列而非新增第二列"),
    UPDATE("UPDATE", "UPDATE", "調整授權範圍", "對有效授權列全量取代 capability／依據／期限；打到已撤回的列一律拒絕（9264），不得靜默復權"),
    REVOKE("REVOKE", "REVOKE", "撤回授權", "撤回授權，並在同一 transaction 內連帶中止該店進行中的代行工作階段");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    DelegationAuthorizationAction(String code, String value, String label, String description) {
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

    private static final Map<String, DelegationAuthorizationAction> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(DelegationAuthorizationAction::code, e -> e));

    private static final Map<String, DelegationAuthorizationAction> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(DelegationAuthorizationAction::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static DelegationAuthorizationAction fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static DelegationAuthorizationAction fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
