package io.github.will413028.hawkr.common.obs.context;

public interface ObsScope extends AutoCloseable {
    @Override
    void close();
}
