package handler

import (
	"strconv"

	"github.com/Will413028/hawkr/gateway/internal/codemeta"
	"github.com/Will413028/hawkr/gateway/internal/response"
	pb "github.com/Will413028/hawkr/go-pkg/proto/aftersales"
	"github.com/gin-gonic/gin"
)

type CreateAfterSaleCaseRequest struct {
	OrderNo     string   `json:"orderNo" binding:"required"`
	Reason      string   `json:"reason" binding:"required"`
	Description string   `json:"description"`
	PhotoTokens []string `json:"photoTokens"`
}

type SupplementEvidenceRequest struct {
	AdditionalDescription string   `json:"additionalDescription"`
	PhotoTokens           []string `json:"photoTokens"`
}

type ResolveAfterSaleCaseRequest struct {
	ResolutionType    string `json:"resolutionType" binding:"required"`
	RefundAmount      string `json:"refundAmount"`
	CouponAmount      string `json:"couponAmount"`
	CouponMinSpend    string `json:"couponMinSpend"`
	CouponMessage     string `json:"couponMessage"`
	RejectReason      string `json:"rejectReason"`
	RejectMessage     string `json:"rejectMessage"`
	NegotiationReason string `json:"negotiationReason"`
}

type CancelShipmentRequest struct {
	Reason string `json:"reason" binding:"required"`
	Remark string `json:"remark"`
}

type ConfirmReturnReceiptRequest struct {
	ActualRefundAmount    string   `json:"actualRefundAmount,omitempty"`
	DeductionReason       string   `json:"deductionReason,omitempty"`
	InspectionNote        string   `json:"inspectionNote,omitempty"`
	InspectionPhotoTokens []string `json:"inspectionPhotoTokens,omitempty"`
}

type AfterSaleCaseSummaryResponse struct {
	TemperatureCode       string `json:"temperatureCode"`
	OrderNo               string `json:"orderNo"`
	BuyerName             string `json:"buyerName"`
	BuyerAvatarKey        string `json:"avatarKey"`
	BuyerAvatarUrl        string `json:"avatarUrl"`
	ShippingAddress       string `json:"shippingAddress"`
	ReturnShippingMethod  string `json:"returnShippingMethod"`
	CaseNo                string `json:"caseNo"`
	Status                string `json:"status"`
	Reason                string `json:"reason"`
	RefundableAmount      string `json:"refundableAmount"`
	CreatedAt             string `json:"createdAt"`
	AppealState           string `json:"appealState"`
	RefundTaskStatus      string `json:"refundTaskStatus"`
	RefundFailureMessage  string `json:"refundFailureMessage"`
	ProviderStatus        string `json:"providerStatus,omitempty"`
	ProviderMessage       string `json:"providerMessage,omitempty"`
	AutoConfirmAt         string `json:"autoConfirmAt,omitempty"`
	StorePickupDeadlineAt string `json:"storePickupDeadlineAt,omitempty"`
	ShipBackDeadlineAt    string `json:"shipBackDeadlineAt,omitempty"`
}

type AfterSaleCaseDetailResponse struct {
	PartnerId             string `json:"partnerId"`
	ReturnShipmentNo      string `json:"returnShipmentNo"`
	BuyerId               string `json:"buyerId"`
	StoreId               string `json:"storeId"`
	Status                string `json:"status"`
	Reason                string `json:"reason"`
	Description           string `json:"description"`
	RefundableAmount      string `json:"refundableAmount"`
	ValidationNo          string `json:"validationNo"`
	ReturnShippingMethod  string `json:"returnShippingMethod"`
	ShipTradeNo           string `json:"shipTradeNo"`
	OrderNo               string `json:"orderNo"`
	AppealDeadline        string `json:"appealDeadline,omitempty"`
	CaseNo                string `json:"caseNo"`
	CreatedAt             string `json:"createdAt"`
	ClosedAt              string `json:"closedAt"`
	AppealState           string `json:"appealState"`
	Odno                  string `json:"odno"`
	RefundTaskStatus      string `json:"refundTaskStatus"`
	RefundFailureMessage  string `json:"refundFailureMessage"`
	ProviderStatus        string `json:"providerStatus,omitempty"`
	ProviderMessage       string `json:"providerMessage,omitempty"`
	ProcessDeadline       string `json:"processDeadline,omitempty"`
	AutoEscalated         bool   `json:"autoEscalated"`
	ProcessDeadlineHours  int32  `json:"processDeadlineHours"`
	AutoConfirmAt         string `json:"autoConfirmAt,omitempty"`
	ReturnDeliveredAt     string `json:"returnDeliveredAt,omitempty"`
	ReturnProviderStatus  string `json:"returnProviderStatus,omitempty"`
	ReturnProviderMessage string `json:"returnProviderMessage,omitempty"`

	StoreArrivedAt        string `json:"storeArrivedAt,omitempty"`
	StorePickupDeadlineAt string `json:"storePickupDeadlineAt,omitempty"`
	SellerPickedUpAt      string `json:"sellerPickedUpAt,omitempty"`
	AutoCompleteAtStamp   string `json:"autoCompleteAtStamp,omitempty"`

	ShipBackDeadlineAt string                      `json:"shipBackDeadlineAt,omitempty"`
	Resolutions        []ResolutionResponse        `json:"resolutions"`
	Evidence           []EvidenceResponse          `json:"evidence"`
	Items              []AfterSaleCaseItemResponse `json:"items"`
	CanAppeal          bool                        `json:"canAppeal"`
}

type AfterSaleCaseItemResponse struct {
	OrderItemId     string `json:"orderItemId"`
	SkuId           string `json:"skuId"`
	SkuName         string `json:"skuName"`
	Quantity        string `json:"quantity"`
	OriginalPrice   string `json:"originalPrice"`
	ActualPayAmount string `json:"actualPayAmount"`
	ImageKey        string `json:"imageKey"`
	ImageUrl        string `json:"imageUrl"`
}

