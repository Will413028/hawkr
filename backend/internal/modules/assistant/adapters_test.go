package assistant

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type fakeOrderReads struct {
	detail     ordering.OrderDetail
	page       ordering.OrderPage
	shipments  map[ids.OrderID][]ordering.OrderShipment
	afterSales map[ids.OrderID]ordering.AfterSales
	err        error
	filter     *ordering.OrderFilter
	size       *int32
}

func (f fakeOrderReads) ListOrders(_ context.Context, _ ids.BuyerID, filter ordering.OrderFilter, _ *ordering.OrderCursor, size int32) (ordering.OrderPage, error) {
	if f.filter != nil {
		*f.filter, *f.size = filter, size
	}
	return f.page, f.err
}

func (f fakeOrderReads) BuyerOrderView(context.Context, ids.BuyerID, string) (ordering.OrderDetail, error) {
	return f.detail, f.err
}

func (f fakeOrderReads) OrderShipments(context.Context, []ids.OrderID) (map[ids.OrderID][]ordering.OrderShipment, error) {
	return f.shipments, f.err
}

func (f fakeOrderReads) OrderAfterSales(context.Context, []ids.OrderID) (map[ids.OrderID]ordering.AfterSales, error) {
	return f.afterSales, f.err
}

type fakeAssistantStores struct{}

func (fakeAssistantStores) StoreCards(context.Context, []ids.StoreID) ([]seller.StoreCard, error) {
	name := "店"
	return []seller.StoreCard{{StoreID: idfixture.Store(3), Name: &name}}, nil
}

func TestAssistantOrdersTranslatesOrderNotFound(t *testing.T) {
	notFound := fmt.Errorf("查詢：%w", ordering.ErrOrderNotFound)
	_, err := buyerOrders{orders: fakeOrderReads{err: notFound}, stores: fakeAssistantStores{}}.OrderDetail(t.Context(), idfixture.Buyer(7), "O1")
	if !errors.Is(err, ErrOrderNotFound) {
		t.Fatalf("查無訂單沒有轉成 ErrOrderNotFound：%v", err)
	}
	if !errors.Is(err, ordering.ErrOrderNotFound) {
		t.Fatalf("原錯誤要保留（%%w）：%v", err)
	}
}

func TestAssistantOrdersKeepsOtherErrorsUntranslated(t *testing.T) {
	boom := errors.New("連不上")
	_, err := buyerOrders{orders: fakeOrderReads{err: boom}, stores: fakeAssistantStores{}}.OrderDetail(t.Context(), idfixture.Buyer(7), "O1")
	if !errors.Is(err, boom) || errors.Is(err, ErrOrderNotFound) {
		t.Fatalf("其他錯誤要原樣回傳、不能被當成查無訂單：%v", err)
	}
}

func fullOrderDetail() ordering.OrderDetail {
	at := func(h int) *time.Time {
		v := time.Date(2026, 12, 1, h, 0, 0, 0, time.UTC)
		return &v
	}
	return ordering.OrderDetail{
		Order: ordering.Order{
			ID: ids.New[ids.OrderID](uuid.NewV7), OrderNo: "O1", StoreID: idfixture.Store(3), Status: ordering.StatusShipped, PayableAmount: 5, ShippingFee: 9, ShippingOptionName: "宅配",
			Recipient: ordering.Recipient{Name: "王"}, PlacedAt: *at(1), HandlingDueAt: at(2), CompletionDueAt: at(4), CompletedAt: at(5), CancelledAt: at(6),
			Items: []ordering.OrderLine{{ProductTitle: "高麗菜", SkuName: "一箱", Quantity: 2, Unit: "BOX", LineTotal: 4}},
		},
		Shipments: []ordering.OrderShipment{{Carrier: ordering.CarrierOther, CarrierName: "自家車隊", TrackingNo: "T1", ShippedAt: *at(3)}},
	}
}

func fullAfterSales() ordering.AfterSales {
	at := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	refund := int64(4)
	return ordering.AfterSales{ReturnRequests: []ordering.ReturnRequest{{
		Status: ordering.ReturnReceived, Reason: ordering.ReturnReasonDefective, ShippedBackAt: &at, RequestedAt: at, RespondDueAt: at, RejectReason: "已拆封", ShipBackDueAt: &at, ConfirmDueAt: &at, RefundAmount: &refund, ClosedAt: &at,
	}}}
}

func TestLatestAfterSaleIsTheMostRecentOfBothKinds(t *testing.T) {
	at := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	returns := []ordering.ReturnRequest{{Status: ordering.ReturnRejected, RequestedAt: at}, {Status: ordering.ReturnWithdrawn, RequestedAt: at.Add(2 * time.Hour)}}
	for name, c := range map[string]struct {
		in           ordering.AfterSales
		kind, status string
	}{
		"newer return":       {ordering.AfterSales{ReturnRequests: returns, NotReceivedReports: []ordering.NotReceivedReport{{Status: ordering.NotReceivedReported, ReportedAt: at.Add(time.Hour)}}}, "RETURN", "WITHDRAWN"},
		"newer not received": {ordering.AfterSales{ReturnRequests: returns, NotReceivedReports: []ordering.NotReceivedReport{{Status: ordering.NotReceivedReported, ReportedAt: at.Add(3 * time.Hour)}}}, "NOT_RECEIVED", "REPORTED"},
	} {
		if got := latestAfterSale(c.in); got == nil || got.Kind != c.kind || got.Status != c.status {
			t.Errorf("%s：%+v，要 %s %s", name, got, c.kind, c.status)
		}
	}
	if got := latestAfterSale(ordering.AfterSales{}); got != nil {
		t.Errorf("沒有售後時要是 nil：%+v", got)
	}
}

