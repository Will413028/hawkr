package handler

import (
	"github.com/Will413028/hawkr/gateway/internal/response"
	pb "github.com/Will413028/hawkr/go-pkg/proto/order"
	"github.com/gin-gonic/gin"
)

type CheckoutValidateDataResponse struct {
	DeliveryTempIntersection []string                          `json:"deliveryTempIntersection"`
	Errors                   []CheckoutValidationErrorResponse `json:"errors"`
	UnavailableItems         []UnavailableItemResponse         `json:"unavailableItems"`
	Valid                    bool                              `json:"valid"`
}

type CheckoutValidationErrorResponse struct {
	ErrorCode    string `json:"errorCode"`
	ErrorMessage string `json:"errorMessage"`
}

type CheckoutPreviewDataResponse struct {
	CheckoutID          string                      `json:"checkoutId"`
	TotalOriginalAmount string                      `json:"totalOriginalAmount"`
	TotalShippingFee    string                      `json:"totalShippingFee"`
	TotalDiscount       string                      `json:"totalDiscount"`
	TotalActualAmount   string                      `json:"totalActualAmount"`
	OrderGroups         []OrderGroupPreviewResponse `json:"orderGroups"`
	UnavailableItems    []UnavailableItemResponse   `json:"unavailableItems,omitempty"`

	Invoice *CheckoutInvoicePreviewResponse `json:"invoice,omitempty"`
}

type CheckoutInvoicePreviewResponse struct {
	InvoiceMode string `json:"invoiceMode"`

	SnapshotVersion string `json:"snapshotVersion"`

	PreviewExpiresAt string                          `json:"previewExpiresAt"`
	Amount           *CheckoutInvoiceAmountResponse  `json:"amount,omitempty"`
	Disclosure       *CheckoutInvoiceDisclosureResp  `json:"disclosure,omitempty"`
	DefaultProfile   *CheckoutInvoiceProfileResponse `json:"defaultProfile,omitempty"`
	IntakeLimit      *CheckoutInvoiceIntakeResponse  `json:"intakeLimit,omitempty"`
}

type CheckoutInvoiceAmountResponse struct {
	ProductAmount  string `json:"productAmount"`
	ShippingAmount string `json:"shippingAmount"`
	DiscountAmount string `json:"discountAmount"`
	InvoiceAmount  string `json:"invoiceAmount"`
	TaxCategory    string `json:"taxCategory"`
}

type CheckoutInvoiceDisclosureResp struct {
	Required     bool   `json:"required"`
	TermsVersion string `json:"termsVersion"`
	Title        string `json:"title"`
	Body         string `json:"body"`
}

type CheckoutInvoiceProfileResponse struct {
	ProfileID    string `json:"profileId"`
	CarrierType  string `json:"carrierType"`
	DisplayValue string `json:"displayValue"`
	BuyerTaxID   string `json:"buyerTaxId,omitempty"`
	BuyerName    string `json:"buyerName,omitempty"`
	IsDefault    bool   `json:"isDefault"`
	Label        string `json:"label,omitempty"`
}

type CheckoutInvoiceIntakeResponse struct {
	OrderCountUsed  string `json:"orderCountUsed"`
	OrderCountLimit string `json:"orderCountLimit"`
	AmountUsed      string `json:"amountUsed"`
	AmountLimit     string `json:"amountLimit"`
	Blocked         bool   `json:"blocked"`
}

func convertCheckoutInvoicePreview(in *pb.CheckoutInvoicePreview) *CheckoutInvoicePreviewResponse {
	if in == nil {
		return nil
	}
	out := &CheckoutInvoicePreviewResponse{
		InvoiceMode:      in.GetInvoiceMode(),
		SnapshotVersion:  in.GetSnapshotVersion(),
		PreviewExpiresAt: in.GetPreviewExpiresAt(),
	}
	if a := in.GetAmount(); a != nil {
		out.Amount = &CheckoutInvoiceAmountResponse{
			ProductAmount:  a.GetProductAmount(),
			ShippingAmount: a.GetShippingAmount(),
			DiscountAmount: a.GetDiscountAmount(),
			InvoiceAmount:  a.GetInvoiceAmount(),
			TaxCategory:    a.GetTaxCategory(),
		}
	}
	if d := in.GetDisclosure(); d != nil {
		out.Disclosure = &CheckoutInvoiceDisclosureResp{
			Required:     d.GetRequired(),
			TermsVersion: d.GetTermsVersion(),
			Title:        d.GetTitle(),
			Body:         d.GetBody(),
		}
	}
	if pf := in.GetDefaultProfile(); pf != nil && pf.GetProfileId() != "" {
		out.DefaultProfile = &CheckoutInvoiceProfileResponse{
			ProfileID:    pf.GetProfileId(),
			CarrierType:  pf.GetCarrierType(),
			DisplayValue: pf.GetDisplayValue(),
			BuyerTaxID:   pf.GetBuyerTaxId(),
			BuyerName:    pf.GetBuyerName(),
			IsDefault:    pf.GetIsDefault(),
			Label:        pf.GetLabel(),
		}
	}
	if l := in.GetIntakeLimit(); l != nil {
		out.IntakeLimit = &CheckoutInvoiceIntakeResponse{
			OrderCountUsed:  l.GetOrderCountUsed(),
			OrderCountLimit: l.GetOrderCountLimit(),
			AmountUsed:      l.GetAmountUsed(),
			AmountLimit:     l.GetAmountLimit(),
			Blocked:         l.GetBlocked(),
		}
	}
	return out
}

