package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/gateway/internal/authz"
	"github.com/Will413028/hawkr/gateway/internal/handler"
	"github.com/Will413028/hawkr/gateway/internal/middleware"
	"github.com/gin-gonic/gin"
)

func TestDelegatedRouteInventory(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	SetupRoutes(r, &handler.Holder{})

	mounted := map[string]struct{}{}
	for _, ri := range r.Routes() {
		mounted[ri.Method+" "+ri.Path] = struct{}{}
	}

	if got := len(authz.RegisteredAdmin()); got != 14 {
		t.Errorf("delegatedHandle registry = %d 支，應為 14", got)
	}

	noAuth := registeredAdminNoAuth()
	if len(noAuth) != 18 {
		t.Errorf("credential-only 路由 = %d 支，A31 白名單恰為 18", len(noAuth))
	}
	if len(adminNoAuthWhitelist) != 18 {
		t.Errorf("adminNoAuthWhitelist = %d 條，恰為 18", len(adminNoAuthWhitelist))
	}
	if p := checkAdminNoAuthWhitelist(mounted, noAuth, adminNoAuthWhitelist); len(p) != 0 {
		t.Errorf("白名單雙向比對不通過：%v", p)
	}

	admOnly := delegatedAdmHostRoutes()
	noAuthSet := map[string]struct{}{}
	for _, k := range noAuth {
		noAuthSet[k] = struct{}{}
	}
	for _, k := range admOnly {
		if _, ok := mounted[k]; !ok {
			t.Errorf("ADM host 端點未掛載：%s", k)
		}
		if _, ok := noAuthSet[k]; ok {
			t.Errorf("ADM host 端點被掛到 credential-only 群組：%s", k)
		}
	}

	if total := len(admOnly) + len(noAuth); total != 32 {
		t.Errorf("代行端點合計 %d 支，總表為 32", total)
	}
}

func TestDelegatedSessionSummaryRequiresAdmin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	SetupRoutes(r, &handler.Holder{})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet,
		adminPrefix+"/delegated-operations/2701445580000001/summary", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("沒有管理員身分的摘要查詢 = %d，預期 401", w.Code)
	}
}

func delegatedAdmHostRoutes() []string {
	return []string{
		"GET " + adminPrefix + "/sellers/:store_id/delegated-operation/preflight",
		"POST " + adminPrefix + "/delegated-operations",
		"POST " + adminPrefix + "/delegated-operations/:session_id/revoke",
		"GET " + adminPrefix + "/delegated-operations/:session_id/audit-logs",
		"GET " + adminPrefix + "/delegated-operations/:session_id/summary",
		"GET " + adminPrefix + "/delegated-operations",
		"GET " + adminPrefix + "/delegated-operations/audit-logs",
		"GET " + adminPrefix + "/delegated-operations/capabilities",
		"GET " + adminPrefix + "/delegated-operations/authorizations",
		"POST " + adminPrefix + "/delegated-operations/authorizations",
		"GET " + adminPrefix + "/delegated-operations/authorizations/:store_id",
		"PUT " + adminPrefix + "/delegated-operations/authorizations/:store_id",
		"POST " + adminPrefix + "/delegated-operations/authorizations/:store_id/revoke",
		"GET " + adminPrefix + "/delegated-operations/authorizations/:store_id/history",
	}
}

func TestDelegatedRoutesAreAllRateLimitRegistered(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	SetupRoutes(r, &handler.Holder{})

	mounted := map[string]struct{}{}
	for _, ri := range r.Routes() {
		mounted[ri.Method+" "+ri.Path] = struct{}{}
	}

	want := map[string]struct{}{}
	for _, k := range delegatedAdmHostRoutes() {
		want[k] = struct{}{}
	}
	for _, k := range registeredAdminNoAuth() {
		want[k] = struct{}{}
	}
	if len(want) != 32 {
		t.Fatalf("代行端點合計 %d 支，總表為 32 —— 先修 TestDelegatedRouteInventory", len(want))
	}

	got := map[string]struct{}{}
	for _, k := range middleware.RegisteredDelegatedRoutes() {
		got[k] = struct{}{}
	}
	for k := range want {
		if _, ok := got[k]; !ok {
			t.Errorf("代行端點未登錄進限流判定：%s —— 它被節流時會回裸 429 而不是 9273", k)
		}
	}
	for k := range got {
		if _, ok := want[k]; !ok {
			t.Errorf("非代行端點被登錄成代行：%s —— 它被節流時會回 9273，前端會誤判成代行狀態出事", k)
		}
		if _, ok := mounted[k]; !ok {
			t.Errorf("登錄了一條沒有掛載的路由：%s", k)
		}
	}
}

func TestDelegatedRoutesUseSnakeCaseParams(t *testing.T) {
	for _, rr := range append(authz.RegisteredAdmin(), regsFrom(adminNoAuthWhitelist)...) {
		for _, seg := range strings.Split(rr.Path, "/") {
			if !strings.HasPrefix(seg, ":") {
				continue
			}
			if seg != strings.ToLower(seg) {
				t.Errorf("%s 的 param %s 不是 snake_case", rr.Path, seg)
			}
		}
	}
}

func regsFrom(entries []string) []authz.RegisteredAdminRoute {
	out := make([]authz.RegisteredAdminRoute, 0, len(entries))
	for _, e := range entries {
		if i := strings.IndexByte(e, ' '); i > 0 {
			out = append(out, authz.RegisteredAdminRoute{Method: e[:i], Path: e[i+1:]})
		}
	}
	return out
}

