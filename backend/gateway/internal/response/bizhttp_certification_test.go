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

func TestStatusForBizCode_ProductCertification(t *testing.T) {
	want := map[int32]int{
		bizcode.CertApplicationNotFound:         http.StatusNotFound,
		bizcode.CertApplicationVersionConflict:  http.StatusConflict,
		bizcode.CertApplicationStateInvalid:     http.StatusConflict,
		bizcode.CertReviewReasonRequired:        http.StatusBadRequest,
		bizcode.CertApplicationDuplicatePending: http.StatusConflict,
	}
	for code, status := range want {
		if got := StatusForBizCode(code); got != status {
			t.Errorf("業務碼 %d → HTTP %d，預期 %d", code, got, status)
		}
	}

	if StatusForBizCode(bizcode.CertApplicationNotFound) == StatusForBizCode(bizcode.CertApplicationVersionConflict) {
		t.Error("3025 與 3026 的 HTTP status 相同 —— 登錄表沒有產生任何分流效果")
	}

	if got := StatusForBizCode(3024); got != http.StatusConflict {
		t.Errorf("未登錄的 3024 → HTTP %d，預期 409 塌縮", got)
	}
}

func TestGrpcErrRestoresProductCertificationBizCodes(t *testing.T) {
	cases := []struct {
		name     string
		grpcCode codes.Code
		message  string
		wantHTTP int
		wantCode int32
	}{
		{"InvalidArgument 帶 3025 走登錄表的 404", codes.InvalidArgument, "[3025] 認證申請不存在", http.StatusNotFound, bizcode.CertApplicationNotFound},
		{"InvalidArgument 帶 3028 維持 400", codes.InvalidArgument, "[3028] 請填寫駁回原因", http.StatusBadRequest, bizcode.CertReviewReasonRequired},
		{"PermissionDenied 帶 3026 走登錄表的 409", codes.PermissionDenied, "[3026] 版本已變更", http.StatusConflict, bizcode.CertApplicationVersionConflict},
		{"FailedPrecondition 帶 3025 走登錄表的 404", codes.FailedPrecondition, "[3025] 認證申請不存在", http.StatusNotFound, bizcode.CertApplicationNotFound},
		{"FailedPrecondition 帶 3028 走登錄表的 400", codes.FailedPrecondition, "[3028] 請填寫駁回原因", http.StatusBadRequest, bizcode.CertReviewReasonRequired},
		{"FailedPrecondition 帶 3027 維持 409", codes.FailedPrecondition, "[3027] 狀態不允許", http.StatusConflict, bizcode.CertApplicationStateInvalid},
		{"FailedPrecondition 帶未登錄的 3024 仍塌縮 409", codes.FailedPrecondition, "[3024] 其他認證錯誤", http.StatusConflict, 3024},
		{"NotFound 帶未登錄的 3021 維持 404", codes.NotFound, "[3021] 商品不存在", http.StatusNotFound, 3021},
		{"ResourceExhausted 帶未登錄的 4291 維持 429", codes.ResourceExhausted, "[4291] 本週額度已用完", http.StatusTooManyRequests, 4291},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/x", nil)
			GrpcErr(c, "product", grpcstatus.Error(tc.grpcCode, tc.message))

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
