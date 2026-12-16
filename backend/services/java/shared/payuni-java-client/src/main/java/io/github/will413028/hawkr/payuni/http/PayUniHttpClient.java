package io.github.will413028.hawkr.payuni.http;

import io.github.will413028.hawkr.payuni.crypto.PayUniCryptoService;
import com.fasterxml.jackson.core.type.TypeReference;
import com.fasterxml.jackson.databind.ObjectMapper;
import okhttp3.*;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;

import java.io.IOException;
import java.util.Map;
import java.util.concurrent.TimeUnit;

public class PayUniHttpClient {
    private static final Logger log = LoggerFactory.getLogger(PayUniHttpClient.class);

    private final PayUniCryptoService cryptoService;
    private final ObjectMapper objectMapper;
    private final OkHttpClient httpClient;
    private final String baseUrl;
    private volatile PayUniRequestLogger requestLogger = PayUniRequestLogger.NOOP;

    public PayUniHttpClient(PayUniCryptoService cryptoService, String baseUrl) {
        this(cryptoService, baseUrl, new ObjectMapper());
    }

    public PayUniHttpClient(PayUniCryptoService cryptoService, String baseUrl, ObjectMapper objectMapper) {
        this.cryptoService = cryptoService;
        this.baseUrl = baseUrl;
        this.objectMapper = objectMapper;
        this.httpClient = new OkHttpClient.Builder()
                .connectTimeout(30, TimeUnit.SECONDS)
                .readTimeout(30, TimeUnit.SECONDS)
                .writeTimeout(30, TimeUnit.SECONDS)
                .build();
    }

    public void setRequestLogger(PayUniRequestLogger logger) {
        this.requestLogger = logger != null ? logger : PayUniRequestLogger.NOOP;
    }

    private void safeOnExchange(PayUniExchangeContext ctx) {
        try {
            requestLogger.onExchange(ctx);
        } catch (Throwable t) {
            log.warn("PayUniRequestLogger.onExchange failed: {}", t.getMessage());
        }
    }

    public PayUniApiResponse callApi(String merId, String path, Map<String, String> params, String version) {
        log.info("PayUni API 請求: path={}, merId={}, version={}, params={}", path, merId, version, params);
        long t0 = System.currentTimeMillis();
        PayUniExchangeContext ctx = new PayUniExchangeContext(merId, path, params);
        try {
            String encryptStr = cryptoService.encrypt(params);
            String hashStr = cryptoService.calculateHash(encryptStr);

            FormBody formBody = new FormBody.Builder()
                    .add("MerID", merId)
                    .add("Version", version)
                    .add("EncryptInfo", encryptStr)
                    .add("HashInfo", hashStr)
                    .add("IsPlatForm", "1")
                    .build();

            Request request = new Request.Builder()
                    .url(baseUrl + path)
                    .header("User-Agent", "payuni")
                    .header("Content-Type", "application/x-www-form-urlencoded")
                    .post(formBody)
                    .build();

            try (Response response = httpClient.newCall(request).execute()) {
                ctx.setHttpStatus(response.code());
                if (!response.isSuccessful()) {
                    ctx.setErrorCode("HTTP_ERROR");
                    ctx.setErrorMessage("HTTP " + response.code());
                    throw new PayUniApiException("HTTP_ERROR", "HTTP " + response.code(), response.code());
                }

                ResponseBody body = response.body();
                if (body == null) {
                    ctx.setErrorCode("EMPTY_RESPONSE");
                    ctx.setErrorMessage("回應為空");
                    throw new PayUniApiException("EMPTY_RESPONSE", "回應為空", response.code());
                }

                String responseBody = body.string();
                log.info("PayUni API 回應: path={}, body={}", path, responseBody);
                ctx.setRawResponseBody(responseBody);
                PayUniApiResponse parsed = parseResponse(responseBody);
                captureParsed(ctx, parsed);
                return parsed;
            }
        } catch (PayUniApiException e) {
            throw e;
        } catch (IOException e) {
            ctx.setErrorCode("IO_EXCEPTION");
            ctx.setErrorMessage(e.getMessage());
            if (ctx.getHttpStatus() == null) {
                ctx.setHttpStatus(0);
            }
            throw new PayUniApiException("PayUni API 呼叫失敗: " + path, e);
        } finally {
            ctx.setDurationMs(System.currentTimeMillis() - t0);
            safeOnExchange(ctx);
        }
    }