type OrderGroupPreviewResponse struct {
	GroupIndex             string                        `json:"groupIndex"`
	StoreID                string                        `json:"storeId"`
	SellerName             string                        `json:"sellerName"`
	StoreCode              string                        `json:"storeCode"`
	DeliveryTemp           string                        `json:"deliveryTemp"`
	ShippingFee            string                        `json:"shippingFee"`
	SubtotalOriginalAmount string                        `json:"subtotalOriginalAmount"`
	DiscountAmount         string                        `json:"discountAmount"`
	Items                  []CheckoutItemPreviewResponse `json:"items"`
}

type CheckoutItemPreviewResponse struct {
	SkuID           string `json:"skuId"`
	ProductID       string `json:"productId"`
	SkuName         string `json:"skuName"`
	Quantity        string `json:"quantity"`
	Price           string `json:"price"`
	ListPrice       string `json:"listPrice,omitempty"`
	SalePrice       string `json:"salePrice,omitempty"`
	ShareDiscount   string `json:"shareDiscount,omitempty"`
	ActualPayAmount string `json:"actualPayAmount,omitempty"`
	Subtotal        string `json:"subtotal"`
	StockQty        string `json:"stockQty"`
	Temperature     string `json:"temperature"`
}

type CheckoutConfirmDataResponse struct {
	CheckoutID       string                    `json:"checkoutId"`
	TotalPayAmount   string                    `json:"totalPayAmount"`
	OrderNos         []string                  `json:"orderNos"`
	UnavailableItems []UnavailableItemResponse `json:"unavailableItems,omitempty"`
}

type PriceChangedDetailResponse struct {
	OldTotalAmount string `json:"oldTotalAmount"`
	NewTotalAmount string `json:"newTotalAmount"`
	ChangeReasons  string `json:"changeReasons"`
	NewSubtotal    string `json:"newSubtotal"`
	NewShippingFee string `json:"newShippingFee"`
	NewDiscount    string `json:"newDiscount"`
}

type UnavailableItemResponse struct {
	SkuID        string `json:"skuId"`
	SkuName      string `json:"skuName"`
	Reason       string `json:"reason"`
	RequestedQty string `json:"requestedQty"`
	AvailableQty string `json:"availableQty"`
}

type CheckoutValidateRequest struct {
	Items []CheckoutItemRequest `json:"items" binding:"required"`
}

type CheckoutPreviewRequest struct {
	DeliveryTemp     string                `json:"deliveryTemp" binding:"required"`
	CouponTemplateID string                `json:"couponTemplateId"`
	Items            []CheckoutItemRequest `json:"items" binding:"required"`
	Consolidated     bool                  `json:"consolidated,omitempty"`
}

type CheckoutConfirmRequest struct {
	CheckoutID       string                `json:"checkoutId" binding:"required"`
	DeliveryTemp     string                `json:"deliveryTemp" binding:"required"`
	RecipientName    string                `json:"recipientName" binding:"required"`
	RecipientPhone   string                `json:"recipientPhone" binding:"required"`
	ShippingAddress  string                `json:"shippingAddress"`
	ShippingNote     string                `json:"shippingNote"`
	OrderRemark      string                `json:"orderRemark"`
	CouponTemplateID string                `json:"couponTemplateId"`
	Items            []CheckoutItemRequest `json:"items" binding:"required"`

	Invoice *CheckoutInvoiceRequest `json:"invoice,omitempty"`
}

