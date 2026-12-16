package io.github.will413028.hawkr.order.exception;

import io.github.will413028.hawkr.common.obs.grpc.GrpcBusinessException;
import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;

public class OrderBusinessException extends RuntimeException implements GrpcBusinessException {
    private final GrpcResponseCode responseCode;

    public OrderBusinessException(GrpcResponseCode responseCode, Object... args) {
        super(responseCode.formatMessage(args));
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
