package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Will413028/hawkr/gateway/internal/middleware"
	"github.com/Will413028/hawkr/go-pkg/ratelimit"
	"github.com/gin-gonic/gin"
)

func rlEngineStatus(limiter *ratelimit.Limiter, policy middleware.RateLimitPolicy, status *int) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.TieredRateLimiter(limiter, policy))
	r.DELETE("/api/v1/app/notifications/device-token", func(c *gin.Context) {
		c.String(*status, "")
	})
	return r
}

func doAuthReq(r *gin.Engine) int {
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/app/notifications/device-token", nil)
	req.RemoteAddr = "203.0.113.9:5555"
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w.Code
}

func authPolicy(authFailures int) middleware.RateLimitPolicy {
	return middleware.RateLimitPolicy{
		ModeratePerWindow: 1000, DefaultPerWindow: 1000,
		ModerateSSRPerWindow: 1000, ModerateCIPerWindow: 1000,
		AuthFailurePerWindow: authFailures,
		Window:               time.Minute,
		FallbackCapacity:     1000,
	}
}

func TestRateLimiter_AuthFailureThrottleTripsAfterThreshold(t *testing.T) {
	limiter, _ := newLimiter(t, 1000)
	status := http.StatusUnauthorized
	r := rlEngineStatus(limiter, authPolicy(3), &status)

	for i := 1; i <= 3; i++ {
		if code := doAuthReq(r); code != http.StatusUnauthorized {
			t.Fatalf("request #%d: got %d, want 401 (still under the auth-failure threshold)", i, code)
		}
	}
	if code := doAuthReq(r); code != http.StatusTooManyRequests {
		t.Fatalf("request #4: got %d, want 429 (threshold of 3 auth failures exceeded)", code)
	}
	if code := doAuthReq(r); code != http.StatusTooManyRequests {
		t.Fatalf("request #5: got %d, want 429 (throttle must persist within the window)", code)
	}
}

func TestRateLimiter_AuthFailureCounterIgnoresNon401(t *testing.T) {
	limiter, _ := newLimiter(t, 1000)
	status := http.StatusOK
	r := rlEngineStatus(limiter, authPolicy(3), &status)

	for i := 1; i <= 20; i++ {
		if code := doAuthReq(r); code != http.StatusOK {
			t.Fatalf("successful request #%d: got %d, want 200 (200s must not count as auth failures)", i, code)
		}
	}
}

func TestRateLimiter_AuthFailureBelowThresholdDoesNotBlockLaterSuccess(t *testing.T) {
	limiter, _ := newLimiter(t, 1000)
	status := http.StatusUnauthorized
	r := rlEngineStatus(limiter, authPolicy(5), &status)

	for i := 1; i <= 4; i++ {
		if code := doAuthReq(r); code != http.StatusUnauthorized {
			t.Fatalf("failing request #%d: got %d, want 401", i, code)
		}
	}
	status = http.StatusOK
	for i := 1; i <= 10; i++ {
		if code := doAuthReq(r); code != http.StatusOK {
			t.Fatalf("recovered request #%d: got %d, want 200 (4 prior failures are under the threshold of 5)", i, code)
		}
	}
}

func TestRateLimiter_AuthFailureThrottleDisabledWhenZero(t *testing.T) {
	limiter, _ := newLimiter(t, 1000)
	status := http.StatusUnauthorized
	r := rlEngineStatus(limiter, authPolicy(0), &status)

	for i := 1; i <= 30; i++ {
		if code := doAuthReq(r); code != http.StatusUnauthorized {
			t.Fatalf("request #%d: got %d, want 401 (throttle disabled by AuthFailurePerWindow=0)", i, code)
		}
	}
}

func TestRateLimiter_AuthFailureIgnoresExemptRoutes(t *testing.T) {
	limiter, _ := newLimiter(t, 1000)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.TieredRateLimiter(limiter, authPolicy(3)))
	r.GET("/api/v1/health", func(c *gin.Context) {
		c.String(http.StatusUnauthorized, "")
	})

	for i := 1; i <= 20; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
		req.RemoteAddr = "203.0.113.9:5555"
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("exempt request #%d: got %d, want 401 (exempt routes bypass the throttle)", i, w.Code)
		}
	}
}

