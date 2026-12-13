package handler

import (
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"testing"

	orderpb "github.com/Will413028/hawkr/go-pkg/proto/order"
	sellerpb "github.com/Will413028/hawkr/go-pkg/proto/seller"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
	grpccodes "google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func fakeJWTAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		idStr := c.GetHeader("X-Account-Id")
		if idStr == "" {
			c.AbortWithStatusJSON(401, gin.H{"code": 401, "msg": "missing token"})
			return
		}
		var accountID int64
		for _, ch := range idStr {
			accountID = accountID*10 + int64(ch-'0')
		}
		c.Set("accountId", accountID)
		if typeStr := c.GetHeader("X-Account-Type"); typeStr != "" {
			var accountType int
			for _, ch := range typeStr {
				accountType = accountType*10 + int(ch-'0')
			}
			c.Set("accountType", accountType)
		}
		if roleStr := c.GetHeader("X-Login-Role"); roleStr != "" {
			var loginRole int
			for _, ch := range roleStr {
				loginRole = loginRole*10 + int(ch-'0')
			}
			c.Set("loginRole", loginRole)
		}
		c.Next()
	}
}

func fakeAdminAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		idStr := c.GetHeader("X-Account-Id")
		if idStr == "" {
			c.AbortWithStatusJSON(401, gin.H{"code": 401, "msg": "missing token"})
			return
		}
		var accountID int64
		for _, ch := range idStr {
			accountID = accountID*10 + int64(ch-'0')
		}
		c.Set("accountId", accountID)
		c.Set("accountType", 4)
		c.Next()
	}
}

func parseJSON(t *testing.T, body io.Reader) map[string]interface{} {
	t.Helper()
	var m map[string]interface{}
	if err := json.NewDecoder(body).Decode(&m); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	return m
}

func assertCode(t *testing.T, body map[string]interface{}, expected int) {
	t.Helper()
	got, ok := body["code"].(float64)
	if !ok {
		t.Fatalf("response missing 'code' field or not a number: %v", body)
	}
	if int(got) != expected {
		t.Errorf("code = %d, want %d; body = %v", int(got), expected, body)
	}
}

func assertHTTPStatus(t *testing.T, w *httptest.ResponseRecorder, expected int) {
	t.Helper()
	if w.Code != expected {
		t.Errorf("HTTP status = %d, want %d; body = %s", w.Code, expected, w.Body.String())
	}
}

type mockSellerServiceClient struct {
	MatchCertificateHolderFn   func(context.Context, *sellerpb.MatchCertificateHolderRequest, ...grpc.CallOption) (*sellerpb.MatchCertificateHolderResponse, error)
	SearchSellerProspectsFn    func(context.Context, *sellerpb.SearchSellerProspectsRequest, ...grpc.CallOption) (*sellerpb.SearchSellerProspectsResponse, error)
	GetSellerFn                func(ctx context.Context, in *sellerpb.GetSellerRequest, opts ...grpc.CallOption) (*sellerpb.SellerResponse, error)
	GetSellerStatsFn           func(ctx context.Context, in *sellerpb.GetSellerStatsRequest, opts ...grpc.CallOption) (*sellerpb.SellerStatsResponse, error)
	BatchGetSellerMetaFn       func(ctx context.Context, in *sellerpb.BatchGetSellerMetaRequest, opts ...grpc.CallOption) (*sellerpb.BatchGetSellerMetaResponse, error)
	GetSellerBatchFn           func(ctx context.Context, in *sellerpb.GetSellerBatchRequest, opts ...grpc.CallOption) (*sellerpb.SellerBatchResponse, error)
	GetCurrentStoreIDFn        func(ctx context.Context, in *sellerpb.GetCurrentStoreIDRequest, opts ...grpc.CallOption) (*sellerpb.GetCurrentStoreIDResponse, error)
	ListPublicStoreIDsByCityFn func(ctx context.Context, in *sellerpb.ListPublicStoreIDsByCityRequest, opts ...grpc.CallOption) (*sellerpb.ListPublicStoreIDsByCityResponse, error)
	ListPublicStoresByCityFn   func(ctx context.Context, in *sellerpb.ListPublicStoresByCityRequest, opts ...grpc.CallOption) (*sellerpb.ListPublicStoresByCityResponse, error)
}

