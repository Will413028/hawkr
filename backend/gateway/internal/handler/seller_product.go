package handler

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/Will413028/hawkr/gateway/internal/response"
	"github.com/Will413028/hawkr/go-pkg/mediaurl"
	pb "github.com/Will413028/hawkr/go-pkg/proto/product"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type GalleryItem struct {
	AssetID  string `json:"assetId,omitempty"`
	ImageKey string `json:"imageKey,omitempty"`
	ImageURL string `json:"imageUrl"`
}

type SellerProductItem struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Rating       string        `json:"rating,omitempty"`
	Status       string        `json:"status"`
	CategoryID   string        `json:"categoryId,omitempty"`
	CategoryName string        `json:"categoryName,omitempty"`
	Origin       string        `json:"origin,omitempty"`
	Gallery      []GalleryItem `json:"gallery,omitempty"`
	PriceMin     string        `json:"priceMin,omitempty"`
	PriceMax     string        `json:"priceMax,omitempty"`
	ListPriceMin string        `json:"listPriceMin,omitempty"`
	ListPriceMax string        `json:"listPriceMax,omitempty"`
	SalePriceMin string        `json:"salePriceMin,omitempty"`
	SalePriceMax string        `json:"salePriceMax,omitempty"`
	CreatedAt    string        `json:"createdAt,omitempty"`
	OwnerID      string        `json:"ownerId,omitempty"`
	Hashtags     []HashtagItem `json:"hashtags,omitempty"`

	Stock           string                   `json:"stock"`
	SalesCount      string                   `json:"salesCount"`
	FavoriteCount   string                   `json:"favoriteCount"`
	DeliveryTemp    []string                 `json:"deliveryTemp,omitempty"`
	ShippingMethods []ShippingMethodResponse `json:"shippingMethods,omitempty"`

	ImageKey  string   `json:"imageKey,omitempty"`
	ImageURL  string   `json:"imageUrl,omitempty"`
	ImageKeys []string `json:"imageKeys,omitempty"`
	ImageUrls []string `json:"imageUrls,omitempty"`
}

type HashtagItem struct {
	Name         string `json:"name"`
	DisplayName  string `json:"displayName,omitempty"`
	ProductCount string `json:"productCount"`
}

func toHashtagItems(protoItems []*pb.HashtagItem) []HashtagItem {
	if len(protoItems) == 0 {
		return nil
	}
	out := make([]HashtagItem, 0, len(protoItems))
	for _, h := range protoItems {
		if h == nil {
			continue
		}
		out = append(out, HashtagItem{
			Name:         h.Name,
			DisplayName:  h.DisplayName,
			ProductCount: h.ProductCount,
		})
	}
	return out
}

func toCertificationItems(protoItems []*pb.Certification) []CertificationItem {
	if len(protoItems) == 0 {
		return nil
	}
	out := make([]CertificationItem, 0, len(protoItems))
	for _, c := range protoItems {
		if c == nil {
			continue
		}
		out = append(out, CertificationItem{
			Name:   c.Name,
			CertNo: c.CertNo,
		})
	}
	return out
}

type SellerProductListData struct {
	Total    string              `json:"total"`
	Page     string              `json:"page"`
	PageSize string              `json:"pageSize"`
	Products []SellerProductItem `json:"records"`
}

type CreateProductImageInput struct {
	ID          string `json:"id,omitempty"`
	StagedToken string `json:"stagedToken,omitempty"`
	AssetID     string `json:"assetId,omitempty"`
}

type CreateSkuInput struct {
	SkuName         string                      `json:"skuName" binding:"required"`
	Weight          string                      `json:"weight" binding:"required"`
	Unit            string                      `json:"unit" binding:"required"`
	Price           string                      `json:"price" binding:"required"`
	SalePrice       string                      `json:"salePrice,omitempty"`
	StockQty        string                      `json:"stockQty" binding:"required"`
	LengthCm        string                      `json:"lengthCm" binding:"required"`
	WidthCm         string                      `json:"widthCm" binding:"required"`
	HeightCm        string                      `json:"heightCm" binding:"required"`
	ShippingMethods []CreateShippingMethodInput `json:"shippingMethods,omitempty"`
}

