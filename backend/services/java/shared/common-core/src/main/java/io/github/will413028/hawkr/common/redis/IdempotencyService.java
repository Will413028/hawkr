package io.github.will413028.hawkr.common.redis;

import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Service;

import java.time.Duration;
import java.util.function.Supplier;

@Slf4j
@Service
@RequiredArgsConstructor
public class IdempotencyService {
    private static final String KEY_PREFIX = "idempotent:mq";
    private static final Duration DEFAULT_TTL = Duration.ofHours(24);

    private final StringRedisTemplate redisTemplate;

    private String buildKey(String eventType, String eventId) {
        return String.format("%s:%s:%s", KEY_PREFIX, eventType, eventId);
    }

    public boolean isProcessed(String eventType, String eventId) {
        String key = buildKey(eventType, eventId);
        return Boolean.TRUE.equals(redisTemplate.hasKey(key));
    }

    public void markProcessed(String eventType, String eventId) {
        markProcessed(eventType, eventId, DEFAULT_TTL);
    }

    public void markProcessed(String eventType, String eventId, Duration ttl) {
        String key = buildKey(eventType, eventId);
        redisTemplate.opsForValue().set(key, "1", ttl);
    }

    public boolean tryProcess(String eventType, String eventId) {
        return tryProcess(eventType, eventId, DEFAULT_TTL);
    }

    public boolean tryProcess(String eventType, String eventId, Duration ttl) {
        String key = buildKey(eventType, eventId);
        Boolean result = redisTemplate.opsForValue().setIfAbsent(key, "1", ttl);
        return Boolean.TRUE.equals(result);
    }

    public void removeKey(String eventType, String eventId) {
        String key = buildKey(eventType, eventId);
        redisTemplate.delete(key);
    }

    public boolean withIdempotency(String eventType, String eventId, Runnable handler) {
        return withIdempotency(eventType, eventId, DEFAULT_TTL, handler);
    }

    public boolean withIdempotency(String eventType, String eventId, Duration ttl, Runnable handler) {
        if (!tryProcess(eventType, eventId, ttl)) {
            log.debug("Event already processed, skipping: type={}, id={}", eventType, eventId);
            return false;
        }

        try {
            handler.run();
            return true;
        } catch (Exception e) {
            removeKey(eventType, eventId);
            throw e;
        }
    }

    public <T> IdempotencyResult<T> withIdempotencyResult(String eventType, String eventId, Supplier<T> handler) {
        return withIdempotencyResult(eventType, eventId, DEFAULT_TTL, handler);
    }

    public <T> IdempotencyResult<T> withIdempotencyResult(String eventType, String eventId, Duration ttl, Supplier<T> handler) {
        if (!tryProcess(eventType, eventId, ttl)) {
            log.debug("Event already processed, skipping: type={}, id={}", eventType, eventId);
            return IdempotencyResult.skipped();
        }

        try {
            T result = handler.get();
            return IdempotencyResult.executed(result);
        } catch (Exception e) {
            removeKey(eventType, eventId);
            throw e;
        }
    }

    public static class IdempotencyResult<T> {
        private final boolean executed;
        private final T result;

        private IdempotencyResult(boolean executed, T result) {
            this.executed = executed;
            this.result = result;
        }

        public static <T> IdempotencyResult<T> executed(T result) {
            return new IdempotencyResult<>(true, result);
        }

        public static <T> IdempotencyResult<T> skipped() {
            return new IdempotencyResult<>(false, null);
        }

        public boolean wasExecuted() {
            return executed;
        }

        public boolean wasSkipped() {
            return !executed;
        }

        public T getResult() {
            return result;
        }
    }
}
