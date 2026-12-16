package io.github.will413028.hawkr.common.cache;

import com.fasterxml.jackson.databind.ObjectMapper;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.transaction.support.TransactionSynchronization;
import org.springframework.transaction.support.TransactionSynchronizationManager;

import java.io.IOException;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.net.http.HttpTimeoutException;
import java.time.Duration;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.CompletionException;

public class RevalidateClient {
    private static final Logger log = LoggerFactory.getLogger(RevalidateClient.class);
    private static final ObjectMapper MAPPER = new ObjectMapper();

    private final WebRevalidateProperties properties;
    private final HttpClient httpClient;

    public RevalidateClient(WebRevalidateProperties properties) {
        this.properties = properties;
        this.httpClient = HttpClient.newBuilder()
                .version(HttpClient.Version.HTTP_1_1)
                .followRedirects(HttpClient.Redirect.NEVER)
                .connectTimeout(Duration.ofSeconds(5))
                .build();
    }

    HttpClient httpClient() {
        return httpClient;
    }

    public void bustAfterCommit(List<String> tags) {
        if (tags == null || tags.isEmpty()) return;
        if (TransactionSynchronizationManager.isSynchronizationActive()) {
            TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
                @Override
                public void afterCommit() {
                    bustAsync(tags);
                }
            });
        } else {
            bustAsync(tags);
        }
    }

    private static final int MAX_ATTEMPTS = 3;

    public void bustAsync(List<String> tags) {
        if (tags == null || tags.isEmpty()) return;
        if (!properties.isEnabled()) {
            return;
        }
        HttpRequest request;
        try {
            Map<String, Object> body = new LinkedHashMap<>();
            body.put("tags", tags);
            String json = MAPPER.writeValueAsString(body);
            request = HttpRequest.newBuilder()
                    .uri(URI.create(properties.getBaseUrl() + "/api/revalidate"))
                    .timeout(Duration.ofSeconds(properties.getTimeoutSeconds()))
                    .header("Content-Type", "application/json")
                    .header("x-revalidate-secret", properties.getSecret())
                    .POST(HttpRequest.BodyPublishers.ofString(json))
                    .build();
        } catch (Exception e) {
            log.warn("RevalidateClient.build.fail buildRequest failed: {}", e.getMessage());
            return;
        }
        sendWithRetry(tags, request, 1);
    }

    private void sendWithRetry(List<String> tags, HttpRequest request, int attempt) {
        httpClient.sendAsync(request, HttpResponse.BodyHandlers.ofString())
                .whenComplete((resp, err) -> {
                    if (err != null) {
                        if (shouldRetry(err) && attempt < MAX_ATTEMPTS) {
                            log.warn("RevalidateClient.send.retry tags={} attempt={} reason={}",
                                    tags, attempt, rootMessage(err));
                            sendWithRetry(tags, request, attempt + 1);
                        } else {
                            log.warn("RevalidateClient.send.error tags={} attempt={} reason={}",
                                    tags, attempt, rootMessage(err));
                        }
                        return;
                    }
                    if (resp.statusCode() >= 200 && resp.statusCode() < 300) {
                        log.info("RevalidateClient.send.success tags={} status={} attempt={}",
                                tags, resp.statusCode(), attempt);
                    } else {
                        log.warn("RevalidateClient.send.non2xx tags={} status={} body={}",
                                tags, resp.statusCode(), truncate(resp.body()));
                    }
                });
    }

    private static boolean shouldRetry(Throwable err) {
        Throwable cause = err;
        while (cause instanceof CompletionException && cause.getCause() != null) {
            cause = cause.getCause();
        }
        return cause instanceof IOException && !(cause instanceof HttpTimeoutException);
    }

    private static String rootMessage(Throwable err) {
        Throwable cause = err;
        while (cause.getCause() != null && cause.getCause() != cause) {
            cause = cause.getCause();
        }
        return cause.getClass().getSimpleName() + ": " + cause.getMessage();
    }

    private static String truncate(String s) {
        if (s == null) return "";
        return s.length() > 200 ? s.substring(0, 200) + "..." : s;
    }
}
