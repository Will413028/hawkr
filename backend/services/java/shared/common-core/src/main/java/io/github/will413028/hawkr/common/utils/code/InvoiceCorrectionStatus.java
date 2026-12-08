package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum InvoiceCorrectionStatus implements CodeMeta {

    REQUESTED("REQUESTED", "REQUESTED", "已送出", "買家送出，等待預檢"),
    REJECTED("REJECTED", "REJECTED", "已婉拒", "預檢不通過或確認無法修改；reject_reason_code 必填（終態）"),
    UPDATED_BEFORE_ISSUE("UPDATED_BEFORE_ISSUE", "UPDATED_BEFORE_ISSUE", "開立前已更新", "尚未送出 AMEGO，直接改快照並遞增 snapshot_version（終態）"),
    VOID_REISSUE_IN_PROGRESS("VOID_REISSUE_IN_PROGRESS", "VOID_REISSUE_IN_PROGRESS", "作廢重開處理中", "已開立，預檢通過，正在作廢並重開"),
    REISSUE_FAILED("REISSUE_FAILED", "REISSUE_FAILED", "重開失敗（買家手上無憑證）", "**最高優先級**：原發票已作廢、新發票不存在。獨立 ADM 佇列 ＋ 15 分鐘告警。⚠️ 與已刪除的 VOID_FAILED 的根本差別：本值買家手上一張憑證都沒有，作廢被拒時原發票仍然有效"),
    COMPLETED("COMPLETED", "COMPLETED", "已完成", "作廢與重開皆成功，原件已轉 SUPERSEDED（終態）");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    InvoiceCorrectionStatus(String code, String value, String label, String description) {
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

    private static final Map<String, InvoiceCorrectionStatus> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(InvoiceCorrectionStatus::code, e -> e));

    private static final Map<String, InvoiceCorrectionStatus> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(InvoiceCorrectionStatus::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static InvoiceCorrectionStatus fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static InvoiceCorrectionStatus fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
