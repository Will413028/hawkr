package ratelimit

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	miniredisServer "github.com/alicebob/miniredis/v2/server"
	"github.com/redis/go-redis/v9"
)

func TestLimiter_FallbackEnforcesAndDegradesOpen(t *testing.T) {
	l := New(nil, 100, nil)
	ctx := context.Background()

	for i := 1; i <= 3; i++ {
		if !l.Allow(ctx, "k", 3, time.Minute) {
			t.Fatalf("request #%d denied, want allowed within quota", i)
		}
	}
	if l.Allow(ctx, "k", 3, time.Minute) {
		t.Fatal("request #4 allowed, want denied (over quota)")
	}
	if !l.Allow(ctx, "other", 3, time.Minute) {
		t.Fatal("distinct key denied, want independent counter")
	}
	if !l.Allow(ctx, "k", 0, time.Minute) {
		t.Fatal("limit 0 should be treated as unlimited")
	}
}

func TestBoundedWindows_EvictsLRU(t *testing.T) {
	b := newBoundedWindows(2)
	b.allow("a", 5, time.Minute)
	b.allow("b", 5, time.Minute)
	b.allow("a", 5, time.Minute)
	b.allow("c", 5, time.Minute)

	if _, ok := b.m["b"]; ok {
		t.Fatal("b should have been evicted as least-recently-used")
	}
	if len(b.m) != 2 {
		t.Fatalf("bounded size = %d, want 2", len(b.m))
	}
	if _, ok := b.m["a"]; !ok {
		t.Fatal("a should be retained (recently used)")
	}
	if _, ok := b.m["c"]; !ok {
		t.Fatal("c should be present (just inserted)")
	}
}

func TestBoundedWindows_WindowReset(t *testing.T) {
	b := newBoundedWindows(10)
	w := 20 * time.Millisecond
	if !b.allow("k", 1, w) {
		t.Fatal("first request should pass")
	}
	if b.allow("k", 1, w) {
		t.Fatal("second request within window should be denied")
	}
	time.Sleep(w + 5*time.Millisecond)
	if !b.allow("k", 1, w) {
		t.Fatal("request after window elapsed should pass (counter reset)")
	}
}

func TestLimiter_CountDoesNotIncrement(t *testing.T) {
	l := New(nil, 100, nil)
	ctx := context.Background()

	if n := l.Count(ctx, "absent", time.Minute); n != 0 {
		t.Fatalf("absent key: got %d, want 0", n)
	}
	for i := 0; i < 5; i++ {
		if n := l.Count(ctx, "absent", time.Minute); n != 0 {
			t.Fatalf("read #%d of absent key: got %d, want 0 (Count must not increment)", i+1, n)
		}
	}

	for i := 0; i < 3; i++ {
		l.Allow(ctx, "k", 100, time.Minute)
	}
	for i := 0; i < 5; i++ {
		if n := l.Count(ctx, "k", time.Minute); n != 3 {
			t.Fatalf("read #%d after 3 increments: got %d, want 3 (Count must not increment)", i+1, n)
		}
	}
}

func TestLimiter_CountResetsWithWindow(t *testing.T) {
	l := New(nil, 100, nil)
	ctx := context.Background()

	l.Allow(ctx, "k", 100, 20*time.Millisecond)
	if n := l.Count(ctx, "k", 20*time.Millisecond); n != 1 {
		t.Fatalf("within window: got %d, want 1", n)
	}
	time.Sleep(30 * time.Millisecond)
	if n := l.Count(ctx, "k", 20*time.Millisecond); n != 0 {
		t.Fatalf("after window elapsed: got %d, want 0 (throttle must release)", n)
	}
}

func TestBoundedWindows_CountDoesNotRefreshLRU(t *testing.T) {
	b := newBoundedWindows(2)
	b.allow("a", 100, time.Minute)
	b.allow("b", 100, time.Minute)

	b.count("a", time.Minute)
	b.allow("c", 100, time.Minute)

	if n := b.count("a", time.Minute); n != 0 {
		t.Fatalf("key a: got %d, want 0 (reading must not protect it from LRU eviction)", n)
	}
	if n := b.count("c", time.Minute); n != 1 {
		t.Fatalf("key c: got %d, want 1", n)
	}
}

func blockScripting(mr *miniredis.Miniredis) {
	mr.Server().SetPreHook(func(c *miniredisServer.Peer, cmd string, args ...string) bool {
		if cmd == "EVAL" || cmd == "EVALSHA" {
			c.WriteError("ERR simulated scripting failure (EVAL blocked)")
			return true
		}
		return false
	})
}

func TestLimiter_AllowStrict_MatchesAllowWhenRedisHealthy(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	l := New(rdb, 100, nil)
	ctx := context.Background()

	for i := 1; i <= 3; i++ {
		ok, err := l.AllowStrict(ctx, "k", 3, time.Minute)
		if err != nil {
			t.Fatalf("request #%d: unexpected error: %v", i, err)
		}
		if !ok {
			t.Fatalf("request #%d denied, want allowed within quota (limit=3)", i)
		}
	}
	ok, err := l.AllowStrict(ctx, "k", 3, time.Minute)
	if err != nil {
		t.Fatalf("request #4: unexpected error: %v", err)
	}
	if ok {
		t.Fatal("request #4 allowed, want denied (over quota)")
	}
	if ok, err := l.AllowStrict(ctx, "k", 0, time.Minute); err != nil || !ok {
		t.Fatalf("limit 0: got (%v, %v), want (true, nil) — should be treated as unlimited", ok, err)
	}
}

func TestLimiter_AllowStrict_NilRedis_ReturnsErrNoRedis(t *testing.T) {
	l := New(nil, 100, nil)
	ctx := context.Background()

	ok, err := l.AllowStrict(ctx, "k", 3, time.Minute)
	if !errors.Is(err, ErrNoRedis) {
		t.Fatalf("err = %v, want ErrNoRedis", err)
	}
	if ok {
		t.Fatal("got allowed=true on nil-Redis AllowStrict, want false (fail closed)")
	}
	if !l.Allow(ctx, "k", 3, time.Minute) {
		t.Fatal("sanity check failed: Allow should still admit via fallback on this Limiter")
	}
}

func TestLimiter_AllowStrict_ScriptFailure_ReturnsErrorNotFallback(t *testing.T) {
	mr := miniredis.RunT(t)
	blockScripting(mr)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	l := New(rdb, 100, nil)
	ctx := context.Background()

	if err := rdb.Ping(ctx).Err(); err != nil {
		t.Fatalf("sanity check failed: PING should succeed with scripting alone blocked: %v", err)
	}

	ok, err := l.AllowStrict(ctx, "k", 3, time.Minute)
	if err == nil {
		t.Fatal("AllowStrict returned nil error despite EVAL/EVALSHA being blocked, want an error")
	}
	if ok {
		t.Fatal("AllowStrict returned allowed=true on script failure, want false (fail closed)")
	}

	l2 := New(rdb, 100, nil)
	if allowed := l2.Allow(ctx, "k", 3, time.Minute); !allowed {
		t.Fatal("sanity check failed: Allow should degrade-open (admit) on the same script failure")
	}
}
