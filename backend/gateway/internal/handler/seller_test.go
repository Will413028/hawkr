package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	grpcclient "github.com/Will413028/hawkr/gateway/internal/grpc"
	productpb "github.com/Will413028/hawkr/go-pkg/proto/product"
	sellerpb "github.com/Will413028/hawkr/go-pkg/proto/seller"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
)

func fakeSellerAuth() gin.HandlerFunc {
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
		c.Set("accountType", 2)
		c.Next()
	}
}

func TestGetSellerProducts_LogoCanonicalFields(t *testing.T) {
	sellerMock := &mockSellerServiceClient{
		GetSellerFn: func(ctx context.Context, in *sellerpb.GetSellerRequest, opts ...grpc.CallOption) (*sellerpb.SellerResponse, error) {
			if in.StoreId != 777 {
				t.Errorf("StoreId = %d, want 777 (resolveStorefrontSellerID PK lookup)", in.StoreId)
			}
			return &sellerpb.SellerResponse{Code: 0, Data: &sellerpb.SellerInfo{
				AccountId: 42, StoreId: "777", Name: "老王鮮魚",
			}}, nil
		},
	}
	productMock := &mockProductServiceClient{
		GetProductListFn: func(ctx context.Context, in *productpb.GetProductListRequest, opts ...grpc.CallOption) (*productpb.GetProductListResponse, error) {
			return &productpb.GetProductListResponse{
				Code: 0,
				Products: []*productpb.ProductListItem{
					{
						Id: "prod-1", Name: "測試商品", StoreId: "777",
						Seller: &productpb.SellerInfo{
							StoreId: "777",
							Name:    "老王鮮魚",
							LogoKey: "public/seller/777/logo.png",
						},
					},
				},
				Total: "1", Page: "1", PageSize: "20",
			}, nil
		},
	}
	h := &Holder{
		Seller:  grpcclient.NewSellerClientForTest(sellerMock),
		Product: grpcclient.NewProductClientForTest(productMock),
	}
	r := gin.New()
	r.GET("/api/v1/public/sellers/:id/products", h.GetSellerProducts)
	req, _ := http.NewRequest("GET", "/api/v1/public/sellers/777/products", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assertHTTPStatus(t, w, http.StatusOK)
	body := parseJSON(t, w.Body)
	data := body["data"].(map[string]interface{})
	records := data["records"].([]interface{})
	if len(records) != 1 {
		t.Fatalf("records count = %d, want 1", len(records))
	}
	seller := records[0].(map[string]interface{})["seller"].(map[string]interface{})

	if got := seller["logoKey"]; got != "public/seller/777/logo.png" {
		t.Errorf("records[0].seller.logoKey = %v, want %q", got, "public/seller/777/logo.png")
	}

	logoURL := seller["logoUrl"]
	if logoURL == nil || logoURL == "" {
		t.Errorf("records[0].seller.logoUrl = %v, want a non-empty built URL", logoURL)
	}

	if seller["logoKey"] == nil {
		t.Errorf("records[0].seller.logoKey (deprecated) should still exist")
	}
	if seller["logoUrl"] == nil {
		t.Errorf("records[0].seller.logoUrl (deprecated) should still exist")
	}
}

func TestGetSellerProducts_CarriesStoreCode(t *testing.T) {
	sellerMock := &mockSellerServiceClient{
		GetSellerFn: func(ctx context.Context, in *sellerpb.GetSellerRequest, opts ...grpc.CallOption) (*sellerpb.SellerResponse, error) {
			return &sellerpb.SellerResponse{Code: 0, Data: &sellerpb.SellerInfo{
				AccountId: 42, StoreId: "777", StoreCode: "2612345678", Name: "老王鮮魚",
			}}, nil
		},
	}
	productMock := &mockProductServiceClient{
		GetProductListFn: func(ctx context.Context, in *productpb.GetProductListRequest, opts ...grpc.CallOption) (*productpb.GetProductListResponse, error) {
			if in.OwnerStoreId != 0 {
				t.Errorf("OwnerStoreId = %d, want 0 (public branch, the one that enriches store_code)", in.OwnerStoreId)
			}
			return &productpb.GetProductListResponse{
				Code: 0,
				Products: []*productpb.ProductListItem{
					{
						Id: "prod-1", Name: "測試商品", StoreId: "777",
						Seller: &productpb.SellerInfo{
							StoreId:   "777",
							StoreCode: "2612345678",
							Name:      "老王鮮魚",
							LogoKey:   "public/seller/777/logo.png",
						},
					},
				},
				Total: "1", Page: "1", PageSize: "20",
			}, nil
		},
	}
	h := &Holder{
		Seller:  grpcclient.NewSellerClientForTest(sellerMock),
		Product: grpcclient.NewProductClientForTest(productMock),
	}
	r := gin.New()
	r.GET("/api/v1/public/sellers/:id/products", h.GetSellerProducts)
	req, _ := http.NewRequest("GET", "/api/v1/public/sellers/777/products", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assertHTTPStatus(t, w, http.StatusOK)
	body := parseJSON(t, w.Body)
	data := body["data"].(map[string]interface{})
	records := data["records"].([]interface{})
	if len(records) != 1 {
		t.Fatalf("records count = %d, want 1", len(records))
	}
	seller, ok := records[0].(map[string]interface{})["seller"].(map[string]interface{})
	if !ok {
		t.Fatalf("records[0].seller missing, got %#v", records[0])
	}
	if got := seller["storeCode"]; got != "2612345678" {
		t.Errorf("records[0].seller.storeCode = %v, want %q", got, "2612345678")
	}
}
