package redis_test

import (
	"context"
	"testing"
	"time"

	pkgredis "github.com/Will413028/hawkr/go-pkg/redis"
	"github.com/redis/go-redis/v9"
)

func TestCheckAuthState_CleanCaller_BlockIsDefiniteCredentialIsNot(t *testing.T) {
	rdb := newTestClient(t)
	ctx := context.Background()

	block, cred := pkgredis.CheckAuthState(ctx, rdb, 7001, "hash-clean", time.Now())
	if block != pkgredis.AccountNotBlocked {
		t.Fatalf("block = %v, want AccountNotBlocked", block)
	}
	if cred != pkgredis.CredentialUnknown {
		t.Fatalf("cred = %v, want CredentialUnknown: absence must send the caller to the source of truth, not acquit", cred)
	}
}

func TestCheckAuthState_RevokedTokenIsRevoked(t *testing.T) {
	rdb := newTestClient(t)
	ctx := context.Background()
	if err := pkgredis.SetTokenRevoked(ctx, rdb, "hash-revoked", time.Hour); err != nil {
		t.Fatal(err)
	}

	if _, cred := pkgredis.CheckAuthState(ctx, rdb, 7002, "hash-revoked", time.Now()); cred != pkgredis.CredentialRevoked {
		t.Fatalf("cred = %v, want CredentialRevoked", cred)
	}
}

func TestCheckAuthState_EpochVoidsOlderTokensOnly(t *testing.T) {
	rdb := newTestClient(t)
	ctx := context.Background()
	epoch := time.Now()
	if err := pkgredis.SetAuthEpoch(ctx, rdb, 7003, epoch, time.Hour); err != nil {
		t.Fatal(err)
	}

	if _, cred := pkgredis.CheckAuthState(ctx, rdb, 7003, "hash-old", epoch.Add(-time.Hour)); cred != pkgredis.CredentialRevoked {
		t.Fatalf("older-than-epoch cred = %v, want CredentialRevoked", cred)
	}
	if _, cred := pkgredis.CheckAuthState(ctx, rdb, 7003, "hash-new", epoch.Add(time.Hour)); cred == pkgredis.CredentialRevoked {
		t.Fatal("a token issued after the epoch must not be convicted by it")
	}
}

func TestCheckAuthState_EpochComparisonIsSecondPrecision(t *testing.T) {
	rdb := newTestClient(t)
	ctx := context.Background()
	epoch := time.Now().Truncate(time.Second)
	if err := pkgredis.SetAuthEpoch(ctx, rdb, 7004, epoch, time.Hour); err != nil {
		t.Fatal(err)
	}

	if _, cred := pkgredis.CheckAuthState(ctx, rdb, 7004, "hash-same-second", epoch.Add(400*time.Millisecond)); cred == pkgredis.CredentialRevoked {
		t.Fatal("sub-second drift must not void a token minted in the same second as the bump")
	}
}

func TestCheckAuthState_NoTokenHash_SkipsTheCredentialLists(t *testing.T) {
	rdb := newTestClient(t)
	ctx := context.Background()
	if err := pkgredis.SetAuthEpoch(ctx, rdb, 7005, time.Now().Add(time.Hour), time.Hour); err != nil {
		t.Fatal(err)
	}

	block, cred := pkgredis.CheckAuthState(ctx, rdb, 7005, "", time.Time{})
	if block != pkgredis.AccountNotBlocked {
		t.Fatalf("block = %v, want AccountNotBlocked", block)
	}
	if cred != pkgredis.CredentialValid {
		t.Fatalf("cred = %v, want CredentialValid (no question was asked)", cred)
	}
}

func TestCheckAuthState_BlockAndRevocationAreIndependent(t *testing.T) {
	rdb := newTestClient(t)
	ctx := context.Background()
	if err := pkgredis.SetAccountBlocked(ctx, rdb, 7006, time.Hour); err != nil {
		t.Fatal(err)
	}

	block, cred := pkgredis.CheckAuthState(ctx, rdb, 7006, "hash-fine", time.Now())
	if block != pkgredis.AccountBlocked {
		t.Fatalf("block = %v, want AccountBlocked", block)
	}
	if cred == pkgredis.CredentialRevoked {
		t.Fatal("a blocked account must not be reported as a revoked credential: they are different facts with different writers")
	}
}

