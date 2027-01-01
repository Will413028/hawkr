package buyeragent

import (
	"encoding/json"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func TestOrderQueryTurnsTheDateRangeIntoATaipeiLowerBound(t *testing.T) {
	now := time.Date(2026, 11, 20, 16, 30, 0, 0, time.UTC)
	taipei := time.FixedZone("taipei", 8*3600)
	for dateRange, want := range map[string]time.Time{
		"today":        time.Date(2026, 11, 21, 0, 0, 0, 0, taipei),
		"last_7_days":  time.Date(2026, 11, 15, 0, 0, 0, 0, taipei),
		"last_30_days": time.Date(2026, 10, 23, 0, 0, 0, 0, taipei),
		"all":          {},
	} {
		q, err := orderQueryInput{DateRange: dateRange}.query(now)
		if err != nil || !q.PlacedFrom.Equal(want) || q.Limit != defaultOrderCount {
			t.Errorf("%s：%+v, %v，下限要是 %s", dateRange, q, err, want)
		}
	}
}

func TestOrderQueryRejectsValuesOutsideTheContract(t *testing.T) {
	for name, in := range map[string]orderQueryInput{
		"date range":    {DateRange: "last_year"},
		"no date range": {},
		"long keyword":  {DateRange: "all", Keyword: strings.Repeat("菜", maxKeywordRunes+1)},
		"nul keyword":   {DateRange: "all", Keyword: "菜\x00"},
		"status":        {DateRange: "all", Statuses: []string{"PAID", "已出貨"}},
		"page too big":  {DateRange: "all", PageSize: maxOrderCount + 1},
		"negative page": {DateRange: "all", PageSize: -1},
	} {
		if q, err := in.query(time.Now()); err == nil {
			t.Errorf("%s：要拒絕，得到 %+v", name, q)
		}
	}
}

func fullOrder(status string) Order {
	at := func(day int) *time.Time {
		v := time.Date(2026, 11, day, 16, 0, 0, 0, time.UTC)
		return &v
	}
	return Order{
		OrderNo: "A1", Status: status, SellerName: "店", Amount: 580, ShippingFee: 120, ShippingMethod: "冷藏",
		PlacedAt: *at(1), HandlingDueAt: at(2), CompletedAt: at(5), CancelledAt: at(6),
		Items:     []OrderItem{{Title: "高麗菜", SKU: "一箱", Quantity: "2", Unit: "箱", Amount: 460}},
		Shipments: []Shipment{{Carrier: "BLACK_CAT", TrackingNo: "T-1", ShippedAt: *at(3)}},
	}
}

func fullAfterSale(status string) *AfterSale {
	at := time.Date(2026, 11, 7, 16, 0, 0, 0, time.UTC)
	refund := int64(300)
	return &AfterSale{Kind: AfterSaleReturn, Status: status, RequestedAt: at, RespondDueAt: at, IfUnanswered: UnansweredRefundsWithoutReturn, ItemSentBack: true, RejectReason: "已拆封", ShipBackDueAt: &at, ConfirmDueAt: &at, RefundAmount: &refund, ClosedAt: &at}
}

func TestEveryOrderOutputFieldIsFilledFromAFullOrder(t *testing.T) {
	outputs := map[string][]any{}
	for _, c := range [][2]string{{statusPaid, afterSaleRequested}, {statusShipped, afterSaleApproved}, {statusShipped, afterSaleShippedBack}, {statusShipped, afterSaleReceived}} {
		o := fullOrder(c[0])
		o.AfterSale = fullAfterSale(c[1])
		list := OrderList{Orders: []Order{o}, More: true}
		outputs["get_my_orders"] = append(outputs["get_my_orders"], asJSON(t, summarize(list)))
		outputs["get_buyer_order_detail"] = append(outputs["get_buyer_order_detail"], asJSON(t, Deps{Log: slog.New(slog.DiscardHandler)}.describe(o)))
		outputs["track_my_package"] = append(outputs["track_my_package"], asJSON(t, Deps{Log: slog.New(slog.DiscardHandler)}.track(list)))
	}
	canceled := fullOrder(statusShipped)
	canceled.AfterSale = fullAfterSale(afterSaleReceived)
	canceled.AfterSale.RefundCanceled = true
	list := OrderList{Orders: []Order{canceled}, More: true}
	outputs["get_my_orders"] = append(outputs["get_my_orders"], asJSON(t, summarize(list)))
	outputs["get_buyer_order_detail"] = append(outputs["get_buyer_order_detail"], asJSON(t, Deps{Log: slog.New(slog.DiscardHandler)}.describe(canceled)))
	outputs["track_my_package"] = append(outputs["track_my_package"], asJSON(t, Deps{Log: slog.New(slog.DiscardHandler)}.track(list)))
	for name, typ := range map[string]reflect.Type{
		"get_my_orders":          reflect.TypeFor[orderQueryOutput](),
		"get_buyer_order_detail": reflect.TypeFor[orderDetailOutput](),
		"track_my_package":       reflect.TypeFor[trackingOutput](),
	} {
		filled := map[string]bool{}
		for _, out := range outputs[name] {
			collectFilled(out, "", filled)
		}
		for _, path := range jsonPaths(typ, "") {
			if !filled[path] {
				t.Errorf("%s 的 %s 在資料齊全時仍是空的：接上資料或刪掉欄位", name, path)
			}
		}
	}
}

func TestShipmentShowsTheCarrierNameAndTaipeiTime(t *testing.T) {
	o := fullOrder(statusShipped)
	got := Deps{Log: slog.New(slog.DiscardHandler), Locale: uitext.EN}.shipments(o)
	if want := []shipment{{Carrier: "Black Cat", TrackingNo: "T-1", ShippedAt: "2026-11-04T00:00:00+08:00"}}; !slices.Equal(got, want) {
		t.Fatalf("shipments = %+v，要 %+v", got, want)
	}
	o.Shipments[0].Carrier, o.Shipments[0].CarrierName = "OTHER", "自家車隊"
	if got := (Deps{Log: slog.New(slog.DiscardHandler)}).shipments(o)[0].Carrier; got != "自家車隊" {
		t.Fatalf("自填物流商 = %q", got)
	}
}

func TestShipByAppearsOnlyWhileTheSellerStillHasToShip(t *testing.T) {
	for _, status := range []string{statusPendingPayment, statusPaid, statusShipped, statusCompleted, statusCancelled} {
		if got := shipBy(fullOrder(status)) != ""; got != (status == statusPaid) {
			t.Errorf("%s：有 ship_by = %v", status, got)
		}
	}
}

func TestAfterSaleShowsOnlyTheDeadlineOfTheCurrentStep(t *testing.T) {
	for status, want := range map[string][3]bool{
		afterSaleRequested: {true, false, false}, afterSaleReported: {true, false, false}, afterSaleApproved: {false, true, false},
		afterSaleShippedBack: {false, false, true}, "RECEIVED": {}, "REJECTED": {}, "WITHDRAWN": {}, "LAPSED": {},
	} {
		a := describeAfterSale(fullAfterSale(status))
		if got := [3]bool{a.SellerRespondBy != "", a.ShipBackBy != "", a.SellerConfirmBy != ""}; got != want {
			t.Errorf("%s：期限 = %v，要 %v", status, got, want)
		}
	}
}

func TestAfterSaleTellsTheUnansweredOutcomeAndWhetherTheItemWasSentBack(t *testing.T) {
	waiting := describeAfterSale(fullAfterSale(afterSaleRequested))
	if waiting.IfUnanswered != UnansweredRefundsWithoutReturn || waiting.ItemSentBack != nil {
		t.Errorf("等待回應 = %+v", waiting)
	}
	closed := fullAfterSale(afterSaleReceived)
	closed.ItemSentBack = false
	got := describeAfterSale(closed)
	if got.IfUnanswered != "" || got.ItemSentBack == nil || *got.ItemSentBack {
		t.Errorf("免寄回結案 = %+v", got)
	}
}

func TestAfterSaleSaysARevokedRefundWillNotBePaid(t *testing.T) {
	amount := int64(40)
	for kind, status := range map[string]string{"RETURN": "RECEIVED", "NOT_RECEIVED": "APPROVED"} {
		out, err := json.Marshal(describeAfterSale(&AfterSale{Kind: kind, Status: status, RefundAmount: &amount, RefundCanceled: true}))
		if err != nil {
			t.Fatal(err)
		}
		if got := string(out); !strings.Contains(got, `"refund_canceled":true`) || strings.Contains(got, "refund_amount_twd") {
			t.Errorf("%s = %s", kind, got)
		}
	}
	for name, instruction := range map[string]string{
		"orders": orderSpecialistInstruction(uitext.ZhTW), "tracking": trackingSpecialistInstruction(uitext.ZhTW), "coordinator": coordinatorInstruction(uitext.ZhTW),
	} {
		if strings.Contains(instruction, "after_sale") && !strings.Contains(instruction, "refund_canceled=true 是退款已取消：平台撤銷了這筆退款，不會再退") {
			t.Errorf("%s 的系統提示沒有說明退款已取消", name)
		}
	}
	if !strings.Contains(afterSaleGuide, "退款已取消：平台撤銷了這筆退款，不會再退") {
		t.Error("afterSaleGuide 沒有說明退款已取消")
	}
}

func TestEveryAgentIsToldToDistrustSellerTextAndNotToClaimRefunds(t *testing.T) {
	for name, instruction := range map[string]string{
		"orders": orderSpecialistInstruction(uitext.ZhTW), "tracking": trackingSpecialistInstruction(uitext.ZhTW), "coordinator": coordinatorInstruction(uitext.ZhTW),
	} {
		if !strings.Contains(instruction, dataGuide) {
			t.Errorf("%s 的系統提示沒有 dataGuide", name)
		}
		if !strings.Contains(instruction, refundGuide) {
			t.Errorf("%s 的系統提示沒有 refundGuide", name)
		}
	}
}

func jsonPaths(typ reflect.Type, prefix string) []string {
	if typ.Kind() == reflect.Slice || typ.Kind() == reflect.Pointer {
		return jsonPaths(typ.Elem(), prefix)
	}
	if typ.Kind() != reflect.Struct {
		return []string{prefix}
	}
	var out []string
	for f := range typ.Fields() {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		out = append(out, jsonPaths(f.Type, prefix+"."+name)...)
	}
	return out
}

func collectFilled(v any, prefix string, filled map[string]bool) {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			collectFilled(e, prefix+"."+k, filled)
		}
	case []any:
		for _, e := range x {
			collectFilled(e, prefix, filled)
		}
	default:
		if v != nil && !reflect.ValueOf(v).IsZero() {
			filled[prefix] = true
		}
	}
}

func asJSON(t *testing.T, v any) any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}
