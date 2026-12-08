package handler

import (
	"github.com/Will413028/hawkr/gateway/internal/response"
	pb "github.com/Will413028/hawkr/go-pkg/proto/product"
	"github.com/gin-gonic/gin"
)

type SellerProductCertificationApplicationItem struct {
	ID                string  `json:"id" example:"843856384063471760"`
	ProductID         string  `json:"productId" example:"843856384063471755"`
	CertificationType string  `json:"certificationType" example:"3701"`
	CertificateNo     string  `json:"certificateNo" example:"1-009-300022"`
	Status            string  `json:"status" example:"APPROVED"`
	GovVerifyState    string  `json:"govVerifyState" example:"VERIFIED"`
	GovVerifiedAt     *string `json:"govVerifiedAt" example:"2026-08-26T04:12:07Z"`
	SubmittedAt       *string `json:"submittedAt" example:"2026-08-26T04:12:05Z"`
	ReviewedAt        *string `json:"reviewedAt"`
	ReasonCode        *string `json:"reasonCode"`
	PublicReason      *string `json:"publicReason"`
	Version           string  `json:"version" example:"1"`
}

func toSellerCertificationApplication(app *pb.ProductCertificationApplication) SellerProductCertificationApplicationItem {
	if app == nil {
		return SellerProductCertificationApplicationItem{}
	}
	return SellerProductCertificationApplicationItem{
		ID:                app.GetId(),
		ProductID:         app.GetProductId(),
		CertificationType: app.GetCertificationType(),
		CertificateNo:     app.GetCertificateNo(),
		Status:            app.GetStatus(),
		GovVerifyState:    app.GetGovVerifyState(),
		GovVerifiedAt:     nilIfEmptyStr(app.GetGovVerifiedAt()),
		SubmittedAt:       nilIfEmptyStr(app.GetSubmittedAt()),
		ReviewedAt:        nilIfEmptyStr(app.GetReviewedAt()),
		ReasonCode:        nilIfEmptyStr(app.GetReasonCode()),
		PublicReason:      nilIfEmptyStr(app.GetPublicReason()),
		Version:           app.GetVersion(),
	}
}

func nilIfEmptyStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func toSellerCertificationApplications(apps []*pb.ProductCertificationApplication) []SellerProductCertificationApplicationItem {
	out := make([]SellerProductCertificationApplicationItem, 0, len(apps))
	for _, app := range apps {
		if app != nil {
			out = append(out, toSellerCertificationApplication(app))
		}
	}
	return out
}

type SubmitProductCertificationRequest struct {
	CertificationType string `json:"certificationType" binding:"required" example:"3701"`
	CertificateNo     string `json:"certificateNo" binding:"required" example:"1-009-300022"`
	IdempotencyKey    string `json:"idempotencyKey" binding:"required" example:"cert-2f0c1f2e"`
}

type WithdrawProductCertificationRequest struct {
	ExpectedVersion string `json:"expectedVersion" binding:"required" example:"2"`
	IdempotencyKey  string `json:"idempotencyKey" binding:"required" example:"cert-wd-2f0c1f2e"`
}

func (h *Holder) sellerCertificationIdentity(c *gin.Context) (accountID int64, storeID int64, ok bool) {
	accountID, ok = getAccountID(c)
	if !ok {
		response.Unauthorized(c)
		return 0, 0, false
	}
	store, ok := h.resolveStoreIDFor(c, accountID)
	if !ok {
		return 0, 0, false
	}
	return accountID, int64(store), true
}

func sellerProductIDParam(c *gin.Context) (string, bool) {
	productID := c.Param("product_id")
	if productID == "" {
		productID = c.Param("id")
	}
	if productID == "" {
		response.BadRequest(c, "invalid product id")
		return "", false
	}
	return productID, true
}

// @Summary      取得商品認證申請列表
// @Description  列出指定商品的認證申請與審核狀態。僅限商品擁有者存取（非本人商品一律 404，避免以商品 ID 枚舉他人資料）。分頁三欄 total/page/pageSize 皆為字串。
// @Tags         商家商品 (Seller Product)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id         path   string  true   "商品 ID（TSID 數字字串）"
// @Param        status     query  string  false  "依申請狀態篩選（ProductCertificationStatus）；省略＝不篩"
// @Param        page       query  string  false  "頁碼（數字字串，預設 1）"
// @Param        page_size  query  string  false  "每頁筆數（數字字串，預設 20）"
// @Success      200  {object}  object{code=int,message=string,data=object{records=[]SellerProductCertificationApplicationItem,total=string,page=string,pageSize=string}}
// @Failure      400  {object}  object{code=int,message=string,traceId=string}
// @Failure      401  {object}  object{code=int,message=string,traceId=string}
// @Failure      403  {object}  object{code=int,message=string,traceId=string}
// @Failure      404  {object}  object{code=int,message=string,traceId=string}
// @Router       /app/products/{id}/certification_applications [get]
func (h *Holder) ListSellerProductCertificationApplications(c *gin.Context) {
	accountID, storeID, ok := h.sellerCertificationIdentity(c)
	if !ok {
		return
	}
	productID, ok := sellerProductIDParam(c)
	if !ok {
		return
	}

	resp, err := h.Product.ListProductCertificationApplications(c.Request.Context(), &pb.ListProductCertificationApplicationsRequest{
		ProductId: productID,
		Status:    c.Query("status"),
		Page:      c.DefaultQuery("page", "1"),
		PageSize:  c.DefaultQuery("page_size", "20"),
		AccountId: accountID,
		StoreId:   storeID,
	})
	if err != nil {
		response.GrpcErr(c, "product", err)
		return
	}
	if resp.GetCode() != 0 {
		response.BizStatus(c, resp.GetCode(), resp.GetMessage())
		return
	}

	response.Page(c,
		toSellerCertificationApplications(resp.GetRecords()),
		resp.GetTotal(), resp.GetPage(), resp.GetPageSize())
}

