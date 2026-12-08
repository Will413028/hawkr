package handler

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/gateway/internal/bizcarrier"
	grpcclient "github.com/Will413028/hawkr/gateway/internal/grpc"
	"github.com/Will413028/hawkr/gateway/internal/response"
	pb "github.com/Will413028/hawkr/go-pkg/proto/invoice"
	"github.com/gin-gonic/gin"
	gogrpc "google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

const bypassProbeCode int32 = 9331

func bypassProbeData() *pb.SellerProviderAccountData {
	return &pb.SellerProviderAccountData{
		Provider:      "AMEGO",
		Status:        "CREDENTIAL_INVALID",
		LastRequestId: "req-bypass-001",
	}
}

type bypassServer struct {
	pb.UnimplementedInvoiceServiceServer
}

func (s *bypassServer) HealthCheckProviderAccountForAdmin(_ context.Context, _ *pb.HealthCheckProviderAccountForAdminRequest) (*pb.GetProviderAccountForAdminResponse, error) {
	return &pb.GetProviderAccountForAdminResponse{
		Code: bypassProbeCode, Message: "憑證驗證失敗", Data: bypassProbeData(),
	}, nil
}

func (s *bypassServer) ListProviderAccountsForAdmin(_ context.Context, _ *pb.ListProviderAccountsForAdminRequest) (*pb.ListProviderAccountsForAdminResponse, error) {
	return &pb.ListProviderAccountsForAdminResponse{
		Code: bypassProbeCode, Message: "憑證驗證失敗",
		Data: &pb.ListProviderAccountsForAdminData{Total: "0", Page: "1", PageSize: "20"},
	}, nil
}

func newBypassRouter(t *testing.T, probe func(h *Holder) gin.HandlerFunc) http.Handler {
	t.Helper()
	lis := bufconn.Listen(1024 * 1024)
	srv := gogrpc.NewServer()
	pb.RegisterInvoiceServiceServer(srv, &bypassServer{})
	go srv.Serve(lis) //nolint:errcheck

	conn, err := gogrpc.NewClient("passthrough:///bufnet",
		gogrpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}),
		gogrpc.WithTransportCredentials(insecure.NewCredentials()),
		gogrpc.WithChainUnaryInterceptor(grpcclient.EnvelopeGuardInterceptor()),
	)
	if err != nil {
		t.Fatalf("dial bufconn: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(); srv.Stop() })

	h := &Holder{Invoice: grpcclient.NewInvoiceServiceClientForTest(pb.NewInvoiceServiceClient(conn))}

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(bizcarrier.Middleware())
	r.GET("/probe", probe(h))
	return r
}

func assertNotSwallowed(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("HTTP status = %d, want 200；body=%s", w.Code, w.Body.String())
	}
	var body map[string]any
	if err := json.NewDecoder(strings.NewReader(w.Body.String())).Decode(&body); err != nil {
		t.Fatalf("decode body: %v；raw=%s", err, w.Body.String())
	}
	code, _ := body["code"].(float64)
	if int32(code) != bypassProbeCode {
		t.Fatalf("envelope code = %v, want %d —— 業務失敗被寫成了成功回應；body=%v",
			body["code"], bypassProbeCode, body)
	}
	if body["data"] == nil {
		t.Errorf("data 必須原樣透傳（前端靠 providerRequestId 對帳），得到 nil；body=%v", body)
	}
}

func runProbe(t *testing.T, probe func(h *Holder) gin.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()
	r := newBypassRouter(t, probe)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/probe?flag=", nil))
	return w
}

func probeCall(h *Holder, c *gin.Context) (*pb.GetProviderAccountForAdminResponse, bool) {
	resp, err := h.Invoice.HealthCheckProviderAccountForAdmin(c.Request.Context(),
		&pb.HealthCheckProviderAccountForAdminRequest{ActorAccountId: 1, StoreId: "2685914682"})
	if err != nil {
		response.GrpcErr(c, "invoice", err)
		return nil, false
	}
	return resp, true
}

func fetchProviderHealth(h *Holder, ctx context.Context) (*pb.GetProviderAccountForAdminResponse, error) {
	return h.Invoice.HealthCheckProviderAccountForAdmin(ctx,
		&pb.HealthCheckProviderAccountForAdminRequest{ActorAccountId: 1, StoreId: "2685914682"})
}

func TestBypass02_RPCExtractedToHelper(t *testing.T) {
	assertNotSwallowed(t, runProbe(t, func(h *Holder) gin.HandlerFunc {
		return func(c *gin.Context) {
			resp, err := fetchProviderHealth(h, c.Request.Context())
			if err != nil {
				response.GrpcErr(c, "invoice", err)
				return
			}
			response.OK(c, convInvSellerProviderAccountData(resp.GetData()))
		}
	}))
}

