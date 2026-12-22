package buyeragent

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/tool/functiontool"
)

const StateKeyBuyer = "buyer_id"

var ErrBuyerScope = errors.New("buyeragent：session 的買家與這一輪不一致")

type orderQueryInput struct {
	DateRange string `json:"date_range" jsonschema:"日期範圍：today, last_7_days, all"`
	Status    string `json:"status,omitempty" jsonschema:"訂單狀態碼（見系統提示的狀態碼表），可用逗號分隔多個，空字串表示全部"`
	PageSize  int    `json:"page_size,omitempty" jsonschema:"回傳筆數（預設10，最大20）"`
}

type orderItem struct {
	OrderNo      string `json:"order_no"`
	Status       string `json:"status"`
	SellerName   string `json:"seller_name"`
	ItemCount    int64  `json:"item_count"`
	AmountTWD    int64  `json:"amount_twd"`
	CreateTimeMs int64  `json:"create_time_ms"`
}

type orderQueryOutput struct {
	Orders []orderItem `json:"orders"`
	Total  int         `json:"total"`
}

type orderDetailInput struct {
	OrderNo string `json:"order_no" jsonschema:"訂單編號"`
}

type orderDetailOutput struct {
	Result map[string]any `json:"result"`
}

type trackingInput struct{}

type trackingItem struct {
	OrderNo        string `json:"order_no"`
	Status         string `json:"status"`
	ShippingMethod string `json:"shipping_method"`
	SellerName     string `json:"seller_name"`
	ShipTime       string `json:"ship_time"`
	Amount         int64  `json:"amount_twd"`
}

type trackingOutput struct {
	Note     string         `json:"note,omitempty"`
	Packages []trackingItem `json:"packages"`
}

const trackingStatuses = "20,30,32,35,40,54"

func upstream(err error) error {
	if errors.Is(err, ErrOrderNotFound) {
		return toolFail(codeOrderNotFound, err)
	}
	return toolFail(codeUpstreamUnavailable, err)
}

func (d Deps) scopedBuyer(ctx agent.Context) (int64, error) {
	raw, err := ctx.State().Get(StateKeyBuyer)
	if err != nil {
		return 0, ErrBuyerScope
	}
	s, ok := raw.(string)
	if !ok {
		return 0, ErrBuyerScope
	}
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil || id <= 0 || id != d.BuyerID {
		return 0, ErrBuyerScope
	}
	return id, nil
}

func newTool[In, Out any](d Deps, id model.Tool, name, description string, run func(ctx context.Context, buyerID int64, in In) (Out, error)) (*guardedTool, error) {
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
	return &guardedTool{inner: c, id: id, out: d.OnTool}, nil
}

func (d Deps) myOrdersTool() (*guardedTool, error) {
	return newTool(d, model.ToolGetMyOrders, "get_my_orders", "查詢這位買家的訂單清單，每筆有訂單編號、狀態碼、店家、商品數、金額（新台幣元）與建立時間。買家沒有給訂單編號，或想看一段時間、某種狀態的訂單時使用；已知訂單編號要看詳情時用 get_buyer_order_detail。只取第一頁：先依 status 取 page_size 筆，再依 date_range 過濾，所以 total 是這次回傳的筆數，不是訂單總數。不含商品明細、收件人與付款方式。",
		func(ctx context.Context, buyerID int64, in orderQueryInput) (orderQueryOutput, error) {
			pageSize := in.PageSize
			if pageSize <= 0 || pageSize > 20 {
				pageSize = 10
			}
			orders, err := d.Orders.MyOrders(ctx, buyerID, in.Status, 1, pageSize)
			if err != nil {
				return orderQueryOutput{}, upstream(err)
			}
			orders = filterByDateRange(orders, in.DateRange, d.Now())
			items := make([]orderItem, 0, len(orders))
			for _, o := range orders {
				items = append(items, orderItem{
					OrderNo: o.OrderNo, Status: o.Status, SellerName: o.SellerName,
					ItemCount: o.ItemCount, AmountTWD: o.Amount, CreateTimeMs: o.CreateTime.UnixMilli(),
				})
			}
			return orderQueryOutput{Orders: items, Total: len(items)}, nil
		})
}

