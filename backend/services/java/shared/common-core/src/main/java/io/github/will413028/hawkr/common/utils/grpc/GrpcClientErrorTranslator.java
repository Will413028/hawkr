package io.github.will413028.hawkr.common.utils.grpc;

import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;
import io.grpc.Status;
import io.grpc.StatusRuntimeException;

import java.util.function.BiFunction;

public final class GrpcClientErrorTranslator {
    private GrpcClientErrorTranslator() {}

    public static <T extends RuntimeException> T translate(
            StatusRuntimeException e,
            BiFunction<GrpcResponseCode, String, T> exceptionFactory) {
        Status status = e.getStatus();
        GrpcResponseCode code = GrpcStatusToResponseCode.map(status.getCode());
        String description = status.getDescription() != null ? status.getDescription() : code.message();
        return exceptionFactory.apply(code, description);
    }
}
