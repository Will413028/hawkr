package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

type fakeOrderReads struct {
	detail   ordering.BuyerOrderDetail
	err      error
	statuses *[]ordering.Status
}

func (f fakeOrderReads) BuyerOrders(_ context.Context, _ int64, statuses []ordering.Status, _, _ int) ([]ordering.BuyerOrderSummary, error) {
	if f.statuses != nil {
		*f.statuses = statuses
	}
	return []ordering.BuyerOrderSummary{{OrderNo: "O1", Status: ordering.StatusPaid, StoreID: 3, PayableAmount: 5, PlacedAt: time.Unix(1, 0), ItemCount: 2}}, f.err
}

func (f fakeOrderReads) BuyerOrder(context.Context, int64, string) (ordering.BuyerOrderDetail, error) {
	return f.detail, f.err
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

func TestAssistantOrdersMapsFields(t *testing.T) {
	var statuses []ordering.Status
	a := assistantOrders{
		orders: fakeOrderReads{detail: ordering.BuyerOrderDetail{OrderNo: "O1", Status: ordering.StatusShipped, StoreID: 3, ShippingFee: 9, ShippingOptionName: "宅配", ReceiverName: "王"}, statuses: &statuses},
		stores: fakeAssistantStores{},
	}
	got, err := a.OrderDetail(t.Context(), 7, "O1")
	if err != nil || got.OrderNo != "O1" || got.Status != "SHIPPED" || got.SellerName != "店" || got.ShippingMethod != "宅配" || got.RecipientName != "王" || got.ShippingFee != 9 {
		t.Fatalf("OrderDetail = %+v, %v", got, err)
	}
	rows, err := a.MyOrders(t.Context(), 7, "PAID, SHIPPED,", 1, 10)
	if err != nil || len(rows) != 1 || rows[0].OrderNo != "O1" || rows[0].SellerName != "店" || rows[0].ItemCount != 2 || rows[0].Amount != 5 {
		t.Fatalf("MyOrders = %+v, %v", rows, err)
	}
	if !slices.Equal(statuses, []ordering.Status{ordering.StatusPaid, ordering.StatusShipped}) {
		t.Fatalf("status filter = %v", statuses)
	}
}
