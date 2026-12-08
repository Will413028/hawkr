package handler

import (
	"errors"
	"strconv"

	"github.com/Will413028/hawkr/gateway/internal/buyerid"
	"github.com/Will413028/hawkr/gateway/internal/response"
	"github.com/Will413028/hawkr/go-pkg/identity"
	"github.com/Will413028/hawkr/go-pkg/mediaurl"
	pb "github.com/Will413028/hawkr/go-pkg/proto/cart"
	"github.com/gin-gonic/gin"
)

type AddToCartRequest struct {
	GuestID  string `json:"guestId"`
	SkuID    string `json:"skuId" binding:"required"`
	Quantity string `json:"quantity" binding:"required"`
}

type SetItemQuantityRequest struct {
	GuestID  string `json:"guestId"`
	Quantity string `json:"quantity" binding:"required"`
}

type MergeCartResponseData struct {
	RemovedSelfOwnedCount string `json:"removedSelfOwnedCount"`
}

type MergeCartRequest struct {
	GuestID string `json:"guestId" binding:"required"`
}

type CartModifyResponse struct {
	TotalItems string `json:"totalItems"`
}

type CartListResponse struct {
	EstimatedTotalAmount string              `json:"estimatedTotalAmount"`
	TotalItems           string              `json:"totalItems"`
	Groups               []CartGroupResponse `json:"groups"`
}

type CartGroupResponse struct {
	StoreId        string             `json:"storeId"`
	SellerName     string             `json:"sellerName"`
	LogoKey        string             `json:"logoKey"`
	LogoUrl        string             `json:"logoUrl"`
	SellerCity     string             `json:"sellerCity"`
	SellerDistrict string             `json:"sellerDistrict"`
	StoreCode      string             `json:"storeCode"`
	Items          []CartItemResponse `json:"items"`
}

type CartItemResponse struct {
	SkuId             string   `json:"skuId"`
	Quantity          string   `json:"quantity"`
	Name              string   `json:"name"`
	Price             string   `json:"price"`
	ListPrice         string   `json:"listPrice,omitempty"`
	Status            string   `json:"status"`
	ProductId         string   `json:"productId"`
	SpecName          string   `json:"specName"`
	ImageKey          string   `json:"imageKey"`
	ImageUrl          string   `json:"imageUrl"`
	StockQty          string   `json:"stockQty"`
	DeliveryTemps     []string `json:"deliveryTemps"`
	Purchasable       bool     `json:"purchasable"`
	UnavailableReason string   `json:"unavailableReason,omitempty"`
}

func getOptionalAccountID(c *gin.Context) int64 {
	accountIDRaw, exists := c.Get("accountId")
	if !exists {
		return 0
	}
	accountID, ok := accountIDRaw.(int64)
	if !ok {
		return 0
	}
	return accountID
}

func (h *Holder) resolveCartBuyerID(c *gin.Context, accountID int64) (int64, bool) {
	if accountID == 0 {
		return 0, true
	}
	resolved, err := h.BuyerID.CurrentBuyerID(c.Request.Context(), identity.AccountID(accountID))
	if err != nil {
		if errors.Is(err, buyerid.ErrNoCurrentBuyer) {
			return accountID, true
		}
		response.GrpcErr(c, "buyer", err)
		return 0, false
	}
	return int64(resolved), true
}