func TestLatestAfterSaleSaysWhatHappensWhenTheSellerStaysSilent(t *testing.T) {
	for reason, want := range map[ordering.ReturnReasonCode]string{
		ordering.ReturnReasonDefective: UnansweredRefundsWithoutReturn, ordering.ReturnReasonWrongItem: UnansweredRefundsWithoutReturn,
		ordering.ReturnReasonNotAsDescribed: UnansweredRefundsWithoutReturn, ordering.ReturnReasonChangeOfMind: UnansweredApprovesBuyerShips,
		ordering.ReturnReasonOther: UnansweredApprovesBuyerShips,
	} {
		got := latestAfterSale(ordering.AfterSales{ReturnRequests: []ordering.ReturnRequest{{Status: ordering.ReturnRequested, Reason: reason}}})
		if got.IfUnanswered != want || got.ItemSentBack {
			t.Errorf("%s = %+v，要 %s", reason, got, want)
		}
	}
	report := latestAfterSale(ordering.AfterSales{NotReceivedReports: []ordering.NotReceivedReport{{Status: ordering.NotReceivedReported}}})
	if report.IfUnanswered != UnansweredRefunds {
		t.Errorf("未收到 = %+v", report)
	}
}

func emptyFields(v reflect.Value, path string) []string {
	if v.Kind() == reflect.Pointer && !v.IsNil() {
		v = v.Elem()
	}
	switch {
	case v.Type() == reflect.TypeFor[time.Time](), v.Kind() != reflect.Struct && v.Kind() != reflect.Slice:
		if v.IsZero() {
			return []string{path}
		}
		return nil
	case v.Kind() == reflect.Slice:
		if v.Len() == 0 {
			return []string{path}
		}
		return emptyFields(v.Index(0), path)
	}
	var out []string
	for i := range v.NumField() {
		out = append(out, emptyFields(v.Field(i), path+"."+v.Type().Field(i).Name)...)
	}
	return out
}

func TestAssistantOrdersFillsEveryFieldTheAssistantDeclares(t *testing.T) {
	d := fullOrderDetail()
	var filter ordering.OrderFilter
	var size int32
	a := buyerOrders{stores: fakeAssistantStores{}, orders: fakeOrderReads{
		detail: d, page: ordering.OrderPage{Orders: []ordering.Order{d.Order}, Next: &ordering.OrderCursor{}},
		shipments: map[ids.OrderID][]ordering.OrderShipment{d.ID: d.Shipments}, afterSales: map[ids.OrderID]ordering.AfterSales{d.ID: fullAfterSales()}, filter: &filter, size: &size,
	}}
	got, err := a.OrderDetail(t.Context(), idfixture.Buyer(7), "O1")
	if err != nil {
		t.Fatal(err)
	}
	empty := slices.DeleteFunc(emptyFields(reflect.ValueOf(got), "BuyerOrder"), func(path string) bool { return path == "BuyerOrder.AfterSale.RefundCanceled" })
	if len(empty) != 0 {
		t.Fatalf("資料齊全時仍是空的欄位（接上資料或刪掉欄位）：%v", empty)
	}
	from := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	list, err := a.MyOrders(t.Context(), idfixture.Buyer(7), BuyerOrderQuery{Statuses: []string{"PAID", "SHIPPED"}, PlacedFrom: from, Keyword: "菜", Limit: 10})
	if err != nil || !list.More || len(list.Orders) != 1 || !reflect.DeepEqual(list.Orders[0], got) {
		t.Fatalf("清單的訂單要和詳情相同：%+v, %v", list, err)
	}
	if !slices.Equal(filter.Statuses, []ordering.Status{ordering.StatusPaid, ordering.StatusShipped}) || !filter.PlacedFrom.Equal(from) || filter.Keyword != "菜" || size != 10 {
		t.Fatalf("filter = %+v, size %d", filter, size)
	}
	if got.SellerName != "店" || got.Shipments[0].TrackingNo != "T1" || got.Items[0].Title != "高麗菜" || got.Amount != 5 || got.ShippingFee != 9 {
		t.Fatalf("OrderDetail = %+v", got)
	}
}

func TestLatestAfterSaleGivesNoRefundAmountOnceTheRefundIsRevoked(t *testing.T) {
	amount := int64(40)
	for name, in := range map[string]ordering.AfterSales{
		"return":       {ReturnRequests: []ordering.ReturnRequest{{Status: ordering.ReturnReceived, RefundAmount: &amount, RefundRevoked: true}}},
		"not received": {NotReceivedReports: []ordering.NotReceivedReport{{Status: ordering.NotReceivedApproved, RefundAmount: &amount, RefundRevoked: true}}},
	} {
		got := latestAfterSale(in)
		if got == nil || !got.RefundCanceled || got.RefundAmount != nil {
			t.Errorf("%s = %+v", name, got)
		}
	}
}