type CheckoutInvoiceRequest struct {
	ProfileID    string `json:"profileId"`
	BuyerTaxID   string `json:"buyerTaxId"`
	BuyerTitle   string `json:"buyerTitle"`
	DonationCode string `json:"donationCode"`
	NotifyEmail  string `json:"notifyEmail"`
}

type CheckoutItemRequest struct {
	SkuID     string `json:"skuId" binding:"required"`
	Quantity  string `json:"quantity" binding:"required"`
	ProductID string `json:"productId" binding:"required"`
}

func convertCheckoutInvoice(in *CheckoutInvoiceRequest) *pb.CheckoutInvoiceRequest {
	if in == nil {
		return nil
	}
	return &pb.CheckoutInvoiceRequest{
		ProfileId:    in.ProfileID,
		BuyerTaxId:   in.BuyerTaxID,
		BuyerTitle:   in.BuyerTitle,
		DonationCode: in.DonationCode,
		NotifyEmail:  in.NotifyEmail,
	}
}

func convertCheckoutValidateData(d *pb.CheckoutValidateData) *CheckoutValidateDataResponse {
	if d == nil {
		return nil
	}
	r := &CheckoutValidateDataResponse{
		Valid:                    d.Valid,
		DeliveryTempIntersection: d.DeliveryTempIntersection,
	}
	if r.DeliveryTempIntersection == nil {
		r.DeliveryTempIntersection = []string{}
	}
	r.Errors = make([]CheckoutValidationErrorResponse, 0, len(d.Errors))
	for _, e := range d.Errors {
		r.Errors = append(r.Errors, CheckoutValidationErrorResponse{
			ErrorCode:    e.ErrorCode,
			ErrorMessage: e.ErrorMessage,
		})
	}
	r.UnavailableItems = convertUnavailableItems(d.UnavailableItems)
	return r
}

func convertUnavailableItems(items []*pb.UnavailableItem) []UnavailableItemResponse {
	out := make([]UnavailableItemResponse, 0, len(items))
	for _, it := range items {
		out = append(out, UnavailableItemResponse{
			SkuID:        it.SkuId,
			SkuName:      it.SkuName,
			Reason:       it.Reason,
			RequestedQty: it.RequestedQty,
			AvailableQty: it.AvailableQty,
		})
	}
	return out
}

func convertCheckoutPreviewData(d *pb.CheckoutPreviewData) *CheckoutPreviewDataResponse {
	if d == nil {
		return nil
	}
	r := &CheckoutPreviewDataResponse{
		CheckoutID:          d.CheckoutId,
		TotalOriginalAmount: d.TotalOriginalAmount,
		TotalShippingFee:    d.TotalShippingFee,
		TotalDiscount:       d.TotalDiscount,
		TotalActualAmount:   d.TotalActualAmount,
		Invoice:             convertCheckoutInvoicePreview(d.GetInvoice()),
	}
	r.OrderGroups = make([]OrderGroupPreviewResponse, 0, len(d.OrderGroups))
	for _, g := range d.OrderGroups {
		group := OrderGroupPreviewResponse{
			GroupIndex:             g.GroupIndex,
			StoreID:                g.StoreId,
			SellerName:             g.SellerName,
			StoreCode:              g.StoreCode,
			DeliveryTemp:           g.DeliveryTemp,
			ShippingFee:            g.ShippingFee,
			SubtotalOriginalAmount: g.SubtotalOriginalAmount,
			DiscountAmount:         g.DiscountAmount,
		}
		group.Items = make([]CheckoutItemPreviewResponse, 0, len(g.Items))
		for _, item := range g.Items {
			group.Items = append(group.Items, CheckoutItemPreviewResponse{
				SkuID:           item.SkuId,
				ProductID:       item.ProductId,
				SkuName:         item.SkuName,
				Quantity:        item.Quantity,
				Price:           item.Price,
				ListPrice:       item.ListPrice,
				SalePrice:       item.SalePrice,
				ShareDiscount:   item.ShareDiscount,
				ActualPayAmount: item.ActualPayAmount,
				Subtotal:        item.Subtotal,
				StockQty:        item.StockQty,
				Temperature:     item.Temperature,
			})
		}
		r.OrderGroups = append(r.OrderGroups, group)
	}
	r.UnavailableItems = convertUnavailableItems(d.UnavailableItems)
	return r
}

func convertPriceChangedDetail(d *pb.CheckoutPriceChangedDetail) *PriceChangedDetailResponse {
	if d == nil {
		return nil
	}
	return &PriceChangedDetailResponse{
		OldTotalAmount: d.OldTotalAmount,
		NewTotalAmount: d.NewTotalAmount,
		ChangeReasons:  d.ChangeReasons,
		NewSubtotal:    d.NewSubtotal,
		NewShippingFee: d.NewShippingFee,
		NewDiscount:    d.NewDiscount,
	}
}

