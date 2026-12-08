package handler

import (
	"strconv"

	"github.com/Will413028/hawkr/gateway/internal/response"
	"github.com/Will413028/hawkr/go-pkg/identity"
	pkglogger "github.com/Will413028/hawkr/go-pkg/logger"
	"github.com/Will413028/hawkr/go-pkg/mediaurl"
	pb "github.com/Will413028/hawkr/go-pkg/proto/product"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type ProductHitData struct {
	ID           string              `json:"id"`
	Name         string              `json:"name"`
	Rating       string              `json:"rating,omitempty"`
	Status       string              `json:"status,omitempty"`
	CategoryID   string              `json:"categoryId,omitempty"`
	CategoryName string              `json:"categoryName,omitempty"`
	Origin       string              `json:"origin,omitempty"`
	Gallery      []PublicGalleryItem `json:"gallery,omitempty"`
	PriceMin     string              `json:"priceMin,omitempty"`
	PriceMax     string              `json:"priceMax,omitempty"`
	CreatedAt    string              `json:"createdAt,omitempty"`
	ReviewCount  string              `json:"reviewCount,omitempty"`
	StoreID      string              `json:"storeId,omitempty"`
	ImageKey     string              `json:"imageKey,omitempty"`
	ImageURL     string              `json:"imageUrl,omitempty"`
	ImageKeys    []string            `json:"imageKeys,omitempty"`
	ImageUrls    []string            `json:"imageUrls,omitempty"`

	Stock           string                   `json:"stock"`
	SalesCount      string                   `json:"salesCount,omitempty"`
	FavoriteCount   string                   `json:"favoriteCount"`
	DeliveryTemp    []string                 `json:"deliveryTemp,omitempty"`
	ShippingMethods []ShippingMethodResponse `json:"shippingMethods,omitempty"`

	Seller        *SellerInfoItem `json:"seller,omitempty"`
	SellerName    string          `json:"sellerName,omitempty"`
	SellerLogoKey string          `json:"sellerLogoKey,omitempty"`
	SellerLogoUrl string          `json:"sellerLogoUrl,omitempty"`

	IsRestockSubscribed bool `json:"isRestockSubscribed"`
}

type SearchResultData struct {
	Products   []ProductHitData `json:"records"`
	Total      string           `json:"total"`
	Page       string           `json:"page"`
	PageSize   string           `json:"pageSize"`
	TotalPages string           `json:"totalPages"`
}

func mapSortToProduct(sortBy, sortOrder string) string {
	switch sortBy {
	case "price":
		if sortOrder == "asc" {
			return "price_min"
		}
		return "price_max"
	case "price_asc":
		return "price_min"
	case "price_desc":
		return "price_max"
	case "created_at":
		return "created_at"
	default:
		return ""
	}
}

// @Summary      商品搜尋
// @Description  關鍵字 + 分類 + 排序商品搜尋（轉 product-service.GetPublicProductList）
// @Tags         搜尋 (Search)
// @Produce      json
// @Param        q            query  string   false  "搜尋關鍵字（別名 keyword）"
// @Param        keyword      query  string   false  "搜尋關鍵字（別名 q）"
// @Param        category_id  query  string   false  "分類 ID"
// @Param        sort_by      query  string   false  "排序欄位（price / price_asc / price_desc / created_at；其他值退化為 created_at DESC）"
// @Param        sort_order   query  string   false  "排序方向（asc 或 desc，預設 desc）"
// @Param        page         query  int      false  "頁碼（預設為 1）"
// @Param        page_size    query  int      false  "每頁筆數（預設為 20）"
// @Success      200  {object}  object{code=int,data=SearchResultData}
// @Router /public/search/products [get]
func (h *Holder) SearchProductsViaES(c *gin.Context) {
	keyword := c.Query("keyword")
	if keyword == "" {
		keyword = c.Query("q")
	}
	categoryID := c.DefaultQuery("category_id", "0")
	page := c.DefaultQuery("page", defaultPageStr)
	size := c.DefaultQuery("page_size", defaultPageSizeStr)
	sort := mapSortToProduct(c.Query("sort_by"), c.DefaultQuery("sort_order", "desc"))

	resp, err := h.Product.GetPublicProductList(c.Request.Context(), categoryID, keyword, page, size, sort)
	if err != nil {
		response.GrpcErr(c, "product", err)
		return
	}
	if resp.Code != 0 {
		response.GrpcResult(c, resp.Code, resp.Message, nil)
		return
	}

	result := buildSearchResult(h.MediaBaseURL, resp)

	accountID := getOptionalAccountID(c)
	if accountID != 0 && len(result.Products) > 0 {
		ids := make([]string, 0, len(result.Products))
		idx := make(map[string]int, len(result.Products))
		for i, p := range result.Products {
			ids = append(ids, p.ID)
			idx[p.ID] = i
		}
		if buyerID, berr := h.BuyerID.CurrentBuyerID(c.Request.Context(), identity.AccountID(accountID)); berr != nil {
			pkglogger.Debug(c.Request.Context(), "Failed to resolve buyer id for restock subscription aggregation", zap.Error(berr))
		} else {
			h.applyRestockSubscribed(c.Request.Context(), int64(buyerID), ids, func(pid string, subscribed bool) {
				if i, ok := idx[pid]; ok {
					result.Products[i].IsRestockSubscribed = subscribed
				}
			})
		}
	}

	response.OK(c, result)
}

// @Summary      搜尋建議
// @Description  依輸入前綴回傳商品名稱建議
// @Tags         搜尋 (Search)
// @Produce      json
// @Param        q      query  string  false  "搜尋前綴（別名 prefix）"
// @Param        prefix query  string  false  "搜尋前綴（別名 q）"
// @Param        limit  query  int     false  "回傳筆數上限（預設為 10）"
// @Success      200  {object}  object{code=int,data=object{suggestions=[]string}}
// @Router /public/search/suggest [get]
func (h *Holder) GetSearchSuggestions(c *gin.Context) {
	prefix := c.Query("q")
	if prefix == "" {
		prefix = c.Query("prefix")
	}
	if prefix == "" {
		response.OK(c, map[string]interface{}{"suggestions": []string{}})
		return
	}
	limit, _ := strconv.ParseInt(c.DefaultQuery("limit", strconv.Itoa(defaultLimit)), 10, 32)
	if limit <= 0 {
		limit = defaultLimit
	}

	resp, err := h.Product.GetPublicProductList(c.Request.Context(), "0", prefix,
		"1", strconv.FormatInt(limit, 10), "")
	if err != nil {
		pkglogger.Debug(c.Request.Context(), "Suggestions: product list failed", zap.Error(err))
		response.OK(c, map[string]interface{}{"suggestions": []string{}})
		return
	}

	suggestions := make([]string, 0, len(resp.Products))
	seen := make(map[string]struct{}, len(resp.Products))
	for _, p := range resp.Products {
		if p.Name == "" {
			continue
		}
		if _, ok := seen[p.Name]; ok {
			continue
		}
		seen[p.Name] = struct{}{}
		suggestions = append(suggestions, p.Name)
	}

	response.OK(c, map[string]interface{}{"suggestions": suggestions})
}

func buildSearchResult(base string, resp *pb.GetProductListResponse) SearchResultData {
	products := make([]ProductHitData, 0, len(resp.Products))
	for _, p := range resp.Products {
		item := ProductHitData{
			ID:              p.Id,
			Name:            p.Name,
			Rating:          p.Rating,
			Status:          p.Status,
			CategoryID:      p.CategoryId,
			CategoryName:    p.CategoryName,
			Origin:          p.Origin,
			PriceMin:        p.PriceMin,
			PriceMax:        p.PriceMax,
			CreatedAt:       p.CreatedAt,
			ReviewCount:     p.ReviewCount,
			StoreID:         p.StoreId,
			ImageKey:        p.ImageKey,
			ImageURL:        mediaurl.BuildURL(base, p.ImageKey),
			ImageKeys:       p.ImageKeys,
			ImageUrls:       buildMediaURLs(base, p.ImageKeys),
			Stock:           p.StockQty,
			SalesCount:      p.SalesCount,
			FavoriteCount:   p.FavoriteCount,
			DeliveryTemp:    nilSafeSlice(p.DeliveryTemp),
			ShippingMethods: toShippingMethodResponses(p.ShippingMethods),
		}
		if len(p.Gallery) > 0 {
			gallery := make([]PublicGalleryItem, 0, len(p.Gallery))
			for _, g := range p.Gallery {
				gallery = append(gallery, PublicGalleryItem{
					ImageKey: g.ObjectKey,
					ImageURL: mediaurl.BuildURL(base, g.ObjectKey),
				})
			}
			item.Gallery = gallery
		}

		if p.Seller != nil {
			item.Seller = buildSellerInfoItem(base, p.Seller)
			item.SellerName, item.SellerLogoKey, item.SellerLogoUrl = flatSellerFields(item.Seller)
		}

		products = append(products, item)
	}

	total, _ := strconv.ParseInt(resp.Total, 10, 64)
	page64, _ := strconv.ParseInt(resp.Page, 10, 32)
	pageSize64, _ := strconv.ParseInt(resp.PageSize, 10, 32)
	var totalPages int64
	if pageSize64 > 0 {
		totalPages = (total + pageSize64 - 1) / pageSize64
	}

	return SearchResultData{
		Products:   products,
		Total:      strconv.FormatInt(total, 10),
		Page:       strconv.FormatInt(page64, 10),
		PageSize:   strconv.FormatInt(pageSize64, 10),
		TotalPages: strconv.FormatInt(totalPages, 10),
	}
}
