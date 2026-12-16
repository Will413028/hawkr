package redis

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	revokedTokenPrefix = "jwt:revoked:"
	authEpochPrefix    = "auth:epoch:"
	rolesEpochPrefix   = "auth:roles-epoch:"
)

func RevokedTokenKey(tokenHash string) string { return revokedTokenPrefix + tokenHash }

func AuthEpochKey(accountID int64) string {
	return authEpochPrefix + strconv.FormatInt(accountID, 10)
}

func RolesEpochKey(accountID int64) string {
	return rolesEpochPrefix + strconv.FormatInt(accountID, 10)
}

type CredentialState int

const (
	CredentialUnknown CredentialState = iota

	CredentialValid

	CredentialRevoked
)

func SetTokenRevoked(ctx context.Context, rdb *redis.Client, tokenHash string, ttl time.Duration) error {
	if rdb == nil {
		return nil
	}
	return rdb.Set(ctx, RevokedTokenKey(tokenHash), 1, ttl).Err()
}

func SetAuthEpoch(ctx context.Context, rdb *redis.Client, accountID int64, epoch time.Time, ttl time.Duration) error {
	if rdb == nil {
		return nil
	}
	return rdb.Set(ctx, AuthEpochKey(accountID), epoch.Unix(), ttl).Err()
}

func SetRolesEpoch(ctx context.Context, rdb *redis.Client, accountID int64, epoch time.Time, ttl time.Duration) error {
	if rdb == nil {
		return nil
	}
	return rdb.Set(ctx, RolesEpochKey(accountID), epoch.Unix(), ttl).Err()
}

func AuthEpochTTL() time.Duration { return AccountBlockedTTL() }

func RolesEpochTTL() time.Duration { return AuthEpochTTL() }

func CheckAuthState(ctx context.Context, rdb *redis.Client, accountID int64, tokenHash string, issuedAt time.Time) (AccountBlockState, CredentialState) {
	if rdb == nil {
		return AccountBlockUnknown, CredentialUnknown
	}

	pipe := rdb.Pipeline()
	blocked := pipe.Exists(ctx, accountBlockedKey(accountID))
	var (
		revoked    *redis.IntCmd
		epoch      *redis.StringCmd
		rolesEpoch *redis.StringCmd
	)
	if tokenHash != "" {
		revoked = pipe.Exists(ctx, RevokedTokenKey(tokenHash))
		epoch = pipe.Get(ctx, AuthEpochKey(accountID))
		rolesEpoch = pipe.Get(ctx, RolesEpochKey(accountID))
	}
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return AccountBlockUnknown, CredentialUnknown
	}

	return blockStateFromExists(blocked), credentialStateFrom(revoked, epoch, rolesEpoch, issuedAt)
}

func blockStateFromExists(cmd *redis.IntCmd) AccountBlockState {
	n, err := cmd.Result()
	if err != nil {
		return AccountBlockUnknown
	}
	if n > 0 {
		return AccountBlocked
	}
	return AccountNotBlocked
}

func credentialStateFrom(revoked *redis.IntCmd, epoch, rolesEpoch *redis.StringCmd, issuedAt time.Time) CredentialState {
	if revoked == nil || epoch == nil {
		return CredentialValid
	}

	if n, err := revoked.Result(); err == nil && n > 0 {
		return CredentialRevoked
	}

	if epochConvicts(epoch, issuedAt) || epochConvicts(rolesEpoch, issuedAt) {
		return CredentialRevoked
	}

	return CredentialUnknown
}

func epochConvicts(epoch *redis.StringCmd, issuedAt time.Time) bool {
	if epoch == nil || issuedAt.IsZero() {
		return false
	}
	raw, err := epoch.Result()
	if err != nil {
		return false
	}
	secs, convErr := strconv.ParseInt(raw, 10, 64)
	return convErr == nil && issuedAt.Unix() < secs
}