type UpdateSkuInput struct {
	ID              string                      `json:"id,omitempty"`
	SkuName         string                      `json:"skuName,omitempty"`
	Weight          string                      `json:"weight" binding:"required"`
	Unit            string                      `json:"unit,omitempty"`
	Price           string                      `json:"price,omitempty"`
	SalePrice       string                      `json:"salePrice,omitempty"`
	StockQty        string                      `json:"stockQty,omitempty"`
	LengthCm        string                      `json:"lengthCm" binding:"required"`
	WidthCm         string                      `json:"widthCm" binding:"required"`
	HeightCm        string                      `json:"heightCm" binding:"required"`
	ShippingMethods []CreateShippingMethodInput `json:"shippingMethods,omitempty"`

	ExpectedVersion string `json:"expectedVersion,omitempty"`
}

type CreateShippingMethodInput struct {
	Type          string `json:"type"`
	FreeThreshold string `json:"freeThreshold"`
	FeePayer      string `json:"feePayer"`
}

type CreateCertificationInput struct {
	Name   string `json:"name"`
	CertNo string `json:"certNo"`
}

type ProductDescriptionInput struct {
	Version string                  `json:"version,omitempty"`
	Blocks  []DescriptionBlockInput `json:"blocks,omitempty"`
}

type DescriptionBlockInput struct {
	Type string `json:"type"`
	ID   string `json:"id,omitempty"`

	Runs    []InlineRunDTO         `json:"runs,omitempty"`
	Content string                 `json:"content,omitempty"`
	Style   map[string]interface{} `json:"style,omitempty"`

	TableJson string `json:"tableJson,omitempty"`

	ListJson string `json:"listJson,omitempty"`

	StagedToken string `json:"stagedToken,omitempty"`
	AssetID     string `json:"assetId,omitempty"`
	ImageKey    string `json:"imageKey,omitempty"`
	Width       string `json:"width,omitempty"`
	Height      string `json:"height,omitempty"`
	Alt         string `json:"alt,omitempty"`
}

type CreateProductRequest struct {
	Description    *ProductDescriptionInput  `json:"description,omitempty"`
	IdempotencyKey string                    `json:"idempotencyKey"`
	Name           string                    `json:"name" binding:"required"`
	CategoryID     string                    `json:"categoryId" binding:"required"`
	Origin         string                    `json:"origin,omitempty"`
	Images         []CreateProductImageInput `json:"images,omitempty"`

	Skus []CreateSkuInput `json:"skus" binding:"required,min=1,dive"`

	Certifications []CreateCertificationInput `json:"certifications,omitempty" binding:"omitempty,max=10"`
	Hashtags       []string                   `json:"hashtags,omitempty"`
}

type SellerProductMutationData struct {
	ProductDetailItem

	CertificationWarnings []CertificationWarningOutput `json:"certificationWarnings"`
}

type UpdateProductRequest struct {
	Description    *ProductDescriptionInput  `json:"description,omitempty"`
	IdempotencyKey string                    `json:"idempotencyKey,omitempty"`
	Name           string                    `json:"name,omitempty"`
	CategoryID     string                    `json:"categoryId,omitempty"`
	Origin         string                    `json:"origin,omitempty"`
	Status         string                    `json:"status,omitempty"`
	Images         []CreateProductImageInput `json:"images,omitempty"`

	Skus []UpdateSkuInput `json:"skus,omitempty" binding:"omitempty,dive"`

	Certifications []CreateCertificationInput `json:"certifications,omitempty" binding:"omitempty,max=10"`
	Hashtags       []string                   `json:"hashtags,omitempty"`
	UpdateHashtags bool                       `json:"updateHashtags,omitempty"`
}

func convertDescriptionInputToProto(mediaBase string, input *ProductDescriptionInput) (*pb.ProductDescription, error) {
	if input == nil {
		return nil, nil
	}

	blocks := make([]*pb.DescriptionBlock, 0, len(input.Blocks))
	for _, b := range input.Blocks {
		objectKey, err := resolveInputObjectKey(mediaBase, b.ImageKey, "", "public/")
		if err != nil {
			return nil, err
		}

		block := &pb.DescriptionBlock{
			Type:        b.Type,
			Id:          b.ID,
			Content:     b.Content,
			TableJson:   b.TableJson,
			ListJson:    b.ListJson,
			StagedToken: b.StagedToken,
			AssetId:     b.AssetID,
			ObjectKey:   objectKey,
			Width:       b.Width,
			Height:      b.Height,
			Alt:         b.Alt,
		}

		if len(b.Runs) > 0 {
			runs := make([]*pb.InlineRun, 0, len(b.Runs))
			for _, r := range b.Runs {
				runs = append(runs, &pb.InlineRun{
					Text:      r.Text,
					Bold:      r.Bold,
					Italic:    r.Italic,
					Underline: r.Underline,
					Color:     r.Color,
					Href:      r.Href,
				})
			}
			block.Runs = runs
		}

		if len(b.Style) > 0 {
			styleBytes, err := json.Marshal(b.Style)
			if err == nil {
				block.StyleJson = string(styleBytes)
			}
		}

		blocks = append(blocks, block)
	}

	return &pb.ProductDescription{
		Version: input.Version,
		Blocks:  blocks,
	}, nil
}