func TestCheckAuthState_RedisDown_IsUnknownOnBothAxes(t *testing.T) {
	dead := redis.NewClient(&redis.Options{Addr: "127.0.0.1:19998"})
	t.Cleanup(func() { _ = dead.Close() })

	block, cred := pkgredis.CheckAuthState(context.Background(), dead, 7007, "hash-x", time.Now())
	if block != pkgredis.AccountBlockUnknown {
		t.Fatalf("block = %v, want AccountBlockUnknown", block)
	}
	if cred != pkgredis.CredentialUnknown {
		t.Fatalf("cred = %v, want CredentialUnknown — 'Redis is down' is not 'this credential is fine'", cred)
	}
}

func TestCheckAuthState_NilClient_IsUnknown(t *testing.T) {
	block, cred := pkgredis.CheckAuthState(context.Background(), nil, 7008, "hash-y", time.Now())
	if block != pkgredis.AccountBlockUnknown || cred != pkgredis.CredentialUnknown {
		t.Fatalf("got (%v, %v), want both Unknown: a client that was never injected knows nothing", block, cred)
	}
}

func TestCheckAuthState_UnparseableEpoch_IsUnknown(t *testing.T) {
	rdb := newTestClient(t)
	ctx := context.Background()
	if err := rdb.Set(ctx, pkgredis.AuthEpochKey(7009), "not-a-number", time.Hour).Err(); err != nil {
		t.Fatal(err)
	}

	if _, cred := pkgredis.CheckAuthState(ctx, rdb, 7009, "hash-z", time.Now()); cred != pkgredis.CredentialUnknown {
		t.Fatalf("cred = %v, want CredentialUnknown", cred)
	}
}

func TestCheckAuthState_ZeroIssuedAt_EpochCannotSpeak(t *testing.T) {
	rdb := newTestClient(t)
	ctx := context.Background()
	if err := pkgredis.SetAuthEpoch(ctx, rdb, 7010, time.Now(), time.Hour); err != nil {
		t.Fatal(err)
	}

	if _, cred := pkgredis.CheckAuthState(ctx, rdb, 7010, "hash-noiat", time.Time{}); cred == pkgredis.CredentialRevoked {
		t.Fatal("a JWT with no iat cannot be placed against the epoch, so the epoch must not convict it")
	}
}

func TestAuthEpochTTL_OutlivesASessionLifetime(t *testing.T) {
	if got, want := pkgredis.AuthEpochTTL(), pkgredis.SessionTTL(); got <= want {
		t.Fatalf("AuthEpochTTL = %v, must exceed SessionTTL %v", got, want)
	}
}

func TestCheckAuthState_RolesEpochVoidsOlderTokens(t *testing.T) {
	rdb := newTestClient(t)
	ctx := context.Background()
	epoch := time.Now()
	if err := pkgredis.SetRolesEpoch(ctx, rdb, 7101, epoch, time.Hour); err != nil {
		t.Fatal(err)
	}

	if _, cred := pkgredis.CheckAuthState(ctx, rdb, 7101, "hash-stale", epoch.Add(-time.Hour)); cred != pkgredis.CredentialRevoked {
		t.Fatalf("token predating the roles epoch: cred = %v, want CredentialRevoked", cred)
	}
	if _, cred := pkgredis.CheckAuthState(ctx, rdb, 7101, "hash-fresh", epoch.Add(time.Hour)); cred == pkgredis.CredentialRevoked {
		t.Fatal("a token issued after the roles epoch already carries the new roles and must not be convicted")
	}
}

func TestCheckAuthState_NoTokenHash_RolesEpochStaysSilent(t *testing.T) {
	rdb := newTestClient(t)
	ctx := context.Background()
	epoch := time.Now()
	if err := pkgredis.SetRolesEpoch(ctx, rdb, 7102, epoch, time.Hour); err != nil {
		t.Fatal(err)
	}

	if _, cred := pkgredis.CheckAuthState(ctx, rdb, 7102, "", epoch.Add(-time.Hour)); cred != pkgredis.CredentialValid {
		t.Fatalf("cookie caller: cred = %v, want CredentialValid (no bearer credential was presented)", cred)
	}
}
