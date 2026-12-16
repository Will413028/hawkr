package io.github.will413028.hawkr.order.util;

public final class MaskUtils {
    private static final int PHONE_PREFIX = 4;
    private static final int PHONE_SUFFIX = 3;
    private static final int PHONE_MIN_LENGTH = 8;
    private static final int ADDRESS_FALLBACK_LENGTH = 6;

    private static final char[] DISTRICT_MARKERS = {'區', '鄉', '鎮'};

    private MaskUtils() {}

    public static String maskPhone(String phone) {
        if (phone == null || phone.isEmpty()) {
            return phone;
        }
        if (phone.length() < PHONE_MIN_LENGTH) {
            return "***";
        }
        return phone.substring(0, PHONE_PREFIX)
                + "-***-"
                + phone.substring(phone.length() - PHONE_SUFFIX);
    }

    public static String maskAddressToDistrict(String address) {
        if (address == null || address.isEmpty()) {
            return address;
        }
        int cut = -1;
        for (char marker : DISTRICT_MARKERS) {
            int idx = address.indexOf(marker);
            if (idx >= 0 && (cut < 0 || idx < cut)) {
                cut = idx;
            }
        }
        if (cut < 0) {
            cut = address.indexOf('市');
        }
        if (cut < 0) {
            return address.length() <= ADDRESS_FALLBACK_LENGTH
                    ? address : address.substring(0, ADDRESS_FALLBACK_LENGTH);
        }
        return address.substring(0, cut + 1);
    }
}
