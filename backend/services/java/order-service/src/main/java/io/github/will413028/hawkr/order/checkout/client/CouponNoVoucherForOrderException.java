package io.github.will413028.hawkr.order.checkout.client;

public class CouponNoVoucherForOrderException extends IllegalStateException {
    public static final int CODE = 7009;

    public CouponNoVoucherForOrderException(String message) {
        super(message);
    }
}
