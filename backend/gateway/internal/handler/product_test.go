package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	grpcclient "github.com/Will413028/hawkr/gateway/internal/grpc"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	"github.com/Will413028/hawkr/go-pkg/mediaurl"
	buyerpb "github.com/Will413028/hawkr/go-pkg/proto/buyer"
	productpb "github.com/Will413028/hawkr/go-pkg/proto/product"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
)

const (
	favoriteTestAccountID int64 = 42
	favoriteTestBuyerID   int64 = 777
)

func setupProductRouter(h *Holder) *gin.Engine {
	r := gin.New()
	v1 := r.Group("/api/v1")
	pub := v1.Group("/public/products")
	{
		pub.GET("", h.GetProductList)
		pub.GET("/:id", h.GetProductDetailByID)
		pub.GET("/:id/rating", h.GetProductRating)
	}
	v1.DELETE("/admin/products/cache", h.PurgeProductCache)
	return r
}

func fakeOptionalAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		if idStr := c.GetHeader("X-Account-Id"); idStr != "" {
			var accountID int64
			for _, ch := range idStr {
				accountID = accountID*10 + int64(ch-'0')
			}
			c.Set("accountId", accountID)
		}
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

func setupProductRouterWithAuth(h *Holder) *gin.Engine {
	r := gin.New()
	v1 := r.Group("/api/v1")
	pub := v1.Group("/public/products")
	pub.Use(fakeOptionalAuth())
	{
		pub.GET("", h.GetProductList)
		pub.GET("/:id", h.GetProductDetailByID)
	}
	return r
}

func TestGetProductList_Success(t *testing.T) {
	mock := &mockProductServiceClient{
		GetProductListFn: func(ctx context.Context, in *productpb.GetProductListRequest, opts ...grpc.CallOption) (*productpb.GetProductListResponse, error) {
			if in.Page != "1" {
				t.Errorf("Page = %q, want 1", in.Page)
			}
			if in.PageSize != "20" {
				t.Errorf("PageSize = %q, want 20", in.PageSize)
			}
			return &productpb.GetProductListResponse{
				Code:     0,
				Total:    "2",
				Page:     "1",
				PageSize: "20",
				Products: []*productpb.ProductListItem{
					{
						Id:       "prod-1",
						Name:     "Apple",
						Status:   "ACTIVE",
						PriceMin: "100",
						PriceMax: "200",
						Rating:   "4.5",
						ImageKey: "public/product/apple.jpg",
						Seller: &productpb.SellerInfo{
							StoreId: "100",
							Name:    "Test Store",
						},
					},
					{
						Id:       "prod-2",
						Name:     "Banana",
						Status:   "ACTIVE",
						PriceMin: "50",
						PriceMax: "80",
					},
				},
			}, nil
		},
	}
	h := &Holder{Product: grpcclient.NewProductClientForTest(mock)}
	router := setupProductRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/public/products?page=1&page_size=20", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assertHTTPStatus(t, w, http.StatusOK)
	resp := parseJSON(t, w.Body)
	assertCode(t, resp, 0)

	data, ok := resp["data"].(map[string]interface{})
	if !ok {
		t.Fatal("missing data field")
	}
	if data["total"] != "2" {
		t.Errorf("total = %v, want 2", data["total"])
	}
	records, ok := data["records"].([]interface{})
	if !ok || len(records) != 2 {
		t.Fatalf("records length = %d, want 2", len(records))
	}
}

func TestGetProductList_PassesSellerCityCodeToProductService(t *testing.T) {
	productMock := &mockProductServiceClient{
		GetProductListFn: func(_ context.Context, in *productpb.GetProductListRequest, _ ...grpc.CallOption) (*productpb.GetProductListResponse, error) {
			if in.SellerCityCode != "TW-TPE" {
				t.Fatalf("seller_city_code = %q, want TW-TPE", in.SellerCityCode)
			}
			if !reflect.DeepEqual(in.StoreIds, []string{"102", "999"}) {
				t.Fatalf("store_ids = %v, want unchanged [102 999]", in.StoreIds)
			}
			return &productpb.GetProductListResponse{Code: 0, Page: "1", PageSize: "20"}, nil
		},
	}
	h := &Holder{Product: grpcclient.NewProductClientForTest(productMock)}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/public/products?seller_city_code=TW-TPE&store_ids=102,999", nil)
	w := httptest.NewRecorder()
	setupProductRouter(h).ServeHTTP(w, req)
	assertHTTPStatus(t, w, http.StatusOK)
}

func TestGetProductList_GrpcError(t *testing.T) {
	mock := &mockProductServiceClient{
		GetProductListFn: func(ctx context.Context, in *productpb.GetProductListRequest, opts ...grpc.CallOption) (*productpb.GetProductListResponse, error) {
			return nil, fmt.Errorf("connection refused")
		},
	}
	h := &Holder{Product: grpcclient.NewProductClientForTest(mock)}
	router := setupProductRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/public/products", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assertHTTPStatus(t, w, http.StatusServiceUnavailable)
	resp := parseJSON(t, w.Body)
	assertCode(t, resp, 503)
}