func (d Deps) orderDetailTool() (*guardedTool, error) {
	return newTool(d, model.ToolGetBuyerOrderDetail, "get_buyer_order_detail", "以訂單編號查詢這位買家的單筆訂單：狀態碼、金額與運費（新台幣元）、店家、配送方式、收件人姓名、付款方式。需要先有訂單編號，沒有時先用 get_my_orders 找。不含商品明細、物流單號與預計送達時間；查不到這筆訂單時回 order_not_found。",
		func(ctx context.Context, buyerID int64, in orderDetailInput) (orderDetailOutput, error) {
			detail, err := d.Orders.OrderDetail(ctx, buyerID, in.OrderNo)
			if err != nil {
				return orderDetailOutput{}, upstream(err)
			}
			return orderDetailOutput{Result: map[string]any{
				"order_no":        detail.OrderNo,
				"status":          detail.Status,
				"amount_twd":      detail.Amount,
				"seller_name":     detail.SellerName,
				"shipping_method": detail.ShippingMethod,
				"shipping_fee":    detail.ShippingFee,
				"recipient_name":  detail.RecipientName,
				"payment_method":  detail.PaymentMethod,
			}}, nil
		})
}

const trackingPageSize = 10

func (d Deps) trackingTool() (*guardedTool, error) {
	return newTool(d, model.ToolTrackMyPackage, "track_my_package", "列出這位買家在出貨與配送階段的訂單（待出貨、配送中、待取貨、物流異常、已送達、配送失敗未退款），每個包裹有自己的狀態碼、配送方式、店家與金額。不需要參數，最多 10 筆，不能指定單一訂單。不含物流單號、配送軌跡與預計送達時間；note 說明清單是否為空或不完整。",
		func(ctx context.Context, buyerID int64, _ trackingInput) (trackingOutput, error) {
			orders, err := d.Orders.MyOrders(ctx, buyerID, trackingStatuses, 1, trackingPageSize)
			if err != nil {
				return trackingOutput{}, upstream(err)
			}
			if len(orders) == 0 {
				return trackingOutput{Note: noteNoPackages}, nil
			}
			packages := make([]trackingItem, 0, len(orders))
			var upstreamFailures []error
			gone := 0
			for _, o := range orders {
				detail, err := d.Orders.OrderDetail(ctx, buyerID, o.OrderNo)
				if err != nil {
					if errors.Is(err, ErrOrderNotFound) {
						gone++
					} else {
						upstreamFailures = append(upstreamFailures, fmt.Errorf("訂單 %s：%w", o.OrderNo, err))
					}
					continue
				}
				packages = append(packages, trackingItem{
					OrderNo: detail.OrderNo, Status: detail.Status, ShippingMethod: detail.ShippingMethod,
					SellerName: detail.SellerName, Amount: detail.Amount,
				})
			}
			if len(packages) == 0 {
				if gone > 0 {
					upstreamFailures = append(upstreamFailures, fmt.Errorf("另有 %d 筆訂單已不存在：%w", gone, ErrOrderNotFound))
				}
				return trackingOutput{}, toolFail(codeUpstreamUnavailable, errors.Join(upstreamFailures...))
			}
			for _, err := range upstreamFailures {
				slog.WarnContext(ctx, "assistant：包裹詳情查詢失敗", "tool", "track_my_package", "error", err)
			}
			var notes []string
			if len(upstreamFailures) > 0 {
				notes = append(notes, noteSomePackagesUnavailable)
			}
			if len(orders) == trackingPageSize {
				notes = append(notes, noteMorePackagesNotShown)
			}
			return trackingOutput{Note: strings.Join(notes, ","), Packages: packages}, nil
		})
}

func filterByDateRange(orders []Order, dateRange string, now time.Time) []Order {
	var cutoff int64
	switch dateRange {
	case "today":
		cutoff = twtime.Midnight(now).UnixMilli()
	case "last_7_days":
		cutoff = now.AddDate(0, 0, -7).UnixMilli()
	default:
		return orders
	}
	filtered := make([]Order, 0, len(orders))
	for _, o := range orders {
		if o.CreateTime.UnixMilli() >= cutoff {
			filtered = append(filtered, o)
		}
	}
	return filtered
}
