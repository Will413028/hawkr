package io.github.will413028.hawkr.payuni.http;

import java.util.Map;

public interface PayUniAuditLogRow {
    void setTradeNo(String tradeNo);

    void setRefundNo(String refundNo);

    void setMerId(String merId);

    void setApiPath(String apiPath);

    void setRequestParams(Map<String, Object> requestParams);

    void setResponseRaw(String responseRaw);

    void setResponseDecrypted(Map<String, Object> responseDecrypted);

    void setOuterStatus(String outerStatus);

    void setOuterMessage(String outerMessage);

    void setErrorCode(String errorCode);

    void setErrorMessage(String errorMessage);

    void setHttpStatus(Integer httpStatus);

    void setDurationMs(Long durationMs);
}
