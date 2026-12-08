package response

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"
)

func TestStatusForBizCode_PayuniMerchantProfile(t *testing.T) {
	want := map[int32]int{
		bizcode.PayuniMerchantProfileVersionConflict:      http.StatusPreconditionFailed,
		bizcode.PayuniMerchantProfileIdempotencyKeyReused: http.StatusConflict,
		bizcode.PayuniMerchantProfileNotActive:            http.StatusConflict,
	}
	for code, status := range want {
		if got := StatusForBizCode(code); got != status {
			t.Errorf("業務碼 %d → HTTP %d，預期 %d", code, got, status)
		}
	}

	if StatusForBizCode(bizcode.PayuniMerchantProfileVersionConflict) == StatusForBizCode(bizcode.PayuniMerchantProfileIdempotencyKeyReused) {
		t.Error("9234 與 9235 的 HTTP status 相同 —— 登錄表沒有產生任何分流效果")
	}
}

func TestGrpcErrRestoresPayuniMerchantProfileBizCodes(t *testing.T) {
	cases := []struct {
		name     string
		message  string
		wantHTTP int
		wantCode int32
	}{
		{"9234 版本衝突走登錄表的 412", "[9234] 資料已被更新，請重新整理後再試", http.StatusPreconditionFailed, bizcode.PayuniMerchantProfileVersionConflict},
		{"9235 Idempotency-Key 重用維持 409", "[9235] 這個操作已經處理過，但內容不同，請重新操作", http.StatusConflict, bizcode.PayuniMerchantProfileIdempotencyKeyReused},
		{"9236 尚未 active 維持 409", "[9236] 商家尚未完成 PayUni 綁定或審核中，暫不可修改聯絡資訊", http.StatusConflict, bizcode.PayuniMerchantProfileNotActive},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPatch, "/x", nil)
			GrpcErr(c, "seller", grpcstatus.Error(codes.FailedPrecondition, tc.message))

			var env struct {
				Code int32 `json:"code"`
			}
			_ = json.Unmarshal(w.Body.Bytes(), &env)
			if w.Code != tc.wantHTTP || env.Code != tc.wantCode {
				t.Fatalf("HTTP %d / code %d，預期 HTTP %d / code %d（body=%s）",
					w.Code, env.Code, tc.wantHTTP, tc.wantCode, w.Body.String())
			}
		})
	}
}