// @Summary      取得商家商品列表
// @Description  取得當前登入商家的商品列表，支援狀態篩選、分類篩選、關鍵字搜尋與分頁
// @Tags         商家商品 (Seller Product)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        status      query  string  false  "商品狀態（CodeMeta: 4001=草稿, 4002=審核中, 4003=未上架, 4004=已上架）"
// @Param        page        query  string  false  "頁碼（預設為 1）"
// @Param        page_size   query  string  false  "每頁筆數（預設為 20）"
// @Param        keyword     query  string  false  "搜尋關鍵字"
// @Param        category_id query  string  false  "第二層分類 ID（預設為 0，表示全部分類）"
// @Success      200  {object}  object{code=int,data=SellerProductListData}
// @Failure      400  {object}  object{code=int,message=string}
// @Failure      403  {object}  object{code=int,message=string}
// @Failure      404  {object}  object{code=int,message=string}
// @Router       /app/products [get]
func (h *Holder) ListSellerProducts(c *gin.Context) {
	storeID, ok := h.resolveStoreID(c)
	if !ok {
		return
	}

	page := c.DefaultQuery("page", defaultPageStr)
	size := c.DefaultQuery("page_size", defaultPageSizeStr)
	status := c.DefaultQuery("status", "")
	categoryID := c.DefaultQuery("category_id", "0")
	keyword := c.DefaultQuery("keyword", "")
	hashtags := parseHashtagsQuery(c.DefaultQuery("hashtags", ""))
	matchAll := strings.EqualFold(c.DefaultQuery("match", "any"), "all")

	resp, err := h.Product.ListSellerProductsWithHashtags(c.Request.Context(), storeID, page, size, status, categoryID, keyword, hashtags, matchAll)
	if err != nil {
		zap.S().Infof("Failed to get merchant products: %v", err)
		response.GrpcDomainErr(c, "product", err)
		return
	}

	if resp.Code != 0 {
		response.GrpcResult(c, resp.Code, resp.Message, nil)
		return
	}

	base := h.MediaBaseURL
	products := make([]SellerProductItem, 0, len(resp.Products))
	for _, p := range resp.Products {
		gallery := make([]GalleryItem, 0, len(p.Gallery))
		for _, g := range p.Gallery {
			gallery = append(gallery, GalleryItem{
				AssetID:  g.AssetId,
				ImageKey: g.ObjectKey,
				ImageURL: mediaurl.BuildURL(base, g.ObjectKey),
			})
		}

		shippingMethods := make([]ShippingMethodResponse, 0, len(p.ShippingMethods))
		for _, sm := range p.ShippingMethods {
			shippingMethods = append(shippingMethods, ShippingMethodResponse{
				Type:          sm.Type,
				Temperature:   sm.Temperature,
				FreeThreshold: sm.FreeThreshold,
				FeePayer:      sm.FeePayer,
			})
		}

		products = append(products, SellerProductItem{
			ID:              p.Id,
			Name:            p.Name,
			Rating:          p.Rating,
			Status:          p.Status,
			CategoryID:      p.CategoryId,
			CategoryName:    p.CategoryName,
			Origin:          p.Origin,
			Gallery:         gallery,
			PriceMin:        p.PriceMin,
			PriceMax:        p.PriceMax,
			ListPriceMin:    p.ListPriceMin,
			ListPriceMax:    p.ListPriceMax,
			SalePriceMin:    p.SalePriceMin,
			SalePriceMax:    p.SalePriceMax,
			CreatedAt:       p.CreatedAt,
			OwnerID:         p.StoreId,
			Hashtags:        toHashtagItems(p.Hashtags),
			Stock:           p.StockQty,
			SalesCount:      p.SalesCount,
			FavoriteCount:   p.FavoriteCount,
			DeliveryTemp:    p.DeliveryTemp,
			ShippingMethods: shippingMethods,
			ImageKey:        p.ImageKey,
			ImageURL:        mediaurl.BuildURL(base, p.ImageKey),
			ImageKeys:       p.ImageKeys,
			ImageUrls:       buildMediaURLs(base, p.ImageKeys),
		})
	}

	response.OK(c, SellerProductListData{
		Products: products,
		Total:    resp.Total,
		Page:     resp.Page,
		PageSize: resp.PageSize,
	})
}

