package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Will413028/hawkr/gateway/internal/middleware"
	"github.com/gin-gonic/gin"
)

const (
	testOriginSecret   = "origin-secret-for-tests-0123456789"
	testOriginCISecret = "ci-secret-for-tests-9876543210"
	moderatePath       = "/api/v1/public/products"
)

func subjectPolicy() middleware.RateLimitPolicy {
	return middleware.RateLimitPolicy{
		DefaultPerWindow:     100,
		ModeratePerWindow:    2,
		ModerateSSRPerWindow: 5,
		ModerateCIPerWindow:  8,
		AuthFailurePerWindow: 100,
		Window:               time.Minute,
		FallbackCapacity:     1000,
	}
}

func getWithHeaders(t *testing.T, r *gin.Engine, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, moderatePath, nil)
	req.RemoteAddr = "203.0.113.7:5555"
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func signed(kind middleware.SubjectKind, visitorIP string) map[string]string {
	secret := []byte(testOriginSecret)
	if kind == middleware.SubjectCI {
		secret = []byte(testOriginCISecret)
	}
	return map[string]string{
		"X-HK-Origin-Auth": middleware.SignOriginAuth(secret, kind, visitorIP,
			http.MethodGet, moderatePath, time.Now()),
	}
}

func countUntilBlocked(t *testing.T, r *gin.Engine, headers map[string]string, max int) int {
	t.Helper()
	for i := 1; i <= max; i++ {
		if getWithHeaders(t, r, headers).Code == http.StatusTooManyRequests {
			return i - 1
		}
	}
	return max
}

func subjectEngine(t *testing.T) *gin.Engine {
	t.Helper()
	limiter, _ := newLimiter(t, 1000)
	middleware.SetOriginAuthSecrets(testOriginSecret, "", testOriginCISecret, nil)
	t.Cleanup(func() { middleware.SetOriginAuthSecrets("", "", "", nil) })
	return rlEngine(limiter, subjectPolicy())
}

func TestRateLimitSubject_KindsGetSeparateQuotas(t *testing.T) {
	r := subjectEngine(t)

	if got := countUntilBlocked(t, r, nil, 10); got != 2 {
		t.Fatalf("unsigned (visitor) allowed %d before 429, want 2 (ModeratePerWindow)", got)
	}
	if got := countUntilBlocked(t, r, signed(middleware.SubjectSSR, ""), 12); got != 5 {
		t.Fatalf("p=ssr allowed %d before 429, want 5 (ModerateSSRPerWindow) — SSR must be its own key", got)
	}
	if got := countUntilBlocked(t, r, signed(middleware.SubjectCI, ""), 12); got != 8 {
		t.Fatalf("p=ci allowed %d before 429, want 8 (ModerateCIPerWindow) — CI must be its own key", got)
	}
}

func TestRateLimitSubject_SignedVisitorIsPerVisitor(t *testing.T) {
	r := subjectEngine(t)

	if got := countUntilBlocked(t, r, signed(middleware.SubjectVisitor, "198.51.100.5"), 10); got != 2 {
		t.Fatalf("visitor A allowed %d before 429, want 2", got)
	}
	if got := countUntilBlocked(t, r, signed(middleware.SubjectVisitor, "198.51.100.6"), 10); got != 2 {
		t.Fatalf("visitor B allowed %d before 429, want 2 — B must not inherit A's spent quota", got)
	}
}

func TestRateLimitSubject_ForgedHeaderCannotReachSSRAxis(t *testing.T) {
	limiter, _ := newLimiter(t, 1000)
	middleware.SetOriginAuthSecrets(testOriginSecret, "", testOriginCISecret, nil)
	t.Cleanup(func() { middleware.SetOriginAuthSecrets("", "", "", nil) })

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.TrustedPlatform = gin.PlatformCloudflare
	r.Use(middleware.TieredRateLimiter(limiter, subjectPolicy()))
	r.GET(moderatePath, func(c *gin.Context) { c.String(http.StatusOK, "ok") })

	forged := map[string]string{"CF-Connecting-IP": "s:ssr"}
	if got := countUntilBlocked(t, r, forged, 10); got != 2 {
		t.Fatalf("forged CF-Connecting-IP=s:ssr allowed %d before 429, want 2 (visitor quota) — it must not get the SSR quota", got)
	}
	if got := countUntilBlocked(t, r, signed(middleware.SubjectSSR, ""), 12); got != 5 {
		t.Fatalf("real SSR traffic allowed %d before 429 after 10 forged CF-Connecting-IP=s:ssr requests, want 5 — the forged requests polluted the SSR counter", got)
	}
}

