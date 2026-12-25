package review

import (
	"context"
	"errors"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
)

type orderReader interface {
	OrderForReview(ctx context.Context, orderNo string) (ordering.ReviewOrder, error)
}

type reviewOrders struct{ client orderReader }

func (a reviewOrders) OrderForReview(ctx context.Context, orderNo string) (OrderForReview, error) {
	o, err := a.client.OrderForReview(ctx, orderNo)
	if errors.Is(err, ordering.ErrOrderNotFound) {
		return OrderForReview{}, ErrOrderNotFound
	}
	if err != nil {
		return OrderForReview{}, err
	}
	return mapReviewOrder(o), nil
}

func mapReviewOrder(o ordering.ReviewOrder) OrderForReview {
	out := OrderForReview{OrderNo: o.OrderNo, BuyerID: o.BuyerID, StoreID: o.StoreID, Status: string(o.Status), CompletedAt: o.CompletedAt, FullyRefunded: o.FullyRefunded, Items: make([]OrderItem, len(o.Items))}
	for i, it := range o.Items {
		out.Items[i] = OrderItem{OrderItemID: it.OrderItemID, SkuName: it.SkuName, Price: it.Price}
		if it.ProductID != nil {
			out.Items[i].ProductID = *it.ProductID
		}
	}
	return out
}
