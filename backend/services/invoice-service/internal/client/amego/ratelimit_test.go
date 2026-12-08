package amego

import (
	"context"
	"testing"
	"time"
)

func TestRateLimiterDegradeAndLinearRecovery(t *testing.T) {
	t.Parallel()
	now := time.Unix(1787577174, 0).UTC()
	clock := &now
	r := newRateLimiter(10, func() time.Time { return *clock })

	if got := r.currentQPS(); got != 10 {
		t.Fatalf("初始 QPS = %v, want 10", got)
	}
	r.Degrade()
	if got := r.currentQPS(); got != 5 {
		t.Fatalf("降檔後 QPS = %v, want 5", got)
	}

	*clock = now.Add(rateRecoveryWindow / 2)
	_ = r.Wait(context.Background())
	if got := r.currentQPS(); got <= 5 || got >= 10 {
		t.Fatalf("回升中的 QPS = %v, want 介於 5 與 10 之間", got)
	}

	*clock = now.Add(rateRecoveryWindow + time.Second)
	_ = r.Wait(context.Background())
	if got := r.currentQPS(); got != 10 {
		t.Fatalf("回升完成後 QPS = %v, want 10", got)
	}
}

func TestRateLimiterWaitHonoursCallerContext(t *testing.T) {
	t.Parallel()
	r := newRateLimiter(1, time.Now)
	if err := r.Wait(context.Background()); err != nil {
		t.Fatalf("第一次 Wait 不該排隊: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := r.Wait(ctx)
	if err == nil {
		t.Fatal("排隊超過 ctx deadline 時必須回錯，而不是無視 deadline 繼續等")
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("Wait 等了 %v，明顯超過呼叫端的 20ms deadline", elapsed)
	}
}

func TestRateLimiterLocalThrottleHookFires(t *testing.T) {
	t.Parallel()
	r := newRateLimiter(1, time.Now)
	fired := 0
	r.onLocalThrottle = func() { fired++ }
	_ = r.Wait(context.Background())
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	_ = r.Wait(ctx)
	if fired == 0 {
		t.Fatal("排隊時必須觸發 local throttle hook")
	}
}
