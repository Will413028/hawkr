package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum InvoiceIssuerType implements CodeMeta {

    SELLER("SELLER", "SELLER", "賣家", "issuer_ref_id = sellers.store_id（store surrogate，非 account_id）"),
    PLATFORM("PLATFORM", "PLATFORM", "平台", "issuer_ref_id 恆為 0。用於平台代製收據（PLATFORM_RECEIPT）**以及平台以自己名義開立的發票**（對賣家的服務費／對買家的訂閱費／對非會員的對外收費）；Phase 1 由 ADM 手動觸發");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    InvoiceIssuerType(String code, String value, String label, String description) {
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

    private static final Map<String, InvoiceIssuerType> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(InvoiceIssuerType::code, e -> e));

    private static final Map<String, InvoiceIssuerType> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(InvoiceIssuerType::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static InvoiceIssuerType fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static InvoiceIssuerType fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