type EvidenceResponse struct {
	AssetId  string `json:"assetId"`
	ImageKey string `json:"imageKey"`
	ImageUrl string `json:"imageUrl"`

	EvidenceType string `json:"evidenceType"`
	CreatedAt    string `json:"createdAt"`
}

type ResolutionResponse struct {
	ResolutionType    string `json:"resolutionType"`
	RefundAmount      string `json:"refundAmount"`
	CouponAmount      string `json:"couponAmount"`
	CouponMinSpend    string `json:"couponMinSpend"`
	CouponMessage     string `json:"couponMessage"`
	RejectReason      string `json:"rejectReason"`
	RejectMessage     string `json:"rejectMessage"`
	NegotiationReason string `json:"negotiationReason"`
	CreatedAt         string `json:"createdAt"`

	DeductionReason string `json:"deductionReason,omitempty"`
	InspectionNote  string `json:"inspectionNote,omitempty"`
}

type ResolveResultResponse struct {
	CaseNo           string `json:"caseNo"`
	Status           string `json:"status"`
	ReturnShipmentNo string `json:"returnShipmentNo"`
}

type CancelShipmentResultResponse struct {
	OrderNo      string `json:"orderNo"`
	RefundAmount string `json:"refundAmount"`
}

func convertAfterSaleSummary(s *pb.AfterSaleCaseSummary, mediaBase string) AfterSaleCaseSummaryResponse {
	if s == nil {
		return AfterSaleCaseSummaryResponse{}
	}
	return AfterSaleCaseSummaryResponse{
		CaseNo:                s.CaseNo,
		OrderNo:               s.OrderNo,
		BuyerName:             s.BuyerName,
		BuyerAvatarKey:        s.BuyerAvatarKey,
		BuyerAvatarUrl:        buildURL(mediaBase, s.BuyerAvatarKey),
		ShippingAddress:       s.ShippingAddress,
		ReturnShippingMethod:  s.ReturnShippingMethod,
		TemperatureCode:       s.TemperatureCode,
		Status:                s.Status,
		Reason:                s.Reason,
		RefundableAmount:      s.RefundableAmount,
		CreatedAt:             s.CreatedAt,
		AppealState:           s.AppealState,
		RefundTaskStatus:      s.RefundTaskStatus,
		RefundFailureMessage:  s.RefundFailureMessage,
		ProviderStatus:        s.GetProviderStatus(),
		ProviderMessage:       s.GetProviderMessage(),
		AutoConfirmAt:         s.GetAutoConfirmAt(),
		StorePickupDeadlineAt: s.GetStorePickupDeadlineAt(),
		ShipBackDeadlineAt:    s.GetShipBackDeadlineAt(),
	}
}

func convertAfterSaleSummaries(list []*pb.AfterSaleCaseSummary, mediaBase string) []AfterSaleCaseSummaryResponse {
	result := make([]AfterSaleCaseSummaryResponse, 0, len(list))
	for _, s := range list {
		result = append(result, convertAfterSaleSummary(s, mediaBase))
	}
	return result
}

func convertAfterSaleDetail(d *pb.AfterSaleCaseDetailView, mediaBase string) AfterSaleCaseDetailResponse {
	if d == nil {
		return AfterSaleCaseDetailResponse{}
	}
	items := make([]AfterSaleCaseItemResponse, 0, len(d.Items))
	for _, item := range d.Items {
		items = append(items, AfterSaleCaseItemResponse{
			OrderItemId:     item.OrderItemId,
			SkuId:           item.SkuId,
			SkuName:         item.SkuName,
			Quantity:        item.Quantity,
			OriginalPrice:   item.OriginalPrice,
			ActualPayAmount: item.ActualPayAmount,
			ImageKey:        item.ImageKey,
			ImageUrl:        buildURL(mediaBase, item.ImageKey),
		})
	}
	evidence := make([]EvidenceResponse, 0, len(d.Evidence))
	for _, e := range d.Evidence {
		evidence = append(evidence, EvidenceResponse{
			AssetId:      e.AssetId,
			ImageKey:     e.ImageKey,
			ImageUrl:     buildURL(mediaBase, e.ImageKey),
			EvidenceType: e.EvidenceType,
			CreatedAt:    e.CreatedAt,
		})
	}
	resolutions := make([]ResolutionResponse, 0, len(d.Resolutions))
	for _, r := range d.Resolutions {
		resolutions = append(resolutions, ResolutionResponse{
			ResolutionType:    r.ResolutionType,
			RefundAmount:      r.RefundAmount,
			CouponAmount:      r.CouponAmount,
			CouponMinSpend:    r.CouponMinSpend,
			CouponMessage:     r.CouponMessage,
			RejectReason:      r.RejectReason,
			RejectMessage:     r.RejectMessage,
			NegotiationReason: r.NegotiationReason,
			CreatedAt:         r.CreatedAt,
			DeductionReason:   r.DeductionReason,
			InspectionNote:    r.InspectionNote,
		})
	}
	return AfterSaleCaseDetailResponse{
		CaseNo:                d.CaseNo,
		OrderNo:               d.OrderNo,
		BuyerId:               d.BuyerId,
		StoreId:               d.StoreId,
		Status:                d.Status,
		Reason:                d.Reason,
		Description:           d.Description,
		RefundableAmount:      d.RefundableAmount,
		Items:                 items,
		Evidence:              evidence,
		Resolutions:           resolutions,
		ReturnShipmentNo:      d.ReturnShipmentNo,
		ReturnShippingMethod:  d.ReturnShippingMethod,
		ShipTradeNo:           d.ShipTradeNo,
		PartnerId:             d.PartnerId,
		Odno:                  d.Odno,
		ValidationNo:          d.ValidationNo,
		CreatedAt:             d.CreatedAt,
		ClosedAt:              d.ClosedAt,
		AppealState:           d.AppealState,
		AppealDeadline:        d.AppealDeadline,
		CanAppeal:             d.CanAppeal,
		RefundTaskStatus:      d.RefundTaskStatus,
		RefundFailureMessage:  d.RefundFailureMessage,
		ProviderStatus:        d.GetProviderStatus(),
		ProviderMessage:       d.GetProviderMessage(),
		ProcessDeadline:       d.GetProcessDeadline(),
		AutoEscalated:         d.GetAutoEscalated(),
		ProcessDeadlineHours:  d.GetProcessDeadlineHours(),
		AutoConfirmAt:         d.GetAutoConfirmAt(),
		ReturnDeliveredAt:     d.GetReturnDeliveredAt(),
		ReturnProviderStatus:  d.GetReturnProviderStatus(),
		ReturnProviderMessage: d.GetReturnProviderMessage(),
		StoreArrivedAt:        d.GetStoreArrivedAt(),
		StorePickupDeadlineAt: d.GetStorePickupDeadlineAt(),
		SellerPickedUpAt:      d.GetSellerPickedUpAt(),
		AutoCompleteAtStamp:   d.GetAutoCompleteAtStamp(),
		ShipBackDeadlineAt:    d.GetShipBackDeadlineAt(),
	}
}

