package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Will413028/hawkr/gateway/internal/middleware"
	"github.com/gin-gonic/gin"
)

const wantCacheControl = "private, no-store"

func TestPrivateNoStore_SetsHeaderOnSuccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.PrivateNoStore())
	r.GET("/api/v1/app/whatever", func(c *gin.Context) { c.Status(http.StatusOK) })

	req, _ := http.NewRequest(http.MethodGet, "/api/v1/app/whatever", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if got := w.Header().Get("Cache-Control"); got != wantCacheControl {
		t.Fatalf("Cache-Control = %q, want %q", got, wantCacheControl)
	}
}

func TestPrivateNoStore_SetsHeaderOnAbortedRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.PrivateNoStore())
	r.Use(func(c *gin.Context) {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"code": 401})
	})
	handlerCalled := false
	r.GET("/api/v1/app/whatever", func(c *gin.Context) {
		handlerCalled = true
		c.Status(http.StatusOK)
	})

	req, _ := http.NewRequest(http.MethodGet, "/api/v1/app/whatever", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if handlerCalled {
		t.Fatal("handler should not run after abort")
	}
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
	if got := w.Header().Get("Cache-Control"); got != wantCacheControl {
		t.Fatalf("Cache-Control on 401 = %q, want %q", got, wantCacheControl)
	}
}

func TestPrivateNoStore_HandlerCanOverride(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.PrivateNoStore())
	r.GET("/api/v1/app/whatever", func(c *gin.Context) {
		c.Header("Cache-Control", "no-cache")
		c.Status(http.StatusOK)
	})

	req, _ := http.NewRequest(http.MethodGet, "/api/v1/app/whatever", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if got := w.Header().Get("Cache-Control"); got != "no-cache" {
		t.Fatalf("Cache-Control = %q, want the handler's own value", got)
	}
}
