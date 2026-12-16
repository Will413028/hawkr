package redis

import (
	"context"
	stderrors "errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

const accountBlockedPrefix = "account:blocked:"

func accountBlockedKey(accountID int64) string {
	return fmt.Sprintf("%s%d", accountBlockedPrefix, accountID)
}

var ErrNoRedisClient = stderrors.New("redis client not configured")

func SetAccountBlocked(ctx context.Context, rdb *redis.Client, accountID int64, ttl time.Duration) error {
	if rdb == nil {
		return ErrNoRedisClient
	}
	return rdb.Set(ctx, accountBlockedKey(accountID), 1, ttl).Err()
}

func ClearAccountBlocked(ctx context.Context, rdb *redis.Client, accountID int64) error {
	if rdb == nil {
		return nil
	}
	return rdb.Del(ctx, accountBlockedKey(accountID)).Err()
}

type AccountBlockState int

const (
	AccountBlockUnknown AccountBlockState = iota

	AccountNotBlocked

	AccountBlocked
)

func CheckAccountBlocked(ctx context.Context, rdb *redis.Client, accountID int64) AccountBlockState {
	if rdb == nil {
		return AccountBlockUnknown
	}
	val, err := rdb.Exists(ctx, accountBlockedKey(accountID)).Result()
	if err != nil {
		return AccountBlockUnknown
	}
	if val > 0 {
		return AccountBlocked
	}
	return AccountNotBlocked
}

func SessionTTL() time.Duration {
	return time.Duration(envIntDefault("SESSION_TTL_SECONDS", 7*24*3600)) * time.Second
}

func AccountBlockedTTL() time.Duration {
	return SessionTTL() + 24*time.Hour
}

func AccountSuspendedTTL(bearerTTL time.Duration) time.Duration {
	if floor := bearerTTL + 24*time.Hour; floor > AccountBlockedTTL() {
		return floor
	}
	return AccountBlockedTTL()
}

func envIntDefault(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return def
}
