package buyeragent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/tool/functiontool"

	"github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const StateKeyBuyer = "buyer_id"

var ErrBuyerScope = errors.New("buyeragent：session 的買家與這一輪不一致")

type orderQueryInput struct {
	DateRange string   `json:"date_range" jsonschema:"下單日期範圍，只能是 today、last_7_days、last_30_days、all 其中之一"`
	Statuses  []string `json:"statuses,omitempty" jsonschema:"只列這些狀態碼的訂單（見系統提示的狀態碼表），不給表示全部"`
	Keyword   string   `json:"keyword,omitempty" jsonschema:"只列商品名稱、規格或訂單編號含有這段文字的訂單，最多 100 字，不給表示不限"`
	PageSize  int32    `json:"page_size,omitempty" jsonschema:"最多回傳幾筆，1 到 20，不給是 10"`
}

type orderSummary struct {
	OrderNo    string     `json:"order_no"`
	Status     string     `json:"status"`
	SellerName string     `json:"seller_name,omitempty"`
	Products   []string   `json:"products"`
	AmountTWD  int64      `json:"amount_twd"`
	PlacedAt   string     `json:"placed_at"`
	AfterSale  *afterSale `json:"after_sale,omitempty"`
}

type orderQueryOutput struct {
	Orders  []orderSummary `json:"orders"`
	HasMore bool           `json:"has_more"`
}

type orderDetailInput struct {
	OrderNo string `json:"order_no" jsonschema:"訂單編號"`
}

type orderLine struct {
	Product   string `json:"product"`
	Spec      string `json:"spec,omitempty"`
	Quantity  string `json:"quantity"`
	Unit      string `json:"unit,omitempty"`
	AmountTWD int64  `json:"amount_twd"`
}

type shipment struct {
	Carrier    string `json:"carrier"`
	TrackingNo string `json:"tracking_no"`
	ShippedAt  string `json:"shipped_at"`
}

type afterSale struct {
	Kind            string `json:"kind"`
	Status          string `json:"status"`
	RequestedAt     string `json:"requested_at"`
	SellerRespondBy string `json:"seller_respond_by,omitempty"`
	IfUnanswered    string `json:"if_unanswered,omitempty"`
	ItemSentBack    *bool  `json:"item_sent_back,omitempty"`
	RejectReason    string `json:"reject_reason,omitempty"`
	ShipBackBy      string `json:"ship_back_by,omitempty"`
	SellerConfirmBy string `json:"seller_confirm_by,omitempty"`
	RefundAmountTWD *int64 `json:"refund_amount_twd,omitempty"`
	ClosedAt        string `json:"closed_at,omitempty"`
	RefundCanceled  bool   `json:"refund_canceled,omitempty"`
}

type orderDetailOutput struct {
	OrderNo        string      `json:"order_no"`
	Status         string      `json:"status"`
	SellerName     string      `json:"seller_name,omitempty"`
	Items          []orderLine `json:"items"`
	AmountTWD      int64       `json:"amount_twd"`
	ShippingFeeTWD int64       `json:"shipping_fee_twd"`
	ShippingMethod string      `json:"shipping_method,omitempty"`
	PlacedAt       string      `json:"placed_at"`
	ShipBy         string      `json:"ship_by,omitempty"`
	Shipments      []shipment  `json:"shipments,omitempty"`
	CompletedAt    string      `json:"completed_at,omitempty"`
	CancelledAt    string      `json:"cancelled_at,omitempty"`
	AfterSale      *afterSale  `json:"after_sale,omitempty"`
}

type trackingInput struct{}

type trackingItem struct {
	OrderNo        string     `json:"order_no"`
	Status         string     `json:"status"`
	SellerName     string     `json:"seller_name,omitempty"`
	Products       []string   `json:"products"`
	ShippingMethod string     `json:"shipping_method,omitempty"`
	AmountTWD      int64      `json:"amount_twd"`
	ShipBy         string     `json:"ship_by,omitempty"`
	Shipments      []shipment `json:"shipments,omitempty"`
	AfterSale      *afterSale `json:"after_sale,omitempty"`
}

type trackingOutput struct {
	Note     string         `json:"note,omitempty"`
	Packages []trackingItem `json:"packages"`
}

const (
	defaultOrderCount = 10
	maxOrderCount     = 20
	trackingCount     = 10
	maxKeywordRunes   = 100
)

var trackingStatuses = []string{statusPaid, statusShipped}

func upstream(err error) error {
	if errors.Is(err, ErrOrderNotFound) {
		return toolFail(codeOrderNotFound, err)
	}
	return toolFail(codeUpstreamUnavailable, err)
}

func (d Deps) scopedBuyer(ctx agent.Context) (ids.BuyerID, error) {
	raw, err := ctx.State().Get(StateKeyBuyer)
	if err != nil {
		return ids.BuyerID{}, ErrBuyerScope
	}
	s, ok := raw.(string)
	if !ok {
		return ids.BuyerID{}, ErrBuyerScope
	}
	id, err := ids.Parse[ids.BuyerID](s)
	if err != nil || len(s) != 36 || id.IsZero() || id != d.BuyerID {
		return ids.BuyerID{}, ErrBuyerScope
	}
	return id, nil
}