func TestGetProductList_FollowedFilterGating(t *testing.T) {
	t.Run("NoFilter_ViewerBuyerIdZero_ResolverNotCalled", func(t *testing.T) {
		productMock := &mockProductServiceClient{
			GetProductListFn: func(_ context.Context, in *productpb.GetProductListRequest, _ ...grpc.CallOption) (*productpb.GetProductListResponse, error) {
				if in.ViewerBuyerId != 0 {
					t.Errorf("ViewerBuyerId = %d, want 0 when no followed_* filter is active", in.ViewerBuyerId)
				}
				return &productpb.GetProductListResponse{Code: 0, Page: "1", PageSize: "20"}, nil
			},
		}
		h := &Holder{
			Product: grpcclient.NewProductClientForTest(productMock),
			BuyerID: mustNotResolveBuyer(t),
		}
		req := httptest.NewRequest(http.MethodGet, "/api/v1/public/products", nil)
		req.Header.Set("X-Account-Id", strconv.FormatInt(favoriteTestAccountID, 10))
		w := httptest.NewRecorder()
		setupProductRouterWithAuth(h).ServeHTTP(w, req)

		assertHTTPStatus(t, w, http.StatusOK)
		resp := parseJSON(t, w.Body)
		assertCode(t, resp, 0)
	})

	t.Run("FollowedProductOnly_NoCurrentBuyerStint_Returns403", func(t *testing.T) {
		called := false
		productMock := &mockProductServiceClient{
			GetProductListFn: func(_ context.Context, _ *productpb.GetProductListRequest, _ ...grpc.CallOption) (*productpb.GetProductListResponse, error) {
				called = true
				return &productpb.GetProductListResponse{Code: 0, Page: "1", PageSize: "20"}, nil
			},
		}
		h := &Holder{
			Product: grpcclient.NewProductClientForTest(productMock),
			BuyerID: noBuyerResolverForTest(),
		}
		req := httptest.NewRequest(http.MethodGet, "/api/v1/public/products?followed_product_only=true", nil)
		req.Header.Set("X-Account-Id", strconv.FormatInt(favoriteTestAccountID, 10))
		w := httptest.NewRecorder()
		setupProductRouterWithAuth(h).ServeHTTP(w, req)

		assertHTTPStatus(t, w, http.StatusForbidden)
		resp := parseJSON(t, w.Body)
		assertCode(t, resp, 403)
		if called {
			t.Error("GetProductListFn must not be called when the account has no current buyer stint")
		}
	})

	t.Run("FollowedProductOnly_ForwardsResolvedBuyerID_NotAccountID", func(t *testing.T) {
		productMock := &mockProductServiceClient{
			GetProductListFn: func(_ context.Context, in *productpb.GetProductListRequest, _ ...grpc.CallOption) (*productpb.GetProductListResponse, error) {
				if in.ViewerBuyerId != favoriteTestBuyerID {
					t.Errorf("ViewerBuyerId = %d, want resolved buyer_id %d (account_id %d must not be forwarded)", in.ViewerBuyerId, favoriteTestBuyerID, favoriteTestAccountID)
				}
				if !in.FollowedProductOnly {
					t.Error("FollowedProductOnly = false, want true")
				}
				return &productpb.GetProductListResponse{Code: 0, Page: "1", PageSize: "20"}, nil
			},
		}
		h := &Holder{
			Product: grpcclient.NewProductClientForTest(productMock),
			BuyerID: buyerResolverForTest(favoriteTestBuyerID),
		}
		req := httptest.NewRequest(http.MethodGet, "/api/v1/public/products?followed_product_only=true", nil)
		req.Header.Set("X-Account-Id", strconv.FormatInt(favoriteTestAccountID, 10))
		w := httptest.NewRecorder()
		setupProductRouterWithAuth(h).ServeHTTP(w, req)

		assertHTTPStatus(t, w, http.StatusOK)
		resp := parseJSON(t, w.Body)
		assertCode(t, resp, 0)
	})
}

func TestGetProductList_FavoritesAggregation(t *testing.T) {
	productMock := &mockProductServiceClient{
		GetProductListFn: func(_ context.Context, _ *productpb.GetProductListRequest, _ ...grpc.CallOption) (*productpb.GetProductListResponse, error) {
			return &productpb.GetProductListResponse{
				Code:     0,
				Total:    "2",
				Page:     "1",
				PageSize: "20",
				Products: []*productpb.ProductListItem{
					{Id: "prod-1", Name: "Apple", Status: "ACTIVE", PriceMin: "100", PriceMax: "200"},
					{Id: "prod-2", Name: "Banana", Status: "ACTIVE", PriceMin: "50", PriceMax: "80"},
				},
			}, nil
		},
	}

	t.Run("ResolvedBuyerIDForwarded", func(t *testing.T) {
		buyerMock := &mockBuyerServiceClient{
			BatchCheckFavoritesFn: func(_ context.Context, in *buyerpb.BatchCheckFavoritesRequest, _ ...grpc.CallOption) (*buyerpb.BatchCheckFavoritesResponse, error) {
				if in.BuyerId != favoriteTestBuyerID {
					t.Errorf("BatchCheckFavoritesRequest.BuyerId = %d, want resolved buyer_id %d (account_id %d must not be forwarded)", in.BuyerId, favoriteTestBuyerID, favoriteTestAccountID)
				}
				return &buyerpb.BatchCheckFavoritesResponse{Code: 0, FavoritedProductIds: []string{"prod-1"}}, nil
			},
		}
		h := &Holder{
			Product: grpcclient.NewProductClientForTest(productMock),
			Buyer:   grpcclient.NewBuyerClientForTest(buyerMock),
			BuyerID: buyerResolverForTest(favoriteTestBuyerID),
		}
		req := httptest.NewRequest(http.MethodGet, "/api/v1/public/products", nil)
		req.Header.Set("X-Account-Id", strconv.FormatInt(favoriteTestAccountID, 10))
		w := httptest.NewRecorder()
		setupProductRouterWithAuth(h).ServeHTTP(w, req)

		assertHTTPStatus(t, w, http.StatusOK)
		body := parseJSON(t, w.Body)
		assertCode(t, body, 0)
		records := pageRecords(t, body)
		if len(records) != 2 {
			t.Fatalf("len(records) = %d, want 2", len(records))
		}
		for _, rec := range records {
			item := rec.(map[string]interface{})
			want := item["id"] == "prod-1"
			if item["isFavorited"] != want {
				t.Errorf("product %v isFavorited = %v, want %v", item["id"], item["isFavorited"], want)
			}
		}
	})

	t.Run("NoCurrentBuyer_SkipsGracefully", func(t *testing.T) {
		called := false
		buyerMock := &mockBuyerServiceClient{
			BatchCheckFavoritesFn: func(context.Context, *buyerpb.BatchCheckFavoritesRequest, ...grpc.CallOption) (*buyerpb.BatchCheckFavoritesResponse, error) {
				called = true
				return &buyerpb.BatchCheckFavoritesResponse{Code: 0}, nil
			},
		}
		h := &Holder{
			Product: grpcclient.NewProductClientForTest(productMock),
			Buyer:   grpcclient.NewBuyerClientForTest(buyerMock),
			BuyerID: noBuyerResolverForTest(),
		}
		req := httptest.NewRequest(http.MethodGet, "/api/v1/public/products", nil)
		req.Header.Set("X-Account-Id", strconv.FormatInt(favoriteTestAccountID, 10))
		w := httptest.NewRecorder()
		setupProductRouterWithAuth(h).ServeHTTP(w, req)

		assertHTTPStatus(t, w, http.StatusOK)
		body := parseJSON(t, w.Body)
		assertCode(t, body, 0)
		records := pageRecords(t, body)
		if len(records) != 2 {
			t.Fatalf("len(records) = %d, want 2", len(records))
		}
		for _, rec := range records {
			item := rec.(map[string]interface{})
			if item["isFavorited"] != false {
				t.Errorf("product %v isFavorited = %v, want false (no current buyer stint)", item["id"], item["isFavorited"])
			}
		}
		if called {
			t.Error("BatchCheckFavorites must not be called when the account has no current buyer stint")
		}
	})
}

