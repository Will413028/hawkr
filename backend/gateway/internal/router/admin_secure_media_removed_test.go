package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGenericAdminSecureMediaRoutesAreGone(t *testing.T) {
	r := buildFullRouter(t)

	for _, ri := range r.Routes() {
		if ri.Method == http.MethodGet && strings.HasPrefix(ri.Path, adminPrefix+"/media/") {
			t.Errorf("通用 admin 機敏路由復活了：%s %s", ri.Method, ri.Path)
		}
	}

	for _, path := range []string{
		"/api/v1/admin/media/secure_download/1",
		"/api/v1/admin/media/secure_preview/x",
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404（不得被路由到任何 handler）", path, w.Code)
		}
	}
}

func TestAppMediaRoutesAreGone(t *testing.T) {
	r := buildFullRouter(t)
	for _, ri := range r.Routes() {
		if strings.HasPrefix(ri.Path, appPrefix+"/media/") {
			t.Errorf("app 端 media 路由復活了：%s %s", ri.Method, ri.Path)
		}
	}
}

func TestAdminInvoiceTaxDocumentContentRouteMounted(t *testing.T) {
	r := buildFullRouter(t)

	found := false
	for _, ri := range r.Routes() {
		if ri.Method == http.MethodGet &&
			ri.Path == adminPrefix+"/invoices/tax_reviews/:store_id/documents/:document_id/content" {
			found = true
		}
	}
	if !found {
		t.Fatal("GET /api/v1/admin/invoices/tax_reviews/:store_id/documents/:document_id/content 沒有註冊")
	}

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/admin/invoices/tax_reviews/1/documents/1/content", nil))
	if w.Code != http.StatusUnauthorized && w.Code != http.StatusForbidden {
		t.Errorf("未帶身分 = %d, want 401/403（擋在 admin 群組的身分檢查）", w.Code)
	}
}

func TestAdminTaxDocumentPathMatchesHandlerLiteral(t *testing.T) {
	got := adminPrefix + "/invoices" + strings.NewReplacer(":store_id", "123", ":document_id", "1").Replace(AdminInvoiceTaxDocumentContent)
	if want := "/api/v1/admin/invoices/tax_reviews/123/documents/1/content"; got != want {
		t.Errorf("路由組出 %q，handler 的 fileDownloadPath 寫的是 %q", got, want)
	}
}