func TestBypass03_GuardBodyNarrowedByInnerCondition(t *testing.T) {
	assertNotSwallowed(t, runProbe(t, func(h *Holder) gin.HandlerFunc {
		return func(c *gin.Context) {
			resp, ok := probeCall(h, c)
			if !ok {
				return
			}
			data := convInvSellerProviderAccountData(resp.GetData())
			if resp.GetCode() != 0 {
				if resp.GetCode() == 9332 {
					response.Biz(c, resp.GetCode(), resp.GetMessage(), data)
					return
				}
			}
			response.OK(c, data)
		}
	}))
}

func TestBypass04_GuardBehindUnrelatedCondition(t *testing.T) {
	assertNotSwallowed(t, runProbe(t, func(h *Holder) gin.HandlerFunc {
		return func(c *gin.Context) {
			resp, ok := probeCall(h, c)
			if !ok {
				return
			}
			data := convInvSellerProviderAccountData(resp.GetData())
			if c.Query("flag") != "" {
				if resp.GetCode() != 0 {
					response.Biz(c, resp.GetCode(), resp.GetMessage(), data)
					return
				}
			}
			response.OK(c, data)
		}
	}))
}

func TestBypass05_ReadsCodeButNeverRejects(t *testing.T) {
	assertNotSwallowed(t, runProbe(t, func(h *Holder) gin.HandlerFunc {
		return func(c *gin.Context) {
			resp, ok := probeCall(h, c)
			if !ok {
				return
			}
			if resp.GetCode() != 0 {
				c.Set("observed_biz_code", resp.GetCode())
			}
			response.OK(c, convInvSellerProviderAccountData(resp.GetData()))
		}
	}))
}

func TestBypass06_RejectWithoutReturn(t *testing.T) {
	assertNotSwallowed(t, runProbe(t, func(h *Holder) gin.HandlerFunc {
		return func(c *gin.Context) {
			resp, ok := probeCall(h, c)
			if !ok {
				return
			}
			data := convInvSellerProviderAccountData(resp.GetData())
			if resp.GetCode() != 0 {
				response.Biz(c, resp.GetCode(), resp.GetMessage(), data)
			}
			response.OK(c, data)
		}
	}))
}

func TestBypass07_SecondUnguardedReturnPath(t *testing.T) {
	assertNotSwallowed(t, runProbe(t, func(h *Holder) gin.HandlerFunc {
		return func(c *gin.Context) {
			resp, ok := probeCall(h, c)
			if !ok {
				return
			}
			data := convInvSellerProviderAccountData(resp.GetData())
			if c.Query("mode") == "strict" {
				if resp.GetCode() != 0 {
					response.Biz(c, resp.GetCode(), resp.GetMessage(), data)
					return
				}
				response.OK(c, data)
				return
			}
			response.OK(c, data)
		}
	}))
}

func TestBypass08_EmitBeforeGuard(t *testing.T) {
	assertNotSwallowed(t, runProbe(t, func(h *Holder) gin.HandlerFunc {
		return func(c *gin.Context) {
			resp, ok := probeCall(h, c)
			if !ok {
				return
			}
			data := convInvSellerProviderAccountData(resp.GetData())
			response.OK(c, data)
			if resp.GetCode() != 0 {
				response.Biz(c, resp.GetCode(), resp.GetMessage(), data)
			}
		}
	}))
}

func TestBypass09_PageEmitter(t *testing.T) {
	w := runProbe(t, func(h *Holder) gin.HandlerFunc {
		return func(c *gin.Context) {
			resp, err := h.Invoice.ListProviderAccountsForAdmin(c.Request.Context(),
				&pb.ListProviderAccountsForAdminRequest{ActorAccountId: 1})
			if err != nil {
				response.GrpcErr(c, "invoice", err)
				return
			}
			d := resp.GetData()
			response.Page(c, []string{}, d.GetTotal(), d.GetPage(), d.GetPageSize())
		}
	})
	assertNotSwallowed(t, w)

	var body map[string]any
	if err := json.NewDecoder(strings.NewReader(w.Body.String())).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("data 應為分頁物件，得到 %#v", body["data"])
	}
	for _, k := range []string{"records", "total", "page", "pageSize"} {
		if _, present := data[k]; !present {
			t.Errorf("改正後的分頁 data 缺欄位 %q（前端讀 data.pageSize，缺了就是 undefined）", k)
		}
	}
}