func TestGetProductList_RestockSubscribedAggregation(t *testing.T) {
	productMock := &mockProductServiceClient{
		GetProductListFn: func(_ context.Context, _ *productpb.GetProductListRequest, _ ...grpc.CallOption) (*productpb.GetProductListResponse, error) {
			return &productpb.GetProductListResponse{
				Code:     0,
				Total:    "2",
				Page:     "1",
				PageSize: "20",
				Products: []*productpb.ProductListItem{
					{Id: "prod-1", Name: "Apple", Status: "ACTIVE", PriceMin: "100", PriceMax: "200"},
					{Id: "prod-2", Name: "Banana", Status: "ACTIVE", PriceMin: "50", PriceMax: "80"},
				},
			}, nil
		},
	}

	t.Run("ResolvedBuyerIDForwarded", func(t *testing.T) {
		buyerMock := &mockBuyerServiceClient{
			BatchCheckFavoritesFn: func(context.Context, *buyerpb.BatchCheckFavoritesRequest, ...grpc.CallOption) (*buyerpb.BatchCheckFavoritesResponse, error) {
				return &buyerpb.BatchCheckFavoritesResponse{Code: 0}, nil
			},
			BatchCheckRestockSubscriptionsFn: func(_ context.Context, in *buyerpb.BatchCheckRestockSubscriptionsRequest, _ ...grpc.CallOption) (*buyerpb.BatchCheckRestockSubscriptionsResponse, error) {
				if in.BuyerId != favoriteTestBuyerID {
					t.Errorf("BatchCheckRestockSubscriptionsRequest.BuyerId = %d, want resolved buyer_id %d (account_id %d must not be forwarded)", in.BuyerId, favoriteTestBuyerID, favoriteTestAccountID)
				}
				return &buyerpb.BatchCheckRestockSubscriptionsResponse{Code: 0, Subscribed: map[string]bool{"prod-1": true}}, nil
			},
		}
		h := &Holder{
			Product: grpcclient.NewProductClientForTest(productMock),
			Buyer:   grpcclient.NewBuyerClientForTest(buyerMock),
			BuyerID: buyerResolverForTest(favoriteTestBuyerID),
		}
		req := httptest.NewRequest(http.MethodGet, "/api/v1/public/products", nil)
		req.Header.Set("X-Account-Id", strconv.FormatInt(favoriteTestAccountID, 10))
		w := httptest.NewRecorder()
		setupProductRouterWithAuth(h).ServeHTTP(w, req)

		assertHTTPStatus(t, w, http.StatusOK)
		body := parseJSON(t, w.Body)
		assertCode(t, body, 0)
		records := pageRecords(t, body)
		if len(records) != 2 {
			t.Fatalf("len(records) = %d, want 2", len(records))
		}
		for _, rec := range records {
			item := rec.(map[string]interface{})
			want := item["id"] == "prod-1"
			if item["isRestockSubscribed"] != want {
				t.Errorf("product %v isRestockSubscribed = %v, want %v", item["id"], item["isRestockSubscribed"], want)
			}
		}
	})

	t.Run("NoCurrentBuyer_SkipsGracefully", func(t *testing.T) {
		called := false
		buyerMock := &mockBuyerServiceClient{
			BatchCheckRestockSubscriptionsFn: func(context.Context, *buyerpb.BatchCheckRestockSubscriptionsRequest, ...grpc.CallOption) (*buyerpb.BatchCheckRestockSubscriptionsResponse, error) {
				called = true
				return &buyerpb.BatchCheckRestockSubscriptionsResponse{Code: 0}, nil
			},
		}
		h := &Holder{
			Product: grpcclient.NewProductClientForTest(productMock),
			Buyer:   grpcclient.NewBuyerClientForTest(buyerMock),
			BuyerID: noBuyerResolverForTest(),
		}
		req := httptest.NewRequest(http.MethodGet, "/api/v1/public/products", nil)
		req.Header.Set("X-Account-Id", strconv.FormatInt(favoriteTestAccountID, 10))
		w := httptest.NewRecorder()
		setupProductRouterWithAuth(h).ServeHTTP(w, req)

		assertHTTPStatus(t, w, http.StatusOK)
		body := parseJSON(t, w.Body)
		assertCode(t, body, 0)
		records := pageRecords(t, body)
		if len(records) != 2 {
			t.Fatalf("len(records) = %d, want 2", len(records))
		}
		for _, rec := range records {
			item := rec.(map[string]interface{})
			if item["isRestockSubscribed"] != false {
				t.Errorf("product %v isRestockSubscribed = %v, want false (no current buyer stint)", item["id"], item["isRestockSubscribed"])
			}
		}
		if called {
			t.Error("BatchCheckRestockSubscriptions must not be called when the account has no current buyer stint")
		}
	})
}

func TestGetProductDetailByID_Success(t *testing.T) {
	mock := &mockProductServiceClient{
		GetPublicProductFn: func(ctx context.Context, in *productpb.GetPublicProductRequest, opts ...grpc.CallOption) (*productpb.GetProductResponse, error) {
			if in.ProductId != "prod-1" {
				t.Errorf("ProductId = %q, want prod-1", in.ProductId)
			}
			return &productpb.GetProductResponse{
				Code: 0,
				Data: &productpb.ProductDetail{
					Id:       "prod-1",
					Name:     "Apple",
					Status:   "ACTIVE",
					Rating:   "4.5",
					PriceMin: "100",
					PriceMax: "200",
					Seller: &productpb.SellerInfo{
						StoreId: "100",
						Name:    "Test Store",
						LogoKey: "public/seller/logo.png",
						Address: "台北市中山區",
					},
					ReviewCount:      "10",
					PublicationState: "4012",
					Purchasable:      true,
				},
			}, nil
		},
	}
	h := &Holder{Product: grpcclient.NewProductClientForTest(mock)}
	router := setupProductRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/public/products/prod-1", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assertHTTPStatus(t, w, http.StatusOK)
	resp := parseJSON(t, w.Body)
	assertCode(t, resp, 0)

	data, ok := resp["data"].(map[string]interface{})
	if !ok {
		t.Fatal("missing data field")
	}
	if data["name"] != "Apple" {
		t.Errorf("name = %v, want Apple", data["name"])
	}
	if data["publicationState"] != "4012" || data["purchasable"] != true {
		t.Errorf("publication contract = (%v, %v), want (4012, true)", data["publicationState"], data["purchasable"])
	}
	seller, ok := data["seller"].(map[string]interface{})
	if !ok {
		t.Fatal("missing seller field")
	}
	if seller["storeId"] != "100" {
		t.Errorf("storeId = %v, want 100", seller["storeId"])
	}
}