func TestBootCheckD_CapabilityDeclared(t *testing.T) {
	clean := make([]authz.RegisteredAdminRoute, 0, 2)
	clean = append(clean, authz.RegisteredAdminRoute{Method: "GET", Path: adminPrefix + "/sellers/:store_id/products", Cap: authz.AdminCapProductsRead})
	if p := checkAdminCapabilityDeclared(clean); len(p) != 0 {
		t.Fatalf("正常註冊表不該有 finding：%v", p)
	}

	dirty := append([]authz.RegisteredAdminRoute{}, clean...)
	dirty = append(dirty, authz.RegisteredAdminRoute{Method: "POST", Path: adminPrefix + "/sellers/:store_id/posts", Cap: ""})
	p := checkAdminCapabilityDeclared(dirty)
	if len(p) != 1 {
		t.Fatalf("漏宣告 capability 應產生 1 個 finding，實得 %d：%v", len(p), p)
	}
	if !strings.Contains(p[0], "未宣告 capability") || !strings.Contains(p[0], "/posts") {
		t.Errorf("訊息未指出命中原因與路由：%s", p[0])
	}
}

func TestBootCheckE_ForbiddenWords(t *testing.T) {
	clean := make([]authz.RegisteredAdminRoute, 0, 2)
	clean = append(clean, authz.RegisteredAdminRoute{Method: "GET", Path: adminPrefix + "/sellers/:store_id/orders", Cap: authz.AdminCapOrdersRead})
	if p := checkAdminPathForbiddenWords(clean); len(p) != 0 {
		t.Fatalf("正常註冊表不該有 finding：%v", p)
	}

	dirty := append([]authz.RegisteredAdminRoute{}, clean...)
	dirty = append(dirty, authz.RegisteredAdminRoute{
		Method: "POST", Path: adminPrefix + "/sellers/:store_id/shipments", Cap: authz.AdminCapOrdersRead,
	})
	p := checkAdminPathForbiddenWords(dirty)
	if len(p) != 1 {
		t.Fatalf("禁字應產生 1 個 finding，實得 %d：%v", len(p), p)
	}
	if !strings.Contains(p[0], `"shipment"`) {
		t.Errorf("訊息未指出命中的是哪一個禁字：%s", p[0])
	}

	for _, w := range delegatedPathForbiddenWords {
		route := []authz.RegisteredAdminRoute{{Method: "GET", Path: adminPrefix + "/sellers/:store_id/" + w + "s", Cap: authz.AdminCapOrdersRead}}
		if got := checkAdminPathForbiddenWords(route); len(got) == 0 {
			t.Errorf("禁字 %q 未被攔下", w)
		}
	}
}

func TestBootCheckF_NoWildcard(t *testing.T) {
	clean := make([]gin.RouteInfo, 0, 2)
	clean = append(clean, gin.RouteInfo{Method: "GET", Path: adminPrefix + "/sellers/:store_id/products"})
	if p := checkAdminNoWildcard(clean); len(p) != 0 {
		t.Fatalf("正常路由表不該有 finding：%v", p)
	}

	dirty := append([]gin.RouteInfo{}, clean...)
	dirty = append(dirty, gin.RouteInfo{Method: "GET", Path: adminPrefix + "/*path"})
	p := checkAdminNoWildcard(dirty)
	if len(p) != 1 {
		t.Fatalf("wildcard 應產生 1 個 finding，實得 %d：%v", len(p), p)
	}
	if !strings.Contains(p[0], "wildcard") || !strings.Contains(p[0], "攻擊面") {
		t.Errorf("訊息未指出命中原因：%s", p[0])
	}
}

func TestBootCheckG_NoAuthWhitelist(t *testing.T) {
	whitelist := []string{"GET " + adminPrefix + "/delegated-operations/current"}
	mounted := map[string]struct{}{whitelist[0]: {}}

	if p := checkAdminNoAuthWhitelist(mounted, whitelist, whitelist); len(p) != 0 {
		t.Fatalf("一致時不該有 finding：%v", p)
	}

	rogue := "POST " + adminPrefix + "/sellers/:store_id/suspend"
	mountedRogue := map[string]struct{}{whitelist[0]: {}, rogue: {}}
	p := checkAdminNoAuthWhitelist(mountedRogue, append([]string{rogue}, whitelist...), whitelist)
	if len(p) != 1 || !strings.Contains(p[0], "未列入 A31 白名單") || !strings.Contains(p[0], "/suspend") {
		t.Fatalf("多出的 credential-only 路由未被指名：%v", p)
	}

	p = checkAdminNoAuthWhitelist(map[string]struct{}{}, nil, whitelist)
	if len(p) != 1 || !strings.Contains(p[0], "未被掛載") {
		t.Fatalf("白名單殘留項未被指名：%v", p)
	}
}

func TestAssertRouteCoveragePanicsOnRogueCredentialOnlyRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	SetupRoutes(r, &handler.Holder{})

	rogue := "POST " + adminPrefix + "/sellers/:store_id/payouts"
	adminNoAuthMu.Lock()
	adminNoAuthRegistry[rogue] = struct{}{}
	adminNoAuthMu.Unlock()
	defer func() {
		adminNoAuthMu.Lock()
		delete(adminNoAuthRegistry, rogue)
		adminNoAuthMu.Unlock()

		p := recover()
		if p == nil {
			t.Fatal("略過 requireAdmin 且不在白名單的路由必須讓 boot 斷言 panic")
		}
		if !strings.Contains(toStr(p), "未列入 A31 白名單") {
			t.Fatalf("panic 訊息未指出命中原因：%v", p)
		}
	}()
	assertRouteCoverage(r)
}