func convertCheckoutConfirmData(d *pb.CheckoutConfirmData) *CheckoutConfirmDataResponse {
	if d == nil {
		return nil
	}
	orderNos := d.OrderNos
	if orderNos == nil {
		orderNos = []string{}
	}
	r := &CheckoutConfirmDataResponse{
		CheckoutID:     d.CheckoutId,
		OrderNos:       orderNos,
		TotalPayAmount: d.TotalPayAmount,
	}
	if len(d.UnavailableItems) > 0 {
		r.UnavailableItems = convertUnavailableItems(d.UnavailableItems)
	}
	return r
}

func convertCheckoutItems(items []CheckoutItemRequest) []*pb.CheckoutItem {
	result := make([]*pb.CheckoutItem, 0, len(items))
	for _, item := range items {
		result = append(result, &pb.CheckoutItem{
			SkuId:     item.SkuID,
			Quantity:  item.Quantity,
			ProductId: item.ProductID,
		})
	}
	return result
}

// @Summary      結帳即時驗證
// @Description  購物車勾選商品後呼叫，驗證溫層相容性與商品可購買性
// @Tags         結帳 (Checkout)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request  body  CheckoutValidateRequest  true  "驗證請求"
// @Success      200  {object}  object{code=int,data=CheckoutValidateDataResponse}
// @Failure      400  {object}  object{code=int,message=string}
// @Failure      401  {object}  object{code=int,message=string}
// @Failure      404  {object}  object{code=int,message=string}
// @Failure      409  {object}  object{code=int,message=string}
// @Router       /app/checkout/validate [post]
func (h *Holder) CheckoutValidate(c *gin.Context) {
	accountID, ok := getAccountID(c)
	if !ok || accountID == 0 {
		response.Unauthorized(c)
		return
	}
	buyerID, ok := h.resolveBuyerIDFor(c, accountID)
	if !ok {
		return
	}

	var req struct {
		Items []CheckoutItemRequest `json:"items" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}

	resp, err := h.Order.CheckoutValidate(c.Request.Context(), &pb.CheckoutValidateRequest{
		BuyerId: int64(buyerID),
		Items:   convertCheckoutItems(req.Items),
	})
	if err != nil {
		response.GrpcErr(c, "order", err)
		return
	}

	response.GrpcResult(c, resp.Code, resp.Message, convertCheckoutValidateData(resp.Data))
}

// @Summary      結帳預覽
// @Description  完整驗證 + 精算總額，生成 checkout_id，不建單
// @Tags         結帳 (Checkout)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request  body  CheckoutPreviewRequest  true  "預覽請求"
// @Success      200  {object}  object{code=int,data=CheckoutPreviewDataResponse}
// @Failure      400  {object}  object{code=int,message=string}
// @Failure      401  {object}  object{code=int,message=string}
// @Failure      404  {object}  object{code=int,message=string}
// @Failure      409  {object}  object{code=int,message=string}
// @Router       /app/checkout/preview [post]
func (h *Holder) CheckoutPreview(c *gin.Context) {
	accountID, ok := getAccountID(c)
	if !ok || accountID == 0 {
		response.Unauthorized(c)
		return
	}
	buyerID, ok := h.resolveBuyerIDFor(c, accountID)
	if !ok {
		return
	}

	var req struct {
		DeliveryTemp     string                `json:"deliveryTemp" binding:"required"`
		CouponTemplateID string                `json:"couponTemplateId"`
		Items            []CheckoutItemRequest `json:"items" binding:"required"`
		Consolidated     bool                  `json:"consolidated,omitempty"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}

	resp, err := h.Order.CheckoutPreview(c.Request.Context(), &pb.CheckoutPreviewRequest{
		BuyerId:          int64(buyerID),
		Items:            convertCheckoutItems(req.Items),
		DeliveryTemp:     req.DeliveryTemp,
		CouponTemplateId: req.CouponTemplateID,
		Consolidated:     req.Consolidated,
	})
	if err != nil {
		response.GrpcErr(c, "order", err)
		return
	}

	if resp.Code != 0 && resp.Data != nil && len(resp.Data.UnavailableItems) > 0 {
		response.Biz(c, resp.Code, resp.Message, gin.H{
			"unavailableItems": convertUnavailableItems(resp.Data.UnavailableItems),
		})
		return
	}

	response.GrpcResult(c, resp.Code, resp.Message, convertCheckoutPreviewData(resp.Data))
}