// @Summary      建立商品
// @Description  為當前登入商家建立新商品，包含名稱、分類、描述、圖片、規格、產地、認證等資訊
// @Tags         商家商品 (Seller Product)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request  body  CreateProductRequest  true  "建立商品請求"
// @Success      200  {object}  object{code=int,data=SellerProductMutationData}
// @Failure      400  {object}  object{code=int,message=string}
// @Failure      403  {object}  object{code=int,message=string}
// @Router       /app/products [post]
func (h *Holder) CreateSellerProduct(c *gin.Context) {
	storeID, ok := h.resolveStoreID(c)
	if !ok {
		return
	}

	var req CreateProductRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request: "+err.Error())
		return
	}

	if req.IdempotencyKey == "" {
		response.BadRequest(c, "idempotencyKey 為必填欄位")
		return
	}
	idempotencyKey := req.IdempotencyKey

	images := make([]*pb.ProductImage, 0, len(req.Images))
	for _, img := range req.Images {
		images = append(images, &pb.ProductImage{
			Id:          img.ID,
			StagedToken: img.StagedToken,
			AssetId:     img.AssetID,
		})
	}

	skus := make([]*pb.ProductSku, 0, len(req.Skus))
	for _, v := range req.Skus {
		skuShippingMethods := make([]*pb.ShippingMethod, 0, len(v.ShippingMethods))
		for _, sm := range v.ShippingMethods {
			skuShippingMethods = append(skuShippingMethods, &pb.ShippingMethod{
				Type:          sm.Type,
				Temperature:   ambientShippingTemperature,
				FreeThreshold: sm.FreeThreshold,
				FeePayer:      sm.FeePayer,
			})
		}
		skus = append(skus, &pb.ProductSku{
			SkuName:         v.SkuName,
			Weight:          v.Weight,
			Unit:            v.Unit,
			Price:           v.Price,
			SalePrice:       v.SalePrice,
			StockQty:        v.StockQty,
			LengthCm:        v.LengthCm,
			WidthCm:         v.WidthCm,
			HeightCm:        v.HeightCm,
			ShippingMethods: skuShippingMethods,
		})
	}

	certifications := make([]*pb.Certification, 0, len(req.Certifications))
	for _, cert := range req.Certifications {
		certifications = append(certifications, &pb.Certification{
			Name:   cert.Name,
			CertNo: cert.CertNo,
		})
	}
	certifications, certWarnings := filterCertificationInputs(c, certifications, "", int64(storeID))

	description, err := convertDescriptionInputToProto(h.MediaBaseURL, req.Description)
	if err != nil {
		response.BadRequest(c, "invalid description image: "+err.Error())
		return
	}

	grpcReq := &pb.CreateProductRequest{
		IdempotencyKey: idempotencyKey,
		Name:           req.Name,
		CategoryId:     req.CategoryID,
		Description:    description,
		Images:         images,
		Skus:           skus,
		StoreId:        int64(storeID),
		Origin:         req.Origin,
		Certifications: certifications,
		Hashtags:       req.Hashtags,
	}

	resp, err := h.Product.CreateProduct(c.Request.Context(), grpcReq)
	if err != nil {
		zap.S().Infof("Failed to create product: %v", err)
		response.GrpcDomainErr(c, "product", err)
		return
	}

	if resp.Code != 0 {
		response.GrpcResult(c, resp.Code, resp.Message, nil)
		return
	}

	response.OK(c, SellerProductMutationData{
		ProductDetailItem:     convertToProductDetail(h.MediaBaseURL, resp.Data),
		CertificationWarnings: mergeCertificationWarnings(certWarnings, resp.GetCertificationWarnings()),
	})
}

