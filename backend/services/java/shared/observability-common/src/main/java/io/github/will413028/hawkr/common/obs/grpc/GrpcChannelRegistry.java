package io.github.will413028.hawkr.common.obs.grpc;

import io.github.will413028.hawkr.common.obs.config.GrpcTarget;
import io.github.will413028.hawkr.common.obs.config.ObsProperties;
import io.grpc.ClientInterceptor;
import io.grpc.ManagedChannel;
import io.grpc.ManagedChannelBuilder;
import jakarta.annotation.PreDestroy;

import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.TimeUnit;

public final class GrpcChannelRegistry {
    private final Map<String, ManagedChannel> channels = new ConcurrentHashMap<>();
    private final ObsProperties obsProperties;
    private final List<ClientInterceptor> interceptors;

    public GrpcChannelRegistry(ObsProperties obsProperties, ObsGrpcClientInterceptor obsInterceptor,
                               ClientInterceptor... additionalInterceptors) {
        this.obsProperties = obsProperties;
        this.interceptors = new ArrayList<>();
        this.interceptors.add(obsInterceptor);
        for (ClientInterceptor interceptor : additionalInterceptors) {
            if (interceptor != null) {
                this.interceptors.add(interceptor);
            }
        }
    }

    public ManagedChannel getOrCreate(String targetName) {
        GrpcTarget config = obsProperties.getGrpc().getTargets().get(targetName);
        if (config == null) {
            throw new IllegalArgumentException(
                    String.format("gRPC target '%s' not configured. " +
                                    "Service: %s. " +
                                    "Please add hawkr.obs.grpc.targets.%s in application.yml",
                            targetName,
                            obsProperties.getService(),
                            targetName));
        }

        return channels.computeIfAbsent(targetName, name -> buildChannel(config));
    }

    private ManagedChannel buildChannel(GrpcTarget config) {
        ManagedChannelBuilder<?> builder = ManagedChannelBuilder
                .forAddress(config.getHost(), config.getPort())
                .intercept(interceptors);

        if (config.isPlaintext()) {
            builder.usePlaintext();
        }

        return builder.build();
    }

    @PreDestroy
    public void shutdownAll() {
        channels.values().forEach(channel -> {
            channel.shutdown();
            try {
                if (!channel.awaitTermination(5, TimeUnit.SECONDS)) {
                    channel.shutdownNow();
                }
            } catch (InterruptedException e) {
                channel.shutdownNow();
                Thread.currentThread().interrupt();
            }
        });
        channels.clear();
    }
}
