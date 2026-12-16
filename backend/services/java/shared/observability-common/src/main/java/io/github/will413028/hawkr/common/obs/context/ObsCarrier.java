package io.github.will413028.hawkr.common.obs.context;

public record ObsCarrier(
        String correlationId,
        String requestId,
        String traceparent
) {
}
