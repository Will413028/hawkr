package io.github.will413028.hawkr.common.obs.grpc;

import io.grpc.Channel;

import java.util.function.Function;

public final class GrpcStubFactory {
    private final GrpcChannelRegistry registry;

    public GrpcStubFactory(GrpcChannelRegistry registry) {
        this.registry = registry;
    }

    public <T> T blocking(String targetName, Function<Channel, T> stubFactory) {
        Channel channel = registry.getOrCreate(targetName);
        return stubFactory.apply(channel);
    }
}