func newTool[In, Out any](d Deps, id model.Tool, name, description string, run func(ctx context.Context, buyerID ids.BuyerID, in In) (Out, error)) (*guardedTool, error) {
	t, err := functiontool.New(functiontool.Config{Name: name, Description: description}, func(ctx agent.Context, in In) (Out, error) {
		var zero Out
		buyerID, err := d.scopedBuyer(ctx)
		if err != nil {
			return zero, toolFail(codeForbidden, err)
		}
		return run(ctx, buyerID, in)
	})
	if err != nil {
		return nil, fmt.Errorf("buyeragent：建立 tool %s：%w", name, err)
	}
	c, ok := t.(callable)
	if !ok {
		return nil, fmt.Errorf("buyeragent：tool %s 不能執行（%T）", name, t)
	}
	return &guardedTool{inner: c, id: id, out: d.OnTool, log: d.Log}, nil
}

func (d Deps) myOrdersTool() (*guardedTool, error) {
	return newTool(d, model.ToolGetMyOrders, "get_my_orders", "查詢這位買家的訂單清單，由新到舊，每筆有訂單編號、狀態碼、店家、商品名稱、金額（新台幣元）與下單時間，申請過退貨或「未收到」的訂單另有 after_sale 進度。買家沒有給訂單編號，或想找某段時間、某種狀態的訂單時使用，找某樣商品時給 keyword；已知訂單編號要看詳情時用 get_buyer_order_detail。has_more=true 表示符合條件的訂單不只這些，先加大 page_size 或給 keyword 再查；page_size 已是 20 仍為 true 時，告訴買家只列出最近的訂單，更早的請到訂單頁查看，不要說沒有這筆訂單。",
		func(ctx context.Context, buyerID ids.BuyerID, in orderQueryInput) (orderQueryOutput, error) {
			q, err := in.query(d.Now())
			if err != nil {
				return orderQueryOutput{}, toolFail(codeInvalidArgument, err)
			}
			list, err := d.Orders.MyOrders(ctx, buyerID, q)
			if err != nil {
				return orderQueryOutput{}, upstream(err)
			}
			return summarize(list), nil
		})
}

func (d Deps) orderDetailTool() (*guardedTool, error) {
	return newTool(d, model.ToolGetBuyerOrderDetail, "get_buyer_order_detail", "以訂單編號查詢這位買家的單筆訂單：狀態碼、商品明細、金額與運費（新台幣元）、店家、配送方式、下單時間，以及已經發生的出貨（物流商、物流單號、出貨時間）、完成與取消時間；ship_by 是賣家的出貨期限。需要先有訂單編號，沒有時先用 get_my_orders 找。沒有出現的欄位表示還沒發生或沒有資料。after_sale 是最近一次退貨或「未收到」申請的進度。不含付款方式、退款是否已入帳、自動完成時間、配送軌跡與預計送達時間；查不到這筆訂單時回 order_not_found。",
		func(ctx context.Context, buyerID ids.BuyerID, in orderDetailInput) (orderDetailOutput, error) {
			o, err := d.Orders.OrderDetail(ctx, buyerID, in.OrderNo)
			if err != nil {
				return orderDetailOutput{}, upstream(err)
			}
			return d.describe(o), nil
		})
}

func (d Deps) trackingTool() (*guardedTool, error) {
	return newTool(d, model.ToolTrackMyPackage, "track_my_package", "列出這位買家已付款到完成前的訂單（待出貨、已出貨），由新到舊、最多 10 筆，每筆有狀態碼、店家、商品名稱、配送方式與金額。已出貨的在 shipments 列出物流商、物流單號與出貨時間；待出貨的沒有 shipments，ship_by 是賣家的出貨期限；申請過退貨或「未收到」的另有 after_sale 進度。不需要參數，不能指定單一訂單。不含配送軌跡與預計送達時間；note 說明清單是否為空或不完整。",
		func(ctx context.Context, buyerID ids.BuyerID, _ trackingInput) (trackingOutput, error) {
			list, err := d.Orders.MyOrders(ctx, buyerID, OrderQuery{Statuses: trackingStatuses, Limit: trackingCount})
			if err != nil {
				return trackingOutput{}, upstream(err)
			}
			return d.track(list), nil
		})
}

func summarize(list OrderList) orderQueryOutput {
	out := orderQueryOutput{Orders: make([]orderSummary, 0, len(list.Orders)), HasMore: list.More}
	for _, o := range list.Orders {
		out.Orders = append(out.Orders, orderSummary{
			OrderNo: o.OrderNo, Status: o.Status, SellerName: o.SellerName, Products: productTitles(o.Items),
			AmountTWD: o.Amount, PlacedAt: taipeiTime(o.PlacedAt), AfterSale: describeAfterSale(o.AfterSale),
		})
	}
	return out
}

