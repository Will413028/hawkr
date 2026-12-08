package io.github.will413028.hawkr.common.utils;

import java.time.Instant;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.LocalTime;
import java.time.ZoneId;
import java.time.ZoneOffset;
import java.time.format.DateTimeFormatter;
import java.time.format.DateTimeParseException;

public final class DateTimeUtils {
    private DateTimeUtils() {
    }

    public static final ZoneId TAIWAN_ZONE = ZoneId.of("Asia/Taipei");

    public static final ZoneId PAYUNI_ZONE = TAIWAN_ZONE;

    private static final String PAYUNI_NULL_DATETIME_PLACEHOLDER = "0000-00-00 00:00:00";

    private static final String PAYUNI_DASH_PLACEHOLDER = "-";

    private static final DateTimeFormatter PAYUNI_DATE_FMT =
            DateTimeFormatter.ofPattern("yyyy-MM-dd");
    private static final DateTimeFormatter PAYUNI_DATETIME_FMT =
            DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm:ss");
    private static final DateTimeFormatter PAYUNI_AUTH_DAY_FMT =
            DateTimeFormatter.ofPattern("yyyyMMdd");
    private static final DateTimeFormatter PAYUNI_AUTH_TIME_FMT =
            DateTimeFormatter.ofPattern("HHmmss");

    public static LocalDate todayInTaipei() {
        return LocalDate.now(PAYUNI_ZONE);
    }

    public static LocalDate taipeiPlusDays(int days) {
        return todayInTaipei().plusDays(days);
    }

    public static String formatPayUniDate(LocalDate date) {
        return date.format(PAYUNI_DATE_FMT);
    }

    public static String formatShippingDate(LocalDate date) {
        return date.format(PAYUNI_AUTH_DAY_FMT);
    }

    public static LocalDateTime parsePayUniDateTimeToUtc(String s) {
        if (s == null || s.isBlank()) {
            return null;
        }
        String trimmed = s.trim();
        if (PAYUNI_NULL_DATETIME_PLACEHOLDER.equals(trimmed)
                || PAYUNI_DASH_PLACEHOLDER.equals(trimmed)) {
            return null;
        }
        try {
            LocalDateTime taipeiLocal = LocalDateTime.parse(trimmed, PAYUNI_DATETIME_FMT);
            return taipeiLocal.atZone(PAYUNI_ZONE).withZoneSameInstant(ZoneOffset.UTC)
                    .toLocalDateTime();
        } catch (DateTimeParseException e) {
            return null;
        }
    }

    public static LocalDateTime parsePayUniAuthDayTimeToUtc(String authDay, String authTime) {
        if (authDay == null || authDay.isBlank() || authTime == null || authTime.isBlank()) {
            return null;
        }
        LocalDate date = LocalDate.parse(authDay.trim(), PAYUNI_AUTH_DAY_FMT);
        LocalTime time = LocalTime.parse(authTime.trim(), PAYUNI_AUTH_TIME_FMT);
        LocalDateTime taipeiLocal = LocalDateTime.of(date, time);
        return taipeiLocal.atZone(PAYUNI_ZONE).withZoneSameInstant(ZoneOffset.UTC).toLocalDateTime();
    }

    public static LocalDateTime payUniDateEndOfDayToUtc(String yyyyMmDd) {
        if (yyyyMmDd == null || yyyyMmDd.isBlank()) return null;
        LocalDate date = LocalDate.parse(yyyyMmDd.trim(), PAYUNI_DATE_FMT);
        return date.atTime(23, 59, 59).atZone(PAYUNI_ZONE).withZoneSameInstant(ZoneOffset.UTC).toLocalDateTime();
    }

    public static LocalDateTime nowUtc() {
        return LocalDateTime.now(ZoneOffset.UTC);
    }

    public static LocalDate todayUtc() {
        return LocalDate.now(ZoneOffset.UTC);
    }

    public static String formatIso8601(LocalDateTime utcTime) {
        if (utcTime == null) {
            return "";
        }
        return utcTime.atOffset(ZoneOffset.UTC)
                .format(DateTimeFormatter.ISO_OFFSET_DATE_TIME);
    }

    public static LocalDateTime parseIso8601(String iso) {
        if (iso == null || iso.isBlank()) {
            return null;
        }
        String cleaned = iso.replace("Z", "").replace("z", "").trim();
        if (cleaned.length() == 10 && cleaned.charAt(4) == '-' && cleaned.charAt(7) == '-') {
            cleaned = cleaned + "T00:00:00";
        }
        try {
            return LocalDateTime.parse(cleaned, DateTimeFormatter.ISO_LOCAL_DATE_TIME);
        } catch (DateTimeParseException e) {
            return null;
        }
    }

    public static long toEpochMillis(LocalDateTime utcTime) {
        return utcTime.toInstant(ZoneOffset.UTC).toEpochMilli();
    }

    public static LocalDateTime fromEpochMillis(long epochMillis) {
        return LocalDateTime.ofInstant(Instant.ofEpochMilli(epochMillis), ZoneOffset.UTC);
    }

    public static long toEpochSeconds(LocalDateTime utcTime) {
        return utcTime.toEpochSecond(ZoneOffset.UTC);
    }

    public static LocalDateTime fromEpochSeconds(long epochSeconds) {
        return LocalDateTime.ofEpochSecond(epochSeconds, 0, ZoneOffset.UTC);
    }
}