func TestGetProductList_SellerLogoURLField(t *testing.T) {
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
	router := setupProductRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/public/products", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assertHTTPStatus(t, w, http.StatusOK)
	resp := parseJSON(t, w.Body)
	assertCode(t, resp, 0)

	data, ok := resp["data"].(map[string]interface{})
	if !ok {
		t.Fatal("missing data field")
	}
	records, ok := data["records"].([]interface{})
	if !ok || len(records) != 1 {
		t.Fatalf("records length = %d, want 1", len(records))
	}
	seller, ok := records[0].(map[string]interface{})["seller"].(map[string]interface{})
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

func TestGetProductDetailByID_SellerLogoURLField(t *testing.T) {
	mock := &mockProductServiceClient{
		GetPublicProductFn: func(ctx context.Context, in *productpb.GetPublicProductRequest, opts ...grpc.CallOption) (*productpb.GetProductResponse, error) {
			return &productpb.GetProductResponse{
				Code: 0,
				Data: &productpb.ProductDetail{
					Id:     "prod-1",
					Name:   "Apple",
					Status: "ACTIVE",
					Seller: &productpb.SellerInfo{
						StoreId: "100",
						Name:    "Test Store",
						LogoKey: "public/seller/logo.png",
					},
				},
			}, nil
		},
	}
	h := &Holder{Product: grpcclient.NewProductClientForTest(mock)}
	router := setupProductRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/public/products/prod-1", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assertHTTPStatus(t, w, http.StatusOK)
	resp := parseJSON(t, w.Body)
	assertCode(t, resp, 0)

	data, ok := resp["data"].(map[string]interface{})
	if !ok {
		t.Fatal("missing data field")
	}
	seller, ok := data["seller"].(map[string]interface{})
	if !ok {
		t.Fatal("missing seller field")
	}
	if got := seller["logoKey"]; got != "public/seller/logo.png" {
		t.Errorf("seller.logoKey = %v, want %q", got, "public/seller/logo.png")
	}
	if got := seller["logoUrl"]; got == nil || got == "" {
		t.Errorf("seller.logoUrl = %v, want a non-empty built URL", got)
	}
}

func TestGalleryAssetIDVisibility(t *testing.T) {
	const base = "https://media.test"
	galleryURL := mediaurl.BuildURL(base, "public/p/1.jpg")
	blockURL := mediaurl.BuildURL(base, "public/d/1.jpg")
	data := &productpb.ProductDetail{
		Id:   "prod-1",
		Name: "Apple",
		Gallery: []*productpb.GalleryItem{
			{AssetId: "asset-1", ObjectKey: "public/p/1.jpg"},
		},
		Description: &productpb.ProductDescription{
			Version: "1",
			Blocks: []*productpb.DescriptionBlock{
				{Type: "image", AssetId: "asset-desc-1", ObjectKey: "public/d/1.jpg"},
			},
		},
	}

	seller := convertToProductDetail(base, data)
	if len(seller.Gallery) != 1 || seller.Gallery[0].AssetID != "asset-1" || seller.Gallery[0].ImageKey != "public/p/1.jpg" {
		t.Fatalf("seller gallery should keep assetId/objectKey, got %+v", seller.Gallery)
	}
	if seller.Gallery[0].ImageURL != galleryURL {
		t.Errorf("seller gallery url = %q, want %q", seller.Gallery[0].ImageURL, galleryURL)
	}
	if seller.Description == nil || len(seller.Description.Blocks) != 1 ||
		seller.Description.Blocks[0].AssetID != "asset-desc-1" || seller.Description.Blocks[0].ImageKey != "public/d/1.jpg" {
		t.Fatalf("seller description should keep assetId/objectKey, got %+v", seller.Description)
	}
	sellerBlob, err := json.Marshal(seller)
	if err != nil {
		t.Fatal(err)
	}
	sellerJS := string(sellerBlob)
	if !strings.Contains(sellerJS, `"assetId":"asset-1"`) {
		t.Errorf("seller JSON must keep gallery assetId: %s", sellerJS)
	}
	if !strings.Contains(sellerJS, `"assetId":"asset-desc-1"`) {
		t.Errorf("seller JSON must keep description assetId: %s", sellerJS)
	}

	pub := convertToPublicProductDetail(base, data)
	if len(pub.Gallery) != 1 {
		t.Fatalf("public gallery length = %d, want 1", len(pub.Gallery))
	}
	if pub.Gallery[0].ImageKey != "public/p/1.jpg" {
		t.Errorf("public gallery objectKey must be kept, got %q want %q", pub.Gallery[0].ImageKey, "public/p/1.jpg")
	}
	if pub.Gallery[0].ImageURL != galleryURL {
		t.Errorf("public gallery url must be kept, got %q want %q", pub.Gallery[0].ImageURL, galleryURL)
	}
	if pub.Description == nil || len(pub.Description.Blocks) != 1 {
		t.Fatalf("public description should have exactly 1 block, got %+v", pub.Description)
	}
	if pub.Description.Blocks[0].ImageKey != "public/d/1.jpg" {
		t.Errorf("public description objectKey must be kept, got %q want %q", pub.Description.Blocks[0].ImageKey, "public/d/1.jpg")
	}
	if pub.Description.Blocks[0].ImageURL != blockURL {
		t.Errorf("public description url must be kept, got %q want %q", pub.Description.Blocks[0].ImageURL, blockURL)
	}

	blob, err := json.Marshal(pub)
	if err != nil {
		t.Fatal(err)
	}
	js := string(blob)
	if strings.Contains(js, `"assetId"`) {
		t.Errorf("public JSON must not contain assetId key: %s", js)
	}
	if !strings.Contains(js, `"imageKey":"public/p/1.jpg"`) {
		t.Errorf("public JSON must keep gallery imageKey: %s", js)
	}
	if !strings.Contains(js, `"imageKey":"public/d/1.jpg"`) {
		t.Errorf("public JSON must keep description imageKey: %s", js)
	}
	for _, stale := range []string{`"objectKey"`, `"url":`} {
		if strings.Contains(js, stale) {
			t.Errorf("public JSON 不得再出現舊欄名 %s: %s", stale, js)
		}
	}
	if !strings.Contains(js, galleryURL) {
		t.Errorf("public JSON must keep gallery url: %s", js)
	}
	if strings.Count(js, `"gallery"`) != 1 {
		t.Errorf("public JSON must contain exactly one gallery key: %s", js)
	}
	if strings.Count(js, `"description"`) != 1 {
		t.Errorf("public JSON must contain exactly one description key: %s", js)
	}
}

func TestPublicDTOFieldParity(t *testing.T) {
	cases := []struct {
		name        string
		sellerShape interface{}
		publicShape interface{}
		omitted     []string
	}{
		{"gallery", GalleryItem{}, PublicGalleryItem{}, []string{"assetId"}},
		{"descriptionBlock", DescriptionBlockResponse{}, PublicDescriptionBlock{}, []string{"assetId"}},
		{"descriptionContainer", ProductDescriptionResponse{}, PublicProductDescription{}, nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sellerKeys := jsonFieldKeys(t, tc.sellerShape)
			publicKeys := jsonFieldKeys(t, tc.publicShape)

			if len(sellerKeys) == 0 || len(publicKeys) == 0 {
				t.Fatalf("json field keys must be non-empty: seller=%v public=%v", sellerKeys, publicKeys)
			}

			want := make([]string, 0, len(sellerKeys))
			for _, k := range sellerKeys {
				if !slices.Contains(tc.omitted, k) {
					want = append(want, k)
				}
			}
			if len(want) != len(sellerKeys)-len(tc.omitted) {
				t.Fatalf("omitted keys %v not all present in seller shape %v", tc.omitted, sellerKeys)
			}
			if !slices.Equal(publicKeys, want) {
				t.Errorf("public shape json keys = %v, want %v (seller shape minus %v)", publicKeys, want, tc.omitted)
			}
			for _, k := range tc.omitted {
				if slices.Contains(publicKeys, k) {
					t.Errorf("public shape must not declare %q, got %v", k, publicKeys)
				}
			}
		})
	}
}

