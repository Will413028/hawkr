package io.github.will413028.hawkr.common.config;

import org.springframework.boot.context.properties.ConfigurationProperties;

@ConfigurationProperties(prefix = "hawkr.media")
public class MediaUrlProperties {
    private String baseUrl = "";

    public String getBaseUrl() {
        return baseUrl;
    }

    public void setBaseUrl(String baseUrl) {
        this.baseUrl = baseUrl;
    }

    public String buildUrl(String objectKey) {
        return buildUrl(objectKey, "original");
    }

    public String buildUrl(String objectKey, String preset) {
        if (objectKey == null || objectKey.isEmpty()) {
            return "";
        }
        if (objectKey.startsWith("http://") || objectKey.startsWith("https://")) {
            return objectKey;
        }
        if (baseUrl == null || baseUrl.isEmpty()) {
            return objectKey.startsWith("/") ? objectKey.substring(1) : objectKey;
        }
        String base = baseUrl;
        if (base.endsWith("/")) {
            base = base.substring(0, base.length() - 1);
        }
        String key = objectKey.startsWith("/") ? objectKey.substring(1) : objectKey;
        return base + "/i/" + preset + "/" + key;
    }
}
