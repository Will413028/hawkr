package io.github.will413028.hawkr.common.obs.health;

import java.util.List;
import java.util.LinkedHashMap;
import java.util.Map;

import org.springframework.boot.actuate.health.AbstractHealthIndicator;
import org.springframework.boot.actuate.health.Health;
import org.springframework.boot.actuate.health.Status;

public class ComponentReadinessHealthIndicator extends AbstractHealthIndicator {
    private final List<ComponentReadiness> components;

    public ComponentReadinessHealthIndicator(List<ComponentReadiness> components) {
        super("ComponentReadiness check failed");
        this.components = components;
    }

    @Override
    protected void doHealthCheck(Health.Builder builder) {
        if (components.isEmpty()) {
            builder.status(Status.UP).withDetail("components", "none registered");
            return;
        }

        Map<String, String> details = new LinkedHashMap<>();
        boolean allReady = true;
        for (ComponentReadiness c : components) {
            boolean ready = c.isReady();
            details.put(c.name(), ready ? "UP" : "DOWN");
            if (!ready) {
                allReady = false;
            }
        }

        builder.status(allReady ? Status.UP : Status.DOWN).withDetails(details);
    }
}
