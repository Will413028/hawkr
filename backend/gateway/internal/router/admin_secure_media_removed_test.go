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