func mapResolutionType(s string) string {
	return s
}

// @Summary      申請售後
// @Description  買家對已完成/已送達的訂單申請售後服務（退款/退貨退款）
// @Tags         售後 (AfterSales)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request  body  CreateAfterSaleCaseRequest  true  "售後申請內容"
// @Success      200  {object}  object{code=int,message=string,data=AfterSaleCaseSummaryResponse}
// @Failure      400  {object}  object{code=int,message=string}
// @Failure      401  {object}  object{code=int,message=string}
// @Router       /app/after_sales [post]
func (h *Holder) CreateAfterSaleCase(c *gin.Context) {
	accountID, ok := getAccountID(c)
	if !ok || accountID == 0 {
		response.Unauthorized(c)
		return
	}
	buyerID, ok := h.resolveBuyerIDFor(c, accountID)
	if !ok {
		return
	}

	var req CreateAfterSaleCaseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	resp, err := h.Aftersales.CreateAfterSaleCase(c.Request.Context(), &pb.CreateAfterSaleCaseRequest{
		BuyerId:     int64(buyerID),
		OrderNo:     req.OrderNo,
		Reason:      req.Reason,
		Description: req.Description,
		PhotoTokens: req.PhotoTokens,
	})
	if err != nil {
		response.GrpcErr(c, "aftersales", err)
		return
	}

	response.GrpcResult(c, resp.Code, resp.Message, convertAfterSaleSummary(resp.Data, h.MediaBaseURL))
}

// @Summary      我的售後列表
// @Description  買家查詢自己的售後案件列表，支援分頁和狀態篩選
// @Tags         售後 (AfterSales)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        page       query  string  false  "頁碼（預設 1）"
// @Param        page_size  query  string  false  "每頁筆數（預設 10，最大 50）"
// @Param        status     query  string  false  "狀態篩選（AfterSaleCaseStatus value，支援逗號分隔多值；合法值以 CodeMeta business-status-codes.md 為準）"
// @Success      200  {object}  object{code=int,message=string,data=object{records=[]AfterSaleCaseSummaryResponse,total=string,page=string,pageSize=string}}
// @Failure      401  {object}  object{code=int,message=string}
// @Router       /app/after_sales [get]
func (h *Holder) GetMyAfterSaleCases(c *gin.Context) {
	accountID, ok := getAccountID(c)
	if !ok || accountID == 0 {
		response.Unauthorized(c)
		return
	}

	buyerID, ok := h.resolveBuyerIDFor(c, accountID)
	if !ok {
		return
	}

	page := c.DefaultQuery("page", defaultPageStr)
	pageSize := c.DefaultQuery("page_size", defaultPageSizeStr)
	status := c.DefaultQuery("status", "")

	resp, err := h.Aftersales.GetMyAfterSaleCases(c.Request.Context(), &pb.GetMyAfterSaleCasesRequest{
		BuyerId:  int64(buyerID),
		Page:     page,
		PageSize: pageSize,
		Status:   status,
	})
	if err != nil {
		response.GrpcErr(c, "aftersales", err)
		return
	}

	data := resp.GetData()
	response.GrpcResult(c, resp.Code, resp.Message, response.PageData{
		Records:  convertAfterSaleSummaries(data.GetRecords(), h.MediaBaseURL),
		Total:    data.GetTotal(),
		Page:     data.GetPage(),
		PageSize: data.GetPageSize(),
	})
}

// @Summary      售後詳情
// @Description  買家查詢售後案件詳情（含明細、舉證、決策記錄）
// @Tags         售後 (AfterSales)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        case_no  path  string  true  "案件編號"
// @Success      200  {object}  object{code=int,message=string,data=AfterSaleCaseDetailResponse}
// @Failure      401  {object}  object{code=int,message=string}
// @Failure      404  {object}  object{code=int,message=string}
// @Router       /app/after_sales/{case_no} [get]
func (h *Holder) GetAfterSaleCaseDetail(c *gin.Context) {
	accountID, ok := getAccountID(c)
	if !ok || accountID == 0 {
		response.Unauthorized(c)
		return
	}
	buyerID, ok := h.resolveBuyerIDFor(c, accountID)
	if !ok {
		return
	}

	caseNo := c.Param("case_no")
	if caseNo == "" {
		response.BadRequest(c, "case_no is required")
		return
	}

	resp, err := h.Aftersales.GetAfterSaleCaseDetail(c.Request.Context(), &pb.GetAfterSaleCaseDetailRequest{
		BuyerId: int64(buyerID),
		CaseNo:  caseNo,
	})
	if err != nil {
		response.GrpcErr(c, "aftersales", err)
		return
	}

	response.GrpcResult(c, resp.Code, resp.Message, convertAfterSaleDetail(resp.Data, h.MediaBaseURL))
}

