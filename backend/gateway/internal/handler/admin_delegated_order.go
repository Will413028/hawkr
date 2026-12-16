package handler

import (
	"context"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Will413028/hawkr/gateway/internal/authz"
	"github.com/Will413028/hawkr/gateway/internal/handler/delegation"
	"github.com/Will413028/hawkr/gateway/internal/response"
	"github.com/Will413028/hawkr/go-pkg/codemeta"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	commonpb "github.com/Will413028/hawkr/go-pkg/proto/common"
	orderpb "github.com/Will413028/hawkr/go-pkg/proto/order"
	"github.com/Will413028/hawkr/go-pkg/timeutil"
	"github.com/Will413028/hawkr/go-pkg/twaddr"
	"github.com/gin-gonic/gin"
)

type DelegatedOrderBuyer struct {
	DisplayName string `json:"displayName"`
}

type DelegatedOrderRecipient struct {
	Name        string `json:"name"`
	MaskedPhone string `json:"maskedPhone"`
	City        string `json:"city"`
	District    string `json:"district"`
}

type DelegatedOrderListRecipient struct {
	Name     string `json:"name"`
	City     string `json:"city"`
	District string `json:"district"`
}

type DelegatedOrderListItem struct {
	OrderNo          string                      `json:"orderNo"`
	CreatedAt        string                      `json:"createdAt"`
	Status           string                      `json:"status"`
	StatusLabel      string                      `json:"statusLabel"`
	ItemCount        string                      `json:"itemCount"`
	FirstProductName string                      `json:"firstProductName"`
	TotalAmount      string                      `json:"totalAmount"`
	ShippingMethod   string                      `json:"shippingMethod"`
	DeliveryTemp     string                      `json:"deliveryTemp"`
	Buyer            DelegatedOrderBuyer         `json:"buyer"`
	Recipient        DelegatedOrderListRecipient `json:"recipient"`
}

type DelegatedOrderItem struct {
	ProductID       string `json:"productId"`
	ProductName     string `json:"productName"`
	SkuID           string `json:"skuId"`
	SkuName         string `json:"skuName"`
	Quantity        string `json:"quantity"`
	UnitPrice       string `json:"unitPrice"`
	ListPrice       string `json:"listPrice"`
	ActualPayAmount string `json:"actualPayAmount"`
	ImageKey        string `json:"imageKey"`
}

type DelegatedOrderTimelineEntry struct {
	Status      string `json:"status"`
	StatusLabel string `json:"statusLabel"`
	OccurredAt  string `json:"occurredAt"`
}

type DelegatedOrderDetail struct {
	OrderNo        string                        `json:"orderNo"`
	CreatedAt      string                        `json:"createdAt"`
	Status         string                        `json:"status"`
	StatusLabel    string                        `json:"statusLabel"`
	PaymentMethod  string                        `json:"paymentMethod"`
	ShippingMethod string                        `json:"shippingMethod"`
	DeliveryTemp   string                        `json:"deliveryTemp"`
	ItemCount      string                        `json:"itemCount"`
	ItemsSubtotal  string                        `json:"itemsSubtotal"`
	TotalAmount    string                        `json:"totalAmount"`
	ShippingFee    string                        `json:"shippingFee"`
	DiscountAmount string                        `json:"discountAmount"`
	CancelReason   string                        `json:"cancelReason"`
	CancelRemark   string                        `json:"cancelRemark"`
	CancelByRole   string                        `json:"cancelByRole"`
	Buyer          DelegatedOrderBuyer           `json:"buyer"`
	Recipient      DelegatedOrderRecipient       `json:"recipient"`
	Items          []DelegatedOrderItem          `json:"items"`
	Timeline       []DelegatedOrderTimelineEntry `json:"timeline"`
	OrderRemark    string                        `json:"orderRemark"`
	ShippingNote   string                        `json:"shippingNote"`
}