func (d Deps) describe(o Order) orderDetailOutput {
	items := make([]orderLine, 0, len(o.Items))
	for _, it := range o.Items {
		items = append(items, orderLine{Product: it.Title, Spec: it.SKU, Quantity: it.Quantity, Unit: it.Unit, AmountTWD: it.Amount})
	}
	return orderDetailOutput{
		OrderNo: o.OrderNo, Status: o.Status, SellerName: o.SellerName, Items: items, AmountTWD: o.Amount,
		ShippingFeeTWD: o.ShippingFee, ShippingMethod: o.ShippingMethod,
		PlacedAt: taipeiTime(o.PlacedAt), ShipBy: shipBy(o), Shipments: d.shipments(o),
		CompletedAt: optionalTaipeiTime(o.CompletedAt), CancelledAt: optionalTaipeiTime(o.CancelledAt),
		AfterSale: describeAfterSale(o.AfterSale),
	}
}

func (d Deps) track(list OrderList) trackingOutput {
	out := trackingOutput{Packages: make([]trackingItem, 0, len(list.Orders))}
	for _, o := range list.Orders {
		out.Packages = append(out.Packages, trackingItem{
			OrderNo: o.OrderNo, Status: o.Status, SellerName: o.SellerName, Products: productTitles(o.Items),
			ShippingMethod: o.ShippingMethod, AmountTWD: o.Amount, ShipBy: shipBy(o), Shipments: d.shipments(o),
			AfterSale: describeAfterSale(o.AfterSale),
		})
	}
	switch {
	case len(list.Orders) == 0:
		out.Note = noteNoPackages
	case list.More:
		out.Note = noteMorePackagesNotShown
	}
	return out
}

func (in orderQueryInput) query(now time.Time) (OrderQuery, error) {
	q := OrderQuery{Statuses: in.Statuses, Keyword: in.Keyword, Limit: in.PageSize}
	for _, s := range in.Statuses {
		if !knownStatus(s) {
			return OrderQuery{}, fmt.Errorf("不認得的狀態碼 %q", s)
		}
	}
	if utf8.RuneCountInString(in.Keyword) > maxKeywordRunes || strings.ContainsRune(in.Keyword, 0) {
		return OrderQuery{}, errors.New("keyword 太長或含有不能查詢的字元")
	}
	switch {
	case in.PageSize == 0:
		q.Limit = defaultOrderCount
	case in.PageSize < 0 || in.PageSize > maxOrderCount:
		return OrderQuery{}, fmt.Errorf("page_size %d 超出範圍", in.PageSize)
	}
	today := twtime.Midnight(now)
	switch in.DateRange {
	case "today":
		q.PlacedFrom = today
	case "last_7_days":
		q.PlacedFrom = today.AddDate(0, 0, -6)
	case "last_30_days":
		q.PlacedFrom = today.AddDate(0, 0, -29)
	case "all":
	default:
		return OrderQuery{}, fmt.Errorf("不認得的 date_range %q", in.DateRange)
	}
	return q, nil
}

func (d Deps) shipments(o Order) []shipment {
	out := make([]shipment, 0, len(o.Shipments))
	for _, s := range o.Shipments {
		name := s.CarrierName
		if name == "" {
			label, _ := uitext.For(d.Locale).OrderingCarrier(s.Carrier)
			name = label.String()
		}
		out = append(out, shipment{Carrier: name, TrackingNo: s.TrackingNo, ShippedAt: taipeiTime(s.ShippedAt)})
	}
	return out
}

func describeAfterSale(a *AfterSale) *afterSale {
	if a == nil {
		return nil
	}
	out := &afterSale{
		Kind: a.Kind, Status: a.Status, RequestedAt: taipeiTime(a.RequestedAt), RejectReason: a.RejectReason,
		RefundAmountTWD: a.RefundAmount, ClosedAt: optionalTaipeiTime(a.ClosedAt), RefundCanceled: a.RefundCanceled,
	}
	if a.RefundCanceled {
		out.RefundAmountTWD = nil
	}
	switch a.Status {
	case afterSaleRequested, afterSaleReported:
		out.SellerRespondBy, out.IfUnanswered = taipeiTime(a.RespondDueAt), a.IfUnanswered
	case afterSaleApproved:
		out.ShipBackBy = optionalTaipeiTime(a.ShipBackDueAt)
	case afterSaleShippedBack:
		out.SellerConfirmBy = optionalTaipeiTime(a.ConfirmDueAt)
	case afterSaleReceived:
		out.ItemSentBack = &a.ItemSentBack
	}
	return out
}

func productTitles(items []OrderItem) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.Title)
	}
	return out
}

func shipBy(o Order) string {
	if o.Status != statusPaid {
		return ""
	}
	return optionalTaipeiTime(o.HandlingDueAt)
}

func taipeiTime(t time.Time) string { return t.In(twtime.Taipei).Format(time.RFC3339) }

func optionalTaipeiTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return taipeiTime(*t)
}
