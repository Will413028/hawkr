package io.github.will413028.hawkr.common.utils.code;

import java.util.*;
import java.util.stream.Collectors;

public enum MediaUploadSessionStatus implements CodeMeta {

    INIT("INIT", "7001", "INIT", "已建立上傳會話"),
    COMPLETED("COMPLETED", "7002", "COMPLETED", "已完成上傳等待轉正"),
    FINALIZED("FINALIZED", "7003", "FINALIZED", "已轉正為正式資產"),
    EXPIRED("EXPIRED", "7004", "EXPIRED", "會話過期可由 GC 清理");

    private final String code;
    private final String value;
    private final String label;
    private final String description;

    MediaUploadSessionStatus(String code, String value, String label, String description) {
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

    private static final Map<String, MediaUploadSessionStatus> BY_CODE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(MediaUploadSessionStatus::code, e -> e));

    private static final Map<String, MediaUploadSessionStatus> BY_VALUE =
        Arrays.stream(values()).collect(Collectors.toUnmodifiableMap(MediaUploadSessionStatus::value, e -> e));

    public static boolean isValidCode(String code) {
        return code != null && BY_CODE.containsKey(code);
    }

    public static boolean isValidValue(String value) {
        return value != null && BY_VALUE.containsKey(value);
    }

    public static MediaUploadSessionStatus fromCode(String code) {
        var e = BY_CODE.get(code);
        if (e == null) throw new IllegalArgumentException("Unknown code: " + code);
        return e;
    }

    public static MediaUploadSessionStatus fromValue(String value) {
        var e = BY_VALUE.get(value);
        if (e == null) throw new IllegalArgumentException("Unknown value: " + value);
        return e;
    }

    public static List<CodeMeta> codes() {
        return List.of(values());
    }
}
