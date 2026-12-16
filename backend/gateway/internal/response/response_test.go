package response

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Will413028/hawkr/go-pkg/envelope"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"
)

//nolint:staticcheck
func TestEnvelopeAndPageDataAreEnvelopePkgAliases(t *testing.T) {
	var e Envelope = envelope.Envelope{Code: 0, Message: "success"}
	var _ envelope.Envelope = e
	if e.Message != "success" {
		t.Fatalf("Message = %q, want success", e.Message)
	}

	var p PageData = envelope.PageData{Total: "1", Page: "1", PageSize: "20"}
	var _ envelope.PageData = p
	if p.Total != "1" {
		t.Fatalf("Total = %q, want 1", p.Total)
	}
}

func TestGrpcDomainErr_StaysEquivalentToGrpcErr(t *testing.T) {
	gin.SetMode(gin.TestMode)
	err := grpcstatus.Error(codes.PermissionDenied, "[9262] 這個能力不在授權範圍")

	run := func(fn func(*gin.Context, string, error)) (int, Envelope) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/admin/delegated-operations/x", nil)
		fn(c, "account", err)
		var env Envelope
		if e := json.Unmarshal(w.Body.Bytes(), &env); e != nil {
			t.Fatalf("unmarshal: %v", e)
		}
		return w.Code, env
	}

	wantStatus, wantEnv := run(GrpcErr)
	gotStatus, gotEnv := run(GrpcDomainErr)

	if gotStatus != wantStatus {
		t.Errorf("HTTP status: GrpcDomainErr=%d, GrpcErr=%d —— 別名已與本尊分家", gotStatus, wantStatus)
	}
	if gotEnv.Code != wantEnv.Code {
		t.Errorf("envelope code: GrpcDomainErr=%d, GrpcErr=%d", gotEnv.Code, wantEnv.Code)
	}
	if gotEnv.Message != wantEnv.Message {
		t.Errorf("message: GrpcDomainErr=%q, GrpcErr=%q", gotEnv.Message, wantEnv.Message)
	}
	if wantEnv.Code != 9262 {
		t.Fatalf("前置條件不成立：GrpcErr 沒有還原 9262（拿到 %d），本測試失去鑑別力", wantEnv.Code)
	}
}

func TestGrpcErr_DelegatesToPkgEnvelope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/app/checkout/validate", nil)

	err := grpcstatus.Error(codes.FailedPrecondition, "[4015] 不可購買自己上架的商品")
	GrpcErr(c, "order", err)

	if w.Code != http.StatusConflict {
		t.Fatalf("HTTP status = %d, want 409", w.Code)
	}
	var env Envelope
	if e := json.Unmarshal(w.Body.Bytes(), &env); e != nil {
		t.Fatalf("unmarshal: %v", e)
	}
	if env.Code != 4015 {
		t.Errorf("code = %d, want 4015", env.Code)
	}
	if env.Message != "不可購買自己上架的商品" {
		t.Errorf("message = %q, want prefix stripped", env.Message)
	}
}