func jsonFieldKeys(t *testing.T, v interface{}) []string {
	t.Helper()
	rt := reflect.TypeOf(v)
	if rt.Kind() != reflect.Struct {
		t.Fatalf("jsonFieldKeys expects a struct, got %s", rt.Kind())
	}
	keys := make([]string, 0, rt.NumField())
	for i := 0; i < rt.NumField(); i++ {
		f := rt.Field(i)
		if f.PkgPath != "" {
			continue
		}
		tag := f.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name, _, _ := strings.Cut(tag, ",")
		if name == "" {
			name = f.Name
		}
		keys = append(keys, name)
	}
	return keys
}

func TestGetProductDetailByID_SellerRoleResolvesToCurrentSurrogate(t *testing.T) {
	var gotAccountID int64
	mock := &mockProductServiceClient{
		GetProductFn: func(_ context.Context, in *productpb.GetProductRequest, _ ...grpc.CallOption) (*productpb.GetProductResponse, error) {
			gotAccountID = in.StoreId
			return &productpb.GetProductResponse{Code: 0, Data: &productpb.ProductDetail{Id: in.ProductId, Status: "INACTIVE"}}, nil
		},
	}
	h := &Holder{Product: grpcclient.NewProductClientForTest(mock), Store: storeResolverForTest(rekeyTestSurrogate)}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/public/products/prod-1", nil)
	req.Header.Set("X-Account-Id", "2600000001")
	req.Header.Set("X-Account-Type", "2")
	w := httptest.NewRecorder()
	setupProductRouterWithAuth(h).ServeHTTP(w, req)

	assertHTTPStatus(t, w, http.StatusOK)
	if gotAccountID != rekeyTestSurrogate {
		t.Errorf("GetProductRequest.StoreId = %d, want resolved surrogate %d", gotAccountID, rekeyTestSurrogate)
	}
}

func TestGetProductDetailByID_BuyerViewer_UsesPublicPublicationContract(t *testing.T) {
	publicCalled := false
	mock := &mockProductServiceClient{
		GetPublicProductFn: func(_ context.Context, in *productpb.GetPublicProductRequest, _ ...grpc.CallOption) (*productpb.GetProductResponse, error) {
			publicCalled = true
			return &productpb.GetProductResponse{Code: 0, Data: &productpb.ProductDetail{
				Id: in.ProductId, Status: "4003", PublicationState: "4013", Purchasable: false,
			}}, nil
		},
	}
	h := &Holder{Product: grpcclient.NewProductClientForTest(mock), Store: resolverThatFailsTest(t)}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/public/products/prod-1", nil)
	req.Header.Set("X-Account-Id", "3600000002")
	req.Header.Set("X-Account-Type", "1")
	w := httptest.NewRecorder()
	setupProductRouterWithAuth(h).ServeHTTP(w, req)

	assertHTTPStatus(t, w, http.StatusOK)
	if !publicCalled {
		t.Fatal("buyer public PDP must call GetPublicProduct")
	}
}

func TestGetProductDetailByID_SellerWithNoCurrentStore_FallsBackToRawAccountID(t *testing.T) {
	var gotAccountID int64
	mock := &mockProductServiceClient{
		GetProductFn: func(_ context.Context, in *productpb.GetProductRequest, _ ...grpc.CallOption) (*productpb.GetProductResponse, error) {
			gotAccountID = in.StoreId
			return &productpb.GetProductResponse{Code: 0, Data: &productpb.ProductDetail{Id: in.ProductId, Status: "ACTIVE"}}, nil
		},
	}
	h := &Holder{Product: grpcclient.NewProductClientForTest(mock), Store: noStoreResolverForTest()}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/public/products/prod-1", nil)
	req.Header.Set("X-Account-Id", "2600000001")
	req.Header.Set("X-Account-Type", "2")
	w := httptest.NewRecorder()
	setupProductRouterWithAuth(h).ServeHTTP(w, req)

	assertHTTPStatus(t, w, http.StatusOK)
	if gotAccountID != 2600000001 {
		t.Errorf("GetProductRequest.StoreId = %d, want raw fallback 2600000001", gotAccountID)
	}
}

