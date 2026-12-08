package io.github.will413028.hawkr.order.util;

public final class ColumnWidth {
    private ColumnWidth() {}

    public static final int RECIPIENT_NAME = 50;

    public static final int SHIPPING_ADDRESS = 255;

    public static void requireWithin(String value, int max, String fieldName) {
        if (value != null && value.codePointCount(0, value.length()) > max) {
            throw new IllegalArgumentException(fieldName + " 長度過長，最多 " + max + " 個字");
        }
    }
}