type DelegatedRecipientContact struct {
	Name        string `json:"name"`
	Phone       string `json:"phone"`
	FullAddress string `json:"fullAddress"`
	ZipCode     string `json:"zipCode"`
}

type DelegatedRecipientContactData struct {
	AuditLogID string                    `json:"auditLogId"`
	Recipient  DelegatedRecipientContact `json:"recipient"`
}

// @Summary      代行訂單列表
// @Description  §6.1.10 的唯讀訂單列表，capability = orders.read。keyword 為模糊搜尋，比對範圍恰為訂單編號、收件人姓名與品項名稱（商品／規格）——刻意不含收件人電話與完整地址，那兩者列表投影本來就看不到，拿來當搜尋條件等於在不揭露值的前提下確認它存在。每一列帶 firstProductName（第一件品項名，product_name 為空時退回 sku_name），與 itemCount 一起讓畫面說得出 keyword 命中的是哪一件。date_from／date_to 依建單時間篩選。
// @Tags         代行營運 (Delegated Operations)
// @Accept       json
// @Produce      json
// @Param        X-HK-Operation-Session  header  string  true   "代行工作階段憑證"
// @Param        store_id                path    string  true   "目標店家 store_id"
// @Param        status                  query   string  false  "訂單狀態碼，支援逗號分隔多值（如 20,30）"
// @Param        keyword                 query   string  false  "模糊搜尋，比對訂單編號／收件人姓名／品項名稱，上限 255 字"
// @Param        date_from               query   string  false  "建單時間下界，ISO 8601 UTC（2026-08-01T00:00:00Z）"
// @Param        date_to                 query   string  false  "建單時間上界，ISO 8601 UTC；早於 date_from 回 9260"
// @Param        page                    query   string  false  "頁碼，預設 1"
// @Param        page_size               query   string  false  "每頁筆數，1–50，預設 20（越界回 9260，不靜默夾值）"
// @Success      200  {object}  object{code=int,message=string,data=object{records=[]handler.DelegatedOrderListItem,total=string,page=string,pageSize=string}}
// @Failure      400  {object}  object{code=int,message=string,traceId=string}
// @Failure      401  {object}  object{code=int,message=string,traceId=string}
// @Failure      403  {object}  object{code=int,message=string,traceId=string}
// @Failure      424  {object}  object{code=int,message=string,traceId=string}
// @Router       /admin/sellers/{store_id}/orders [get]
func (h *Holder) ListDelegatedOrders(c *gin.Context) {
	req, ok := resolveDelegatedRequest(c, false)
	if !ok {
		return
	}
	page, pageSize, ok := delegatedPaging(c)
	if !ok {
		return
	}
	keyword, ok := delegatedKeyword(c)
	if !ok {
		return
	}
	dateFrom, dateTo, ok := delegatedDateRange(c)
	if !ok {
		return
	}
	if h.Order == nil {
		denyDelegated(c, upstreamDenial())
		return
	}

	orch := h.orchestrator()
	resp, err := h.Order.GetSellerOrdersForDelegation(c.Request.Context(), &orderpb.GetSellerOrdersRequest{
		StoreId:      req.StoreID,
		StatusFilter: c.Query("status"),
		Keyword:      keyword,
		DateFrom:     dateFrom,
		DateTo:       dateTo,
		Page: &orderpb.PageRequest{
			Page: strconv.FormatInt(int64(page), 10),
			Size: strconv.FormatInt(int64(pageSize), 10),
		},
		Delegation: orch.Context(delegation.Spec{Session: req.Session}, authz.AdminCapOrdersRead, ""),
	}, h.Delegation.GrpcDeadlineDomainReadMs)
	if err != nil {
		denyDelegated(c, denialFromGrpcErr(err))
		return
	}
	if resp.GetCode() != 0 {
		if resp.GetCode() == bizcode.DelegationResourceNotOwned {
			orch.RecordReadDenial(c.Request.Context(), req.readDenial("order", "", resp.GetCode()))
		}
		denyDelegated(c, delegationDenialFromCode(resp.GetCode(), resp.GetMessage()))
		return
	}

	if denial := orch.RecordReadSuccess(c.Request.Context(), req.readSuccess("order", "")); denial != nil {
		denyDelegated(c, denial)
		return
	}

	records := make([]DelegatedOrderListItem, 0, len(resp.GetOrders()))
	for _, o := range resp.GetOrders() {
		city, district := splitMaskedAddress(o.GetShippingAddress())
		records = append(records, DelegatedOrderListItem{
			OrderNo:          o.GetOrderNo(),
			CreatedAt:        normalizeOrderTime(o.GetCreateTime()),
			Status:           o.GetStatus(),
			StatusLabel:      codemeta.OrderStatusLabel(o.GetStatus()),
			ItemCount:        o.GetItemCount(),
			FirstProductName: firstDelegatedProductName(o.GetItems()),
			TotalAmount:      o.GetTotalActualAmount(),
			ShippingMethod:   o.GetShippingMethod(),
			DeliveryTemp:     o.GetDeliveryTemp(),
			Buyer:            DelegatedOrderBuyer{DisplayName: o.GetBuyerNickname()},
			Recipient: DelegatedOrderListRecipient{
				Name:     o.GetRecipientName(),
				City:     city,
				District: district,
			},
		})
	}
	meta := resp.GetMeta()
	response.Page(c, records, meta.GetTotalItems(), meta.GetCurrentPage(), strconv.FormatInt(int64(pageSize), 10))
}

