package redis

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const sessionPrefix = "session:"

const getSessionWithTTLScript = `
local v = redis.call("GET", KEYS[1])
if not v then
    return {0, 0, ""}
end
return {1, redis.call("TTL", KEYS[1]), v}
`

func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func SessionKey(token string) string { return SessionKeyForHash(HashToken(token)) }

func SessionKeyForHash(tokenHash string) string { return sessionPrefix + tokenHash }

type Session struct {
	AccountID   int64 `json:"accountId"`
	AccountType int32 `json:"accountType"`
	LoginRole   int32 `json:"loginRole,omitempty"`
}

func GenerateSessionToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func PutSession(ctx context.Context, rdb *redis.Client, token string, sess *Session, ttl time.Duration) error {
	payload, err := json.Marshal(sess)
	if err != nil {
		return err
	}
	return rdb.Set(ctx, SessionKey(token), payload, ttl).Err()
}

func GetSession(ctx context.Context, rdb *redis.Client, token string) (*Session, error) {
	val, err := rdb.Get(ctx, SessionKey(token)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var sess Session
	if err := json.Unmarshal(val, &sess); err != nil {
		return nil, err
	}
	return &sess, nil
}

func GetSessionWithTTL(ctx context.Context, rdb *redis.Client, token string) (sess *Session, remaining time.Duration, err error) {
	res, err := rdb.Eval(ctx, getSessionWithTTLScript, []string{SessionKey(token)}).Result()
	if err != nil {
		return nil, 0, err
	}
	arr, ok := res.([]interface{})
	if !ok || len(arr) != 3 {
		return nil, 0, fmt.Errorf("session: unexpected eval result %T (%v)", res, res)
	}
	found, _ := arr[0].(int64)
	if found == 0 {
		return nil, 0, nil
	}
	ttlSecs, _ := arr[1].(int64)
	payload, _ := arr[2].(string)
	var s Session
	if err := json.Unmarshal([]byte(payload), &s); err != nil {
		return nil, 0, err
	}
	return &s, time.Duration(ttlSecs) * time.Second, nil
}

func RefreshSessionTTL(ctx context.Context, rdb *redis.Client, token string, ttl time.Duration) error {
	return rdb.Expire(ctx, SessionKey(token), ttl).Err()
}

func DeleteSession(ctx context.Context, rdb *redis.Client, token string) error {
	return rdb.Del(ctx, SessionKey(token)).Err()
}

func DeleteSessionsByTokenHash(ctx context.Context, rdb *redis.Client, tokenHashes []string) error {
	if rdb == nil || len(tokenHashes) == 0 {
		return nil
	}
	keys := make([]string, 0, len(tokenHashes))
	for _, h := range tokenHashes {
		if h == "" {
			continue
		}
		keys = append(keys, SessionKeyForHash(h))
	}
	if len(keys) == 0 {
		return nil
	}
	return rdb.Del(ctx, keys...).Err()
}
