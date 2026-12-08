package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum ProductCertificationActorRole implements CodeMeta {

    SYSTEM("SYSTEM", "SYSTEM", "系統", "背景查驗自動核准（`AUTO_APPROVE`）、被新號碼取代（`SUPERSEDE`），以及匯入／seed／存量遷移路徑送出的申請。`actor_account_id` 必為 null——沒有具體的人在按按鈕，不得拿 `store_id` 頂替"),
    SELLER("SELLER", "SELLER", "賣家", "賣家本人送出（`SUBMIT`）或撤回（`WITHDRAW`）；`actor_account_id` 是賣家的登入 principal"),
    ADMIN("ADMIN", "ADMIN", "管理員", "管理員核准／駁回／撤銷，以及代行工作階段中代替賣家送出（`source = DELEGATED_ADMIN`）。`actor_account_id` 是**管理員本人**，不是被代行的賣家——這正是代行路徑事後追責的唯一依據");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    ProductCertificationActorRole(String code, String value, String label, String description) {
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

    private static final Map<String, ProductCertificationActorRole> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(ProductCertificationActorRole::code, e -> e));

    private static final Map<String, ProductCertificationActorRole> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(ProductCertificationActorRole::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static ProductCertificationActorRole fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static ProductCertificationActorRole fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