// @Summary      更新商品
// @Description  更新指定商品的資訊，包含名稱、分類、描述、圖片、規格、產地、認證、狀態等欄位
// @Tags         商家商品 (Seller Product)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        pid      path  string              true  "商品 ID（UUID）"
// @Param        request  body  UpdateProductRequest true  "更新商品請求"
// @Success      200  {object}  object{code=int,data=SellerProductMutationData}
// @Failure      400  {object}  object{code=int,message=string}
// @Failure      403  {object}  object{code=int,message=string}
// @Failure      404  {object}  object{code=int,message=string}
// @Router       /app/products/{id} [put]
func (h *Holder) UpdateSellerProduct(c *gin.Context) {
	storeID, ok := h.resolveStoreID(c)
	if !ok {
		return
	}

	productID := c.Param("product_id")
	if productID == "" {
		productID = c.Param("id")
	}
	if productID == "" {
		response.BadRequest(c, "invalid product id")
		return
	}

	var req UpdateProductRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request: "+err.Error())
		return
	}

	if req.IdempotencyKey == "" {
		response.BadRequest(c, "idempotencyKey 為必填欄位")
		return
	}
	idempotencyKey := req.IdempotencyKey

	images := make([]*pb.ProductImage, 0, len(req.Images))
	for _, img := range req.Images {
		images = append(images, &pb.ProductImage{
			Id:          img.ID,
			StagedToken: img.StagedToken,
			AssetId:     img.AssetID,
		})
	}

	skus := make([]*pb.ProductSku, 0, len(req.Skus))
	for _, v := range req.Skus {
		skuShippingMethods := make([]*pb.ShippingMethod, 0, len(v.ShippingMethods))
		for _, sm := range v.ShippingMethods {
			skuShippingMethods = append(skuShippingMethods, &pb.ShippingMethod{
				Type:          sm.Type,
				Temperature:   ambientShippingTemperature,
				FreeThreshold: sm.FreeThreshold,
				FeePayer:      sm.FeePayer,
			})
		}
		skus = append(skus, &pb.ProductSku{
			Id:              v.ID,
			SkuName:         v.SkuName,
			Weight:          v.Weight,
			Unit:            v.Unit,
			Price:           v.Price,
			SalePrice:       v.SalePrice,
			StockQty:        v.StockQty,
			LengthCm:        v.LengthCm,
			WidthCm:         v.WidthCm,
			HeightCm:        v.HeightCm,
			ShippingMethods: skuShippingMethods,
			ExpectedVersion: v.ExpectedVersion,
		})
	}

	certifications := make([]*pb.Certification, 0, len(req.Certifications))
	for _, cert := range req.Certifications {
		certifications = append(certifications, &pb.Certification{
			Name:   cert.Name,
			CertNo: cert.CertNo,
		})
	}
	certifications, certWarnings := filterCertificationInputs(c, certifications, productID, int64(storeID))

	description, err := convertDescriptionInputToProto(h.MediaBaseURL, req.Description)
	if err != nil {
		response.BadRequest(c, "invalid description image: "+err.Error())
		return
	}

	grpcReq := &pb.UpdateProductRequest{
		IdempotencyKey:       idempotencyKey,
		ProductId:            productID,
		StoreId:              int64(storeID),
		Name:                 req.Name,
		CategoryId:           req.CategoryID,
		Description:          description,
		Images:               images,
		Skus:                 skus,
		Origin:               req.Origin,
		Certifications:       certifications,
		UpdateCertifications: req.Certifications != nil,
		Status:               req.Status,
		Hashtags:             req.Hashtags,
		UpdateHashtags:       req.UpdateHashtags,
	}

	resp, err := h.Product.UpdateProduct(c.Request.Context(), grpcReq)
	if err != nil {
		zap.S().Infof("Failed to update product: %v", err)
		response.GrpcDomainErr(c, "product", err)
		return
	}

	if resp.Code != 0 {
		response.GrpcResult(c, resp.Code, resp.Message, nil)
		return
	}

	response.OK(c, SellerProductMutationData{
		ProductDetailItem:     convertToProductDetail(h.MediaBaseURL, resp.Data),
		CertificationWarnings: mergeCertificationWarnings(certWarnings, resp.GetCertificationWarnings()),
	})
}