func rlEngineMixed(limiter *ratelimit.Limiter, policy middleware.RateLimitPolicy, status *int) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.TieredRateLimiter(limiter, policy))
	echo := func(c *gin.Context) { c.String(*status, "") }

	r.DELETE("/api/v1/app/notifications/device-token", echo)
	r.GET("/api/v1/public/products", echo)
	r.GET("/api/v1/public/carts", echo)
	return r
}

func doMixed(r *gin.Engine, method, path string) int {
	req := httptest.NewRequest(method, path, nil)
	req.RemoteAddr = "203.0.113.9:5555"
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w.Code
}

func exhaustAuthFailures(t *testing.T, r *gin.Engine, status *int) {
	t.Helper()
	*status = http.StatusUnauthorized
	for i := 1; i <= 10; i++ {
		doMixed(r, http.MethodDelete, "/api/v1/app/notifications/device-token")
	}
	if code := doMixed(r, http.MethodDelete, "/api/v1/app/notifications/device-token"); code != http.StatusTooManyRequests {
		t.Fatalf("after 10 auth failures the authenticated route got %d, want 429 (the axis must have tripped)", code)
	}
}

func TestRateLimiter_AuthFailureDoesNotBlockPublicReads(t *testing.T) {
	limiter, _ := newLimiter(t, 1000)
	status := http.StatusUnauthorized
	r := rlEngineMixed(limiter, authPolicy(3), &status)

	exhaustAuthFailures(t, r, &status)

	status = http.StatusOK
	for i := 1; i <= 20; i++ {
		if code := doMixed(r, http.MethodGet, "/api/v1/public/products"); code != http.StatusOK {
			t.Fatalf("public read #%d: got %d, want 200 (anonymous reads must survive an auth-failure block)", i, code)
		}
	}
}

func TestRateLimiter_AuthFailureStillBlocksAuthenticatedRoutesWhilePublicPasses(t *testing.T) {
	limiter, _ := newLimiter(t, 1000)
	status := http.StatusUnauthorized
	r := rlEngineMixed(limiter, authPolicy(3), &status)

	exhaustAuthFailures(t, r, &status)

	for i := 1; i <= 5; i++ {
		status = http.StatusOK
		if code := doMixed(r, http.MethodGet, "/api/v1/public/products"); code != http.StatusOK {
			t.Fatalf("interleaved public read #%d: got %d, want 200", i, code)
		}
		status = http.StatusUnauthorized
		if code := doMixed(r, http.MethodDelete, "/api/v1/app/notifications/device-token"); code != http.StatusTooManyRequests {
			t.Fatalf("interleaved #106 loop request #%d: got %d, want 429 (the loop must stay stopped)", i, code)
		}
	}
}

func TestRateLimiter_AuthFailureDoesNotBlockOptionalJWTPublicRoutes(t *testing.T) {
	limiter, _ := newLimiter(t, 1000)
	status := http.StatusUnauthorized
	r := rlEngineMixed(limiter, authPolicy(3), &status)

	exhaustAuthFailures(t, r, &status)

	status = http.StatusOK
	for i := 1; i <= 20; i++ {
		if code := doMixed(r, http.MethodGet, "/api/v1/public/carts"); code != http.StatusOK {
			t.Fatalf("OptionalJWT public request #%d: got %d, want 200 (guest cart must survive an auth-failure block)", i, code)
		}
	}
}

func TestRateLimiter_AuthFailureCounterIgnoresPublicReads(t *testing.T) {
	limiter, _ := newLimiter(t, 1000)
	status := http.StatusUnauthorized
	r := rlEngineMixed(limiter, authPolicy(3), &status)

	for i := 1; i <= 20; i++ {
		if code := doMixed(r, http.MethodGet, "/api/v1/public/products"); code != http.StatusUnauthorized {
			t.Fatalf("public 401 #%d: got %d, want 401 (public reads are out of scope in both directions)", i, code)
		}
	}
	for i := 1; i <= 3; i++ {
		if code := doMixed(r, http.MethodDelete, "/api/v1/app/notifications/device-token"); code != http.StatusUnauthorized {
			t.Fatalf("authenticated request #%d: got %d, want 401 (20 public 401s must not have spent the budget)", i, code)
		}
	}
	if code := doMixed(r, http.MethodDelete, "/api/v1/app/notifications/device-token"); code != http.StatusTooManyRequests {
		t.Fatalf("authenticated request #4: got %d, want 429 (its own 3 failures should trip it)", code)
	}
}
