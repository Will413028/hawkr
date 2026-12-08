package router

import (
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/Will413028/hawkr/gateway/internal/handler"
)

func adminProductCertificationRoutes() []string {
	return []string{
		"GET " + adminPrefix + "/product_certification_applications",
		"GET " + adminPrefix + "/product_certification_applications/:id",
		"GET " + adminPrefix + "/product_certification_applications/:id/audit_logs",
		"POST " + adminPrefix + "/product_certification_applications/:id/approve",
		"POST " + adminPrefix + "/product_certification_applications/:id/reject",
		"POST " + adminPrefix + "/product_certification_applications/:id/revoke",
		"POST " + adminPrefix + "/product_certification_applications/:id/reverify",
	}
}

func TestAdminProductCertificationRoutesMountedUnderRequireAdmin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	SetupRoutes(r, &handler.Holder{})

	mounted := map[string]struct{}{}
	for _, ri := range r.Routes() {
		mounted[ri.Method+" "+ri.Path] = struct{}{}
	}
	noAuth := map[string]struct{}{}
	for _, k := range registeredAdminNoAuth() {
		noAuth[k] = struct{}{}
	}

	for _, k := range adminProductCertificationRoutes() {
		if _, ok := mounted[k]; !ok {
			t.Errorf("認證審核端點未掛載：%s", k)
		}
		if _, ok := noAuth[k]; ok {
			t.Errorf("認證審核端點被掛到 credential-only 群組：%s —— 代行憑證持有者將可核准／撤銷全平台的法規標章", k)
		}
	}
}

func TestReverifyRouteIsPostOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	SetupRoutes(r, &handler.Holder{})

	path := adminPrefix + "/product_certification_applications/:id/reverify"
	methods := map[string]bool{}
	for _, ri := range r.Routes() {
		if ri.Path == path {
			methods[ri.Method] = true
		}
	}
	if !methods["POST"] {
		t.Fatalf("%s 沒有 POST 掛載（實際 methods=%v）", path, methods)
	}
	for m := range methods {
		if m != "POST" {
			t.Errorf("%s 不得掛 %s —— 這個動作有副作用，非 POST 會被重放", path, m)
		}
	}
}

func TestLegacyKYCAdminRoutesStayDeleted(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	SetupRoutes(r, &handler.Holder{})

	for _, ri := range r.Routes() {
		if strings.HasPrefix(ri.Path, adminPrefix+"/certifications") {
			t.Errorf("KYC 的 /admin/certifications* 已搬進單體，gateway 不得再註冊：%s %s", ri.Method, ri.Path)
		}
		if ri.Method == "GET" && ri.Path == adminPrefix+"/sellers/:store_id" {
			t.Errorf("GET /admin/sellers/:store_id（KYC 與 PayUni 的詳情）已搬進單體，gateway 不得再註冊：%s %s", ri.Method, ri.Path)
		}
	}

	for _, k := range adminProductCertificationRoutes() {
		if strings.Contains(k, adminPrefix+"/certifications") {
			t.Errorf("商品認證端點佔用了 /admin/certifications 的前綴：%s", k)
		}
	}
}