// @Summary      加入購物車
// @Description  將指定 SKU 加入購物車，支援訪客（需提供 guestId）及登入會員
// @Tags         購物車 (Cart)
// @Accept       json
// @Produce      json
// @Param        request  body  AddToCartRequest  true  "加入購物車請求（訪客需提供 guestId）"
// @Success      200  {object}  object{code=int,data=CartModifyResponse}
// @Failure      400  {object}  object{code=int,message=string}
// @Failure      404  {object}  object{code=int,message=string}
// @Router       /public/carts/items [post]
func (h *Holder) AddToCart(c *gin.Context) {
	accountID := getOptionalAccountID(c)
	buyerID, ok := h.resolveCartBuyerID(c, accountID)
	if !ok {
		return
	}

	var req struct {
		GuestID  string `json:"guestId"`
		SkuID    string `json:"skuId" binding:"required"`
		Quantity string `json:"quantity" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}

	if buyerID == 0 && req.GuestID == "" {
		response.BadRequest(c, "guest_id is required for guest user")
		return
	}

	grpcReq := &pb.AddItemRequest{
		GuestId:  req.GuestID,
		SkuId:    req.SkuID,
		Quantity: req.Quantity,
	}

	resp, err := h.Cart.AddItem(c.Request.Context(), buyerID, grpcReq)
	if err != nil {
		response.GrpcErr(c, "cart", err)
		return
	}

	response.GrpcResult(c, resp.Code, resp.Message, gin.H{
		"totalItems": resp.TotalItems,
	})
}

// @Summary      查詢購物車內容
// @Description  取得購物車商品列表，依賣家分組顯示。支援訪客（需提供 guest_id）及登入會員
// @Tags         購物車 (Cart)
// @Accept       json
// @Produce      json
// @Param        guest_id  query  string  false  "訪客 ID（訪客必填）"
// @Success      200  {object}  object{code=int,data=CartListResponse}
// @Failure      400  {object}  object{code=int,message=string}
// @Router       /public/carts [get]
func (h *Holder) GetCartList(c *gin.Context) {
	accountID := getOptionalAccountID(c)
	buyerID, ok := h.resolveCartBuyerID(c, accountID)
	if !ok {
		return
	}
	guestID := c.Query("guest_id")

	if buyerID == 0 && guestID == "" {
		response.BadRequest(c, "guest_id is required for guest user")
		return
	}

	grpcReq := &pb.GetCartRequest{
		GuestId: guestID,
	}

	resp, err := h.Cart.GetCart(c.Request.Context(), buyerID, grpcReq)
	if err != nil {
		response.GrpcErr(c, "cart", err)
		return
	}

	base := h.MediaBaseURL
	groups := make([]CartGroupResponse, 0, len(resp.Groups))
	for _, g := range resp.Groups {
		items := make([]CartItemResponse, 0, len(g.Items))
		for _, item := range g.Items {
			items = append(items, CartItemResponse{
				SkuId:             item.SkuId,
				Quantity:          item.Quantity,
				Name:              item.Name,
				Price:             item.Price,
				ListPrice:         item.ListPrice,
				Status:            item.Status,
				ProductId:         item.ProductId,
				SpecName:          item.SpecName,
				ImageKey:          item.ImageKey,
				ImageUrl:          mediaurl.BuildURL(base, item.ImageKey),
				StockQty:          item.StockQty,
				DeliveryTemps:     item.DeliveryTemps,
				Purchasable:       item.Purchasable,
				UnavailableReason: item.UnavailableReason,
			})
		}
		groups = append(groups, CartGroupResponse{
			StoreId:        g.StoreId,
			SellerName:     g.SellerName,
			LogoKey:        g.LogoKey,
			LogoUrl:        mediaurl.BuildURL(base, g.LogoKey),
			SellerCity:     g.SellerCity,
			SellerDistrict: g.SellerDistrict,
			StoreCode:      g.StoreCode,
			Items:          items,
		})
	}

	response.OK(c, CartListResponse{
		Groups:               groups,
		EstimatedTotalAmount: resp.EstimatedTotalAmount,
		TotalItems:           resp.TotalItems,
	})
}

// @Summary      設定購物車商品數量
// @Description  更新購物車中指定 SKU 的數量，設為 0 等同刪除該商品。支援訪客（需提供 guestId）及登入會員
// @Tags         購物車 (Cart)
// @Accept       json
// @Produce      json
// @Param        sku_id   path  string  true   "SKU ID"
// @Param        request  body  SetItemQuantityRequest  true  "設定數量請求（訪客需提供 guestId）"
// @Success      200  {object}  object{code=int,data=CartModifyResponse}
// @Failure      400  {object}  object{code=int,message=string}
// @Failure      404  {object}  object{code=int,message=string}
// @Router       /public/carts/items/{sku_id}/quantity [put]
func (h *Holder) SetItemQuantity(c *gin.Context) {
	accountID := getOptionalAccountID(c)
	buyerID, ok := h.resolveCartBuyerID(c, accountID)
	if !ok {
		return
	}
	skuID := c.Param("sku_id")

	var req struct {
		GuestID  string `json:"guestId"`
		Quantity string `json:"quantity" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}

	if buyerID == 0 && req.GuestID == "" {
		response.BadRequest(c, "guest_id is required for guest user")
		return
	}

	grpcReq := &pb.SetItemQuantityRequest{
		GuestId:  req.GuestID,
		SkuId:    skuID,
		Quantity: req.Quantity,
	}

	resp, err := h.Cart.SetItemQuantity(c.Request.Context(), buyerID, grpcReq)
	if err != nil {
		response.GrpcErr(c, "cart", err)
		return
	}

	response.GrpcResult(c, resp.Code, resp.Message, gin.H{
		"totalItems": resp.TotalItems,
	})
}