// @Summary      補件
// @Description  買家為售後案件補充舉證照片或描述
// @Tags         售後 (AfterSales)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        case_no  path  string                     true  "案件編號"
// @Param        request  body  SupplementEvidenceRequest  true  "補件內容"
// @Success      200  {object}  object{code=int,message=string}
// @Failure      400  {object}  object{code=int,message=string}
// @Failure      401  {object}  object{code=int,message=string}
// @Router       /app/after_sales/{case_no}/supplement [post]
func (h *Holder) SupplementEvidence(c *gin.Context) {
	accountID, ok := getAccountID(c)
	if !ok || accountID == 0 {
		response.Unauthorized(c)
		return
	}
	buyerID, ok := h.resolveBuyerIDFor(c, accountID)
	if !ok {
		return
	}

	caseNo := c.Param("case_no")
	if caseNo == "" {
		response.BadRequest(c, "case_no is required")
		return
	}

	var req SupplementEvidenceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	resp, err := h.Aftersales.SupplementEvidence(c.Request.Context(), &pb.SupplementEvidenceRequest{
		BuyerId:               int64(buyerID),
		CaseNo:                caseNo,
		PhotoTokens:           req.PhotoTokens,
		AdditionalDescription: req.AdditionalDescription,
	})
	if err != nil {
		response.GrpcErr(c, "aftersales", err)
		return
	}

	response.GrpcResult(c, resp.Code, resp.Message, nil)
}

// @Summary      取消售後
// @Description  買家取消尚未處理的售後案件
// @Tags         售後 (AfterSales)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        case_no  path  string  true  "案件編號"
// @Success      200  {object}  object{code=int,message=string}
// @Failure      401  {object}  object{code=int,message=string}
// @Router       /app/after_sales/{case_no}/cancel [post]
func (h *Holder) CancelAfterSaleCase(c *gin.Context) {
	accountID, ok := getAccountID(c)
	if !ok || accountID == 0 {
		response.Unauthorized(c)
		return
	}
	buyerID, ok := h.resolveBuyerIDFor(c, accountID)
	if !ok {
		return
	}

	caseNo := c.Param("case_no")
	if caseNo == "" {
		response.BadRequest(c, "case_no is required")
		return
	}

	resp, err := h.Aftersales.CancelAfterSaleCase(c.Request.Context(), &pb.CancelAfterSaleCaseRequest{
		BuyerId: int64(buyerID),
		CaseNo:  caseNo,
	})
	if err != nil {
		response.GrpcErr(c, "aftersales", err)
		return
	}

	response.GrpcResult(c, resp.Code, resp.Message, nil)
}

// @Summary      賣家售後列表
// @Description  賣家查詢收到的售後案件列表，支援分頁和狀態篩選
// @Tags         售後 (AfterSales)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        page       query  string  false  "頁碼（預設 1）"
// @Param        page_size  query  string  false  "每頁筆數（預設 10，最大 50）"
// @Param        status     query  string  false  "狀態篩選（AfterSaleCaseStatus value，支援逗號分隔多值；合法值以 CodeMeta business-status-codes.md 為準）"
// @Success      200  {object}  object{code=int,message=string,data=object{records=[]AfterSaleCaseSummaryResponse,total=string,page=string,pageSize=string}}
// @Failure      401  {object}  object{code=int,message=string}
// @Router       /app/seller/after_sales [get]
func (h *Holder) GetSellerAfterSaleCases(c *gin.Context) {
	sellerID, ok := h.resolveStoreID(c)
	if !ok {
		return
	}

	page := c.DefaultQuery("page", defaultPageStr)
	pageSize := c.DefaultQuery("page_size", defaultPageSizeStr)
	status := c.DefaultQuery("status", "")

	resp, err := h.Aftersales.GetSellerAfterSaleCases(c.Request.Context(), &pb.GetSellerAfterSaleCasesRequest{
		StoreId:  int64(sellerID),
		Page:     page,
		PageSize: pageSize,
		Status:   status,
	})
	if err != nil {
		response.GrpcErr(c, "aftersales", err)
		return
	}

	data := resp.GetData()
	response.GrpcResult(c, resp.Code, resp.Message, response.PageData{
		Records:  convertAfterSaleSummaries(data.GetRecords(), h.MediaBaseURL),
		Total:    data.GetTotal(),
		Page:     data.GetPage(),
		PageSize: data.GetPageSize(),
	})
}

// @Summary      售後詳情（賣家視角）
// @Description  賣家查詢售後案件詳情（含明細、舉證、決策記錄）
// @Tags         售後 (AfterSales)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        case_no  path  string  true  "案件編號"
// @Success      200  {object}  object{code=int,message=string,data=AfterSaleCaseDetailResponse}
// @Failure      401  {object}  object{code=int,message=string}
// @Failure      404  {object}  object{code=int,message=string}
// @Router       /app/seller/after_sales/{case_no} [get]
func (h *Holder) GetSellerAfterSaleCaseDetail(c *gin.Context) {
	sellerID, ok := h.resolveStoreID(c)
	if !ok {
		return
	}

	caseNo := c.Param("case_no")
	if caseNo == "" {
		response.BadRequest(c, "case_no is required")
		return
	}

	resp, err := h.Aftersales.GetSellerAfterSaleCaseDetail(c.Request.Context(), &pb.GetSellerAfterSaleCaseDetailRequest{
		StoreId: int64(sellerID),
		CaseNo:  caseNo,
	})
	if err != nil {
		response.GrpcErr(c, "aftersales", err)
		return
	}

	response.GrpcResult(c, resp.Code, resp.Message, convertAfterSaleDetail(resp.Data, h.MediaBaseURL))
}

