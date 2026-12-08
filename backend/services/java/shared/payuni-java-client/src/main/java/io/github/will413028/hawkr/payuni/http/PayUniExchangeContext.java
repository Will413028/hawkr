package io.github.will413028.hawkr.payuni.http;

import java.util.Map;

public class PayUniExchangeContext {
    private final String merId;
    private final String path;
    private final Map<String, String> requestParams;

    private String rawResponseBody;
    private String outerStatus;
    private String outerMessage;
    private Map<String, String> decryptedPayload;
    private String errorCode;
    private String errorMessage;
    private Integer httpStatus;
    private Long durationMs;

    public PayUniExchangeContext(String merId, String path, Map<String, String> requestParams) {
        this.merId = merId;
        this.path = path;
        this.requestParams = requestParams;
    }

    public String getMerId() { return merId; }
    public String getPath() { return path; }
    public Map<String, String> getRequestParams() { return requestParams; }

    public String getRawResponseBody() { return rawResponseBody; }
    public void setRawResponseBody(String rawResponseBody) { this.rawResponseBody = rawResponseBody; }

    public String getOuterStatus() { return outerStatus; }
    public void setOuterStatus(String outerStatus) { this.outerStatus = outerStatus; }

    public String getOuterMessage() { return outerMessage; }
    public void setOuterMessage(String outerMessage) { this.outerMessage = outerMessage; }

    public Map<String, String> getDecryptedPayload() { return decryptedPayload; }
    public void setDecryptedPayload(Map<String, String> decryptedPayload) { this.decryptedPayload = decryptedPayload; }

    public String getErrorCode() { return errorCode; }
    public void setErrorCode(String errorCode) { this.errorCode = errorCode; }

    public String getErrorMessage() { return errorMessage; }
    public void setErrorMessage(String errorMessage) { this.errorMessage = errorMessage; }

    public Integer getHttpStatus() { return httpStatus; }
    public void setHttpStatus(Integer httpStatus) { this.httpStatus = httpStatus; }

    public Long getDurationMs() { return durationMs; }
    public void setDurationMs(Long durationMs) { this.durationMs = durationMs; }
}
