package io.github.will413028.hawkr.product.exception;

import io.github.will413028.hawkr.common.obs.grpc.GrpcBusinessException;
import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;

public class ProductBusinessException extends RuntimeException implements GrpcBusinessException {
    private final GrpcResponseCode responseCode;

    public ProductBusinessException(GrpcResponseCode responseCode) {
        super(responseCode.message());
        this.responseCode = responseCode;
    }

    public ProductBusinessException(GrpcResponseCode responseCode, String message) {
        super(message);
        this.responseCode = responseCode;
    }

    @Override
    public int code() {
        return responseCode.code();
    }

    public GrpcResponseCode responseCode() {
        return responseCode;
    }
}
