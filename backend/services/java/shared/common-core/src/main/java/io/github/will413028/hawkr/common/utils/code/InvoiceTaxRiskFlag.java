package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum InvoiceTaxRiskFlag implements CodeMeta {

    TAX_ID_MISMATCH_KYC("TAX_ID_MISMATCH_KYC", "TAX_ID_MISMATCH_KYC", "統編與實名資料不符", "申請填寫的統編與賣家 KYC 認證單上的統編不同；提示 ADM 追問，不是駁回理由"),
    REPEAT_APPLICATION("REPEAT_APPLICATION", "REPEAT_APPLICATION", "90 天內重複送審", "90 天內第 3 次以上送審（與決策 C3 的 7 天冷卻是兩件事：冷卻擋的是頻率，本旗標提示的是模式）"),
    OPEN_COMPLAINTS("OPEN_COMPLAINTS", "OPEN_COMPLAINTS", "有未結案發票申訴", "該賣家有 `invoice_complaints.status ∈ {OPEN, OVERDUE, SELLER_RESPONDED, ESCALATED_TO_ADM}` 的案件");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    InvoiceTaxRiskFlag(String code, String value, String label, String description) {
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

    private static final Map<String, InvoiceTaxRiskFlag> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(InvoiceTaxRiskFlag::code, e -> e));

    private static final Map<String, InvoiceTaxRiskFlag> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(InvoiceTaxRiskFlag::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static InvoiceTaxRiskFlag fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static InvoiceTaxRiskFlag fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
