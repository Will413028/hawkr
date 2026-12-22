package router

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Will413028/hawkr/gateway/internal/middleware"
	"github.com/gin-gonic/gin"
)

func TestCredentialHandleAttachesNoGuard(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	reached := false
	credentialHandle(r.Group("/api/v1/admin"), http.MethodGet, "/delegated-operations/current",
		func(c *gin.Context) { reached = true; c.JSON(http.StatusOK, gin.H{"code": 0}) })

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/delegated-operations/current", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if !reached || w.Code != http.StatusOK {
		t.Fatalf("credentialHandle 不得攔下請求：reached=%v status=%d", reached, w.Code)
	}
}

func TestStripDelegationReservedHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.StripDelegationReservedHeaders())
	var seen []string
	r.GET("/x", func(c *gin.Context) {
		for _, h := range middleware.DelegationReservedHeaders {
			if c.GetHeader(h) != "" {
				seen = append(seen, h)
			}
		}
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	for _, h := range middleware.DelegationReservedHeaders {
		req.Header.Set(h, "spoofed")
	}
	r.ServeHTTP(httptest.NewRecorder(), req)

	if len(seen) != 0 {
		t.Fatalf("保留 header 未被刪除：%v", seen)
	}
}