func (m *mockSellerServiceClient) GetSeller(ctx context.Context, in *sellerpb.GetSellerRequest, opts ...grpc.CallOption) (*sellerpb.SellerResponse, error) {
	if m.GetSellerFn != nil {
		return m.GetSellerFn(ctx, in, opts...)
	}
	return nil, grpcstatus.Error(grpccodes.NotFound, "seller not found")
}
func (m *mockSellerServiceClient) GetSellerBatch(ctx context.Context, in *sellerpb.GetSellerBatchRequest, opts ...grpc.CallOption) (*sellerpb.SellerBatchResponse, error) {
	if m.GetSellerBatchFn != nil {
		return m.GetSellerBatchFn(ctx, in, opts...)
	}
	return nil, nil
}
func (m *mockSellerServiceClient) ListPublicStoreIDsByCity(ctx context.Context, in *sellerpb.ListPublicStoreIDsByCityRequest, opts ...grpc.CallOption) (*sellerpb.ListPublicStoreIDsByCityResponse, error) {
	if m.ListPublicStoreIDsByCityFn != nil {
		return m.ListPublicStoreIDsByCityFn(ctx, in, opts...)
	}
	return &sellerpb.ListPublicStoreIDsByCityResponse{}, nil
}

func (m *mockSellerServiceClient) ListPublicStoresByCity(ctx context.Context, in *sellerpb.ListPublicStoresByCityRequest, opts ...grpc.CallOption) (*sellerpb.ListPublicStoresByCityResponse, error) {
	if m.ListPublicStoresByCityFn != nil {
		return m.ListPublicStoresByCityFn(ctx, in, opts...)
	}
	return &sellerpb.ListPublicStoresByCityResponse{}, nil
}
func (m *mockSellerServiceClient) GetSellerStats(ctx context.Context, in *sellerpb.GetSellerStatsRequest, opts ...grpc.CallOption) (*sellerpb.SellerStatsResponse, error) {
	if m.GetSellerStatsFn != nil {
		return m.GetSellerStatsFn(ctx, in, opts...)
	}
	return nil, nil
}

func (m *mockSellerServiceClient) ResolvePrincipals(ctx context.Context, in *sellerpb.ResolvePrincipalsRequest, opts ...grpc.CallOption) (*sellerpb.ResolvePrincipalsResponse, error) {
	return nil, nil
}
func (m *mockSellerServiceClient) ListStoreIDsByAccount(ctx context.Context, in *sellerpb.ListStoreIDsByAccountRequest, opts ...grpc.CallOption) (*sellerpb.ListStoreIDsByAccountResponse, error) {
	return nil, nil
}
func (m *mockSellerServiceClient) BatchGetSellerMeta(ctx context.Context, in *sellerpb.BatchGetSellerMetaRequest, opts ...grpc.CallOption) (*sellerpb.BatchGetSellerMetaResponse, error) {
	if m.BatchGetSellerMetaFn != nil {
		return m.BatchGetSellerMetaFn(ctx, in, opts...)
	}
	sellers := make(map[int64]*sellerpb.SellerMeta, len(in.StoreIds))
	for _, id := range in.StoreIds {
		sellers[id] = &sellerpb.SellerMeta{CanAcceptOrders: true, HasPublicCard: true}
	}
	return &sellerpb.BatchGetSellerMetaResponse{Sellers: sellers}, nil
}

func (m *mockSellerServiceClient) ResolveSellerAccountID(ctx context.Context, in *sellerpb.ResolveSellerAccountIDRequest, opts ...grpc.CallOption) (*sellerpb.ResolveSellerAccountIDResponse, error) {
	return nil, grpcstatus.Error(grpccodes.Unimplemented, "ResolveSellerAccountID not wired in test")
}
func (m *mockSellerServiceClient) GetCurrentStoreID(ctx context.Context, in *sellerpb.GetCurrentStoreIDRequest, opts ...grpc.CallOption) (*sellerpb.GetCurrentStoreIDResponse, error) {
	if m.GetCurrentStoreIDFn != nil {
		return m.GetCurrentStoreIDFn(ctx, in, opts...)
	}
	return nil, grpcstatus.Error(grpccodes.Unimplemented, "GetCurrentStoreIDFn not wired in test")
}

func (m *mockSellerServiceClient) MatchCertificateHolder(ctx context.Context, in *sellerpb.MatchCertificateHolderRequest, opts ...grpc.CallOption) (*sellerpb.MatchCertificateHolderResponse, error) {
	if m.MatchCertificateHolderFn != nil {
		return m.MatchCertificateHolderFn(ctx, in, opts...)
	}
	return nil, grpcstatus.Error(grpccodes.Unimplemented, "MatchCertificateHolderFn not wired in test")
}

