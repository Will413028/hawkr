package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum ProcurementPublicationState implements CodeMeta {

    PUBLISHED("PUBLISHED", "PUBLISHED", "已建立發布", "server transaction 完成；**不代表已投遞或已被看到**"),
    SUPERSEDED("SUPERSEDED", "SUPERSEDED", "已被後續發布取代", "同一 request 的新一次發布取代本次"),
    CANCELLED("CANCELLED", "CANCELLED", "已取消", "買家撤回本次發布");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    ProcurementPublicationState(String code, String value, String label, String description) {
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

    private static final Map<String, ProcurementPublicationState> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(ProcurementPublicationState::code, e -> e));

    private static final Map<String, ProcurementPublicationState> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(ProcurementPublicationState::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static ProcurementPublicationState fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static ProcurementPublicationState fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
