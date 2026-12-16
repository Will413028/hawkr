package router

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Will413028/hawkr/gateway/internal/handler"
	"github.com/gin-gonic/gin"
)

func TestInfraRoutes_MetricsNotPublic(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &handler.Holder{}
	r := gin.New()
	registerInfraRoutes(r, h)

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("GET /metrics on public engine: want 404, got %d", w.Code)
	}
}
