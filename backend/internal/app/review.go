package app

import (
	"context"
	"errors"
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/legacy/reviewrelay"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func newReview(d *db.DB, bus *events.Bus, jc jobs.Enqueuer, buyers *buyer.Module, sellers *seller.Module, cat *catalog.Module, med mediaPort, orders reviewOrderClient, log *slog.Logger) *review.Module {
	m := review.New(review.Deps{
		DB: d, Events: bus, Media: med, Jobs: jc, Buyers: buyers, Stores: sellers, Orders: reviewOrders{orders}, Catalog: cat,
		NewID: uuid.NewV7, Now: time.Now, Logger: log,
	})
	return m
}

func subscribeReview(bus *events.Bus, m *review.Module, jc jobs.Enqueuer) {
	events.SubscribeNamed(bus, "review.buyer_deletion_requested", m.OnBuyerDeletionRequested)
	events.SubscribeNamed(bus, "review.buyer_deleted", m.OnBuyerDeleted)
	events.SubscribeNamed(bus, "review.measure_created", m.OnMeasureCreated)
	events.SubscribeNamed(bus, "review.measure_revoked", m.OnMeasureRevoked)
	subscribeReviewRelay(bus, jc)
}

func subscribeReviewRelay(bus *events.Bus, queue jobs.Enqueuer) {
	events.SubscribeNamed(bus, "review.relay_created", reviewrelay.OnReviewCreated(queue))
}

type reviewOrders struct{ client reviewOrderClient }

type reviewOrderClient interface {
	OrderForReview(ctx context.Context, orderNo string) (ordering.ReviewOrder, error)
}

func (a reviewOrders) OrderForReview(ctx context.Context, orderNo string) (review.OrderForReview, error) {
	o, err := a.client.OrderForReview(ctx, orderNo)
	if errors.Is(err, ordering.ErrOrderNotFound) {
		return review.OrderForReview{}, review.ErrOrderNotFound
	}
	if err != nil {
		return review.OrderForReview{}, err
	}
	return mapReviewOrder(o), nil
}

func mapReviewOrder(o ordering.ReviewOrder) review.OrderForReview {
	out := review.OrderForReview{OrderNo: o.OrderNo, BuyerID: o.BuyerID, StoreID: o.StoreID, Status: string(o.Status), CompletedAt: o.CompletedAt, Items: make([]review.OrderItem, len(o.Items))}
	for i, it := range o.Items {
		out.Items[i] = review.OrderItem{OrderItemID: it.OrderItemID, SkuName: it.SkuName, Price: it.Price}
		if it.ProductID != nil {
			out.Items[i].ProductID = *it.ProductID
		}
	}
	return out
}
