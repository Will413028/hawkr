package io.github.will413028.hawkr.common.obs.grpc;

import io.github.will413028.hawkr.common.obs.context.ObsKeys;
import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;
import com.google.protobuf.Descriptors;
import com.google.protobuf.GeneratedMessageV3;
import io.grpc.stub.StreamObserver;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.slf4j.MDC;

public final class GrpcErrorHandler {
    private GrpcErrorHandler() {
    }

    @SuppressWarnings("unchecked")
    public static <T extends GeneratedMessageV3, B extends GeneratedMessageV3.Builder<B>>
    void handleException(StreamObserver<T> responseObserver, B builder, Exception e,
                         String className, String method) {
        handleException(responseObserver, builder, e, className, method, GrpcResponseCode.INTERNAL_ERROR);
    }

    @SuppressWarnings("unchecked")
    public static <T extends GeneratedMessageV3, B extends GeneratedMessageV3.Builder<B>>
    void handleException(StreamObserver<T> responseObserver, B builder, Exception e,
                         String className, String method,
                         GrpcResponseCode systemErrorCode) {
        Logger logger = LoggerFactory.getLogger(className);
        try {
            if (e instanceof io.grpc.StatusRuntimeException sre) {
                responseObserver.onError(sre);
                return;
            } else if (e instanceof GrpcBusinessException biz) {
                Throwable cause = e.getCause();
                withEvent(className + "." + method + ".businessError", () -> {
                    if (cause != null) {
                        logger.warn("{}: {}", e.getClass().getSimpleName(), e.getMessage(), e);
                    } else {
                        logger.warn("{}: {}", e.getClass().getSimpleName(), e.getMessage());
                    }
                });
                setResponse(builder, biz.code(), e.getMessage());
            } else if (e instanceof IllegalArgumentException) {
                withEvent(className + "." + method + ".invalidParam", () ->
                        logger.warn(e.getMessage()));
                setResponse(builder, GrpcResponseCode.INVALID_PARAM.code(), e.getMessage());
            } else {
                withEvent(className + "." + method + ".error", () ->
                        logger.error(method + " 失敗", e));
                setResponse(builder, systemErrorCode.code(), systemErrorCode.message());
            }
            responseObserver.onNext((T) builder.build());
            responseObserver.onCompleted();
        } catch (Exception ex) {
            responseObserver.onError(io.grpc.Status.INTERNAL
                    .withDescription(GrpcResponseCode.INTERNAL_ERROR.message())
                    .asRuntimeException());
        }
    }

    private static void withEvent(String event, Runnable logAction) {
        MDC.put(ObsKeys.EVENT, event);
        try {
            logAction.run();
        } finally {
            MDC.remove(ObsKeys.EVENT);
        }
    }

    private static void setResponse(GeneratedMessageV3.Builder<?> builder, int code, String message) {
        Descriptors.FieldDescriptor codeField = builder.getDescriptorForType().findFieldByName("code");
        Descriptors.FieldDescriptor messageField = builder.getDescriptorForType().findFieldByName("message");
        if (codeField != null) {
            builder.setField(codeField, code);
        }
        if (messageField != null) {
            builder.setField(messageField, message);
        }
    }
}