func (m *mockSellerServiceClient) SearchSellerProspects(ctx context.Context, in *sellerpb.SearchSellerProspectsRequest, opts ...grpc.CallOption) (*sellerpb.SearchSellerProspectsResponse, error) {
	if m.SearchSellerProspectsFn != nil {
		return m.SearchSellerProspectsFn(ctx, in, opts...)
	}
	return nil, grpcstatus.Error(grpccodes.Unimplemented, "SearchSellerProspectsFn not wired in test")
}

type mockOrderServiceClient struct {
	orderpb.OrderServiceClient
	GetBuyerOrdersForSellerFn    func(ctx context.Context, in *orderpb.GetBuyerOrdersForSellerRequest, opts ...grpc.CallOption) (*orderpb.GetBuyerOrdersForSellerResponse, error)
	GetMyOrdersFn                func(ctx context.Context, in *orderpb.GetMyOrdersRequest, opts ...grpc.CallOption) (*orderpb.GetMyOrdersResponse, error)
	GetMyOrderStatusCountsFn     func(ctx context.Context, in *orderpb.GetMyOrderStatusCountsRequest, opts ...grpc.CallOption) (*orderpb.GetMyOrderStatusCountsResponse, error)
	GetOrderFn                   func(ctx context.Context, in *orderpb.GetOrderRequest, opts ...grpc.CallOption) (*orderpb.GetOrderResponse, error)
	GetSellerOrdersFn            func(ctx context.Context, in *orderpb.GetSellerOrdersRequest, opts ...grpc.CallOption) (*orderpb.GetSellerOrdersResponse, error)
	GetSellerOrderDetailFn       func(ctx context.Context, in *orderpb.GetSellerOrderDetailRequest, opts ...grpc.CallOption) (*orderpb.GetSellerOrderDetailResponse, error)
	CancelOrderFn                func(ctx context.Context, in *orderpb.CancelOrderRequest, opts ...grpc.CallOption) (*orderpb.CancelOrderResponse, error)
	ConfirmReceiptFn             func(ctx context.Context, in *orderpb.ConfirmReceiptRequest, opts ...grpc.CallOption) (*orderpb.ConfirmReceiptResponse, error)
	CheckoutValidateFn           func(ctx context.Context, in *orderpb.CheckoutValidateRequest, opts ...grpc.CallOption) (*orderpb.CheckoutValidateResponse, error)
	CheckoutPreviewFn            func(ctx context.Context, in *orderpb.CheckoutPreviewRequest, opts ...grpc.CallOption) (*orderpb.CheckoutPreviewResponse, error)
	CheckoutConfirmFn            func(ctx context.Context, in *orderpb.CheckoutConfirmRequest, opts ...grpc.CallOption) (*orderpb.CheckoutConfirmResponse, error)
	CreateOrderFn                func(ctx context.Context, in *orderpb.CreateOrderRequest, opts ...grpc.CallOption) (*orderpb.CreateOrderResponse, error)
	SearchOrdersFn               func(ctx context.Context, in *orderpb.SearchOrdersRequest, opts ...grpc.CallOption) (*orderpb.SearchOrdersResponse, error)
	ListAbnormalOrdersForAdminFn func(ctx context.Context, in *orderpb.ListAbnormalOrdersForAdminRequest, opts ...grpc.CallOption) (*orderpb.ListAbnormalOrdersForAdminResponse, error)
}

func (m *mockOrderServiceClient) GetBuyerOrdersForSeller(ctx context.Context, in *orderpb.GetBuyerOrdersForSellerRequest, opts ...grpc.CallOption) (*orderpb.GetBuyerOrdersForSellerResponse, error) {
	if m.GetBuyerOrdersForSellerFn != nil {
		return m.GetBuyerOrdersForSellerFn(ctx, in, opts...)
	}
	return &orderpb.GetBuyerOrdersForSellerResponse{}, nil
}

func (m *mockOrderServiceClient) GetSellerOrders(ctx context.Context, in *orderpb.GetSellerOrdersRequest, opts ...grpc.CallOption) (*orderpb.GetSellerOrdersResponse, error) {
	if m.GetSellerOrdersFn != nil {
		return m.GetSellerOrdersFn(ctx, in, opts...)
	}
	return &orderpb.GetSellerOrdersResponse{Code: 0, Meta: &orderpb.PageMeta{}}, nil
}

func (m *mockOrderServiceClient) GetSellerOrderDetail(ctx context.Context, in *orderpb.GetSellerOrderDetailRequest, opts ...grpc.CallOption) (*orderpb.GetSellerOrderDetailResponse, error) {
	if m.GetSellerOrderDetailFn != nil {
		return m.GetSellerOrderDetailFn(ctx, in, opts...)
	}
	return &orderpb.GetSellerOrderDetailResponse{}, nil
}

