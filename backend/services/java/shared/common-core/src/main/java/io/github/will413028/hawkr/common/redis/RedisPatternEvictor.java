package io.github.will413028.hawkr.common.redis;

import org.springframework.data.redis.core.Cursor;
import org.springframework.data.redis.core.ScanOptions;
import org.springframework.data.redis.core.StringRedisTemplate;

import java.util.ArrayList;
import java.util.List;

public final class RedisPatternEvictor {
    private static final int DEFAULT_SCAN_COUNT = 200;

    private RedisPatternEvictor() {
    }

    public static long scanUnlink(StringRedisTemplate redisTemplate, String pattern) {
        return scanUnlink(redisTemplate, pattern, DEFAULT_SCAN_COUNT);
    }

    public static long scanUnlink(StringRedisTemplate redisTemplate, String pattern, int count) {
        ScanOptions options = ScanOptions.scanOptions().match(pattern).count(count).build();
        List<String> keys = new ArrayList<>();
        try (Cursor<String> cursor = redisTemplate.scan(options)) {
            while (cursor.hasNext()) {
                keys.add(cursor.next());
            }
        }
        if (keys.isEmpty()) {
            return 0L;
        }
        redisTemplate.unlink(keys);
        return keys.size();
    }
}