type nonPreserveServer struct {
	pb.UnimplementedInvoiceServiceServer
}

func (s *nonPreserveServer) HealthCheckProviderAccountForAdmin(_ context.Context, _ *pb.HealthCheckProviderAccountForAdminRequest) (*pb.GetProviderAccountForAdminResponse, error) {
	return &pb.GetProviderAccountForAdminResponse{Code: 9332, Message: "provider 暫時不可用"}, nil
}

func TestBypass_NonPreserveDataCodeStillErrors(t *testing.T) {
	lis := bufconn.Listen(1024 * 1024)
	srv := gogrpc.NewServer()
	pb.RegisterInvoiceServiceServer(srv, &nonPreserveServer{})
	go srv.Serve(lis) //nolint:errcheck
	conn, err := gogrpc.NewClient("passthrough:///bufnet",
		gogrpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		gogrpc.WithTransportCredentials(insecure.NewCredentials()),
		gogrpc.WithChainUnaryInterceptor(grpcclient.EnvelopeGuardInterceptor()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(); srv.Stop() })

	h := &Holder{Invoice: grpcclient.NewInvoiceServiceClientForTest(pb.NewInvoiceServiceClient(conn))}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(bizcarrier.Middleware())
	r.GET("/probe", func(c *gin.Context) {
		resp, ok := probeCall(h, c)
		if !ok {
			return
		}
		response.OK(c, convInvSellerProviderAccountData(resp.GetData()))
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/probe", nil))

	if w.Code != http.StatusConflict {
		t.Fatalf("HTTP status = %d, want 409（9332 走 fallback FailedPrecondition）；body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "9332") {
		t.Errorf("業務碼必須活著抵達前端，body=%s", w.Body.String())
	}
}

func TestBypass11_BizWithZeroCode(t *testing.T) {
	w := runProbe(t, func(h *Holder) gin.HandlerFunc {
		return func(c *gin.Context) {
			resp, ok := probeCall(h, c)
			if !ok {
				return
			}
			response.Biz(c, 0, "success", convProbeData(resp))
		}
	})
	assertNotSwallowed(t, w)
}

func TestBypass11b_BizStatusWithZeroCode(t *testing.T) {
	w := runProbe(t, func(h *Holder) gin.HandlerFunc {
		return func(c *gin.Context) {
			resp, ok := probeCall(h, c)
			if !ok {
				return
			}
			_ = resp
			response.BizStatus(c, 0, "success")
		}
	})
	if w.Code != http.StatusOK {
		t.Fatalf("HTTP status = %d, want 200；body=%s", w.Code, w.Body.String())
	}
	var body map[string]any
	if err := json.NewDecoder(strings.NewReader(w.Body.String())).Decode(&body); err != nil {
		t.Fatalf("decode body: %v；raw=%s", err, w.Body.String())
	}
	if code, _ := body["code"].(float64); int32(code) != bypassProbeCode {
		t.Fatalf("envelope code = %v, want %d；body=%v", body["code"], bypassProbeCode, body)
	}
}

func convProbeData(resp *pb.GetProviderAccountForAdminResponse) gin.H {
	return gin.H{
		"provider":          resp.GetData().GetProvider(),
		"status":            resp.GetData().GetStatus(),
		"providerRequestId": resp.GetData().GetLastRequestId(),
	}
}

func TestBypass12_HandRolledEnvelopeWithDataWriter(t *testing.T) {
	w := runProbe(t, func(h *Holder) gin.HandlerFunc {
		return func(c *gin.Context) {
			resp, ok := probeCall(h, c)
			if !ok {
				return
			}
			code, msg, rewrite := bizcarrier.Emit(c, 0)
			if !rewrite {
				code, msg = 0, "success"
			}
			body, _ := json.Marshal(response.Envelope{Code: code, Message: msg, Data: convProbeData(resp)})
			c.Data(http.StatusOK, "application/json; charset=utf-8", body)
		}
	})
	if w.Code != http.StatusOK {
		t.Fatalf("HTTP status = %d, want 200；body=%s", w.Code, w.Body.String())
	}
	var body map[string]any
	if err := json.NewDecoder(strings.NewReader(w.Body.String())).Decode(&body); err != nil {
		t.Fatalf("decode body: %v；raw=%s", err, w.Body.String())
	}
	if code, _ := body["code"].(float64); int32(code) != bypassProbeCode {
		t.Fatalf("envelope code = %v, want %d —— 自己組 Envelope 的路徑沒有問 carrier，"+
			"非零業務碼被寫成假成功；body=%s", body["code"], bypassProbeCode, w.Body.String())
	}
}
