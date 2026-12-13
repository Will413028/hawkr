package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	grpcclient "github.com/Will413028/hawkr/gateway/internal/grpc"
	"github.com/Will413028/hawkr/gateway/internal/middleware"
	accountpb "github.com/Will413028/hawkr/go-pkg/proto/account"
	orderpb "github.com/Will413028/hawkr/go-pkg/proto/order"
	productpb "github.com/Will413028/hawkr/go-pkg/proto/product"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
)

type readSuccessProductStub struct {
	productpb.ProductServiceClient
}

func (readSuccessProductStub) GetProduct(context.Context, *productpb.GetProductRequest, ...grpc.CallOption) (*productpb.GetProductResponse, error) {
	return &productpb.GetProductResponse{Data: &productpb.ProductDetail{}}, nil
}

func (readSuccessProductStub) GetProductList(context.Context, *productpb.GetProductListRequest, ...grpc.CallOption) (*productpb.GetProductListResponse, error) {
	return &productpb.GetProductListResponse{}, nil
}

type readSuccessOrderStub struct {
	orderpb.OrderServiceClient
}

func (readSuccessOrderStub) GetSellerOrders(context.Context, *orderpb.GetSellerOrdersRequest, ...grpc.CallOption) (*orderpb.GetSellerOrdersResponse, error) {
	return &orderpb.GetSellerOrdersResponse{Meta: &orderpb.PageMeta{TotalItems: "0", CurrentPage: "1"}}, nil
}

func (readSuccessOrderStub) GetSellerOrderDetail(context.Context, *orderpb.GetSellerOrderDetailRequest, ...grpc.CallOption) (*orderpb.GetSellerOrderDetailResponse, error) {
	return &orderpb.GetSellerOrderDetailResponse{Data: &orderpb.OrderDetailView{OrderNo: "O005001417"}}, nil
}

type failingIntentStub struct {
	delegationStub
}

func (s *failingIntentStub) RecordAuditIntent(context.Context, *accountpb.RecordAuditIntentRequest, ...grpc.CallOption) (*accountpb.RecordAuditIntentResponse, error) {
	return nil, context.DeadlineExceeded
}

func readSuccessRouter(audit accountpb.DelegationServiceClient) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := &Holder{
		Product: grpcclient.NewProductClientForTest(readSuccessProductStub{}),
		Order:   grpcclient.NewOrderClientForTest(readSuccessOrderStub{}),
		Account: grpcclient.NewAccountDelegationClientForTest(audit),
	}
	r := gin.New()
	g := r.Group("/api/v1/admin")
	g.Use(func(c *gin.Context) {
		middleware.SetDelegationSession(c, &accountpb.OperationSessionSummary{
			SessionId: "2701445580000001",
			Actor:     &accountpb.DelegationActor{AdminId: "2701338845", DisplayName: "Cora Chen"},
			Target:    &accountpb.DelegationTarget{StoreId: scopeTestStoreID},
			Status:    "active",
		})
		c.Next()
	})
	g.GET("/sellers/:store_id/products", h.ListDelegatedProducts)
	g.GET("/sellers/:store_id/products/:product_id", h.GetDelegatedProduct)
	g.GET("/sellers/:store_id/orders", h.ListDelegatedOrders)
	g.GET("/sellers/:store_id/orders/:order_no", h.GetDelegatedOrder)
	return r
}

func TestDelegatedReadsRecordOneSucceededAuditRowPerRequest(t *testing.T) {
	base := "/api/v1/admin/sellers/" + scopeTestStoreID
	cases := []struct {
		name, path, action, resourceType, capability, resourceID string
	}{
		{"商品列表", base + "/products", "PRODUCT_READ", "product", "products.read", ""},
		{"商品詳情", base + "/products/" + scopeTestProductID, "PRODUCT_READ", "product", "products.read", scopeTestProductID},
		{"訂單列表", base + "/orders", "ORDER_READ", "order", "orders.read", ""},
		{"訂單詳情", base + "/orders/O005001417", "ORDER_READ", "order", "orders.read", "O005001417"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stub := &delegationStub{}
			w := httptest.NewRecorder()
			readSuccessRouter(stub).ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if w.Code != http.StatusOK {
				t.Fatalf("HTTP %d：%s", w.Code, w.Body.String())
			}
			if len(stub.intents) != 1 || len(stub.confirms) != 1 {
				t.Fatalf("成功的代行讀取應該恰好寫一列：intent=%d confirm=%d", len(stub.intents), len(stub.confirms))
			}
			in, cf := stub.intents[0], stub.confirms[0]
			if in.GetAction() != tc.action || in.GetResourceType() != tc.resourceType || in.GetCapability() != tc.capability || in.GetResourceId() != tc.resourceID {
				t.Fatalf("intent = %s/%s/%s/%s", in.GetAction(), in.GetResourceType(), in.GetCapability(), in.GetResourceId())
			}
			if cf.GetResult() != "SUCCEEDED" || cf.GetBizCode() != 0 {
				t.Fatalf("confirm = %s/%d，預期 SUCCEEDED/0", cf.GetResult(), cf.GetBizCode())
			}
		})
	}
}

func TestDelegatedOrderDetailFailsClosedWhenTheAuditRowCannotBeWritten(t *testing.T) {
	w := httptest.NewRecorder()
	readSuccessRouter(&failingIntentStub{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/admin/sellers/"+scopeTestStoreID+"/orders/O005001417", nil))
	if strings.Contains(w.Body.String(), "O005001417") {
		t.Fatalf("稽核寫不進去仍交出訂單：%s", w.Body.String())
	}
}

func TestDelegatedReadFailsClosedWhenTheAuditRowCannotBeWritten(t *testing.T) {
	for _, path := range []string{
		"/api/v1/admin/sellers/" + scopeTestStoreID + "/products",
		"/api/v1/admin/sellers/" + scopeTestStoreID + "/orders",
	} {
		w := httptest.NewRecorder()
		readSuccessRouter(&failingIntentStub{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code == http.StatusOK && w.Body.Len() > 0 && strings.Contains(w.Body.String(), `"records"`) {
			t.Fatalf("%s：稽核寫不進去仍交出資料：%s", path, w.Body.String())
		}
	}
}