// @Summary      送出商品認證申請
// @Description  為指定商品送出一筆農業認證申請。同步快取命中「有效」且該類型允許自動核准時會直接核准，否則落審核中並排背景查驗。重送同一組 (類型, 編號) 為冪等 no-op；同類型已有待審且編號不同時回 3029。
// @Tags         商家商品 (Seller Product)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path  string                             true  "商品 ID（TSID 數字字串）"
// @Param        request  body  SubmitProductCertificationRequest  true  "認證申請請求"
// @Success      200  {object}  object{code=int,message=string,data=SellerProductCertificationApplicationItem}
// @Failure      400  {object}  object{code=int,message=string,traceId=string}
// @Failure      401  {object}  object{code=int,message=string,traceId=string}
// @Failure      403  {object}  object{code=int,message=string,traceId=string}
// @Failure      404  {object}  object{code=int,message=string,traceId=string}
// @Failure      409  {object}  object{code=int,message=string,traceId=string}
// @Router       /app/products/{id}/certification_applications [post]
func (h *Holder) SubmitSellerProductCertification(c *gin.Context) {
	accountID, storeID, ok := h.sellerCertificationIdentity(c)
	if !ok {
		return
	}
	productID, ok := sellerProductIDParam(c)
	if !ok {
		return
	}

	var req SubmitProductCertificationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request: "+err.Error())
		return
	}

	resp, err := h.Product.SubmitProductCertification(c.Request.Context(), &pb.SubmitProductCertificationRequest{
		ProductId:         productID,
		CertificationType: req.CertificationType,
		CertificateNo:     req.CertificateNo,
		IdempotencyKey:    req.IdempotencyKey,
		AccountId:         accountID,
		StoreId:           storeID,
	})
	if err != nil {
		response.GrpcErr(c, "product", err)
		return
	}
	if resp.GetCode() != 0 {
		response.BizStatus(c, resp.GetCode(), resp.GetMessage())
		return
	}

	response.OK(c, toSellerCertificationApplication(resp.GetData()))
}

// @Summary      撤回商品認證申請
// @Description  撤回一筆尚未裁決的認證申請。expectedVersion 不符或該筆已被裁決回 3026；狀態不允許撤回回 3027。
// @Tags         商家商品 (Seller Product)
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id              path  string                               true  "商品 ID（TSID 數字字串）"
// @Param        application_id  path  string                               true  "認證申請 ID（TSID 數字字串）"
// @Param        request         body  WithdrawProductCertificationRequest  true  "撤回請求"
// @Success      200  {object}  object{code=int,message=string,data=SellerProductCertificationApplicationItem}
// @Failure      400  {object}  object{code=int,message=string,traceId=string}
// @Failure      401  {object}  object{code=int,message=string,traceId=string}
// @Failure      403  {object}  object{code=int,message=string,traceId=string}
// @Failure      404  {object}  object{code=int,message=string,traceId=string}
// @Failure      409  {object}  object{code=int,message=string,traceId=string}
// @Router       /app/products/{id}/certification_applications/{application_id}/withdraw [post]
func (h *Holder) WithdrawSellerProductCertification(c *gin.Context) {
	accountID, storeID, ok := h.sellerCertificationIdentity(c)
	if !ok {
		return
	}
	productID, ok := sellerProductIDParam(c)
	if !ok {
		return
	}
	applicationID := c.Param("application_id")
	if applicationID == "" {
		response.BadRequest(c, "invalid application id")
		return
	}

	var req WithdrawProductCertificationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request: "+err.Error())
		return
	}

	resp, err := h.Product.WithdrawProductCertification(c.Request.Context(), &pb.WithdrawProductCertificationRequest{
		ProductId:       productID,
		ApplicationId:   applicationID,
		ExpectedVersion: req.ExpectedVersion,
		IdempotencyKey:  req.IdempotencyKey,
		AccountId:       accountID,
		StoreId:         storeID,
	})
	if err != nil {
		response.GrpcErr(c, "product", err)
		return
	}
	if resp.GetCode() != 0 {
		response.BizStatus(c, resp.GetCode(), resp.GetMessage())
		return
	}

	response.OK(c, toSellerCertificationApplication(resp.GetData()))
}