// @Summary      提交售後決策
// @Description  賣家對售後案件提交處理決策（退貨退款/部分退款/全額免退/優惠券補償/拒絕）
// @Tags         售後 (AfterSales)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        case_no  path  string                        true  "案件編號"
// @Param        request  body  ResolveAfterSaleCaseRequest   true  "決策內容"
// @Success      200  {object}  object{code=int,message=string,data=ResolveResultResponse}
// @Failure      400  {object}  object{code=int,message=string}
// @Failure      401  {object}  object{code=int,message=string}
// @Router       /app/seller/after_sales/{case_no}/resolve [post]
func (h *Holder) ResolveAfterSaleCase(c *gin.Context) {
	sellerID, ok := h.resolveStoreID(c)
	if !ok {
		return
	}

	caseNo := c.Param("case_no")
	if caseNo == "" {
		response.BadRequest(c, "case_no is required")
		return
	}

	var req ResolveAfterSaleCaseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	resp, err := h.Aftersales.ResolveAfterSaleCase(c.Request.Context(), &pb.ResolveAfterSaleCaseRequest{
		StoreId:           int64(sellerID),
		CaseNo:            caseNo,
		ResolutionType:    mapResolutionType(req.ResolutionType),
		RefundAmount:      req.RefundAmount,
		CouponAmount:      req.CouponAmount,
		CouponMinSpend:    req.CouponMinSpend,
		CouponMessage:     req.CouponMessage,
		RejectReason:      req.RejectReason,
		RejectMessage:     req.RejectMessage,
		NegotiationReason: req.NegotiationReason,
	})
	if err != nil {
		response.GrpcErr(c, "aftersales", err)
		return
	}

	d := resp.GetData()
	response.GrpcResult(c, resp.Code, resp.Message, ResolveResultResponse{
		CaseNo:           d.GetCaseNo(),
		Status:           d.GetStatus(),
		ReturnShipmentNo: d.GetReturnShipmentNo(),
	})
}

// @Summary      確認收到退貨（含驗貨扣款）
// @Description  賣家確認已收到買家退回的商品。可選填實際退款金額（驗貨扣款）、扣款原因、驗貨照片、備註。詳見設計書 §5.3.3 / §2.5.2。
// @Description  空 body = 無瑕疵退全額（向後相容）；若傳 actualRefundAmount 則必須 > 0 且 ≤ 決議階段金額，<決議金額時 deductionReason 必填。
// @Tags         售後 (AfterSales)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        case_no  path  string                       true   "案件編號"
// @Param        request  body  ConfirmReturnReceiptRequest  false  "驗貨扣款參數（全為選填，未傳 = 全額退款）"
// @Success      200  {object}  object{code=int,message=string}
// @Failure      400  {object}  object{code=int,message=string}  "參數錯誤（actualRefundAmount ≤ 0 或 deductionReason 缺失）"
// @Failure      401  {object}  object{code=int,message=string}
// @Failure      403  {object}  object{code=int,message=string}  "9010 無權操作此售後單"
// @Failure      404  {object}  object{code=int,message=string}  "9001 售後單不存在"
// @Failure      409  {object}  object{code=int,message=string}  "9004 售後單狀態不允許此操作 / 9006 退款金額超過可退款上限"
// @Router       /app/seller/after_sales/{case_no}/confirm_receipt [post]
func (h *Holder) ConfirmReturnReceipt(c *gin.Context) {
	sellerID, ok := h.resolveStoreID(c)
	if !ok {
		return
	}

	caseNo := c.Param("case_no")
	if caseNo == "" {
		response.BadRequest(c, "case_no is required")
		return
	}

	var req ConfirmReturnReceiptRequest
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			response.BadRequest(c, err.Error())
			return
		}
	}

	resp, err := h.Aftersales.ConfirmReturnReceipt(c.Request.Context(), &pb.ConfirmReturnReceiptRequest{
		StoreId:               int64(sellerID),
		CaseNo:                caseNo,
		ActualRefundAmount:    req.ActualRefundAmount,
		DeductionReason:       req.DeductionReason,
		InspectionPhotoTokens: req.InspectionPhotoTokens,
		InspectionNote:        req.InspectionNote,
	})
	if err != nil {
		response.GrpcErr(c, "aftersales", err)
		return
	}

	response.GrpcResult(c, resp.Code, resp.Message, nil)
}

// @Summary      賣家取消出貨
// @Description  賣家取消已付款未出貨的訂單（僅限 status=10(已付款) / 20(待出貨) 狀態），自動啟動退款流程
// @Tags         售後 (AfterSales)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        order_no  path  string                  true  "訂單編號"
// @Param        request   body  CancelShipmentRequest   true  "取消原因"
// @Success      200  {object}  object{code=int,message=string,data=CancelShipmentResultResponse}
// @Failure      400  {object}  object{code=int,message=string}
// @Failure      401  {object}  object{code=int,message=string}
// @Router       /app/orders/{order_no}/seller_cancellations [post]
func (h *Holder) CancelShipment(c *gin.Context) {
	sellerID, ok := h.resolveStoreID(c)
	if !ok {
		return
	}

	orderNo := c.Param("order_no")
	if orderNo == "" {
		response.BadRequest(c, "order_no is required")
		return
	}

	var req CancelShipmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	resp, err := h.Aftersales.CancelShipment(c.Request.Context(), &pb.CancelShipmentRequest{
		StoreId: int64(sellerID),
		OrderNo: orderNo,
		Reason:  req.Reason,
		Remark:  req.Remark,
	})
	if err != nil {
		response.GrpcErr(c, "aftersales", err)
		return
	}

	d := resp.GetData()
	response.GrpcResult(c, resp.Code, resp.Message, CancelShipmentResultResponse{
		OrderNo:      d.GetOrderNo(),
		RefundAmount: d.GetRefundAmount(),
	})
}