func firstDelegatedProductName(items []*orderpb.OrderItemView) string {
	if len(items) == 0 {
		return ""
	}
	first := items[0]
	if name := strings.TrimSpace(first.GetProductName()); name != "" {
		return name
	}
	return strings.TrimSpace(first.GetSkuName())
}

func (h *Holder) GetDelegatedOrder(c *gin.Context) {
	req, ok := resolveDelegatedRequest(c, false)
	if !ok {
		return
	}
	orderNo := c.Param("order_no")
	orch := h.orchestrator()
	detail, denial := h.readDelegatedOrder(c.Request.Context(), req, orderNo, false,
		orch.Context(delegation.Spec{Session: req.Session}, authz.AdminCapOrdersRead, ""))
	if denial != nil {
		if denial.Code == bizcode.DelegationResourceNotOwned {
			orch.RecordReadDenial(c.Request.Context(), req.readDenial("order", orderNo, denial.Code))
		}
		denyDelegated(c, denial)
		return
	}
	if denial := orch.RecordReadSuccess(c.Request.Context(), req.readSuccess("order", orderNo)); denial != nil {
		denyDelegated(c, denial)
		return
	}
	response.OK(c, delegatedOrderDetailDTO(detail))
}

func (h *Holder) RevealDelegatedRecipientContact(c *gin.Context) {
	req, ok := resolveDelegatedRequest(c, false)
	if !ok {
		return
	}
	orderNo := c.Param("order_no")
	orch := h.orchestrator()
	result, denial := orch.Orchestrate(c.Request.Context(), delegation.Spec{
		Session:          req.Session,
		Action:           "ORDER_PII_REVEAL",
		ResourceType:     "order",
		ReadCap:          authz.AdminCapOrdersRead,
		WriteCap:         authz.AdminCapOrdersRead,
		SnapshotFields:   nil,
		IdempotencyKey:   "",
		RequestID:        req.RequestID,
		CorrelationID:    req.CorrelationID,
		UserAgent:        req.UserAgent,
		ResourceID:       orderNo,
		ResourceName:     orderNo,
		SnapshotOverride: map[string]any{"revealedFields": []string{"phone", "fullAddress"}},
		Write: func(ctx context.Context, dctx *commonpb.DelegationContext) (*delegation.Resource, *delegation.Denial) {
			detail, denial := h.readDelegatedOrder(ctx, req, orderNo, true, dctx)
			if denial != nil {
				return nil, denial
			}
			full := detail.GetShippingAddress()
			return &delegation.Resource{
				ID:     orderNo,
				Name:   orderNo,
				Fields: map[string]any{},
				Payload: DelegatedRecipientContact{
					Name:        detail.GetRecipientName(),
					Phone:       detail.GetRecipientPhone(),
					FullAddress: full,
					ZipCode:     leadingZipCode(full),
				},
			}, nil
		},
	})
	if denial != nil {
		denyDelegated(c, denial)
		return
	}
	contact, _ := result.Resource.(DelegatedRecipientContact)
	response.OK(c, DelegatedRecipientContactData{
		AuditLogID: result.AuditLogID,
		Recipient:  contact,
	})
}

