package io.github.will413028.hawkr.common.obs.config;

import org.springframework.boot.context.properties.ConfigurationProperties;

import java.util.HashMap;
import java.util.Map;

@ConfigurationProperties(prefix = "hawkr.obs")
public class ObsProperties {
    private String service;

    @Deprecated
    private String env;

    private Grpc grpc = new Grpc();

    private AccessLog accessLog = new AccessLog();

    public String getService() {
        return service;
    }

    public void setService(String service) {
        this.service = service;
    }

    @Deprecated
    public String getEnv() {
        return env;
    }

    @Deprecated
    public void setEnv(String env) {
        this.env = env;
    }

    public Grpc getGrpc() {
        return grpc;
    }

    public void setGrpc(Grpc grpc) {
        this.grpc = grpc;
    }

    public AccessLog getAccessLog() {
        return accessLog;
    }

    public void setAccessLog(AccessLog accessLog) {
        this.accessLog = accessLog;
    }

    public static class Grpc {
        private Map<String, GrpcTarget> targets = new HashMap<>();

        public Map<String, GrpcTarget> getTargets() {
            return targets;
        }

        public void setTargets(Map<String, GrpcTarget> targets) {
            this.targets = targets;
        }
    }

    public static class AccessLog {
        private double okSampleRate = 0.0;

        private long slowThresholdMs = 1000;

        public double getOkSampleRate() {
            return okSampleRate;
        }

        public void setOkSampleRate(double okSampleRate) {
            this.okSampleRate = okSampleRate;
        }

        public long getSlowThresholdMs() {
            return slowThresholdMs;
        }

        public void setSlowThresholdMs(long slowThresholdMs) {
            this.slowThresholdMs = slowThresholdMs;
        }
    }
}
