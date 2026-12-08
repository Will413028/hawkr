package io.github.will413028.hawkr.cart.exception;

import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;

public class CartBusinessException extends RuntimeException {
    private final GrpcResponseCode responseCode;

    public CartBusinessException(GrpcResponseCode responseCode) {
        super(responseCode.message());
        this.responseCode = responseCode;
    }

    public CartBusinessException(GrpcResponseCode responseCode, String message) {
        super(message);
        this.responseCode = responseCode;
    }

    public GrpcResponseCode getResponseCode() {
        return responseCode;
    }

    public int code() {
        return responseCode.code();
    }
}
