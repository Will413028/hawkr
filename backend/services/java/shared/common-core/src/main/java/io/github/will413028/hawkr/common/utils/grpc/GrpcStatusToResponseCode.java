package io.github.will413028.hawkr.common.utils.grpc;

import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;
import io.grpc.Status;

public final class GrpcStatusToResponseCode {
    private GrpcStatusToResponseCode() {}

    public static GrpcResponseCode map(Status.Code grpcCode) {
        return switch (grpcCode) {
            case OK -> GrpcResponseCode.SUCCESS;
            case INVALID_ARGUMENT, OUT_OF_RANGE -> GrpcResponseCode.INVALID_PARAM;
            case NOT_FOUND -> GrpcResponseCode.NOT_FOUND;
            case ALREADY_EXISTS, FAILED_PRECONDITION, ABORTED -> GrpcResponseCode.CONFLICT;
            case UNAUTHENTICATED -> GrpcResponseCode.UNAUTHORIZED;
            case PERMISSION_DENIED -> GrpcResponseCode.PERMISSION_DENIED;
            case UNAVAILABLE, DEADLINE_EXCEEDED -> GrpcResponseCode.SERVICE_UNAVAILABLE;
            default -> GrpcResponseCode.INTERNAL_ERROR;
        };
    }
}
