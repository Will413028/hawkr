package grpc

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/gateway/internal/bizcarrier"
	accountpb "github.com/Will413028/hawkr/go-pkg/proto/account"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func fakeInvoker(replyCode int32, replyMsg string, retErr error) grpc.UnaryInvoker {
	return func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, opts ...grpc.CallOption) error {
		if retErr != nil {
			return retErr
		}
		if r, ok := reply.(*accountpb.AccountInfoResponse); ok {
			r.Code = replyCode
			r.Message = replyMsg
		}
		return nil
	}
}

func TestEnvelopeGuard_Success_NoWrap(t *testing.T) {
	intercept := EnvelopeGuardInterceptor()
	reply := &accountpb.AccountInfoResponse{}
	err := intercept(context.Background(), "/m", &accountpb.GetAccountInfoRequest{}, reply, nil,
		fakeInvoker(0, "OK", nil))
	if err != nil {
		t.Fatalf("expected nil error for code=0, got %v", err)
	}
}

func TestEnvelopeGuard_InvokerError_Passthrough(t *testing.T) {
	intercept := EnvelopeGuardInterceptor()
	want := errors.New("connection refused")
	got := intercept(context.Background(), "/m", &accountpb.GetAccountInfoRequest{}, &accountpb.AccountInfoResponse{}, nil,
		fakeInvoker(0, "", want))
	if got == nil || got.Error() != want.Error() {
		t.Fatalf("expected invoker error to passthrough, got %v", got)
	}
}

func TestEnvelopeGuard_QuotaExceeded_MapsToResourceExhaustedWithBizCode(t *testing.T) {
	intercept := EnvelopeGuardInterceptor()
	got := intercept(context.Background(), "/m", &accountpb.GetAccountInfoRequest{}, &accountpb.AccountInfoResponse{}, nil,
		fakeInvoker(4291, "本週 AI 修圖額度已用完（10/10），下週一重置", nil))

	st, ok := status.FromError(got)
	if !ok {
		t.Fatalf("expected gRPC status error, got %v", got)
	}
	if st.Code() != codes.ResourceExhausted {
		t.Errorf("code = %v, want ResourceExhausted", st.Code())
	}
	if st.Message() != "[4291] 本週 AI 修圖額度已用完（10/10），下週一重置" {
		t.Errorf("message = %q, want [4291]-prefixed quota message", st.Message())
	}
}

func TestEnvelopeGuard_ProductVisibilityCodes_MapToNotFoundWithBizCode(t *testing.T) {
	intercept := EnvelopeGuardInterceptor()
	for _, code := range []int32{3021, 3022, 3023} {
		t.Run(fmt.Sprintf("code_%d", code), func(t *testing.T) {
			got := intercept(context.Background(), "/m", &accountpb.GetAccountInfoRequest{}, &accountpb.AccountInfoResponse{}, nil,
				fakeInvoker(code, "商品不可公開", nil))
			st, ok := status.FromError(got)
			if !ok {
				t.Fatalf("expected gRPC status error, got %v", got)
			}
			if st.Code() != codes.NotFound {
				t.Fatalf("code = %v, want NotFound", st.Code())
			}
			want := fmt.Sprintf("[%d] 商品不可公開", code)
			if st.Message() != want {
				t.Fatalf("message = %q, want %q", st.Message(), want)
			}
		})
	}
}

func TestEnvelopeGuard_UnknownBusinessCode_AddsPrefix(t *testing.T) {
	intercept := EnvelopeGuardInterceptor()
	got := intercept(context.Background(), "/m", &accountpb.GetAccountInfoRequest{}, &accountpb.AccountInfoResponse{}, nil,
		fakeInvoker(9999, "something broke", nil))

	st, ok := status.FromError(got)
	if !ok {
		t.Fatalf("expected gRPC status error, got %v", got)
	}
	if st.Code() != codes.FailedPrecondition {
		t.Errorf("code = %v, want FailedPrecondition (default for unknown)", st.Code())
	}
	if st.Message() != "[9999] something broke" {
		t.Errorf("message = %q, want %q", st.Message(), "[9999] something broke")
	}
}

func TestEnvelopeGuard_KnownCodeMapping_Unprefixed(t *testing.T) {
	intercept := EnvelopeGuardInterceptor()
	cases := []struct {
		code int32
		want codes.Code
	}{
		{400, codes.InvalidArgument},
		{401, codes.Unauthenticated},
		{403, codes.PermissionDenied},
		{404, codes.NotFound},
		{409, codes.AlreadyExists},
		{412, codes.FailedPrecondition},
		{500, codes.Internal},
		{503, codes.Unavailable},
	}
	for _, tc := range cases {
		err := intercept(context.Background(), "/m", &accountpb.GetAccountInfoRequest{}, &accountpb.AccountInfoResponse{}, nil,
			fakeInvoker(tc.code, "msg", nil))
		st, _ := status.FromError(err)
		if st.Code() != tc.want {
			t.Errorf("code=%d: got %v, want %v", tc.code, st.Code(), tc.want)
		}
		if st.Message() != "msg" {
			t.Errorf("code=%d: message=%q, want unprefixed %q", tc.code, st.Message(), "msg")
		}
	}
}

