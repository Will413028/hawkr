package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum SellerTaxEntityType implements CodeMeta {

    FARMER("FARMER", "FARMER", "農漁民／農戶", "個人從事農林漁牧生產"),
    SOLE_PROPRIETOR("SOLE_PROPRIETOR", "SOLE_PROPRIETOR", "獨資商號", "已辦商業登記的獨資事業"),
    PARTNERSHIP("PARTNERSHIP", "PARTNERSHIP", "合夥事業", "已辦商業登記的合夥事業"),
    COMPANY("COMPANY", "COMPANY", "公司", "依公司法設立"),
    OTHER("OTHER", "OTHER", "其他", "上述以外；ADM 審核時必須在 review_note 註明實際型態");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    SellerTaxEntityType(String code, String value, String label, String description) {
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

    private static final Map<String, SellerTaxEntityType> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(SellerTaxEntityType::code, e -> e));

    private static final Map<String, SellerTaxEntityType> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(SellerTaxEntityType::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static SellerTaxEntityType fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static SellerTaxEntityType fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
