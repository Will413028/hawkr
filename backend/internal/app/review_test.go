package app

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
)

var (
	_ review.Orders     = reviewOrders{}
	_ reviewOrderClient = (*ordering.Reader)(nil)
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
	item, quote, product := uuid.UUID{15: 5}, uuid.UUID{15: 6}, uuid.UUID{15: 7}
	ok := ordering.ReviewOrder{
		OrderNo: "N1", BuyerID: 11, StoreID: 22, Status: ordering.StatusCompleted, CompletedAt: completed,
		Items: []ordering.ReviewOrderItem{
			{OrderItemID: item, ProductID: &product, SkuName: "紅茶", Price: 120},
			{OrderItemID: quote, SkuName: "報價品", Price: 80},
		},
	}
	got, err := reviewOrders{reviewOrderReads{order: ok}}.OrderForReview(context.Background(), "N1")
	if err != nil || got.OrderNo != "N1" || got.BuyerID != 11 || got.StoreID != 22 || got.Status != review.OrderStatusCompleted || !got.CompletedAt.Equal(completed) || len(got.Items) != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if got.Items[0] != (review.OrderItem{OrderItemID: item, ProductID: product, SkuName: "紅茶", Price: 120}) || got.Items[1] != (review.OrderItem{OrderItemID: quote, SkuName: "報價品", Price: 80}) {
		t.Fatalf("items = %+v", got.Items)
	}
}

func TestReviewOrdersMapsNotFoundAndKeepsOtherErrors(t *testing.T) {
	_, err := reviewOrders{reviewOrderReads{err: fmt.Errorf("包住：%w", ordering.ErrOrderNotFound)}}.OrderForReview(context.Background(), "N1")
	if !errors.Is(err, review.ErrOrderNotFound) {
		t.Fatalf("ErrOrderNotFound 要對應 review.ErrOrderNotFound：%v", err)
	}
	_, err = reviewOrders{reviewOrderReads{err: errors.New("boom")}}.OrderForReview(context.Background(), "N1")
	if err == nil || errors.Is(err, review.ErrOrderNotFound) {
		t.Fatalf("其他錯誤不是訂單不存在：%v", err)
	}
}
