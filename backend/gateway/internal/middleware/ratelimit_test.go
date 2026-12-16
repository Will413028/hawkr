package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Will413028/hawkr/gateway/internal/middleware"
	"github.com/Will413028/hawkr/go-pkg/ratelimit"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

func rlEngine(limiter *ratelimit.Limiter, policy middleware.RateLimitPolicy) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.TieredRateLimiter(limiter, policy))
	ok := func(c *gin.Context) { c.String(http.StatusOK, "ok") }

	r.GET("/api/v1/health", ok)

	r.GET("/api/v1/public/products", ok)
	r.GET("/api/v1/app/orders", ok)
	return r
}

func doReq(r *gin.Engine, method, path string) int {
	req := httptest.NewRequest(method, path, nil)
	req.RemoteAddr = "203.0.113.7:5555"
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w.Code
}

func newLimiter(t *testing.T, capacity int) (*ratelimit.Limiter, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return ratelimit.New(rdb, capacity, nil), mr
}

func TestRateLimiter_ExemptPathsNeverLimited(t *testing.T) {
	limiter, _ := newLimiter(t, 1000)
	policy := middleware.RateLimitPolicy{
		ModeratePerWindow: 1, DefaultPerWindow: 1,
		ModerateSSRPerWindow: 1, ModerateCIPerWindow: 1,
		Window: time.Minute, FallbackCapacity: 1000,
	}
	r := rlEngine(limiter, policy)

	exempt := []struct{ method, path string }{
		{"GET", "/api/v1/health"},
	}
	for _, e := range exempt {
		for i := 0; i < 5; i++ {
			if code := doReq(r, e.method, e.path); code != http.StatusOK {
				t.Fatalf("exempt %s %s: request #%d got %d, want 200 (must never be rate limited)", e.method, e.path, i+1, code)
			}
		}
	}
}

func TestRateLimiter_TierEnforces429(t *testing.T) {
	limiter, _ := newLimiter(t, 1000)
	policy := middleware.RateLimitPolicy{
		ModeratePerWindow: 3, DefaultPerWindow: 100,
		ModerateSSRPerWindow: 1000, ModerateCIPerWindow: 1000,
		Window: time.Minute, FallbackCapacity: 1000,
	}
	r := rlEngine(limiter, policy)

	for i := 1; i <= 3; i++ {
		if code := doReq(r, "GET", "/api/v1/public/products"); code != http.StatusOK {
			t.Fatalf("moderate request #%d: got %d, want 200", i, code)
		}
	}
	if code := doReq(r, "GET", "/api/v1/public/products"); code != http.StatusTooManyRequests {
		t.Fatalf("moderate request #4: got %d, want 429", code)
	}
}

func TestRateLimiter_TiersHaveSeparateBuckets(t *testing.T) {
	limiter, _ := newLimiter(t, 1000)
	policy := middleware.RateLimitPolicy{
		ModeratePerWindow: 2, DefaultPerWindow: 10,
		ModerateSSRPerWindow: 1000, ModerateCIPerWindow: 1000,
		Window: time.Minute, FallbackCapacity: 1000,
	}
	r := rlEngine(limiter, policy)

	_ = doReq(r, "GET", "/api/v1/public/products")
	_ = doReq(r, "GET", "/api/v1/public/products")
	if code := doReq(r, "GET", "/api/v1/public/products"); code != http.StatusTooManyRequests {
		t.Fatalf("moderate request #3: got %d, want 429", code)
	}
	for i := 1; i <= 3; i++ {
		if code := doReq(r, "GET", "/api/v1/app/orders"); code != http.StatusOK {
			t.Fatalf("default request #%d: got %d, want 200 (default has its own bucket)", i, code)
		}
	}
}

func TestRateLimiter_RedisSharedAcrossPods(t *testing.T) {
	mr := miniredis.RunT(t)
	rdbA := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	rdbB := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdbA.Close(); _ = rdbB.Close() })

	policy := middleware.RateLimitPolicy{
		ModeratePerWindow: 4, DefaultPerWindow: 100,
		ModerateSSRPerWindow: 1000, ModerateCIPerWindow: 1000,
		Window: time.Minute, FallbackCapacity: 1000,
	}
	podA := rlEngine(ratelimit.New(rdbA, 1000, nil), policy)
	podB := rlEngine(ratelimit.New(rdbB, 1000, nil), policy)

	if c := doReq(podA, "GET", "/api/v1/public/products"); c != http.StatusOK {
		t.Fatalf("podA #1: got %d, want 200", c)
	}
	if c := doReq(podA, "GET", "/api/v1/public/products"); c != http.StatusOK {
		t.Fatalf("podA #2: got %d, want 200", c)
	}
	if c := doReq(podB, "GET", "/api/v1/public/products"); c != http.StatusOK {
		t.Fatalf("podB #1: got %d, want 200", c)
	}
	if c := doReq(podB, "GET", "/api/v1/public/products"); c != http.StatusOK {
		t.Fatalf("podB #2: got %d, want 200", c)
	}
	if c := doReq(podB, "GET", "/api/v1/public/products"); c != http.StatusTooManyRequests {
		t.Fatalf("shared 5th request: got %d, want 429 (quota must be shared across pods, not per-pod)", c)
	}
}

