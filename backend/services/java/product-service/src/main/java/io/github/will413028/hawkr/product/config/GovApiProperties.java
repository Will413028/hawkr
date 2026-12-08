package io.github.will413028.hawkr.product.config;

import org.springframework.boot.context.properties.ConfigurationProperties;
import org.springframework.context.annotation.Configuration;

@Configuration
@ConfigurationProperties(prefix = "hawkr.gov-api")
public class GovApiProperties {
    private String organicUrl = "https://data.moa.gov.tw/api/v1/TWOrganicAgricultureVerificationInformationType/";
    private String tapUrl = "https://data.moa.gov.tw/api/v1/TraceabilityType/";
    private String casUrl = "https://data.moa.gov.tw/api/v1/CASProductInquiryType/";
    private String apiKey1 = "";
    private int connectTimeout = 5000;
    private int readTimeout = 10000;

    private int backgroundReadTimeout = 90000;

    private long cacheTtlExists = 604800;
    private long cacheTtlNotExists = 3600;
    private long cacheTtlInvalid = 86400;

    public String getOrganicUrl() { return organicUrl; }
    public void setOrganicUrl(String organicUrl) { this.organicUrl = organicUrl; }

    public String getTapUrl() { return tapUrl; }
    public void setTapUrl(String tapUrl) { this.tapUrl = tapUrl; }

    public String getCasUrl() { return casUrl; }
    public void setCasUrl(String casUrl) { this.casUrl = casUrl; }

    public String getApiKey1() { return apiKey1; }
    public void setApiKey1(String apiKey1) { this.apiKey1 = apiKey1; }

    public int getConnectTimeout() { return connectTimeout; }
    public void setConnectTimeout(int connectTimeout) { this.connectTimeout = connectTimeout; }

    public int getReadTimeout() { return readTimeout; }
    public void setReadTimeout(int readTimeout) { this.readTimeout = readTimeout; }

    public int getBackgroundReadTimeout() { return backgroundReadTimeout; }
    public void setBackgroundReadTimeout(int backgroundReadTimeout) { this.backgroundReadTimeout = backgroundReadTimeout; }

    public long getCacheTtlExists() { return cacheTtlExists; }
    public void setCacheTtlExists(long cacheTtlExists) { this.cacheTtlExists = cacheTtlExists; }

    public long getCacheTtlNotExists() { return cacheTtlNotExists; }
    public void setCacheTtlNotExists(long cacheTtlNotExists) { this.cacheTtlNotExists = cacheTtlNotExists; }

    public long getCacheTtlInvalid() { return cacheTtlInvalid; }
    public void setCacheTtlInvalid(long cacheTtlInvalid) { this.cacheTtlInvalid = cacheTtlInvalid; }
}
