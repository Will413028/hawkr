package infrastructure

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Will413028/hawkr/gateway/internal/bizcarrier"
	"github.com/Will413028/hawkr/gateway/internal/config"
	"github.com/Will413028/hawkr/gateway/internal/handler"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func TestNewEngine_MountsBizCarrier(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := newEngine(&config.Config{}, zap.NewNop(), &handler.Holder{})

	var armed bool
	r.GET("/__bizcarrier_probe", func(c *gin.Context) {
		armed = bizcarrier.Arm(c.Request.Context(), "/probe.Service/Probe", 9331, "probe")
		c.Status(http.StatusOK)
	})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/__bizcarrier_probe", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("probe 沒被執行：HTTP %d（若是 404，表示全域鏈上有東西提前 abort）", w.Code)
	}
	if !armed {
		t.Fatal("bizcarrier.Middleware 不在 newEngine 的全域鏈上：" +
			"preserveData 業務碼會在 gRPC 邊界降級成無 data 的錯誤（見 internal/bizcarrier 的 package doc）")
	}
}