func TestRateLimiter_FallbackWhenRedisDown(t *testing.T) {
	limiter, mr := newLimiter(t, 1000)
	mr.Close()

	policy := middleware.RateLimitPolicy{
		ModeratePerWindow: 2, DefaultPerWindow: 100,
		ModerateSSRPerWindow: 1000, ModerateCIPerWindow: 1000,
		Window: time.Minute, FallbackCapacity: 1000,
	}
	r := rlEngine(limiter, policy)

	if c := doReq(r, "GET", "/api/v1/public/products"); c != http.StatusOK {
		t.Fatalf("fallback #1: got %d, want 200 (Redis down must not block)", c)
	}
	if c := doReq(r, "GET", "/api/v1/public/products"); c != http.StatusOK {
		t.Fatalf("fallback #2: got %d, want 200", c)
	}
	if c := doReq(r, "GET", "/api/v1/public/products"); c != http.StatusTooManyRequests {
		t.Fatalf("fallback #3: got %d, want 429 (fallback must still enforce quota)", c)
	}
}

func TestTrustedProxies_ForgedXFFIgnored(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.TrustedPlatform = gin.PlatformCloudflare
	if err := r.SetTrustedProxies([]string{"10.0.0.0/8"}); err != nil {
		t.Fatalf("SetTrustedProxies: %v", err)
	}
	r.GET("/whoami", func(c *gin.Context) { c.String(http.StatusOK, c.ClientIP()) })

	req := httptest.NewRequest("GET", "/whoami", nil)
	req.RemoteAddr = "203.0.113.9:5555"
	req.Header.Set("X-Forwarded-For", "1.2.3.4")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if got := w.Body.String(); got != "203.0.113.9" {
		t.Fatalf("forged XFF from untrusted peer: ClientIP=%q, want socket peer 203.0.113.9", got)
	}

	req = httptest.NewRequest("GET", "/whoami", nil)
	req.RemoteAddr = "10.1.2.3:5555"
	req.Header.Set("X-Forwarded-For", "1.2.3.4")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if got := w.Body.String(); got != "1.2.3.4" {
		t.Fatalf("XFF from trusted proxy: ClientIP=%q, want 1.2.3.4", got)
	}

	req = httptest.NewRequest("GET", "/whoami", nil)
	req.RemoteAddr = "203.0.113.9:5555"
	req.Header.Set("CF-Connecting-IP", "5.6.7.8")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if got := w.Body.String(); got != "5.6.7.8" {
		t.Fatalf("CF-Connecting-IP: ClientIP=%q, want 5.6.7.8", got)
	}
}

func TestTrustedProxies_InClusterPeerIsAlwaysTrusted(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.TrustedPlatform = gin.PlatformCloudflare
	if err := r.SetTrustedProxies([]string{"10.0.0.0/8"}); err != nil {
		t.Fatalf("SetTrustedProxies: %v", err)
	}
	r.GET("/whoami", func(c *gin.Context) {
		subject, kind := middleware.RateLimitSubject(c)
		c.String(http.StatusOK, c.ClientIP()+"|"+subject+"|"+kind.String())
	})

	fire := func(header, value string) string {
		req := httptest.NewRequest("GET", "/whoami", nil)
		req.RemoteAddr = "10.42.0.1:5555"
		req.Header.Set(header, value)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Body.String()
	}

	if got, want := fire("X-Forwarded-For", "1.2.3.4"), "1.2.3.4|v:1.2.3.4|visitor"; got != want {
		t.Fatalf("got %q, want %q — SetTrustedProxies does not (and here cannot) stop a forged XFF; if this ever starts passing again, re-read whether traefik still overwrites the header", got, want)
	}

	if got, want := fire("CF-Connecting-IP", "s:ssr"), "s:ssr|v:invalid|visitor"; got != want {
		t.Fatalf("got %q, want %q — ClientIP=s:ssr is expected (gin passes the platform header through unvalidated); the subject must still be v:invalid / visitor, never the SSR axis", got, want)
	}
}