func (m *mockOrderServiceClient) GetMyOrders(ctx context.Context, in *orderpb.GetMyOrdersRequest, opts ...grpc.CallOption) (*orderpb.GetMyOrdersResponse, error) {
	if m.GetMyOrdersFn != nil {
		return m.GetMyOrdersFn(ctx, in, opts...)
	}
	return &orderpb.GetMyOrdersResponse{}, nil
}

func (m *mockOrderServiceClient) GetMyOrderStatusCounts(ctx context.Context, in *orderpb.GetMyOrderStatusCountsRequest, opts ...grpc.CallOption) (*orderpb.GetMyOrderStatusCountsResponse, error) {
	if m.GetMyOrderStatusCountsFn != nil {
		return m.GetMyOrderStatusCountsFn(ctx, in, opts...)
	}
	return &orderpb.GetMyOrderStatusCountsResponse{}, nil
}

func (m *mockOrderServiceClient) GetOrder(ctx context.Context, in *orderpb.GetOrderRequest, opts ...grpc.CallOption) (*orderpb.GetOrderResponse, error) {
	if m.GetOrderFn != nil {
		return m.GetOrderFn(ctx, in, opts...)
	}
	return &orderpb.GetOrderResponse{}, nil
}

func (m *mockOrderServiceClient) CancelOrder(ctx context.Context, in *orderpb.CancelOrderRequest, opts ...grpc.CallOption) (*orderpb.CancelOrderResponse, error) {
	if m.CancelOrderFn != nil {
		return m.CancelOrderFn(ctx, in, opts...)
	}
	return &orderpb.CancelOrderResponse{}, nil
}

func (m *mockOrderServiceClient) ConfirmReceipt(ctx context.Context, in *orderpb.ConfirmReceiptRequest, opts ...grpc.CallOption) (*orderpb.ConfirmReceiptResponse, error) {
	if m.ConfirmReceiptFn != nil {
		return m.ConfirmReceiptFn(ctx, in, opts...)
	}
	return &orderpb.ConfirmReceiptResponse{}, nil
}

func (m *mockOrderServiceClient) CheckoutValidate(ctx context.Context, in *orderpb.CheckoutValidateRequest, opts ...grpc.CallOption) (*orderpb.CheckoutValidateResponse, error) {
	if m.CheckoutValidateFn != nil {
		return m.CheckoutValidateFn(ctx, in, opts...)
	}
	return &orderpb.CheckoutValidateResponse{}, nil
}

func (m *mockOrderServiceClient) CheckoutPreview(ctx context.Context, in *orderpb.CheckoutPreviewRequest, opts ...grpc.CallOption) (*orderpb.CheckoutPreviewResponse, error) {
	if m.CheckoutPreviewFn != nil {
		return m.CheckoutPreviewFn(ctx, in, opts...)
	}
	return &orderpb.CheckoutPreviewResponse{}, nil
}

func (m *mockOrderServiceClient) CheckoutConfirm(ctx context.Context, in *orderpb.CheckoutConfirmRequest, opts ...grpc.CallOption) (*orderpb.CheckoutConfirmResponse, error) {
	if m.CheckoutConfirmFn != nil {
		return m.CheckoutConfirmFn(ctx, in, opts...)
	}
	return &orderpb.CheckoutConfirmResponse{}, nil
}

func (m *mockOrderServiceClient) CreateOrder(ctx context.Context, in *orderpb.CreateOrderRequest, opts ...grpc.CallOption) (*orderpb.CreateOrderResponse, error) {
	if m.CreateOrderFn != nil {
		return m.CreateOrderFn(ctx, in, opts...)
	}
	return &orderpb.CreateOrderResponse{}, nil
}

func (m *mockOrderServiceClient) SearchOrders(ctx context.Context, in *orderpb.SearchOrdersRequest, opts ...grpc.CallOption) (*orderpb.SearchOrdersResponse, error) {
	if m.SearchOrdersFn != nil {
		return m.SearchOrdersFn(ctx, in, opts...)
	}
	return &orderpb.SearchOrdersResponse{}, nil
}

func (m *mockOrderServiceClient) ListAbnormalOrdersForAdmin(ctx context.Context, in *orderpb.ListAbnormalOrdersForAdminRequest, opts ...grpc.CallOption) (*orderpb.ListAbnormalOrdersForAdminResponse, error) {
	if m.ListAbnormalOrdersForAdminFn != nil {
		return m.ListAbnormalOrdersForAdminFn(ctx, in, opts...)
	}
	return &orderpb.ListAbnormalOrdersForAdminResponse{}, nil
}
