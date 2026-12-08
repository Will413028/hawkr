package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum ProcurementOrderProvisioningState implements CodeMeta {

    CREATING_ORDER("CREATING_ORDER", "CREATING_ORDER", "訂單建立中", "已接受、價格已凍結、**尚未付款**；`orderNo` 與 `paymentDeadline` 為空字串"),
    ORDER_CREATED("ORDER_CREATED", "ORDER_CREATED", "訂單已建立", "order shell 已建；`orderNo` 與 `paymentDeadline` 此時才有值"),
    ORDER_FAILED("ORDER_FAILED", "ORDER_FAILED", "建單失敗", "需要前滾或補償；acceptance 本身仍成立");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    ProcurementOrderProvisioningState(String code, String value, String label, String description) {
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

    private static final Map<String, ProcurementOrderProvisioningState> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(ProcurementOrderProvisioningState::code, e -> e));

    private static final Map<String, ProcurementOrderProvisioningState> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(ProcurementOrderProvisioningState::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static ProcurementOrderProvisioningState fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static ProcurementOrderProvisioningState fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
