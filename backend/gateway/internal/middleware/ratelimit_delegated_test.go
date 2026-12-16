package middleware_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Will413028/hawkr/gateway/internal/middleware"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	"github.com/Will413028/hawkr/go-pkg/ratelimit"
	"github.com/gin-gonic/gin"
)

const (
	delegatedProductsRoute = "/api/v1/admin/sellers/:store_id/products"
	delegatedProductsURL   = "/api/v1/admin/sellers/2685914682/products"
	adminPlainRoute        = "/api/v1/admin/sellers/:store_id/plain"
	adminPlainURL          = "/api/v1/admin/sellers/2685914682/plain"
)

func rlEngineDelegated(limiter *ratelimit.Limiter, policy middleware.RateLimitPolicy, status *int) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.TieredRateLimiter(limiter, policy))
	h := func(c *gin.Context) { c.String(*status, "") }
	r.GET(delegatedProductsRoute, h)
	r.POST(adminPlainRoute, h)
	return r
}

func envelopeCode(t *testing.T, body []byte) int32 {
	t.Helper()
	var env struct {
		Code int32 `json:"code"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatalf("回應不是合法 envelope：%v（body=%s）", err, body)
	}
	return env.Code
}

func doRL(r *gin.Engine, method, url string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, url, nil)
	req.RemoteAddr = "203.0.113.77:5555"
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestRateLimiter_DelegatedRouteReturnsDelegationRateLimited(t *testing.T) {
	middleware.RegisterDelegatedRoute(http.MethodGet, delegatedProductsRoute)

	limiter, _ := newLimiter(t, 1000)
	status := http.StatusOK
	policy := middleware.RateLimitPolicy{
		ModeratePerWindow:    1000,
		ModerateSSRPerWindow: 1000, ModerateCIPerWindow: 1000,
		DefaultPerWindow: 2,
		Window:           time.Minute, FallbackCapacity: 1000,
	}
	r := rlEngineDelegated(limiter, policy, &status)

	for i := 1; i <= 2; i++ {
		if w := doRL(r, http.MethodGet, delegatedProductsURL); w.Code != http.StatusOK {
			t.Fatalf("第 %d 次請求 = %d，額度內應為 200", i, w.Code)
		}
	}
	w := doRL(r, http.MethodGet, delegatedProductsURL)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("超額後 HTTP = %d, want 429", w.Code)
	}
	if got := envelopeCode(t, w.Body.Bytes()); got != bizcode.DelegationRateLimited {
		t.Errorf("業務碼 = %d, want %d（DELEGATION_RATE_LIMITED，§6.1.0 行 2317）",
			got, bizcode.DelegationRateLimited)
	}
}

func TestRateLimiter_NonDelegatedAdminRouteKeepsPlain429(t *testing.T) {
	middleware.RegisterDelegatedRoute(http.MethodGet, delegatedProductsRoute)

	limiter, _ := newLimiter(t, 1000)
	status := http.StatusOK
	policy := middleware.RateLimitPolicy{
		ModeratePerWindow:    1000,
		ModerateSSRPerWindow: 1000, ModerateCIPerWindow: 1000,
		DefaultPerWindow: 1,
		Window:           time.Minute, FallbackCapacity: 1000,
	}
	r := rlEngineDelegated(limiter, policy, &status)

	if w := doRL(r, http.MethodPost, adminPlainURL); w.Code != http.StatusOK {
		t.Fatalf("第 1 次請求 = %d，額度內應為 200", w.Code)
	}
	w := doRL(r, http.MethodPost, adminPlainURL)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("超額後 HTTP = %d, want 429", w.Code)
	}
	if got := envelopeCode(t, w.Body.Bytes()); got != 429 {
		t.Errorf("業務碼 = %d, want 429 —— /sellers/:store_id/ 這一段同時住著代行與非代行"+
			"端點，前綴式判斷會把 /plain 一起改掉", got)
	}
}

func TestRateLimiter_DelegatedAuthFailureBranchAlsoReturns9273(t *testing.T) {
	middleware.RegisterDelegatedRoute(http.MethodGet, delegatedProductsRoute)

	limiter, _ := newLimiter(t, 1000)
	status := http.StatusUnauthorized
	policy := middleware.RateLimitPolicy{
		ModeratePerWindow:    1000,
		ModerateSSRPerWindow: 1000, ModerateCIPerWindow: 1000,
		DefaultPerWindow:     1000,
		AuthFailurePerWindow: 2,
		Window:               time.Minute, FallbackCapacity: 1000,
	}
	r := rlEngineDelegated(limiter, policy, &status)

	for i := 1; i <= 2; i++ {
		if w := doRL(r, http.MethodGet, delegatedProductsURL); w.Code != http.StatusUnauthorized {
			t.Fatalf("第 %d 次請求 = %d，門檻內應原樣回 401", i, w.Code)
		}
	}
	w := doRL(r, http.MethodGet, delegatedProductsURL)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("超過 auth-failure 門檻後 HTTP = %d, want 429", w.Code)
	}
	if got := envelopeCode(t, w.Body.Bytes()); got != bizcode.DelegationRateLimited {
		t.Errorf("業務碼 = %d, want %d", got, bizcode.DelegationRateLimited)
	}
}

func TestIsDelegatedRoute_UnmatchedRouteIsNotDelegated(t *testing.T) {
	middleware.RegisterDelegatedRoute(http.MethodGet, delegatedProductsRoute)

	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, delegatedProductsURL, nil)
	if middleware.IsDelegatedRoute(c) {
		t.Error("未經路由匹配的請求（FullPath 為空）被判成代行路由")
	}
}