// @Summary      取得商品編輯詳情
// @Description  取得指定商品的完整詳情，供商家編輯使用。僅限商品擁有者存取
// @Tags         商家商品 (Seller Product)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        pid  path  string  true  "商品 ID（UUID）"
// @Success      200  {object}  object{code=int,data=ProductDetailItem}
// @Failure      400  {object}  object{code=int,message=string}
// @Failure      403  {object}  object{code=int,message=string}
// @Failure      404  {object}  object{code=int,message=string}
// @Router       /app/products/{id} [get]
func (h *Holder) GetSellerProductDetail(c *gin.Context) {
	accountID, ok := getAccountID(c)
	if !ok {
		response.Forbidden(c, "seller access required")
		return
	}
	storeID, ok := h.resolveStoreIDFor(c, accountID)
	if !ok {
		return
	}

	productID := c.Param("product_id")
	if productID == "" {
		productID = c.Param("id")
	}
	if productID == "" {
		response.BadRequest(c, "invalid product id")
		return
	}

	resp, err := h.Product.GetProduct(c.Request.Context(), productID, int64(storeID))
	if err != nil {
		zap.S().Infof("Failed to get product detail: %v", err)
		response.GrpcDomainErr(c, "product", err)
		return
	}

	if resp.Code != 0 {
		response.GrpcResult(c, resp.Code, resp.Message, nil)
		return
	}
	if resp.Data.CreatedBy != strconv.FormatInt(int64(storeID), 10) {
		response.Forbidden(c, "not authorized to access this product")
		return
	}

	response.OK(c, convertToProductDetail(h.MediaBaseURL, resp.Data))
}

// @Summary      刪除商品（軟刪除）
// @Description  賣家刪除自己的商品，僅草稿(status=4001)或未上架(status=4003)狀態可刪除，操作為軟刪除（設定 deleted_at）
// @Tags         商家商品 (Seller Product)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id  path  string  true  "商品 ID"
// @Success      200  {object}  object{code=int,message=string}
// @Failure      400  {object}  object{code=int,message=string}
// @Failure      403  {object}  object{code=int,message=string}
// @Failure      404  {object}  object{code=int,message=string}
// @Router       /app/products/{id} [delete]
func (h *Holder) DeleteSellerProduct(c *gin.Context) {
	accountID, ok := getAccountID(c)
	if !ok {
		response.Forbidden(c, "seller access required")
		return
	}
	storeID, ok := h.resolveStoreIDFor(c, accountID)
	if !ok {
		return
	}

	productID := c.Param("id")
	if productID == "" {
		response.BadRequest(c, "invalid product id")
		return
	}

	resp, err := h.Product.DeleteProduct(c.Request.Context(), productID, storeID)
	if err != nil {
		zap.S().Infof("Failed to delete product: %v", err)
		response.GrpcDomainErr(c, "product", err)
		return
	}

	if resp.Code != 0 {
		response.GrpcResult(c, resp.Code, resp.Message, nil)
		return
	}

	response.OK(c, nil)
}

type UpdateSellerProductStatusRequest struct {
	Status string `json:"status" binding:"required"`
}

// @Summary      賣家更新商品狀態
// @Description  賣家更新自己商品的狀態（上架/下架）。允許轉換：草稿→上架、上架→下架、下架→上架。審核中的商品不可操作
// @Tags         商家商品 (Seller Product)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      string                               true  "商品 ID"
// @Param        request  body      UpdateSellerProductStatusRequest      true  "更新商品狀態請求（status: 4003=下架, 4004=上架）"
// @Success      200      {object}  object{code=int,message=string}
// @Failure      400      {object}  object{code=int,message=string}
// @Failure      403      {object}  object{code=int,message=string}
// @Failure      404      {object}  object{code=int,message=string}
// @Router       /app/products/{id}/status [put]
func (h *Holder) UpdateSellerProductStatus(c *gin.Context) {
	accountID, ok := getAccountID(c)
	if !ok {
		response.Forbidden(c, "seller access required")
		return
	}
	storeID, ok := h.resolveStoreIDFor(c, accountID)
	if !ok {
		return
	}

	productID := c.Param("id")
	if productID == "" {
		response.BadRequest(c, "invalid product id")
		return
	}

	var req UpdateSellerProductStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request: "+err.Error())
		return
	}

	resp, err := h.Product.UpdateSellerProductStatus(c.Request.Context(), productID, storeID, req.Status)
	if err != nil {
		response.GrpcDomainErr(c, "product", err)
		return
	}

	if resp.Code != 0 {
		response.GrpcResult(c, resp.Code, resp.Message, nil)
		return
	}

	response.OK(c, nil)
}
