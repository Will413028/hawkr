package io.github.will413028.hawkr.common.utils.proto;

import io.github.will413028.hawkr.common.utils.DateTimeUtils;

import java.math.BigDecimal;
import java.math.BigInteger;
import java.time.LocalDateTime;
import java.time.format.DateTimeFormatter;
import java.time.format.DateTimeParseException;
import java.util.UUID;

public final class ProtoConversionUtils {
    private static final DateTimeFormatter ISO_FORMATTER = DateTimeFormatter.ISO_LOCAL_DATE_TIME;

    private ProtoConversionUtils() {
    }

    public static long parseLongRequired(String value, String fieldName) {
        if (value == null || value.isBlank()) {
            throw new IllegalArgumentException(fieldName + " 不可為空");
        }
        try {
            return Long.parseLong(value);
        } catch (NumberFormatException e) {
            throw new IllegalArgumentException(fieldName + " 格式不合法: " + value, e);
        }
    }

    public static Long parseLongOrNull(String value) {
        if (value == null || value.isBlank()) {
            return null;
        }
        try {
            return Long.parseLong(value);
        } catch (NumberFormatException e) {
            return null;
        }
    }

    public static long parseLongOrDefault(String value, long defaultValue) {
        if (value == null || value.isBlank()) {
            return defaultValue;
        }
        try {
            return Long.parseLong(value);
        } catch (NumberFormatException e) {
            return defaultValue;
        }
    }

    public static String formatLong(Long value) {
        return value == null ? "" : String.valueOf(value);
    }

    public static UUID parseUuidRequired(String value, String fieldName) {
        if (value == null || value.isBlank()) {
            throw new IllegalArgumentException(fieldName + " 不可為空");
        }
        UUID id = parseUuidOrNull(value);
        if (id == null) {
            throw new IllegalArgumentException(fieldName + " 格式不合法: " + value);
        }
        return id;
    }

    public static UUID parseUuidOrNull(String value) {
        if (value == null || value.isBlank()) {
            return null;
        }
        try {
            UUID id = UUID.fromString(value);
            return id.toString().equalsIgnoreCase(value) ? id : null;
        } catch (IllegalArgumentException e) {
            return null;
        }
    }

    public static String formatUuid(UUID value) {
        return value == null ? "" : value.toString();
    }

    public static int parseIntRequired(String value, String fieldName) {
        if (value == null || value.isBlank()) {
            throw new IllegalArgumentException(fieldName + " 不可為空");
        }
        try {
            return Integer.parseInt(value);
        } catch (NumberFormatException e) {
            throw new IllegalArgumentException(fieldName + " 格式不合法: " + value, e);
        }
    }

    public static Integer parseIntOrNull(String value) {
        if (value == null || value.isBlank()) {
            return null;
        }
        try {
            return Integer.parseInt(value);
        } catch (NumberFormatException e) {
            return null;
        }
    }

    public static int parseIntOrDefault(String value, int defaultValue) {
        if (value == null || value.isBlank()) {
            return defaultValue;
        }
        try {
            return Integer.parseInt(value);
        } catch (NumberFormatException e) {
            return defaultValue;
        }
    }

    public static String formatInt(Integer value) {
        return value == null ? "" : String.valueOf(value);
    }

    public static int parseDecimalToInt(String value, String fieldName) {
        BigDecimal d = parseDecimal(value, fieldName);
        BigInteger big = d.toBigInteger();
        if (big.bitLength() >= 32) {
            throw new IllegalArgumentException(fieldName + " 超出 int 範圍: " + value);
        }
        return big.intValue();
    }

    public static long parseDecimalToLong(String value, String fieldName) {
        BigDecimal d = parseDecimal(value, fieldName);
        BigInteger big = d.toBigInteger();
        if (big.bitLength() >= 64) {
            throw new IllegalArgumentException(fieldName + " 超出 long 範圍: " + value);
        }
        return big.longValue();
    }

    private static BigDecimal parseDecimal(String value, String fieldName) {
        if (value == null || value.isBlank()) {
            throw new IllegalArgumentException(fieldName + " 不可為空");
        }
        try {
            return new BigDecimal(value.trim());
        } catch (NumberFormatException e) {
            throw new IllegalArgumentException(fieldName + " 格式不合法: " + value, e);
        }
    }

    public static String formatIso8601(LocalDateTime dateTime) {
        return DateTimeUtils.formatIso8601(dateTime);
    }

    public static LocalDateTime parseIso8601Required(String iso, String fieldName) {
        if (iso == null || iso.isBlank()) {
            throw new IllegalArgumentException(fieldName + " 不可為空");
        }
        LocalDateTime result = parseIso8601Internal(iso);
        if (result == null) {
            throw new IllegalArgumentException(fieldName + " 時間格式不合法: " + iso);
        }
        return result;
    }

    public static LocalDateTime parseIso8601OrNull(String iso) {
        if (iso == null || iso.isBlank()) {
            return null;
        }
        return parseIso8601Internal(iso);
    }

    private static LocalDateTime parseIso8601Internal(String iso) {
        String cleaned = iso.replace("Z", "").trim();
        if (cleaned.length() == 10 && cleaned.charAt(4) == '-' && cleaned.charAt(7) == '-') {
            cleaned = cleaned + "T00:00:00";
        }
        try {
            return LocalDateTime.parse(cleaned, ISO_FORMATTER);
        } catch (DateTimeParseException e) {
            return null;
        }
    }

    public static long parseAmountRequired(String amountStr, String fieldName) {
        long amount = parseLongRequired(amountStr, fieldName);
        if (amount <= 0) {
            throw new IllegalArgumentException(fieldName + " 必須大於 0，實際值: " + amount);
        }
        return amount;
    }

    public static String formatAmount(Long amount) {
        return amount == null ? "0" : String.valueOf(amount);
    }
}
