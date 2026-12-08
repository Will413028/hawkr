package ratelimit

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

var ErrNoRedis = errors.New("ratelimit: no redis client configured")

const fixedWindowScript = `
local c = redis.call("INCR", KEYS[1])
if c == 1 then
	redis.call("PEXPIRE", KEYS[1], ARGV[1])
end
return c
`

type Limiter struct {
	rdb      *redis.Client
	fallback *boundedWindows
	script   *redis.Script
	logger   *zap.Logger
}

func New(rdb *redis.Client, capacity int, logger *zap.Logger) *Limiter {
	if capacity <= 0 {
		capacity = 10000
	}
	if logger == nil {
		logger = zap.NewNop()
	}
	return &Limiter{
		rdb:      rdb,
		fallback: newBoundedWindows(capacity),
		script:   redis.NewScript(fixedWindowScript),
		logger:   logger,
	}
}

func (l *Limiter) Allow(ctx context.Context, key string, limit int, window time.Duration) bool {
	if limit <= 0 || window <= 0 {
		return true
	}
	if l.rdb != nil {
		count, err := l.script.Run(ctx, l.rdb, []string{key}, window.Milliseconds()).Int64()
		if err == nil {
			return count <= int64(limit)
		}
		l.logger.Warn("ratelimit: redis unavailable, using in-memory fallback", zap.Error(err))
	}
	return l.fallback.allow(key, limit, window)
}

func (l *Limiter) AllowStrict(ctx context.Context, key string, limit int, window time.Duration) (bool, error) {
	if limit <= 0 || window <= 0 {
		return true, nil
	}
	if l.rdb == nil {
		return false, ErrNoRedis
	}
	count, err := l.script.Run(ctx, l.rdb, []string{key}, window.Milliseconds()).Int64()
	if err != nil {
		return false, fmt.Errorf("ratelimit: script execution failed: %w", err)
	}
	return count <= int64(limit), nil
}

func (l *Limiter) Count(ctx context.Context, key string, window time.Duration) int64 {
	if l.rdb != nil {
		n, err := l.rdb.Get(ctx, key).Int64()
		switch {
		case err == nil:
			return n
		case errors.Is(err, redis.Nil):
			return 0
		default:
			l.logger.Warn("ratelimit: redis unavailable for count, using in-memory fallback", zap.Error(err))
		}
	}
	return l.fallback.count(key, window)
}
