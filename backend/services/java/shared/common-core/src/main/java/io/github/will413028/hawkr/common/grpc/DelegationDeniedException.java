package io.github.will413028.hawkr.common.grpc;

import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;

public class DelegationDeniedException extends RuntimeException {
    private static final long serialVersionUID = 1L;

    private final transient GrpcResponseCode responseCode;

    public DelegationDeniedException(GrpcResponseCode responseCode) {
        this(responseCode, responseCode.message());
    }

    public DelegationDeniedException(GrpcResponseCode responseCode, String message) {
        super(message);
        this.responseCode = responseCode;
    }

    public GrpcResponseCode responseCode() {
        return responseCode;
    }

    public int code() {
        return responseCode.code();
    }
}