// @Summary      合併購物車
// @Description  登入後將訪客購物車合併至會員購物車，需提供訪客 guestId。同帳號上架的商品在合併時靜默移除，移除數量回傳於 removedSelfOwnedCount（§5.3）
// @Tags         購物車 (Cart)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request  body  MergeCartRequest  true  "合併購物車請求"
// @Success      200  {object}  object{code=int,message=string,data=MergeCartResponseData}
// @Failure      400  {object}  object{code=int,message=string}
// @Failure      401  {object}  object{code=int,message=string}
// @Router       /app/carts/merge [post]
func (h *Holder) MergeCart(c *gin.Context) {
	accountID, ok := getAccountID(c)
	if !ok || accountID == 0 {
		response.Unauthorized(c)
		return
	}
	buyerID, ok := h.resolveCartBuyerID(c, accountID)
	if !ok {
		return
	}

	var req struct {
		GuestID string `json:"guestId" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "guest_id is required")
		return
	}

	grpcReq := &pb.MergeCartRequest{
		GuestId: req.GuestID,
	}

	resp, err := h.Cart.MergeCart(c.Request.Context(), buyerID, grpcReq)
	if err != nil {
		response.GrpcErr(c, "cart", err)
		return
	}

	if resp.Code != 0 {
		response.GrpcResult(c, resp.Code, "merge cart failed", nil)
		return
	}
	response.OK(c, MergeCartResponseData{
		RemovedSelfOwnedCount: resp.RemovedSelfOwnedCount,
	})
}

// @Summary      刪除購物車商品
// @Description  刪除購物車中指定 SKU 的商品（等同將數量設為 0）。支援訪客（需提供 guest_id）及登入會員
// @Tags         購物車 (Cart)
// @Accept       json
// @Produce      json
// @Param        sku_id    path   string  true   "SKU ID"
// @Param        guest_id  query  string  false  "訪客 ID（訪客必填）"
// @Success      200  {object}  object{code=int,data=CartModifyResponse}
// @Failure      400  {object}  object{code=int,message=string}
// @Failure      404  {object}  object{code=int,message=string}
// @Router       /public/carts/items/{sku_id} [delete]
func (h *Holder) DeleteCartItem(c *gin.Context) {
	accountID := getOptionalAccountID(c)
	buyerID, ok := h.resolveCartBuyerID(c, accountID)
	if !ok {
		return
	}
	skuID := c.Param("sku_id")

	guestID := c.Query("guest_id")

	if buyerID == 0 && guestID == "" {
		response.BadRequest(c, "guest_id is required for guest user")
		return
	}

	grpcReq := &pb.SetItemQuantityRequest{
		GuestId:  guestID,
		SkuId:    skuID,
		Quantity: strconv.Itoa(0),
	}

	resp, err := h.Cart.SetItemQuantity(c.Request.Context(), buyerID, grpcReq)
	if err != nil {
		response.GrpcErr(c, "cart", err)
		return
	}

	response.GrpcResult(c, resp.Code, resp.Message, gin.H{
		"totalItems": resp.TotalItems,
	})
}
