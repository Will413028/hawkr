package router

import (
	"strings"
	"testing"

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

	noAuth := registeredAdminNoAuth()
	if len(noAuth) != 4 {
		t.Errorf("credential-only 路由 = %d 支，A31 白名單 4", len(noAuth))
	}
	if len(adminNoAuthWhitelist) != 4 {
		t.Errorf("adminNoAuthWhitelist = %d 條，4", len(adminNoAuthWhitelist))
	}
	if p := checkAdminNoAuthWhitelist(mounted, noAuth, adminNoAuthWhitelist); len(p) != 0 {
		t.Errorf("白名單雙向比對不通過：%v", p)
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
	for _, k := range registeredAdminNoAuth() {
		want[k] = struct{}{}
	}
	if len(want) != 4 {
		t.Fatalf("代行端點合計 %d 支，總表為 4 —— 先修 TestDelegatedRouteInventory", len(want))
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
