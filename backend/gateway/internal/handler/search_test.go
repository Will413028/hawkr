package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	grpcclient "github.com/Will413028/hawkr/gateway/internal/grpc"
	productpb "github.com/Will413028/hawkr/go-pkg/proto/product"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
)

func setupSearchRouter(h *Holder) *gin.Engine {
	r := gin.New()
	v1 := r.Group("/api/v1")
	pub := v1.Group("/public/search")
	{
		pub.GET("/products", h.SearchProductsViaES)
		pub.GET("/suggest", h.GetSearchSuggestions)
	}
	return r
}

func TestSearchProductsViaES_SellerLogoURLField(t *testing.T) {
	mock := &mockProductServiceClient{
		GetProductListFn: func(ctx context.Context, in *productpb.GetProductListRequest, opts ...grpc.CallOption) (*productpb.GetProductListResponse, error) {
			return &productpb.GetProductListResponse{
				Code:     0,
				Total:    "1",
				Page:     "1",
				PageSize: "20",
				Products: []*productpb.ProductListItem{
					{
						Id:   "prod-1",
						Name: "蕃茄",
						Seller: &productpb.SellerInfo{
							StoreId: "42",
							Name:    "老王鮮魚",
							LogoKey: "public/seller/42/logo.png",
						},
					},
				},
			}, nil
		},
	}
	h := &Holder{Product: grpcclient.NewProductClientForTest(mock)}
	router := setupSearchRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/public/search/products?q=蕃茄", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assertHTTPStatus(t, w, http.StatusOK)
	resp := parseJSON(t, w.Body)
	assertCode(t, resp, 0)

	data, ok := resp["data"].(map[string]interface{})
	if !ok {
		t.Fatal("missing data field")
	}
	products, ok := data["records"].([]interface{})
	if !ok || len(products) != 1 {
		t.Fatalf("products length = %d, want 1", len(products))
	}
	seller, ok := products[0].(map[string]interface{})["seller"].(map[string]interface{})
	if !ok {
		t.Fatal("missing seller field")
	}
	if got := seller["logoKey"]; got != "public/seller/42/logo.png" {
		t.Errorf("seller.logoKey = %v, want %q", got, "public/seller/42/logo.png")
	}
	if got := seller["logoUrl"]; got == nil || got == "" {
		t.Errorf("seller.logoUrl = %v, want a non-empty built URL", got)
	}
}

func TestSearchProductsViaES_CarriesStoreCode(t *testing.T) {
	mock := &mockProductServiceClient{
		GetProductListFn: func(ctx context.Context, in *productpb.GetProductListRequest, opts ...grpc.CallOption) (*productpb.GetProductListResponse, error) {
			return &productpb.GetProductListResponse{
				Code:     0,
				Total:    "1",
				Page:     "1",
				PageSize: "20",
				Products: []*productpb.ProductListItem{
					{
						Id:      "prod-1",
						Name:    "蕃茄",
						StoreId: "42",
						Seller: &productpb.SellerInfo{
							StoreId:   "42",
							StoreCode: "2612345678",
							Name:      "老王鮮魚",
							LogoKey:   "public/seller/42/logo.png",
							City:      "台北市",
							District:  "大安區",
						},
					},
				},
			}, nil
		},
	}
	h := &Holder{Product: grpcclient.NewProductClientForTest(mock)}
	router := setupSearchRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/public/search/products?q=蕃茄", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assertHTTPStatus(t, w, http.StatusOK)
	resp := parseJSON(t, w.Body)
	assertCode(t, resp, 0)

	data, ok := resp["data"].(map[string]interface{})
	if !ok {
		t.Fatal("missing data field")
	}
	products, ok := data["records"].([]interface{})
	if !ok || len(products) != 1 {
		t.Fatalf("products length = %d, want 1", len(products))
	}
	seller, ok := products[0].(map[string]interface{})["seller"].(map[string]interface{})
	if !ok {
		t.Fatal("missing seller field")
	}
	if got := seller["storeCode"]; got != "2612345678" {
		t.Errorf("products[0].seller.storeCode = %v, want %q", got, "2612345678")
	}
}