func TestRateLimitSubject_InvalidSignatureFailsOpenToVisitor(t *testing.T) {
	r := subjectEngine(t)

	cases := map[string]map[string]string{
		"wrong key": {"X-HK-Origin-Auth": middleware.SignOriginAuth([]byte("not-the-secret"),
			middleware.SubjectSSR, "", http.MethodGet, moderatePath, time.Now())},
		"expired": {"X-HK-Origin-Auth": middleware.SignOriginAuth([]byte(testOriginSecret),
			middleware.SubjectSSR, "", http.MethodGet, moderatePath, time.Now().Add(-5*time.Minute))},
		"signed for another path": {"X-HK-Origin-Auth": middleware.SignOriginAuth([]byte(testOriginSecret),
			middleware.SubjectSSR, "", http.MethodGet, "/api/v1/public/posts", time.Now())},
		"CI key claiming ssr": {"X-HK-Origin-Auth": middleware.SignOriginAuth([]byte(testOriginCISecret),
			middleware.SubjectSSR, "", http.MethodGet, moderatePath, time.Now())},
		"garbage": {"X-HK-Origin-Auth": "not-a-signature"},
	}
	for name, headers := range cases {
		t.Run(name, func(t *testing.T) {
			r := r
			for i := 0; i < 3; i++ {
				if code := getWithHeaders(t, r, headers).Code; code != http.StatusOK && code != http.StatusTooManyRequests {
					t.Fatalf("%s: got %d, want 200 or 429 (verification failure must fail open, never reject)", name, code)
				}
			}
			if got := countUntilBlocked(t, r, headers, 3); got != 0 {
				t.Fatalf("%s: still allowed %d requests after the visitor quota was spent — it reached a signed axis it did not prove", name, got)
			}
		})
	}
}

func TestRateLimitSubject_EmptySecretDisablesOnlyThatKey(t *testing.T) {
	limiter, _ := newLimiter(t, 1000)
	middleware.SetOriginAuthSecrets("", "", testOriginCISecret, nil)
	t.Cleanup(func() { middleware.SetOriginAuthSecrets("", "", "", nil) })
	r := rlEngine(limiter, subjectPolicy())

	forgedWithEmptyKey := map[string]string{
		"X-HK-Origin-Auth": middleware.SignOriginAuth(nil, middleware.SubjectSSR, "",
			http.MethodGet, moderatePath, time.Now()),
	}
	if got := countUntilBlocked(t, r, forgedWithEmptyKey, 10); got != 2 {
		t.Fatalf("signature under the EMPTY key allowed %d before 429, want 2 — an unset secret must disable verification, never become the key", got)
	}
	if got := countUntilBlocked(t, r, signed(middleware.SubjectSSR, ""), 10); got != 0 {
		t.Fatalf("p=ssr with main secret unset allowed %d more requests, want 0 (shares the already-spent visitor bucket)", got)
	}
	if got := countUntilBlocked(t, r, signed(middleware.SubjectCI, ""), 12); got != 8 {
		t.Fatalf("p=ci allowed %d before 429, want 8 — the CI key must not be disabled by the main key being unset", got)
	}
}

func TestRateLimitSubject_AuthFailureAxisExcludesSSRAndCI(t *testing.T) {
	limiter, _ := newLimiter(t, 1000)
	middleware.SetOriginAuthSecrets(testOriginSecret, "", testOriginCISecret, nil)
	t.Cleanup(func() { middleware.SetOriginAuthSecrets("", "", "", nil) })

	policy := subjectPolicy()
	policy.AuthFailurePerWindow = 2
	policy.DefaultPerWindow = 1000

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.TieredRateLimiter(limiter, policy))
	r.GET("/api/v1/app/orders", func(c *gin.Context) { c.String(http.StatusUnauthorized, "nope") })

	fire := func(headers map[string]string) int {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/app/orders", nil)
		req.RemoteAddr = "203.0.113.7:5555"
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code
	}
	ssr := map[string]string{
		"X-HK-Origin-Auth": middleware.SignOriginAuth([]byte(testOriginSecret),
			middleware.SubjectSSR, "", http.MethodGet, "/api/v1/app/orders", time.Now()),
	}

	for i := 1; i <= 6; i++ {
		if code := fire(ssr); code != http.StatusUnauthorized {
			t.Fatalf("ssr 401 #%d: got %d, want 401 (SSR must stay off the auth-failure axis)", i, code)
		}
	}
	for i := 1; i <= 3; i++ {
		_ = fire(nil)
	}
	if code := fire(nil); code != http.StatusTooManyRequests {
		t.Fatalf("visitor after repeated 401s: got %d, want 429 (visitors must stay ON the auth-failure axis)", code)
	}
}

func TestRateLimit429CarriesRetryHeaders(t *testing.T) {
	limiter, _ := newLimiter(t, 1000)
	policy := subjectPolicy()

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.TieredRateLimiter(limiter, policy))
	r.GET(moderatePath, func(c *gin.Context) { c.String(http.StatusOK, "ok") })

	var w *httptest.ResponseRecorder
	for i := 0; i < 3; i++ {
		w = getWithHeaders(t, r, nil)
	}
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("got %d, want 429", w.Code)
	}
	if got := w.Header().Get("Retry-After"); got != "60" {
		t.Fatalf("Retry-After = %q, want \"60\" (seconds, not an HTTP-date)", got)
	}
	if got := w.Header().Get("X-RateLimit-Limit"); got != "2" {
		t.Fatalf("X-RateLimit-Limit = %q, want \"2\" (the axis actually applied)", got)
	}
	if got := w.Header().Get("X-RateLimit-Remaining"); got != "0" {
		t.Fatalf("X-RateLimit-Remaining = %q, want \"0\"", got)
	}
	if w.Header().Get("X-RateLimit-Reset") == "" {
		t.Fatal("X-RateLimit-Reset missing")
	}
}