// @Summary      確認結帳
// @Description  重新驗證 + 建立訂單，回傳訂單編號與付款金額。業務錯誤碼：
// @Description  - 4006 CHECKOUT_EXPIRED：checkoutId 已使用或過期（同 checkoutId 重送會觸發）
// @Description  - 4091 CHECKOUT_PRICE_CHANGED：Preview 與 Confirm 之間金額變動，需重新 preview
// @Description  - 4092 ORDER_ALREADY_CREATED：buyer 已有未付款訂單包含相同 sku，message 含 orderNo，前端應導向付款頁
// @Description  - 6005 CHECKOUT_LOCK_FAILED：購物車鎖定失敗（真併發或殘留 LOCKED，罕見）
// @Description  - 8026 ORDER_AMOUNT_EXCEEDS_LIMIT：訂單實付金額超出系統支援上限（199,999 元），請分批下單
// @Description  - 9305 INVOICE_CARRIER_INVALID：invoice 區塊的統編／捐贈碼／抬頭／通知信箱格式不正確
// @Description  - 9306 INVOICE_TARGET_CONFLICT：invoice 區塊同時給了統編、常用資料與捐贈碼中的兩項以上
// @Tags         結帳 (Checkout)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request  body  CheckoutConfirmRequest  true  "確認結帳請求"
// @Success      200  {object}  object{code=int,data=CheckoutConfirmDataResponse}
// @Failure      400  {object}  object{code=int,message=string}
// @Failure      401  {object}  object{code=int,message=string}
// @Failure      404  {object}  object{code=int,message=string}
// @Failure      409  {object}  object{code=int,message=string}  "業務碼 4092 ORDER_ALREADY_CREATED / 6005 CHECKOUT_LOCK_FAILED / 8026 ORDER_AMOUNT_EXCEEDS_LIMIT 皆映射 HTTP 409"
// @Router       /app/checkout/confirm [post]
func (h *Holder) CheckoutConfirm(c *gin.Context) {
	accountID, ok := getAccountID(c)
	if !ok || accountID == 0 {
		response.Unauthorized(c)
		return
	}
	buyerID, ok := h.resolveBuyerIDFor(c, accountID)
	if !ok {
		return
	}

	var req struct {
		CheckoutID       string                  `json:"checkoutId" binding:"required"`
		DeliveryTemp     string                  `json:"deliveryTemp" binding:"required"`
		RecipientName    string                  `json:"recipientName" binding:"required"`
		RecipientPhone   string                  `json:"recipientPhone" binding:"required"`
		ShippingAddress  string                  `json:"shippingAddress"`
		ShippingNote     string                  `json:"shippingNote"`
		OrderRemark      string                  `json:"orderRemark"`
		CouponTemplateID string                  `json:"couponTemplateId"`
		Items            []CheckoutItemRequest   `json:"items" binding:"required"`
		Invoice          *CheckoutInvoiceRequest `json:"invoice,omitempty"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}

	resp, err := h.Order.CheckoutConfirm(c.Request.Context(), &pb.CheckoutConfirmRequest{
		BuyerId:          int64(buyerID),
		CheckoutId:       req.CheckoutID,
		Items:            convertCheckoutItems(req.Items),
		DeliveryTemp:     req.DeliveryTemp,
		RecipientName:    req.RecipientName,
		RecipientPhone:   req.RecipientPhone,
		ShippingAddress:  req.ShippingAddress,
		ShippingNote:     req.ShippingNote,
		OrderRemark:      req.OrderRemark,
		CouponTemplateId: req.CouponTemplateID,
		Invoice:          convertCheckoutInvoice(req.Invoice),
	})
	if err != nil {
		response.GrpcErr(c, "order", err)
		return
	}

	if resp.PriceChanged != nil && resp.PriceChanged.NewTotalAmount != "" {
		response.Biz(c, resp.Code, resp.Message, gin.H{
			"priceChanged": convertPriceChangedDetail(resp.PriceChanged),
		})
		return
	}

	if resp.Code != 0 && resp.Data != nil && len(resp.Data.UnavailableItems) > 0 {
		response.Biz(c, resp.Code, resp.Message, gin.H{
			"unavailableItems": convertUnavailableItems(resp.Data.UnavailableItems),
		})
		return
	}

	response.GrpcResult(c, resp.Code, resp.Message, convertCheckoutConfirmData(resp.Data))
}
