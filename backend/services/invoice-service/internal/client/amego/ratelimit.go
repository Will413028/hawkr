package amego

import (
	"context"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

const (
	rateRecoveryWindow = 5 * time.Minute
	rateDegradeFactor  = 0.5
)

type rateLimiter struct {
	mu         sync.Mutex
	lim        *rate.Limiter
	baseQPS    float64
	degradedAt time.Time
	now        func() time.Time

	onLocalThrottle func()
}

func newRateLimiter(qps int, now func() time.Time) *rateLimiter {
	if qps <= 0 {
		qps = 1
	}
	if now == nil {
		now = time.Now
	}
	return &rateLimiter{
		lim:     rate.NewLimiter(rate.Limit(qps), qps),
		baseQPS: float64(qps),
		now:     now,
	}
}

func (r *rateLimiter) Wait(ctx context.Context) error {
	r.recover()
	if !r.lim.Allow() {
		if r.onLocalThrottle != nil {
			r.onLocalThrottle()
		}
		return r.lim.Wait(ctx) //nolint:wrapcheck // ctx 錯誤原樣上拋，由呼叫端歸類
	}
	return nil
}

func (r *rateLimiter) Degrade() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.degradedAt = r.now()
	r.lim.SetLimit(rate.Limit(r.baseQPS * rateDegradeFactor))
}

func (r *rateLimiter) recover() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.degradedAt.IsZero() {
		return
	}
	elapsed := r.now().Sub(r.degradedAt)
	if elapsed >= rateRecoveryWindow {
		r.degradedAt = time.Time{}
		r.lim.SetLimit(rate.Limit(r.baseQPS))
		return
	}
	ratio := float64(elapsed) / float64(rateRecoveryWindow)
	cur := r.baseQPS * (rateDegradeFactor + rateDegradeFactor*ratio)
	r.lim.SetLimit(rate.Limit(cur))
}

func (r *rateLimiter) currentQPS() float64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return float64(r.lim.Limit())
}