    public PayUniApiResponse callAgentApi(String agentId, String path, Map<String, String> params, String version) {
        log.info("PayUni Agent API 請求: path={}, agentId={}, version={}, params={}", path, agentId, version, params);
        long t0 = System.currentTimeMillis();
        PayUniExchangeContext ctx = new PayUniExchangeContext(agentId, path, params);
        try {
            String encryptStr = cryptoService.encrypt(params);
            String hashStr = cryptoService.calculateHash(encryptStr);

            FormBody formBody = new FormBody.Builder()
                    .add("AgentID", agentId)
                    .add("Version", version)
                    .add("EncryptInfo", encryptStr)
                    .add("HashInfo", hashStr)
                    .build();

            Request request = new Request.Builder()
                    .url(baseUrl + path)
                    .header("User-Agent", "payuni")
                    .header("Content-Type", "application/x-www-form-urlencoded")
                    .post(formBody)
                    .build();

            try (Response response = httpClient.newCall(request).execute()) {
                ctx.setHttpStatus(response.code());
                if (!response.isSuccessful()) {
                    ctx.setErrorCode("HTTP_ERROR");
                    ctx.setErrorMessage("HTTP " + response.code());
                    throw new PayUniApiException("HTTP_ERROR", "HTTP " + response.code(), response.code());
                }

                ResponseBody body = response.body();
                if (body == null) {
                    ctx.setErrorCode("EMPTY_RESPONSE");
                    ctx.setErrorMessage("回應為空");
                    throw new PayUniApiException("EMPTY_RESPONSE", "回應為空", response.code());
                }

                String responseBody = body.string();
                log.info("PayUni Agent API 回應: path={}, body={}", path, responseBody);
                ctx.setRawResponseBody(responseBody);
                PayUniApiResponse parsed = parseResponse(responseBody);
                captureParsed(ctx, parsed);
                return parsed;
            }
        } catch (PayUniApiException e) {
            throw e;
        } catch (IOException e) {
            ctx.setErrorCode("IO_EXCEPTION");
            ctx.setErrorMessage(e.getMessage());
            if (ctx.getHttpStatus() == null) {
                ctx.setHttpStatus(0);
            }
            throw new PayUniApiException("PayUni Agent API 呼叫失敗: " + path, e);
        } finally {
            ctx.setDurationMs(System.currentTimeMillis() - t0);
            safeOnExchange(ctx);
        }
    }

    public String callApiHtml(String merId, String path, Map<String, String> params, String version) {
        log.info("PayUni API 請求 (HTML): path={}, merId={}, version={}, params={}", path, merId, version, params);
        long t0 = System.currentTimeMillis();
        PayUniExchangeContext ctx = new PayUniExchangeContext(merId, path, params);
        try {
            String encryptStr = cryptoService.encrypt(params);
            String hashStr = cryptoService.calculateHash(encryptStr);

            FormBody formBody = new FormBody.Builder()
                    .add("MerID", merId)
                    .add("Version", version)
                    .add("EncryptInfo", encryptStr)
                    .add("HashInfo", hashStr)
                    .add("IsPlatForm", "1")
                    .build();

            Request request = new Request.Builder()
                    .url(baseUrl + path)
                    .header("User-Agent", "payuni")
                    .header("Content-Type", "application/x-www-form-urlencoded")
                    .post(formBody)
                    .build();

            try (Response response = httpClient.newCall(request).execute()) {
                ctx.setHttpStatus(response.code());
                if (!response.isSuccessful()) {
                    ctx.setErrorCode("HTTP_ERROR");
                    ctx.setErrorMessage("HTTP " + response.code());
                    throw new PayUniApiException("HTTP_ERROR", "HTTP " + response.code(), response.code());
                }

                ResponseBody body = response.body();
                if (body == null) {
                    ctx.setErrorCode("EMPTY_RESPONSE");
                    ctx.setErrorMessage("回應為空");
                    throw new PayUniApiException("EMPTY_RESPONSE", "回應為空", response.code());
                }

                String html = body.string();
                log.info("PayUni API 回應 (HTML): path={}, length={}", path, html.length());
                ctx.setRawResponseBody(html);
                return html;
            }
        } catch (PayUniApiException e) {
            throw e;
        } catch (IOException e) {
            ctx.setErrorCode("IO_EXCEPTION");
            ctx.setErrorMessage(e.getMessage());
            if (ctx.getHttpStatus() == null) {
                ctx.setHttpStatus(0);
            }
            throw new PayUniApiException("PayUni API 呼叫失敗: " + path, e);
        } finally {
            ctx.setDurationMs(System.currentTimeMillis() - t0);
            safeOnExchange(ctx);
        }
    }

    public String getBaseUrl() {
        return baseUrl;
    }

    public PayUniCryptoService getCryptoService() {
        return cryptoService;
    }

    private void captureParsed(PayUniExchangeContext ctx, PayUniApiResponse parsed) {
        ctx.setOuterStatus(parsed.status());
        ctx.setOuterMessage(parsed.message());
        ctx.setDecryptedPayload(parsed.decryptedData());
    }

    private PayUniApiResponse parseResponse(String responseBody) {
        try {
            Map<String, Object> raw = objectMapper.readValue(responseBody, new TypeReference<>() {});

            String status = (String) raw.get("Status");
            String message = (String) raw.get("Message");

            Map<String, String> decryptedData = null;

            Object encryptInfo = raw.get("EncryptInfo");
            Object hashInfo = raw.get("HashInfo");

            if (encryptInfo != null && hashInfo != null) {
                String encryptStr = encryptInfo.toString();
                String hash = hashInfo.toString();

                if (!encryptStr.isEmpty() && !hash.isEmpty()) {
                    if (!cryptoService.verifyHash(encryptStr, hash)) {
                        return new PayUniApiResponse("HASH_INVALID", "簽章驗證失敗", null);
                    }
                    decryptedData = cryptoService.decrypt(encryptStr);
                    log.info("PayUni 解密後資料: {}", decryptedData);
                }
            }

            if (message == null && decryptedData != null && decryptedData.containsKey("Message")) {
                message = decryptedData.get("Message");
            }

            return new PayUniApiResponse(status, message, decryptedData);

        } catch (Exception e) {
            log.error("解析 PayUni 回應失敗", e);
            return new PayUniApiResponse("PARSE_ERROR", e.getMessage(), null);
        }
    }
}