func TestGetProductDetailByID_FavoriteAggregation(t *testing.T) {
	const pdpProductID = "9001"
	productMock := &mockProductServiceClient{
		GetPublicProductFn: func(_ context.Context, in *productpb.GetPublicProductRequest, _ ...grpc.CallOption) (*productpb.GetProductResponse, error) {
			return &productpb.GetProductResponse{
				Code: 0,
				Data: &productpb.ProductDetail{Id: pdpProductID, Status: "ACTIVE", PublicationState: "4012", Purchasable: true},
			}, nil
		},
	}

	t.Run("ResolvedBuyerIDForwarded", func(t *testing.T) {
		buyerMock := &mockBuyerServiceClient{
			CheckFavoriteFn: func(_ context.Context, in *buyerpb.CheckFavoriteRequest, _ ...grpc.CallOption) (*buyerpb.CheckFavoriteResponse, error) {
				if in.BuyerId != favoriteTestBuyerID {
					t.Errorf("CheckFavoriteRequest.BuyerId = %d, want resolved buyer_id %d (account_id %d must not be forwarded)", in.BuyerId, favoriteTestBuyerID, favoriteTestAccountID)
				}
				return &buyerpb.CheckFavoriteResponse{Code: 0, Favorited: true}, nil
			},
			BatchCheckRestockSubscriptionsFn: func(_ context.Context, in *buyerpb.BatchCheckRestockSubscriptionsRequest, _ ...grpc.CallOption) (*buyerpb.BatchCheckRestockSubscriptionsResponse, error) {
				if in.BuyerId != favoriteTestBuyerID {
					t.Errorf("BatchCheckRestockSubscriptionsRequest.BuyerId = %d, want resolved buyer_id %d (account_id %d must not be forwarded)", in.BuyerId, favoriteTestBuyerID, favoriteTestAccountID)
				}
				return &buyerpb.BatchCheckRestockSubscriptionsResponse{Code: 0, Subscribed: map[string]bool{pdpProductID: true}}, nil
			},
		}
		h := &Holder{
			Product: grpcclient.NewProductClientForTest(productMock),
			Buyer:   grpcclient.NewBuyerClientForTest(buyerMock),
			BuyerID: buyerResolverForTest(favoriteTestBuyerID),
		}
		req := httptest.NewRequest(http.MethodGet, "/api/v1/public/products/"+pdpProductID, nil)
		req.Header.Set("X-Account-Id", strconv.FormatInt(favoriteTestAccountID, 10))
		w := httptest.NewRecorder()
		setupProductRouterWithAuth(h).ServeHTTP(w, req)

		assertHTTPStatus(t, w, http.StatusOK)
		body := parseJSON(t, w.Body)
		assertCode(t, body, 0)
		data, ok := body["data"].(map[string]interface{})
		if !ok {
			t.Fatal("missing data field")
		}
		if data["isFavorited"] != true {
			t.Errorf("isFavorited = %v, want true", data["isFavorited"])
		}
		if data["isRestockSubscribed"] != true {
			t.Errorf("isRestockSubscribed = %v, want true (sibling goroutine unaffected)", data["isRestockSubscribed"])
		}
	})

	t.Run("NoCurrentBuyer_SkipsBothGracefully", func(t *testing.T) {
		favoriteCalled := false
		restockCalled := false
		buyerMock := &mockBuyerServiceClient{
			CheckFavoriteFn: func(context.Context, *buyerpb.CheckFavoriteRequest, ...grpc.CallOption) (*buyerpb.CheckFavoriteResponse, error) {
				favoriteCalled = true
				return &buyerpb.CheckFavoriteResponse{Code: 0, Favorited: true}, nil
			},
			BatchCheckRestockSubscriptionsFn: func(_ context.Context, _ *buyerpb.BatchCheckRestockSubscriptionsRequest, _ ...grpc.CallOption) (*buyerpb.BatchCheckRestockSubscriptionsResponse, error) {
				restockCalled = true
				return &buyerpb.BatchCheckRestockSubscriptionsResponse{Code: 0, Subscribed: map[string]bool{pdpProductID: true}}, nil
			},
		}
		h := &Holder{
			Product: grpcclient.NewProductClientForTest(productMock),
			Buyer:   grpcclient.NewBuyerClientForTest(buyerMock),
			BuyerID: noBuyerResolverForTest(),
		}
		req := httptest.NewRequest(http.MethodGet, "/api/v1/public/products/"+pdpProductID, nil)
		req.Header.Set("X-Account-Id", strconv.FormatInt(favoriteTestAccountID, 10))
		w := httptest.NewRecorder()
		setupProductRouterWithAuth(h).ServeHTTP(w, req)

		assertHTTPStatus(t, w, http.StatusOK)
		body := parseJSON(t, w.Body)
		assertCode(t, body, 0)
		data, ok := body["data"].(map[string]interface{})
		if !ok {
			t.Fatal("missing data field")
		}
		if data["isFavorited"] != false {
			t.Errorf("isFavorited = %v, want false (no current buyer stint)", data["isFavorited"])
		}
		if favoriteCalled {
			t.Error("CheckFavorite must not be called when the account has no current buyer stint")
		}
		if data["isRestockSubscribed"] != false {
			t.Errorf("isRestockSubscribed = %v, want false (no current buyer stint) — restock now shares the same resolved buyer_id as favorites", data["isRestockSubscribed"])
		}
		if restockCalled {
			t.Error("BatchCheckRestockSubscriptions must not be called when the account has no current buyer stint — it now shares the favorites resolution instead of resolving independently")
		}
	})
}

