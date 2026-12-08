package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum InvoiceDocumentTimelineEvent implements CodeMeta {

    ISSUED("ISSUED", "ISSUED", "已開立", "投影自 `subject_type='DOCUMENT'` 且 `to_status='ISSUED'`（58 §7.3.1）"),
    UPDATED("UPDATED", "UPDATED", "已修改", "投影自 `subject_type='CORRECTION_REQUEST'` 且 `to_status='UPDATED_BEFORE_ISSUE'`（58 §7.3.6 **R03**，開票前改快照）"),
    VOIDED("VOIDED", "VOIDED", "已作廢", "投影自 `subject_type='DOCUMENT'` 且 `to_status='VOIDED'`（58 §7.3.1；該轉態由 §7.3.7 **G09** 的作廢副作用寫入）"),
    REISSUED("REISSUED", "REISSUED", "已重新開立", "投影自 `subject_type='DOCUMENT'` 且 `to_status='SUPERSEDED'`（58 §7.3.1「重開文件轉 `ISSUED`」那一列）。⚠️ 這一列落在**舊文件**的時間軸上；新文件的時間軸只有它自己的 `ISSUED`"),
    ALLOWANCE_APPLIED("ALLOWANCE_APPLIED", "ALLOWANCE_APPLIED", "已開立折讓", "投影自 `subject_type='ADJUSTMENT'` 且 `to_status='COMPLETED'`，並要求該 `invoice_adjustments.adjustment_type='ALLOWANCE'` 且 `document_id` ＝本文件（58 §7.3.7 **G09**／**G13**／**G17**）");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    InvoiceDocumentTimelineEvent(String code, String value, String label, String description) {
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

    private static final Map<String, InvoiceDocumentTimelineEvent> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(InvoiceDocumentTimelineEvent::code, e -> e));

    private static final Map<String, InvoiceDocumentTimelineEvent> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(InvoiceDocumentTimelineEvent::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static InvoiceDocumentTimelineEvent fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static InvoiceDocumentTimelineEvent fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