func (h *Holder) readDelegatedOrder(ctx context.Context, req *delegatedRequest, orderNo string, reveal bool, dctx *commonpb.DelegationContext) (*orderpb.OrderDetailView, *delegation.Denial) {
	if h.Order == nil {
		return nil, upstreamDenial()
	}
	resp, err := h.Order.GetSellerOrderDetailForDelegation(ctx, &orderpb.GetSellerOrderDetailRequest{
		StoreId:                req.StoreID,
		OrderNo:                orderNo,
		Delegation:             dctx,
		RevealRecipientContact: reveal,
	}, h.Delegation.GrpcDeadlineDomainReadMs)
	if err != nil {
		return nil, denialFromGrpcErr(err)
	}
	if resp.GetCode() != 0 {
		return nil, delegationDenialFromCode(resp.GetCode(), resp.GetMessage())
	}
	return resp.GetData(), nil
}

func delegatedOrderDetailDTO(d *orderpb.OrderDetailView) DelegatedOrderDetail {
	items := make([]DelegatedOrderItem, 0, len(d.GetItems()))
	for _, it := range d.GetItems() {
		items = append(items, DelegatedOrderItem{
			ProductID:       it.GetProductId(),
			ProductName:     it.GetProductName(),
			SkuID:           it.GetSkuId(),
			SkuName:         it.GetSkuName(),
			Quantity:        it.GetQuantity(),
			UnitPrice:       it.GetUnitPrice(),
			ListPrice:       it.GetListPrice(),
			ActualPayAmount: it.GetActualPayAmount(),
			ImageKey:        it.GetImageKey(),
		})
	}
	city, district := splitMaskedAddress(d.GetShippingAddress())
	return DelegatedOrderDetail{
		OrderNo:        d.GetOrderNo(),
		CreatedAt:      normalizeOrderTime(d.GetCreateTime()),
		Status:         d.GetStatus(),
		StatusLabel:    codemeta.OrderStatusLabel(d.GetStatus()),
		PaymentMethod:  d.GetPaymentMethod(),
		ShippingMethod: d.GetShippingMethod(),
		DeliveryTemp:   d.GetDeliveryTemp(),
		ItemCount:      strconv.Itoa(len(items)),
		ItemsSubtotal:  d.GetTotalOriginalAmount(),
		TotalAmount:    d.GetTotalActualAmount(),
		ShippingFee:    d.GetShippingFee(),
		DiscountAmount: d.GetDiscountAmount(),
		CancelReason:   d.GetCancelReason(),
		CancelRemark:   d.GetCancelRemark(),
		CancelByRole:   d.GetCancelByRole(),
		Buyer:          DelegatedOrderBuyer{DisplayName: d.GetBuyerNickname()},
		Recipient: DelegatedOrderRecipient{
			Name:        d.GetRecipientName(),
			MaskedPhone: d.GetRecipientPhone(),
			City:        city,
			District:    district,
		},
		Items:        items,
		Timeline:     buildOrderTimeline(d),
		OrderRemark:  d.GetOrderRemark(),
		ShippingNote: d.GetShippingNote(),
	}
}