func TestEnvelopeGuard_Unavailable_MapsToGRPCUnavailable(t *testing.T) {
	intercept := EnvelopeGuardInterceptor()
	invoker := func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, opts ...grpc.CallOption) error {
		r, ok := reply.(*accountpb.AccountInfoResponse)
		if !ok {
			t.Fatalf("reply type = %T, want *accountpb.AccountInfoResponse", reply)
		}
		r.Code = 503
		r.Message = "credential store unavailable"
		return nil
	}

	err := intercept(context.Background(), accountpb.AccountService_GetAccountInfo_FullMethodName,
		&accountpb.GetAccountInfoRequest{}, &accountpb.AccountInfoResponse{}, nil, invoker)

	st, ok := status.FromError(err)
	if !ok {
		t.Fatalf("expected gRPC status error, got %v", err)
	}
	if st.Code() != codes.Unavailable {
		t.Errorf("code = %v, want codes.Unavailable (this is what response.GrpcErr maps to HTTP 503; "+
			"gateway/internal/handler/auth.go's resp.Code == errors.CodeUnavailable check is unreachable "+
			"in production because err != nil short-circuits before that line)", st.Code())
	}
}

func TestEnvelopeGuard_KnownCodeMapping_PrefixedBizCode(t *testing.T) {
	intercept := EnvelopeGuardInterceptor()
	cases := []struct {
		code int32
		want codes.Code
	}{
		{4291, codes.ResourceExhausted},
		{9400, codes.InvalidArgument},
	}
	for _, tc := range cases {
		err := intercept(context.Background(), "/m", &accountpb.GetAccountInfoRequest{}, &accountpb.AccountInfoResponse{}, nil,
			fakeInvoker(tc.code, "msg", nil))
		st, _ := status.FromError(err)
		if st.Code() != tc.want {
			t.Errorf("code=%d: got %v, want %v", tc.code, st.Code(), tc.want)
		}
		want := fmt.Sprintf("[%d] msg", tc.code)
		if st.Message() != want {
			t.Errorf("code=%d: message=%q, want %q", tc.code, st.Message(), want)
		}
	}
}

func carrierCtx(t *testing.T) (context.Context, *gin.Context) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(bizcarrier.Middleware())
	var ctx context.Context
	var gc *gin.Context
	r.GET("/probe", func(c *gin.Context) {
		ctx, gc = c.Request.Context(), c
		c.Status(200)
	})
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/probe", nil))
	if ctx == nil {
		t.Fatal("probe handler 沒被呼叫")
	}
	return ctx, gc
}

func TestEnvelopeGuard_PreserveData_ArmsCarrier(t *testing.T) {
	ctx, gc := carrierCtx(t)
	intercept := EnvelopeGuardInterceptor()
	reply := &accountpb.AccountInfoResponse{}
	err := intercept(ctx, "/m", &accountpb.GetAccountInfoRequest{}, reply, nil,
		fakeInvoker(4001, "商品不可購買", nil))
	if err != nil {
		t.Fatalf("preserveData 碼不該轉成 gRPC error，得到 %v", err)
	}
	code, armed := bizcarrier.Armed(gc)
	if !armed || code != 4001 {
		t.Fatalf("carrier = (%d, %v)，want (4001, true)", code, armed)
	}
}

func TestEnvelopeGuard_PreserveData_NoCarrier_FailsClosed(t *testing.T) {
	intercept := EnvelopeGuardInterceptor()
	reply := &accountpb.AccountInfoResponse{}
	err := intercept(context.Background(), "/m", &accountpb.GetAccountInfoRequest{}, reply, nil,
		fakeInvoker(9331, "憑證驗證失敗", nil))
	if err == nil {
		t.Fatal("沒有 carrier 時 preserveData 碼必須降級成 gRPC error，不得 return nil")
	}
	st, _ := status.FromError(err)
	if st.Code() != codes.FailedPrecondition {
		t.Errorf("gRPC code = %v, want FailedPrecondition", st.Code())
	}
	if !strings.Contains(st.Message(), "[9331]") {
		t.Errorf("降級後業務碼必須仍在 message 裡，得到 %q", st.Message())
	}
}

func TestEnvelopeGuard_OtherMethodSuccessDoesNotDisarm(t *testing.T) {
	ctx, gc := carrierCtx(t)
	intercept := EnvelopeGuardInterceptor()
	if err := intercept(ctx, "/m1", &accountpb.GetAccountInfoRequest{}, &accountpb.AccountInfoResponse{}, nil,
		fakeInvoker(4091, "價格已變動", nil)); err != nil {
		t.Fatalf("arm 階段不該有 error: %v", err)
	}
	if _, armed := bizcarrier.Armed(gc); !armed {
		t.Fatal("前置條件不成立：第一支 RPC 應該已經 arm")
	}
	if err := intercept(ctx, "/m2", &accountpb.GetAccountInfoRequest{}, &accountpb.AccountInfoResponse{}, nil,
		fakeInvoker(0, "success", nil)); err != nil {
		t.Fatalf("code=0 不該有 error: %v", err)
	}
	if code, armed := bizcarrier.Armed(gc); !armed || code != 4091 {
		t.Fatalf("別支 RPC 成功之後 carrier 必須仍掛著 4091，得到 (%d, %v)", code, armed)
	}
}

func TestEnvelopeGuard_SameMethodRetrySuccessDisarms(t *testing.T) {
	ctx, gc := carrierCtx(t)
	intercept := EnvelopeGuardInterceptor()
	if err := intercept(ctx, "/m1", &accountpb.GetAccountInfoRequest{}, &accountpb.AccountInfoResponse{}, nil,
		fakeInvoker(4091, "價格已變動", nil)); err != nil {
		t.Fatalf("arm 階段不該有 error: %v", err)
	}
	if err := intercept(ctx, "/m1", &accountpb.GetAccountInfoRequest{}, &accountpb.AccountInfoResponse{}, nil,
		fakeInvoker(0, "success", nil)); err != nil {
		t.Fatalf("code=0 不該有 error: %v", err)
	}
	if _, armed := bizcarrier.Armed(gc); armed {
		t.Error("同一支 method 重試成功之後 carrier 必須已解除")
	}
}
