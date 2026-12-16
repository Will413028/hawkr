package io.github.will413028.hawkr.common.utils.validation;

import com.ibm.icu.text.Transliterator;

import java.util.regex.Pattern;

public final class InputValidator {
    private InputValidator() {}

    public static int requirePositiveCm(String value, String fieldName) {
        requireNotEmpty(value, fieldName);
        double parsed;
        try {
            parsed = Double.parseDouble(value);
        } catch (NumberFormatException e) {
            throw new IllegalArgumentException(fieldName + " 格式不合法: " + value, e);
        }
        if (parsed <= 0) {
            throw new IllegalArgumentException(fieldName + " 必須大於 0");
        }
        int result = (int) Math.round(parsed);
        if (result <= 0) {
            throw new IllegalArgumentException(fieldName + " 四捨五入後必須至少為 1 cm");
        }
        return result;
    }

    public static int requirePositiveInt(String value, String fieldName) {
        requireNotEmpty(value, fieldName);
        int parsed;
        try {
            parsed = Integer.parseInt(value);
        } catch (NumberFormatException e) {
            throw new IllegalArgumentException(fieldName + " 必須為整數: " + value, e);
        }
        if (parsed <= 0) {
            throw new IllegalArgumentException(fieldName + " 必須大於 0");
        }
        return parsed;
    }

    public static int requireNonNegativeInt(String value, String fieldName) {
        requireNotEmpty(value, fieldName);
        int parsed;
        try {
            parsed = Integer.parseInt(value);
        } catch (NumberFormatException e) {
            throw new IllegalArgumentException(fieldName + " 必須為整數: " + value, e);
        }
        if (parsed < 0) {
            throw new IllegalArgumentException(fieldName + " 不可為負數");
        }
        return parsed;
    }

    public static long requirePositiveAmount(String value, String fieldName) {
        requireNotEmpty(value, fieldName);
        long parsed;
        try {
            parsed = Long.parseLong(value);
        } catch (NumberFormatException e) {
            throw new IllegalArgumentException(fieldName + " 必須為整數金額: " + value, e);
        }
        if (parsed <= 0) {
            throw new IllegalArgumentException(fieldName + " 必須大於 0");
        }
        return parsed;
    }

    public static long requireNonNegativeAmount(String value, String fieldName) {
        requireNotEmpty(value, fieldName);
        long parsed;
        try {
            parsed = Long.parseLong(value);
        } catch (NumberFormatException e) {
            throw new IllegalArgumentException(fieldName + " 必須為整數金額: " + value, e);
        }
        if (parsed < 0) {
            throw new IllegalArgumentException(fieldName + " 不可為負數");
        }
        return parsed;
    }

    private static final java.util.regex.Pattern MOBILE_PATTERN =
            java.util.regex.Pattern.compile("^09\\d{8}$");

    public static String requireMobile(String value, String fieldName) {
        requireNotEmpty(value, fieldName);
        if (!MOBILE_PATTERN.matcher(value).matches()) {
            throw new IllegalArgumentException(fieldName + " 必須為 09 開頭的 10 碼數字: " + value);
        }
        return value;
    }

    private static final Pattern ADDRESS_ALLOWED_CHARS =
            Pattern.compile("^[\\u4e00-\\u9fff0-9\\-之]+$");

    private static final Transliterator SIMPLIFIED_TO_TRADITIONAL =
            Transliterator.getInstance("Simplified-Traditional");

    public static String requireAddress(String value, String fieldName) {
        requireNotEmpty(value, fieldName);
        if (!ADDRESS_ALLOWED_CHARS.matcher(value).matches()) {
            throw new IllegalArgumentException(fieldName + " 僅能使用繁體中文及數字填寫，不可包含英文或特殊符號");
        }
        String traditional = SIMPLIFIED_TO_TRADITIONAL.transliterate(value);
        if (!traditional.equals(value)) {
            for (int i = 0; i < value.length(); i++) {
                if (value.charAt(i) != traditional.charAt(i)) {
                    throw new IllegalArgumentException(fieldName + " 包含簡體中文「"
                            + value.charAt(i) + "」，請使用繁體中文「"
                            + traditional.charAt(i) + "」");
                }
            }
        }
        if (!value.contains("號")) {
            throw new IllegalArgumentException(fieldName + " 格式不完整，必須包含門牌號碼（號）");
        }
        return value;
    }

    public static int displayLength(String value) {
        if (value == null || value.isEmpty()) {
            return 0;
        }
        int len = 0;
        int i = 0;
        while (i < value.length()) {
            int cp = value.codePointAt(i);
            len += (cp <= 0x7F) ? 1 : 2;
            i += Character.charCount(cp);
        }
        return len;
    }

    public static String requireDisplayLengthBetween(String value, int min, int max, String fieldName) {
        requireNotEmpty(value, fieldName);
        int len = displayLength(value);
        if (len < min) {
            throw new IllegalArgumentException(
                    fieldName + " 長度過短，至少需 " + min + " 個字（中文 1 字算 2、英文 1 字算 1）");
        }
        if (len > max) {
            throw new IllegalArgumentException(fieldName + " 長度過長，最多 " + max + " 個字");
        }
        return value;
    }

    public static String truncateByDisplayLength(String value, int max) {
        if (value == null || value.isEmpty() || max <= 0) {
            return value;
        }
        int len = 0;
        int i = 0;
        while (i < value.length()) {
            int cp = value.codePointAt(i);
            int w = (cp <= 0x7F) ? 1 : 2;
            if (len + w > max) {
                return value.substring(0, i);
            }
            len += w;
            i += Character.charCount(cp);
        }
        return value;
    }

    public static void requireNotEmpty(String value, String fieldName) {
        if (value == null || value.isEmpty()) {
            throw new IllegalArgumentException(fieldName + " 為必填欄位");
        }
    }

    private static final java.util.regex.Pattern HTML_TAG_PATTERN =
            java.util.regex.Pattern.compile("<\\w[^>]*>|</\\w+\\s*>");

    public static String requireNoHtmlTags(String value, String fieldName) {
        if (value == null || value.isEmpty()) {
            return value;
        }
        if (HTML_TAG_PATTERN.matcher(value).find()) {
            throw new IllegalArgumentException(fieldName + " 不可包含 HTML 標籤");
        }
        return value;
    }
}
