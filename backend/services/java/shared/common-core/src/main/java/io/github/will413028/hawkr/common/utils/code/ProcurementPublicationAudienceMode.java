package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum ProcurementPublicationAudienceMode implements CodeMeta {

    WISH_POOL("WISH_POOL", "WISH_POOL", "許願池", "公開池，不指定對象；不需要 `candidateSet`，空 recipient list 不得冒充本模式"),
    DIRECT_RECIPIENTS("DIRECT_RECIPIENTS", "DIRECT_RECIPIENTS", "指定對象", "引用 `candidateSet` 與 ordered recipient 身分快照");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    ProcurementPublicationAudienceMode(String code, String value, String label, String description) {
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

    private static final Map<String, ProcurementPublicationAudienceMode> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(ProcurementPublicationAudienceMode::code, e -> e));

    private static final Map<String, ProcurementPublicationAudienceMode> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(ProcurementPublicationAudienceMode::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static ProcurementPublicationAudienceMode fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static ProcurementPublicationAudienceMode fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