func buildOrderTimeline(d *orderpb.OrderDetailView) []DelegatedOrderTimelineEntry {
	entries := make([]DelegatedOrderTimelineEntry, 0, 4)
	entry := func(status, at string) DelegatedOrderTimelineEntry {
		return DelegatedOrderTimelineEntry{
			Status:      status,
			StatusLabel: codemeta.OrderStatusLabel(status),
			OccurredAt:  at,
		}
	}

	current := d.GetStatus()
	reach := happyPathReach(current)
	for i, milestone := range []struct {
		status int
		at     string
	}{
		{codemeta.OrderStatusPendingPayment, d.GetCreateTime()},
		{codemeta.OrderStatusPaid, d.GetPayTime()},
		{codemeta.OrderStatusInTransit, d.GetShipTime()},
	} {
		if reach >= 0 && i > reach {
			break
		}
		at := normalizeOrderTime(milestone.at)
		if at == "" {
			break
		}
		entries = append(entries, entry(strconv.Itoa(milestone.status), at))
	}

	if current != "" && (len(entries) == 0 || entries[len(entries)-1].Status != current) {
		entries = append(entries, entry(current, terminalStatusTime(d, current)))
	}
	return entries
}

func terminalStatusTime(d *orderpb.OrderDetailView, status string) string {
	switch status {
	case strconv.Itoa(codemeta.OrderStatusDelivered):
		return normalizeOrderTime(d.GetDeliveredAt())
	case strconv.Itoa(codemeta.OrderStatusCompleted):
		return normalizeOrderTime(d.GetCompletedAt())
	case strconv.Itoa(codemeta.OrderStatusCancelled):
		return normalizeOrderTime(d.GetCancelledAt())
	default:
		return ""
	}
}

func happyPathReach(status string) int {
	switch status {
	case strconv.Itoa(codemeta.OrderStatusPendingPayment):
		return 0
	case strconv.Itoa(codemeta.OrderStatusPaid),
		strconv.Itoa(codemeta.OrderStatusPendingShipment):
		return 1
	case strconv.Itoa(codemeta.OrderStatusInTransit),
		strconv.Itoa(codemeta.OrderStatusWaitingPickup),
		strconv.Itoa(codemeta.OrderStatusDelivered),
		strconv.Itoa(codemeta.OrderStatusCompleted):
		return 2
	default:
		return -1
	}
}

func splitMaskedAddress(masked string) (city, district string) {
	trimmed := strings.TrimSpace(masked)
	if trimmed == "" {
		return "", ""
	}
	trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, leadingZipCode(trimmed)))
	for _, candidate := range twaddr.TaiwanCities {
		if strings.HasPrefix(trimmed, candidate) {
			return candidate, strings.TrimSpace(strings.TrimPrefix(trimmed, candidate))
		}
	}
	for _, alias := range []string{"臺北市", "臺中市", "臺南市", "臺東縣"} {
		if strings.HasPrefix(trimmed, alias) {
			canonical, _ := twaddr.CanonicalCity(alias)
			return canonical, strings.TrimSpace(strings.TrimPrefix(trimmed, alias))
		}
	}
	return "", trimmed
}

func leadingZipCode(addr string) string {
	trimmed := strings.TrimSpace(addr)
	end := 0
	for end < len(trimmed) && unicode.IsDigit(rune(trimmed[end])) {
		end++
	}
	if end < 3 || end > 5 {
		return ""
	}
	return trimmed[:end]
}

func normalizeOrderTime(v string) string {
	if v == "" || v == "0" {
		return ""
	}
	if n, err := strconv.ParseInt(v, 10, 64); err == nil {
		if n <= 0 {
			return ""
		}
		return timeutil.FormatISO8601(time.UnixMilli(n).UTC().Truncate(time.Second))
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, v); err == nil {
			return timeutil.FormatISO8601(t.UTC().Truncate(time.Second))
		}
	}
	return ""
}
