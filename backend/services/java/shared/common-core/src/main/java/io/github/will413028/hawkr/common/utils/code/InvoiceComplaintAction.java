package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum InvoiceComplaintAction implements CodeMeta {

    RESENT("RESENT", "RESENT", "已重新寄送", "actor = SELLER；端點 36。原發票存在，賣家重寄通知／載具"),
    REISSUED("REISSUED", "REISSUED", "已補開或更正", "actor = SELLER；端點 36"),
    NEED_PLATFORM_HELP("NEED_PLATFORM_HELP", "NEED_PLATFORM_HELP", "需要平台協助", "actor = SELLER；端點 36。必填說明，同時把案件推進 `ESCALATED_TO_ADM`（58 §7 K03）"),
    REMINDED("REMINDED", "REMINDED", "平台已提醒賣家", "actor = ADMIN；端點 60 的 `REMIND_SELLER`。不改變狀態也不改變 SLA"),
    DECIDED_RESOLVED("DECIDED_RESOLVED", "DECIDED_RESOLVED", "平台判定已解決", "actor = ADMIN；端點 60 的 `DECIDE_RESOLVED`（58 §7 K08）"),
    DECIDED_VIOLATION("DECIDED_VIOLATION", "DECIDED_VIOLATION", "平台判定賣家違規", "actor = ADMIN；端點 60 的 `DECIDE_VIOLATION`（58 §7 K09）。**只有這個值計入 90 天違規計數**");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    InvoiceComplaintAction(String code, String value, String label, String description) {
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

    private static final Map<String, InvoiceComplaintAction> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(InvoiceComplaintAction::code, e -> e));

    private static final Map<String, InvoiceComplaintAction> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(InvoiceComplaintAction::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static InvoiceComplaintAction fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static InvoiceComplaintAction fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
