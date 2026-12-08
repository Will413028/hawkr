package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum ProductCertificationGovVerifyState implements CodeMeta {

    PENDING("PENDING", "PENDING", "待查驗", "DB 預設值；背景查驗事件尚未處理完成"),
    VERIFIED("VERIFIED", "VERIFIED", "查驗通過", "政府資料查得到且推導出的 `validity = VALID`。⚠️ 只有 3701 有機（有權威 `Status` 欄＋效期＋編號一對一）會據此自動核准"),
    NOT_FOUND("NOT_FOUND", "NOT_FOUND", "查無此編號", "政府資料查無此編號。**不是**上游故障——上游故障一律落 `UNAVAILABLE`"),
    EXPIRED("EXPIRED", "EXPIRED", "證書已失效", "查得到但推導出 `EXPIRED`／`TERMINATED`／`SUSPENDED`；需人工審"),
    UNSUPPORTED("UNSUPPORTED", "UNSUPPORTED", "不支援線上查驗", "3704 HACCP／3705 ISO／3706 GMP 無政府開放資料介面，永遠人工審，不排背景查驗"),
    UNAVAILABLE("UNAVAILABLE", "UNAVAILABLE", "查驗服務不可用", "政府 API 逾時／連線失敗／回應的 `RS` 欄不是 OK／編號自我校驗失敗／斷路器命中。ADM 可稍後按「重新查驗」重試");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    ProductCertificationGovVerifyState(String code, String value, String label, String description) {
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

    private static final Map<String, ProductCertificationGovVerifyState> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(ProductCertificationGovVerifyState::code, e -> e));

    private static final Map<String, ProductCertificationGovVerifyState> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(ProductCertificationGovVerifyState::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static ProductCertificationGovVerifyState fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static ProductCertificationGovVerifyState fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