func TestGetProductDetailByID_NotFound(t *testing.T) {
	mock := &mockProductServiceClient{
		GetPublicProductFn: func(ctx context.Context, in *productpb.GetPublicProductRequest, opts ...grpc.CallOption) (*productpb.GetProductResponse, error) {
			return &productpb.GetProductResponse{
				Code:    404,
				Message: "product not found",
			}, nil
		},
	}
	h := &Holder{Product: grpcclient.NewProductClientForTest(mock)}
	router := setupProductRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/public/products/nonexistent", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assertHTTPStatus(t, w, http.StatusOK)
	resp := parseJSON(t, w.Body)
	assertCode(t, resp, 404)
}

func TestGetProductDetailByID_GrpcError(t *testing.T) {
	mock := &mockProductServiceClient{
		GetPublicProductFn: func(ctx context.Context, in *productpb.GetPublicProductRequest, opts ...grpc.CallOption) (*productpb.GetProductResponse, error) {
			return nil, fmt.Errorf("connection refused")
		},
	}
	h := &Holder{Product: grpcclient.NewProductClientForTest(mock)}
	router := setupProductRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/public/products/prod-1", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assertHTTPStatus(t, w, http.StatusServiceUnavailable)
	resp := parseJSON(t, w.Body)
	assertCode(t, resp, 503)
}

func TestGetProductRating_Success(t *testing.T) {
	mock := &mockProductServiceClient{
		GetPublicProductFn: func(ctx context.Context, in *productpb.GetPublicProductRequest, opts ...grpc.CallOption) (*productpb.GetProductResponse, error) {
			return &productpb.GetProductResponse{
				Code: 0,
				Data: &productpb.ProductDetail{
					Id:          "prod-1",
					Name:        "Apple",
					Status:      "ACTIVE",
					Rating:      "4.5",
					ReviewCount: "42",
				},
			}, nil
		},
	}
	h := &Holder{Product: grpcclient.NewProductClientForTest(mock)}
	router := setupProductRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/public/products/prod-1/rating", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assertHTTPStatus(t, w, http.StatusOK)
	resp := parseJSON(t, w.Body)
	assertCode(t, resp, 0)

	data, ok := resp["data"].(map[string]interface{})
	if !ok {
		t.Fatal("missing data field")
	}
	if data["rating"] != "4.5" {
		t.Errorf("rating = %v, want 4.5", data["rating"])
	}
	if data["reviewCount"] != "42" {
		t.Errorf("reviewCount = %v, want 42", data["reviewCount"])
	}
}

func purgeCacheRequest(t *testing.T, body string) *http.Request {
	t.Helper()
	return httptest.NewRequest(http.MethodDelete, "/api/v1/admin/products/cache", strings.NewReader(body))
}

func TestPurgeProductCache_ListScope_ResolvesAccountIDToCurrentSurrogate(t *testing.T) {
	var gotStoreID int64
	mock := &mockProductServiceClient{
		PurgeProductCacheFn: func(_ context.Context, in *productpb.PurgeProductCacheRequest, _ ...grpc.CallOption) (*productpb.PurgeProductCacheResponse, error) {
			gotStoreID = in.StoreId
			return &productpb.PurgeProductCacheResponse{Code: 0, Data: &productpb.PurgeCacheResult{Scope: in.Scope, PurgedKeys: "1"}}, nil
		},
	}
	h := &Holder{Product: grpcclient.NewProductClientForTest(mock), Store: storeResolverForTest(rekeyTestSurrogate)}
	router := setupProductRouter(h)

	req := purgeCacheRequest(t, `{"scope":"list","accountId":2600000001}`)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assertHTTPStatus(t, w, http.StatusOK)
	resp := parseJSON(t, w.Body)
	assertCode(t, resp, 0)
	if gotStoreID != rekeyTestSurrogate {
		t.Errorf("PurgeProductCacheRequest.StoreId = %d, want resolved surrogate %d", gotStoreID, rekeyTestSurrogate)
	}
}

func TestPurgeProductCache_ListScope_ZeroAccountID_SkipsResolver(t *testing.T) {
	var called bool
	mock := &mockProductServiceClient{
		PurgeProductCacheFn: func(_ context.Context, in *productpb.PurgeProductCacheRequest, _ ...grpc.CallOption) (*productpb.PurgeProductCacheResponse, error) {
			called = true
			if in.StoreId != 0 {
				t.Errorf("StoreId = %d, want 0", in.StoreId)
			}
			return &productpb.PurgeProductCacheResponse{Code: 0, Data: &productpb.PurgeCacheResult{Scope: in.Scope, PurgedKeys: "5"}}, nil
		},
	}
	h := &Holder{Product: grpcclient.NewProductClientForTest(mock), Store: resolverThatFailsTest(t)}
	router := setupProductRouter(h)

	req := purgeCacheRequest(t, `{"scope":"list"}`)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assertHTTPStatus(t, w, http.StatusOK)
	if !called {
		t.Error("product-service was never called")
	}
}

func TestPurgeProductCache_DetailScope_SkipsResolver(t *testing.T) {
	var gotProductID string
	mock := &mockProductServiceClient{
		PurgeProductCacheFn: func(_ context.Context, in *productpb.PurgeProductCacheRequest, _ ...grpc.CallOption) (*productpb.PurgeProductCacheResponse, error) {
			gotProductID = in.ProductId
			return &productpb.PurgeProductCacheResponse{Code: 0, Data: &productpb.PurgeCacheResult{Scope: in.Scope, PurgedKeys: "1"}}, nil
		},
	}
	h := &Holder{Product: grpcclient.NewProductClientForTest(mock), Store: resolverThatFailsTest(t)}
	router := setupProductRouter(h)

	req := purgeCacheRequest(t, `{"scope":"detail","productId":"prod-1"}`)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assertHTTPStatus(t, w, http.StatusOK)
	if gotProductID != "prod-1" {
		t.Errorf("PurgeProductCacheRequest.ProductId = %q, want prod-1", gotProductID)
	}
}

func TestPurgeProductCache_ListScope_NoCurrentSeller_ReturnsZeroPurged(t *testing.T) {
	mock := &mockProductServiceClient{
		PurgeProductCacheFn: func(context.Context, *productpb.PurgeProductCacheRequest, ...grpc.CallOption) (*productpb.PurgeProductCacheResponse, error) {
			t.Fatal("product-service must not be called when account has no current seller")
			return nil, nil
		},
	}
	h := &Holder{Product: grpcclient.NewProductClientForTest(mock), Store: noStoreResolverForTest()}
	router := setupProductRouter(h)

	req := purgeCacheRequest(t, `{"scope":"list","accountId":2600000001}`)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assertHTTPStatus(t, w, http.StatusOK)
	resp := parseJSON(t, w.Body)
	assertCode(t, resp, 0)
	data, ok := resp["data"].(map[string]interface{})
	if !ok {
		t.Fatal("missing data field")
	}
	if data["purgedKeys"] != "0" {
		t.Errorf("purgedKeys = %v, want 0", data["purgedKeys"])
	}
}