func TestSearchProductsViaES_JSONKeysAreCamelCase(t *testing.T) {
	mock := &mockProductServiceClient{
		GetProductListFn: func(ctx context.Context, in *productpb.GetProductListRequest, opts ...grpc.CallOption) (*productpb.GetProductListResponse, error) {
			return &productpb.GetProductListResponse{
				Code:     0,
				Total:    "1",
				Page:     "1",
				PageSize: "20",
				Products: []*productpb.ProductListItem{
					{
						Id:            "prod-1",
						Name:          "蕃茄",
						StoreId:       "42",
						CategoryId:    "7",
						CategoryName:  "蔬果",
						PriceMin:      "30",
						PriceMax:      "80",
						CreatedAt:     "2026-01-02T03:04:05Z",
						ReviewCount:   "9",
						StockQty:      "11",
						SalesCount:    "13",
						FavoriteCount: "17",
						DeliveryTemp:  []string{"3201"},
					},
				},
			}, nil
		},
	}
	h := &Holder{Product: grpcclient.NewProductClientForTest(mock)}
	router := setupSearchRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/public/search/products?q=蕃茄", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assertHTTPStatus(t, w, http.StatusOK)
	resp := parseJSON(t, w.Body)
	assertCode(t, resp, 0)

	data, ok := resp["data"].(map[string]interface{})
	if !ok {
		t.Fatal("missing data field")
	}
	products, ok := data["records"].([]interface{})
	if !ok || len(products) != 1 {
		t.Fatalf("products length = %d, want 1", len(products))
	}
	hit, ok := products[0].(map[string]interface{})
	if !ok {
		t.Fatal("products[0] is not an object")
	}

	for key, want := range map[string]interface{}{
		"categoryId":    "7",
		"categoryName":  "蔬果",
		"priceMin":      "30",
		"priceMax":      "80",
		"createdAt":     "2026-01-02T03:04:05Z",
		"reviewCount":   "9",
		"storeId":       "42",
		"stock":         "11",
		"salesCount":    "13",
		"favoriteCount": "17",
	} {
		if got := hit[key]; got != want {
			t.Errorf("products[0][%q] = %v, want %v", key, got, want)
		}
	}
	if got, ok := hit["deliveryTemp"].([]interface{}); !ok || len(got) != 1 || got[0] != "3201" {
		t.Errorf("products[0][\"deliveryTemp\"] = %v, want [\"3201\"]", hit["deliveryTemp"])
	}
	for field, want := range map[string]string{
		"total": "1", "page": "1", "pageSize": "20", "totalPages": "1",
	} {
		got, ok := data[field].(string)
		if !ok || got != want {
			t.Errorf("data[%q] = %v (%T), want string %q", field, data[field], data[field], want)
		}
	}
	if v, present := data["products"]; present {
		t.Errorf("data 仍帶舊分頁 key \"products\" = %v；已改為 records", v)
	}

	for _, stale := range []string{
		"category_id", "category_name", "price_min", "price_max", "created_at",
		"review_count", "store_id", "account_id", "sales_count", "favorite_count",
		"delivery_temp", "shipping_methods",
	} {
		if v, present := hit[stale]; present {
			t.Errorf("products[0] still carries snake_case key %q = %v", stale, v)
		}
	}
	for _, stale := range []string{"page_size", "total_pages"} {
		if v, present := data[stale]; present {
			t.Errorf("data still carries snake_case key %q = %v", stale, v)
		}
	}
}

func TestSearchProductsViaES_GalleryKeepsObjectKeyWithoutAssetID(t *testing.T) {
	mock := &mockProductServiceClient{
		GetProductListFn: func(ctx context.Context, in *productpb.GetProductListRequest, opts ...grpc.CallOption) (*productpb.GetProductListResponse, error) {
			return &productpb.GetProductListResponse{
				Code:     0,
				Total:    "1",
				Page:     "1",
				PageSize: "20",
				Products: []*productpb.ProductListItem{
					{
						Id:   "prod-1",
						Name: "蕃茄",
						Gallery: []*productpb.GalleryItem{
							{AssetId: "asset-1", ObjectKey: "public/p/1.jpg"},
						},
					},
				},
			}, nil
		},
	}
	h := &Holder{Product: grpcclient.NewProductClientForTest(mock), MediaBaseURL: "https://media.test"}
	router := setupSearchRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/public/search/products?q=蕃茄", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assertHTTPStatus(t, w, http.StatusOK)
	resp := parseJSON(t, w.Body)
	assertCode(t, resp, 0)

	data := resp["data"].(map[string]interface{})
	products, ok := data["records"].([]interface{})
	if !ok || len(products) != 1 {
		t.Fatalf("products length = %d, want 1", len(products))
	}
	gallery, ok := products[0].(map[string]interface{})["gallery"].([]interface{})
	if !ok || len(gallery) != 1 {
		t.Fatalf("gallery length = %d, want 1", len(gallery))
	}
	item := gallery[0].(map[string]interface{})
	if got := item["imageKey"]; got != "public/p/1.jpg" {
		t.Errorf("gallery[0].imageKey = %v, want %q", got, "public/p/1.jpg")
	}
	if got := item["imageUrl"]; got != "https://media.test/i/original/public/p/1.jpg" {
		t.Errorf("gallery[0].imageUrl = %v, want the Gateway-built original URL", got)
	}
	for _, stale := range []string{"objectKey", "url"} {
		if v, present := item[stale]; present {
			t.Errorf("gallery[0] 不得再出現舊欄名 %q, got %v", stale, v)
		}
	}
	if v, present := item["assetId"]; present {
		t.Errorf("public search gallery must not expose assetId, got %v", v)
	}
}