var _ = strconv.Itoa

type SubmitAppealRequest struct {
	Reason              string   `json:"reason" binding:"required,max=128"`
	Description         string   `json:"description" binding:"max=1000"`
	EvidencePhotoTokens []string `json:"evidencePhotoTokens" binding:"max=5"`
}

type SubmitAppealResponse struct {
	AppealId    string `json:"appealId"`
	AppealState string `json:"appealState"`
}

type ArbitrationResponse struct {
	Decision *PlatformDecisionResponse `json:"decision,omitempty"`
	State    string                    `json:"state"`
	Timeline []AppealEventResponse     `json:"timeline"`
}

type AppealEventResponse struct {
	EventType   string `json:"eventType"`
	Timestamp   string `json:"timestamp"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

type PlatformDecisionResponse struct {
	Outcome      string `json:"outcome"`
	RefundAmount string `json:"refundAmount,omitempty"`
	Reason       string `json:"reason"`
	DecidedAt    string `json:"decidedAt"`
}

type AppealSummaryResponse struct {
	CaseNo            string `json:"caseNo"`
	OrderNo           string `json:"orderNo"`
	BuyerId           string `json:"buyerId"`
	StoreId           string `json:"storeId"`
	AppealState       string `json:"appealState"`
	AppealSubmittedAt string `json:"appealSubmittedAt"`
	LastRejectedAt    string `json:"lastRejectedAt"`
	RefundableAmount  string `json:"refundableAmount"`

	BuyerName       string `json:"buyerName"`
	BuyerAvatarKey  string `json:"avatarKey"`
	BuyerAvatarUrl  string `json:"avatarUrl"`
	SellerName      string `json:"sellerName"`
	SellerAvatarKey string `json:"logoKey"`
	SellerAvatarUrl string `json:"logoUrl"`
}

type AdminAppealDetailResponse struct {
	ProviderContext *AdminProviderContextResponse `json:"providerContext,omitempty"`
	AdminContext    AdminContextResponse          `json:"adminContext"`
	Arbitration     ArbitrationResponse           `json:"arbitration"`
	CaseDetail      AfterSaleCaseDetailResponse   `json:"caseDetail"`
}

type AdminProviderContextResponse struct {
	ProviderSource   string `json:"providerSource"`
	ProviderStatus   string `json:"providerStatus"`
	ProviderMessage  string `json:"providerMessage"`
	ProviderRefundNo string `json:"providerRefundNo,omitempty"`
	ShipTradeNo      string `json:"shipTradeNo,omitempty"`
}

type AdminContextResponse struct {
	DecidedByAdminId       string `json:"decidedByAdminId,omitempty"`
	BuyerAppealReason      string `json:"buyerAppealReason"`
	BuyerAppealDescription string `json:"buyerAppealDescription"`
	SellerRejectReason     string `json:"sellerRejectReason"`
	SellerRejectMessage    string `json:"sellerRejectMessage"`
	BuyerName              string `json:"buyerName"`
	BuyerAvatarKey         string `json:"avatarKey"`
	BuyerAvatarUrl         string `json:"avatarUrl"`
	SellerName             string `json:"sellerName"`
	SellerAvatarKey        string `json:"logoKey"`
	SellerAvatarUrl        string `json:"logoUrl"`
}

type DecideAppealRequest struct {
	Outcome      string `json:"outcome" binding:"required"`
	RefundAmount string `json:"refundAmount,omitempty"`
	Reason       string `json:"reason" binding:"required,max=1000"`
}

type DecideAppealResponse struct {
	CaseNo       string `json:"caseNo"`
	Outcome      string `json:"outcome"`
	RefundAmount string `json:"refundAmount,omitempty"`
}

func convertArbitration(data *pb.ArbitrationData) ArbitrationResponse {
	if data == nil {
		return ArbitrationResponse{}
	}
	timeline := make([]AppealEventResponse, 0, len(data.GetTimeline()))
	for _, ev := range data.GetTimeline() {
		timeline = append(timeline, AppealEventResponse{
			EventType:   ev.GetEventType(),
			Timestamp:   ev.GetTimestamp(),
			Label:       ev.GetLabel(),
			Description: ev.GetDescription(),
		})
	}

	resp := ArbitrationResponse{
		State:    data.GetState(),
		Timeline: timeline,
	}

	if d := data.GetDecision(); d != nil && d.GetOutcome() != "" {
		resp.Decision = &PlatformDecisionResponse{
			Outcome:      d.GetOutcome(),
			RefundAmount: d.GetRefundAmount(),
			Reason:       d.GetReason(),
			DecidedAt:    d.GetDecidedAt(),
		}
	}
	return resp
}

// @Summary      提交申訴
// @Description  買家對已被賣家拒絕的售後案件向平台提交申訴，72 小時內限一次
// @Tags         售後 (AfterSales)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        case_no  path  string               true  "案件編號"
// @Param        body     body  SubmitAppealRequest  true  "申訴請求"
// @Success      200  {object}  object{code=int,message=string,data=SubmitAppealResponse}
// @Failure      401  {object}  object{code=int,message=string}
// @Failure      409  {object}  object{code=int,message=string}
// @Router       /app/after_sales/{case_no}/appeal [post]
func (h *Holder) SubmitAppeal(c *gin.Context) {
	accountID, ok := getAccountID(c)
	if !ok || accountID == 0 {
		response.Unauthorized(c)
		return
	}
	buyerID, ok := h.resolveBuyerIDFor(c, accountID)
	if !ok {
		return
	}
	caseNo := c.Param("case_no")
	if caseNo == "" {
		response.BadRequest(c, "case_no is required")
		return
	}
	var req SubmitAppealRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	resp, err := h.Aftersales.SubmitAppeal(c.Request.Context(), &pb.SubmitAppealRequest{
		BuyerId:             int64(buyerID),
		CaseNo:              caseNo,
		Reason:              req.Reason,
		Description:         req.Description,
		EvidencePhotoTokens: req.EvidencePhotoTokens,
	})
	if err != nil {
		response.GrpcErr(c, "aftersales", err)
		return
	}
	d := resp.GetData()
	response.GrpcResult(c, resp.GetCode(), resp.GetMessage(), SubmitAppealResponse{
		AppealId:    d.GetAppealId(),
		AppealState: d.GetAppealState(),
	})
}

// @Summary      查詢申訴裁決
// @Description  買家查詢申訴的 timeline 與裁決結果
// @Tags         售後 (AfterSales)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        case_no  path  string  true  "案件編號"
// @Success      200  {object}  object{code=int,message=string,data=ArbitrationResponse}
// @Failure      401  {object}  object{code=int,message=string}
// @Failure      409  {object}  object{code=int,message=string}
// @Router       /app/after_sales/{case_no}/arbitration [get]
func (h *Holder) GetArbitration(c *gin.Context) {
	accountID, ok := getAccountID(c)
	if !ok || accountID == 0 {
		response.Unauthorized(c)
		return
	}
	buyerID, ok := h.resolveBuyerIDFor(c, accountID)
	if !ok {
		return
	}
	caseNo := c.Param("case_no")
	if caseNo == "" {
		response.BadRequest(c, "case_no is required")
		return
	}
	resp, err := h.Aftersales.GetArbitration(c.Request.Context(), &pb.GetArbitrationRequest{
		BuyerId: int64(buyerID),
		CaseNo:  caseNo,
	})
	if err != nil {
		response.GrpcErr(c, "aftersales", err)
		return
	}
	response.GrpcResult(c, resp.GetCode(), resp.GetMessage(), convertArbitration(resp.GetData()))
}

// @Summary      賣家查詢申訴裁決
// @Description  賣家 read-only 查看自己售後案件的申訴狀態與裁決結果
// @Tags         售後-賣家 (AfterSales-Seller)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        case_no  path  string  true  "案件編號"
// @Success      200  {object}  object{code=int,message=string,data=ArbitrationResponse}
// @Failure      401  {object}  object{code=int,message=string}
// @Failure      409  {object}  object{code=int,message=string}
// @Router       /app/seller/after_sales/{case_no}/arbitration [get]
func (h *Holder) GetSellerArbitration(c *gin.Context) {
	sellerID, ok := h.resolveStoreID(c)
	if !ok {
		return
	}
	caseNo := c.Param("case_no")
	if caseNo == "" {
		response.BadRequest(c, "case_no is required")
		return
	}
	resp, err := h.Aftersales.GetSellerArbitration(c.Request.Context(), &pb.GetSellerArbitrationRequest{
		StoreId: int64(sellerID),
		CaseNo:  caseNo,
	})
	if err != nil {
		response.GrpcErr(c, "aftersales", err)
		return
	}
	response.GrpcResult(c, resp.GetCode(), resp.GetMessage(), convertArbitration(resp.GetData()))
}

const appealStateFilterAll = "all"

var allowedAppealStateFilters = map[string]struct{}{
	"":                                    {},
	codemeta.AfterSaleAppealStateAppealed: {},
	codemeta.AfterSaleAppealStateInvestigating: {},
	codemeta.AfterSaleAppealStateResolved:      {},
	appealStateFilterAll:                       {},
}

// @Summary      Admin 待裁決列表
// @Description  Admin 查詢待裁決的申訴案件列表，預設 appeal_state=10（已申訴）
// @Tags         售後-Admin (AfterSales-Admin)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        appeal_state  query  string  false  "AfterSaleAppealState value: 10=已申訴（預設）/ 20=平台調查中 / 30=已裁決 / all=不限"
// @Param        page          query  string  false  "頁碼，預設 1"
// @Param        page_size     query  string  false  "每頁筆數，預設 20，最大 100"
// @Success      200  {object}  object{code=int,message=string,data=object{records=[]AppealSummaryResponse,total=string,page=string,pageSize=string}}
// @Failure      400  {object}  object{code=int,message=string}
// @Failure      401  {object}  object{code=int,message=string}
// @Router       /admin/after_sales/appeals [get]
func (h *Holder) ListAppealsForAdmin(c *gin.Context) {
	accountID, ok := getAccountID(c)
	if !ok || accountID == 0 {
		response.Unauthorized(c)
		return
	}
	appealState := c.DefaultQuery("appeal_state", "")
	if _, valid := allowedAppealStateFilters[appealState]; !valid {
		response.BadRequest(c, "invalid appeal_state: must be one of 10 / 20 / 30 / all")
		return
	}
	page := c.DefaultQuery("page", defaultPageStr)
	pageSize := c.DefaultQuery("page_size", defaultPageSizeStr)

	resp, err := h.Aftersales.ListAppealsForAdmin(c.Request.Context(), &pb.ListAppealsForAdminRequest{
		AccountId:   accountID,
		AppealState: appealState,
		Page:        page,
		PageSize:    pageSize,
	})
	if err != nil {
		response.GrpcErr(c, "aftersales", err)
		return
	}
	data := resp.GetData()
	records := make([]AppealSummaryResponse, 0, len(data.GetRecords()))
	for _, r := range data.GetRecords() {
		records = append(records, AppealSummaryResponse{
			CaseNo:            r.GetCaseNo(),
			OrderNo:           r.GetOrderNo(),
			BuyerId:           r.GetBuyerId(),
			StoreId:           r.GetStoreId(),
			AppealState:       r.GetAppealState(),
			AppealSubmittedAt: r.GetAppealSubmittedAt(),
			LastRejectedAt:    r.GetLastRejectedAt(),
			RefundableAmount:  r.GetRefundableAmount(),
			BuyerName:         r.GetBuyerName(),
			BuyerAvatarKey:    r.GetBuyerAvatarKey(),
			BuyerAvatarUrl:    buildURL(h.MediaBaseURL, r.GetBuyerAvatarKey()),
			SellerName:        r.GetSellerName(),
			SellerAvatarKey:   r.GetSellerAvatarKey(),
			SellerAvatarUrl:   buildURL(h.MediaBaseURL, r.GetSellerAvatarKey()),
		})
	}
	response.GrpcResult(c, resp.GetCode(), resp.GetMessage(), response.PageData{
		Records:  records,
		Total:    data.GetTotal(),
		Page:     data.GetPage(),
		PageSize: data.GetPageSize(),
	})
}

// @Summary      Admin 裁決申訴
// @Description  Admin 對申訴案件做出裁決（FULL_REFUND / PARTIAL_REFUND / REJECT_APPEAL）
// @Tags         售後-Admin (AfterSales-Admin)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        case_no  path  string               true  "案件編號"
// @Param        body     body  DecideAppealRequest  true  "裁決請求"
// @Success      200  {object}  object{code=int,message=string,data=DecideAppealResponse}
// @Failure      400  {object}  object{code=int,message=string}
// @Failure      401  {object}  object{code=int,message=string}
// @Failure      409  {object}  object{code=int,message=string}
// @Router       /admin/after_sales/{case_no}/decide [post]
func (h *Holder) DecideAppealForAdmin(c *gin.Context) {
	accountID, ok := getAccountID(c)
	if !ok || accountID == 0 {
		response.Unauthorized(c)
		return
	}
	caseNo := c.Param("case_no")
	if caseNo == "" {
		response.BadRequest(c, "case_no is required")
		return
	}
	var req DecideAppealRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	resp, err := h.Aftersales.DecideAppealForAdmin(c.Request.Context(), &pb.DecideAppealForAdminRequest{
		AccountId:    accountID,
		CaseNo:       caseNo,
		Outcome:      req.Outcome,
		RefundAmount: req.RefundAmount,
		Reason:       req.Reason,
	})
	if err != nil {
		response.GrpcErr(c, "aftersales", err)
		return
	}
	d := resp.GetData()
	response.GrpcResult(c, resp.GetCode(), resp.GetMessage(), DecideAppealResponse{
		CaseNo:       d.GetCaseNo(),
		Outcome:      d.GetOutcome(),
		RefundAmount: d.GetRefundAmount(),
	})
}

// @Summary      Admin 單案詳情
// @Description  Admin 查詢單一售後案件完整資訊，含買家申訴理由 / 證據照片 / 賣家原始拒絕理由等裁決依據。查詢範圍不限 appeal_state。
// @Tags         售後-Admin (AfterSales-Admin)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        case_no  path  string  true  "案件編號"
// @Success      200  {object}  object{code=int,message=string,data=AdminAppealDetailResponse}
// @Failure      401  {object}  object{code=int,message=string}
// @Failure      404  {object}  object{code=int,message=string}
// @Router       /admin/after_sales/{case_no} [get]
func (h *Holder) GetAppealDetailForAdmin(c *gin.Context) {
	accountID, ok := getAccountID(c)
	if !ok || accountID == 0 {
		response.Unauthorized(c)
		return
	}
	caseNo := c.Param("case_no")
	if caseNo == "" {
		response.BadRequest(c, "case_no is required")
		return
	}
	resp, err := h.Aftersales.GetAppealDetailForAdmin(c.Request.Context(), &pb.GetAppealDetailForAdminRequest{
		AccountId: accountID,
		CaseNo:    caseNo,
	})
	if err != nil {
		response.GrpcErr(c, "aftersales", err)
		return
	}
	data := resp.GetData()
	if data == nil {
		response.GrpcResult(c, resp.GetCode(), resp.GetMessage(), AdminAppealDetailResponse{})
		return
	}

	detail := AdminAppealDetailResponse{
		CaseDetail:  convertAfterSaleDetail(data.GetCaseDetail(), h.MediaBaseURL),
		Arbitration: convertArbitration(data.GetArbitration()),
	}
	if ac := data.GetAdminContext(); ac != nil {
		detail.AdminContext = AdminContextResponse{
			DecidedByAdminId:       ac.GetDecidedByAdminId(),
			BuyerAppealReason:      ac.GetBuyerAppealReason(),
			BuyerAppealDescription: ac.GetBuyerAppealDescription(),
			SellerRejectReason:     ac.GetSellerRejectReason(),
			SellerRejectMessage:    ac.GetSellerRejectMessage(),
			BuyerName:              ac.GetBuyerName(),
			BuyerAvatarKey:         ac.GetBuyerAvatarKey(),
			BuyerAvatarUrl:         buildURL(h.MediaBaseURL, ac.GetBuyerAvatarKey()),
			SellerName:             ac.GetSellerName(),
			SellerAvatarKey:        ac.GetSellerAvatarKey(),
			SellerAvatarUrl:        buildURL(h.MediaBaseURL, ac.GetSellerAvatarKey()),
		}
	}
	if pc := data.GetProviderContext(); pc != nil && pc.GetProviderSource() != "" {
		detail.ProviderContext = &AdminProviderContextResponse{
			ProviderSource:   pc.GetProviderSource(),
			ProviderStatus:   pc.GetProviderStatus(),
			ProviderMessage:  pc.GetProviderMessage(),
			ProviderRefundNo: pc.GetProviderRefundNo(),
			ShipTradeNo:      pc.GetShipTradeNo(),
		}
	}
	response.GrpcResult(c, resp.GetCode(), resp.GetMessage(), detail)
}