func setupCertificationRouter(h *Holder) *gin.Engine {
	r := gin.New()
	r.GET("/api/v1/app/products/certifications/verify", h.VerifyCertification)
	return r
}

func certificationRequest(certNo string) *http.Request {
	return certificationRequestWithType("3701", certNo)
}

func certificationRequestWithType(certType, certNo string) *http.Request {
	u := "/api/v1/app/products/certifications/verify?type=" + url.QueryEscape(certType) +
		"&cert_no=" + url.QueryEscape(certNo)
	return httptest.NewRequest(http.MethodGet, u, nil)
}

func TestVerifyCertification_RejectsNonWhitelistedCertNo(t *testing.T) {
	cases := []struct {
		name   string
		certNo string
	}{
		{"空白", "1-008 131005"},
		{"角括號", "1-008-131005<x>"},
		{"大括號", "abc{}"},
		{"直線", "abc|def"},
		{"caret", "abc^def"},
		{"裸百分號", "%41"},
		{"多塞查詢參數", "abc&api_key=stolen"},
		{"井字號", "abc#frag"},
		{"路徑分隔", "abc/def"},
		{"非 ASCII", "有機認證"},
		{"超出長度上限", strings.Repeat("A", certNoMaxLength+1)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			mock := &mockProductServiceClient{
				VerifyCertificationFn: func(context.Context, *productpb.VerifyCertificationRequest, ...grpc.CallOption) (*productpb.VerifyCertificationResponse, error) {
					called = true
					return &productpb.VerifyCertificationResponse{Code: 0, Exists: true}, nil
				},
			}
			h := &Holder{Product: grpcclient.NewProductClientForTest(mock)}
			w := httptest.NewRecorder()
			setupCertificationRouter(h).ServeHTTP(w, certificationRequest(tc.certNo))

			if called {
				t.Fatalf("cert_no %q 被送進 gRPC：外洩就發生在這一刻，回幾號都無關", tc.certNo)
			}
			assertHTTPStatus(t, w, http.StatusBadRequest)
			resp := parseJSON(t, w.Body)
			msg, _ := resp["message"].(string)
			if !strings.Contains(msg, "認證編號") {
				t.Errorf("message = %q, 應指出是認證編號這一欄", msg)
			}
		})
	}
}

func TestVerifyCertification_RejectsEmptyCertNo(t *testing.T) {
	called := false
	mock := &mockProductServiceClient{
		VerifyCertificationFn: func(context.Context, *productpb.VerifyCertificationRequest, ...grpc.CallOption) (*productpb.VerifyCertificationResponse, error) {
			called = true
			return nil, nil
		},
	}
	h := &Holder{Product: grpcclient.NewProductClientForTest(mock)}
	w := httptest.NewRecorder()
	setupCertificationRouter(h).ServeHTTP(w, httptest.NewRequest(http.MethodGet,
		"/api/v1/app/products/certifications/verify?type=3701&cert_no=", nil))

	if called {
		t.Fatal("空 cert_no 不該送進 gRPC")
	}
	assertHTTPStatus(t, w, http.StatusBadRequest)
}

func TestVerifyCertification_AcceptsWhitelistedCertNo(t *testing.T) {
	for _, certNo := range []string{
		"1-008-131005",
		"1-009-300022",
		"TAP-2025-0032",
		"CAS-2025-1234",
		"ALI-TEA-2026-015",
		"abc_123",
		"A",
		strings.Repeat("A", certNoMaxLength),
	} {
		t.Run(certNo, func(t *testing.T) {
			var got string
			mock := &mockProductServiceClient{
				VerifyCertificationFn: func(_ context.Context, in *productpb.VerifyCertificationRequest, _ ...grpc.CallOption) (*productpb.VerifyCertificationResponse, error) {
					got = in.CertNo
					return &productpb.VerifyCertificationResponse{Code: 0, Exists: true}, nil
				},
			}
			h := &Holder{Product: grpcclient.NewProductClientForTest(mock)}
			w := httptest.NewRecorder()
			setupCertificationRouter(h).ServeHTTP(w, certificationRequest(certNo))

			assertHTTPStatus(t, w, http.StatusOK)
			if got != certNo {
				t.Errorf("送進 gRPC 的 cert_no = %q, want %q", got, certNo)
			}
			resp := parseJSON(t, w.Body)
			assertCode(t, resp, 0)
		})
	}
}

func TestVerifyCertification_NonVerifiableTypeSkipsWhitelist(t *testing.T) {
	cases := []struct {
		name     string
		certType string
		certNo   string
	}{
		{"HACCP 帶空白", "3704", "HACCP 2026 DP 0047"},
		{"ISO 帶冒號", "3705", "ISO 22000:2018"},
		{"GMP 帶斜線", "3706", "GMP/2026/0031"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got string
			mock := &mockProductServiceClient{
				VerifyCertificationFn: func(_ context.Context, in *productpb.VerifyCertificationRequest, _ ...grpc.CallOption) (*productpb.VerifyCertificationResponse, error) {
					got = in.CertNo
					return &productpb.VerifyCertificationResponse{
						Code:    bizcode.CertTypeNotVerifiable,
						Message: "此認證類型暫不支援線上驗證",
					}, nil
				},
			}
			h := &Holder{Product: grpcclient.NewProductClientForTest(mock)}
			w := httptest.NewRecorder()
			setupCertificationRouter(h).ServeHTTP(w, certificationRequestWithType(tc.certType, tc.certNo))

			if got != tc.certNo {
				t.Fatalf("送進 gRPC 的 cert_no = %q, want %q（白名單不該擋下不可線上驗證的類型）", got, tc.certNo)
			}
			resp := parseJSON(t, w.Body)
			assertCode(t, resp, int(bizcode.CertTypeNotVerifiable))
			msg, _ := resp["message"].(string)
			if strings.Contains(msg, "格式不正確") {
				t.Errorf("message = %q, 不該是白名單的格式錯誤", msg)
			}
		})
	}
}
