package io.github.will413028.hawkr.common.utils.code;

import java.util.Arrays;
import java.util.stream.Collectors;

public final class CodeMetaValidator {
    private CodeMetaValidator() {}

    public static <E extends Enum<E> & CodeMeta> void requireValidCode(
            Class<E> enumClass, String code, String fieldName) {
        if (code == null || code.isBlank()) {
            throw new IllegalArgumentException(
                    fieldName + " 為必填欄位，允許值: " + allCodes(enumClass));
        }
        if (!isValidCode(enumClass, code)) {
            throw new IllegalArgumentException(
                    "無效的 " + fieldName + ": " + code + "，允許值: " + allCodes(enumClass));
        }
    }

    public static <E extends Enum<E> & CodeMeta> void requireValidValue(
            Class<E> enumClass, String value, String fieldName) {
        if (value == null || value.isBlank()) {
            throw new IllegalArgumentException(
                    fieldName + " 為必填欄位，允許值: " + allValues(enumClass));
        }
        if (!isValidValue(enumClass, value)) {
            throw new IllegalArgumentException(
                    "無效的 " + fieldName + ": " + value + "，允許值: " + allValues(enumClass));
        }
    }

    public static <E extends Enum<E> & CodeMeta> void validateCodeIfPresent(
            Class<E> enumClass, String code, String fieldName) {
        if (code != null && !code.isBlank() && !isValidCode(enumClass, code)) {
            throw new IllegalArgumentException(
                    "無效的 " + fieldName + ": " + code + "，允許值: " + allCodes(enumClass));
        }
    }

    public static <E extends Enum<E> & CodeMeta> void validateValueIfPresent(
            Class<E> enumClass, String value, String fieldName) {
        if (value != null && !value.isBlank() && !isValidValue(enumClass, value)) {
            throw new IllegalArgumentException(
                    "無效的 " + fieldName + ": " + value + "，允許值: " + allValues(enumClass));
        }
    }

    public static <E extends Enum<E> & CodeMeta> boolean isValidCode(Class<E> enumClass, String code) {
        if (code == null) return false;
        for (E e : enumClass.getEnumConstants()) {
            if (e.code().equals(code)) return true;
        }
        return false;
    }

    public static <E extends Enum<E> & CodeMeta> boolean isValidValue(Class<E> enumClass, String value) {
        if (value == null) return false;
        for (E e : enumClass.getEnumConstants()) {
            if (e.value().equals(value)) return true;
        }
        return false;
    }

    public static <E extends Enum<E> & CodeMeta> String allCodes(Class<E> enumClass) {
        return Arrays.stream(enumClass.getEnumConstants())
                .map(CodeMeta::code)
                .collect(Collectors.joining(", "));
    }

    public static <E extends Enum<E> & CodeMeta> String allValues(Class<E> enumClass) {
        return Arrays.stream(enumClass.getEnumConstants())
                .map(CodeMeta::value)
                .collect(Collectors.joining(", "));
    }
}
