package app

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

type fakeOrderReads struct {
	detail    ordering.OrderDetail
	page      ordering.OrderPage
	shipments map[uuid.UUID][]ordering.OrderShipment
	err       error
	filter    *ordering.OrderFilter
	size      *int32
}

func (f fakeOrderReads) ListOrders(_ context.Context, _ int64, filter ordering.OrderFilter, _ *ordering.OrderCursor, size int32) (ordering.OrderPage, error) {
	if f.filter != nil {
		*f.filter, *f.size = filter, size
	}
	return f.page, f.err
}

func (f fakeOrderReads) BuyerOrderView(context.Context, int64, string) (ordering.OrderDetail, error) {
	return f.detail, f.err
}

func (f fakeOrderReads) OrderShipments(context.Context, []uuid.UUID) (map[uuid.UUID][]ordering.OrderShipment, error) {
	return f.shipments, f.err
}

type fakeAssistantStores struct{}

func (fakeAssistantStores) StoreCards(context.Context, []int64) ([]seller.StoreCard, error) {
	name := "店"
	return []seller.StoreCard{{StoreID: 3, Name: &name}}, nil
}

func TestAssistantOrdersTranslatesOrderNotFound(t *testing.T) {
	notFound := fmt.Errorf("查詢：%w", ordering.ErrOrderNotFound)
	_, err := assistantOrders{orders: fakeOrderReads{err: notFound}, stores: fakeAssistantStores{}}.OrderDetail(t.Context(), 7, "O1")
	if !errors.Is(err, assistant.ErrOrderNotFound) {
		t.Fatalf("查無訂單沒有轉成 assistant.ErrOrderNotFound：%v", err)
	}
	if !errors.Is(err, ordering.ErrOrderNotFound) {
		t.Fatalf("原錯誤要保留（%%w）：%v", err)
	}
}

func TestAssistantOrdersKeepsOtherErrorsUntranslated(t *testing.T) {
	boom := errors.New("連不上")
	_, err := assistantOrders{orders: fakeOrderReads{err: boom}, stores: fakeAssistantStores{}}.OrderDetail(t.Context(), 7, "O1")
	if !errors.Is(err, boom) || errors.Is(err, assistant.ErrOrderNotFound) {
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
			ID: uuid.NewV7(), OrderNo: "O1", StoreID: 3, Status: ordering.StatusShipped, PayableAmount: 5, ShippingFee: 9, ShippingOptionName: "宅配",
			Recipient: ordering.Recipient{Name: "王"}, PlacedAt: *at(1), HandlingDueAt: at(2), CompletionDueAt: at(4), CompletedAt: at(5), CancelledAt: at(6),
			Items: []ordering.OrderLine{{ProductTitle: "高麗菜", SkuName: "一箱", Quantity: "2", Unit: "箱", LineTotal: 4}},
		},
		Shipments: []ordering.OrderShipment{{Carrier: ordering.CarrierOther, CarrierName: "自家車隊", TrackingNo: "T1", ShippedAt: *at(3)}},
	}
}

func emptyFields(v reflect.Value, path string) []string {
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
	a := assistantOrders{stores: fakeAssistantStores{}, orders: fakeOrderReads{
		detail: d, page: ordering.OrderPage{Orders: []ordering.Order{d.Order}, Next: &ordering.OrderCursor{}},
		shipments: map[uuid.UUID][]ordering.OrderShipment{d.ID: d.Shipments}, filter: &filter, size: &size,
	}}
	got, err := a.OrderDetail(t.Context(), 7, "O1")
	if err != nil {
		t.Fatal(err)
	}
	if empty := emptyFields(reflect.ValueOf(got), "BuyerOrder"); len(empty) != 0 {
		t.Fatalf("資料齊全時仍是空的欄位（接上資料或刪掉欄位）：%v", empty)
	}
	from := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	list, err := a.MyOrders(t.Context(), 7, assistant.BuyerOrderQuery{Statuses: []string{"PAID", "SHIPPED"}, PlacedFrom: from, Keyword: "菜", Limit: 10})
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
