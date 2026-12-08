package io.github.will413028.hawkr.common.grpc;

import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;
import io.grpc.StatusRuntimeException;

public final class GrpcServiceHelper {
    private GrpcServiceHelper() {
    }

    public static String getErrorMessage(Exception e) {
        if (e == null) {
            return "未知錯誤";
        }
        String message = e.getMessage();
        if (message == null || message.isEmpty()) {
            return e.getClass().getSimpleName();
        }
        return message;
    }

    public static String formatSystemError(Exception e) {
        return "系統錯誤: " + getErrorMessage(e);
    }

    public static int mapStatusCode(StatusRuntimeException e) {
        return switch (e.getStatus().getCode()) {
            case INVALID_ARGUMENT -> GrpcResponseCode.INVALID_PARAM.code();
            case UNAUTHENTICATED -> GrpcResponseCode.UNAUTHORIZED.code();
            case PERMISSION_DENIED -> GrpcResponseCode.PERMISSION_DENIED.code();
            case NOT_FOUND -> GrpcResponseCode.NOT_FOUND.code();
            case ALREADY_EXISTS -> GrpcResponseCode.CONFLICT.code();
            case UNAVAILABLE -> GrpcResponseCode.SERVICE_UNAVAILABLE.code();
            default -> GrpcResponseCode.INTERNAL_ERROR.code();
        };
    }

    public static String getStatusDescription(StatusRuntimeException e) {
        String desc = e.getStatus().getDescription();
        return desc != null ? desc : "系統錯誤";
    }

    public static boolean isStatusRuntimeException(Exception e) {
        return e instanceof StatusRuntimeException;
    }
}
