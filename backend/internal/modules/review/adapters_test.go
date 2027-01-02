package review

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var (
	_ model.Orders = reviewOrders{}
	_ orderReader  = (*ordering.Reader)(nil)
)

type reviewOrderReads struct {
	order ordering.ReviewOrder
	err   error
}

func (f reviewOrderReads) OrderForReview(context.Context, string) (ordering.ReviewOrder, error) {
	return f.order, f.err
}

func TestReviewOrdersMapsTheOrderingOrder(t *testing.T) {
	completed := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	item, quote, product := ids.From[ids.OrderItemID](uuid.UUID{15: 5}), ids.From[ids.OrderItemID](uuid.UUID{15: 6}), ids.From[ids.ProductID](uuid.UUID{15: 7})
	ok := ordering.ReviewOrder{
		OrderNo: "N1", BuyerID: idfixture.Buyer(11), StoreID: idfixture.Store(22), Status: ordering.StatusCompleted, CompletedAt: completed,
		Items: []ordering.ReviewOrderItem{
			{OrderItemID: item, ProductID: &product, SkuName: "紅茶", Price: 120},
			{OrderItemID: quote, SkuName: "報價品", Price: 80},
		},
	}
	got, err := reviewOrders{reviewOrderReads{order: ok}}.OrderForReview(context.Background(), "N1")
	if err != nil || got.OrderNo != "N1" || got.BuyerID != idfixture.Buyer(11) || got.StoreID != idfixture.Store(22) || got.Status != OrderStatusCompleted || !got.CompletedAt.Equal(completed) || len(got.Items) != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if got.Items[0] != (OrderItem{OrderItemID: item, ProductID: product, SkuName: "紅茶", Price: 120}) || got.Items[1] != (OrderItem{OrderItemID: quote, SkuName: "報價品", Price: 80}) {
		t.Fatalf("items = %+v", got.Items)
	}
}

func TestReviewOrdersMapsNotFoundAndKeepsOtherErrors(t *testing.T) {
	_, err := reviewOrders{reviewOrderReads{err: fmt.Errorf("包住：%w", ordering.ErrOrderNotFound)}}.OrderForReview(context.Background(), "N1")
	if !errors.Is(err, ErrOrderNotFound) {
		t.Fatalf("ErrOrderNotFound 要對應 ErrOrderNotFound：%v", err)
	}
	_, err = reviewOrders{reviewOrderReads{err: errors.New("boom")}}.OrderForReview(context.Background(), "N1")
	if err == nil || errors.Is(err, ErrOrderNotFound) {
		t.Fatalf("其他錯誤不是訂單不存在：%v", err)
	}
}
