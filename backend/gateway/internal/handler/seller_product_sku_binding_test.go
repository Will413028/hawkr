package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	grpcclient "github.com/Will413028/hawkr/gateway/internal/grpc"
	productpb "github.com/Will413028/hawkr/go-pkg/proto/product"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
)

func TestCreateSellerProduct_NestedSkuValidationIsEnforced(t *testing.T) {
	const validSku = `{"skuName":"s1","unit":"3301","price":"100","stockQty":"5",` +
		`"weight":"1","lengthCm":"10","widthCm":"10","heightCm":"10"}`

	cases := []struct {
		name       string
		skusJSON   string
		wantStatus int
	}{
		{"完整 SKU（控制組，證明其他斷言不是恆真）", `[` + validSku + `]`, http.StatusOK},
		{"省略 stockQty", `[{"skuName":"s1","unit":"3301","price":"100","weight":"1","lengthCm":"10","widthCm":"10","heightCm":"10"}]`, http.StatusBadRequest},
		{"skuName 空字串", `[{"skuName":"","unit":"3301","price":"100","stockQty":"5","weight":"1","lengthCm":"10","widthCm":"10","heightCm":"10"}]`, http.StatusBadRequest},
		{"省略 weight", `[{"skuName":"s1","unit":"3301","price":"100","stockQty":"5","lengthCm":"10","widthCm":"10","heightCm":"10"}]`, http.StatusBadRequest},
		{"省略 lengthCm", `[{"skuName":"s1","unit":"3301","price":"100","stockQty":"5","weight":"1","widthCm":"10","heightCm":"10"}]`, http.StatusBadRequest},
		{"空陣列", `[]`, http.StatusBadRequest},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			mock := &mockProductServiceClient{
				CreateProductFn: func(ctx context.Context, in *productpb.CreateProductRequest, opts ...grpc.CallOption) (*productpb.CreateProductResponse, error) {
					called = true
					return &productpb.CreateProductResponse{Code: 0, Data: &productpb.ProductDetail{Id: "p1"}}, nil
				},
			}
			h := &Holder{Product: grpcclient.NewProductClientForTest(mock), Store: storeResolverForTest(7001)}

			r := gin.New()
			app := r.Group("/api/v1/app")
			app.Use(fakeSellerAuth())
			app.POST("/products", h.CreateSellerProduct)

			body := `{"idempotencyKey":"k1","name":"高麗菜","categoryId":"1","skus":` + tc.skusJSON + `}`
			req := httptest.NewRequest("POST", "/api/v1/app/products", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Account-Id", "99")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			if w.Code != tc.wantStatus {
				t.Fatalf("HTTP status = %d, want %d; body = %s", w.Code, tc.wantStatus, w.Body.String())
			}
			if tc.wantStatus == http.StatusBadRequest && called {
				t.Error("請求已被驗證擋下，product-service 不應被呼叫")
			}
		})
	}
}

func TestUpdateSellerProduct_SkuPatchSemantics(t *testing.T) {
	cases := []struct {
		name       string
		body       string
		wantStatus int
	}{
		{
			"只帶 id + 重量材積（省略 skuName/unit/price/stockQty）→ 允許",
			`{"idempotencyKey":"k1","skus":[{"id":"356","weight":"2","lengthCm":"11","widthCm":"11","heightCm":"11"}]}`,
			http.StatusOK,
		},
		{
			"完全不帶 skus（只改名稱）→ 允許，且不動 SKU",
			`{"idempotencyKey":"k1","name":"改名"}`,
			http.StatusOK,
		},
		{
			"帶了 SKU 卻省略 weight → 擋下（product-service 會讀成 0 並回 400）",
			`{"idempotencyKey":"k1","skus":[{"id":"356","lengthCm":"11","widthCm":"11","heightCm":"11"}]}`,
			http.StatusBadRequest,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := &mockProductServiceClient{
				UpdateProductFn: func(ctx context.Context, in *productpb.UpdateProductRequest, opts ...grpc.CallOption) (*productpb.UpdateProductResponse, error) {
					return &productpb.UpdateProductResponse{Code: 0, Data: &productpb.ProductDetail{Id: "p1"}}, nil
				},
			}
			h := &Holder{Product: grpcclient.NewProductClientForTest(mock), Store: storeResolverForTest(7001)}

			r := gin.New()
			app := r.Group("/api/v1/app")
			app.Use(fakeSellerAuth())
			app.PUT("/products/:id", h.UpdateSellerProduct)

			req := httptest.NewRequest("PUT", "/api/v1/app/products/7312345678901234567", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Account-Id", "99")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			if w.Code != tc.wantStatus {
				t.Fatalf("HTTP status = %d, want %d; body = %s", w.Code, tc.wantStatus, w.Body.String())
			}
		})
	}
}
