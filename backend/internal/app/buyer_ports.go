package app

import (
	"context"
	"errors"
	"time"
	"uuid"

	httpbuyer "github.com/Will413028/hawkr/backend/internal/httpapi/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
)

type buyerProducts struct{ catalog *catalog.Module }

func (a buyerProducts) Cards(ctx context.Context, ids []uuid.UUID, includeInactive bool) (map[uuid.UUID]httpbuyer.ProductInfo, error) {
	cards, err := a.catalog.ProductCards(ctx, time.Now(), ids, includeInactive)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]httpbuyer.ProductInfo, len(cards))
	for id, card := range cards {
		out[id] = productInfo(card)
	}
	return out, nil
}

func productInfo(card catalog.ProductCard) httpbuyer.ProductInfo {
	var rating *float32
	if card.ReviewCount > 0 {
		value := float32(card.RatingAverage)
		rating = &value
	}
	return httpbuyer.ProductInfo{
		ID: card.ID, StoreID: card.StoreID, Name: card.Title, ImageKey: card.CoverKey,
		MinPrice: card.MinPrice, MaxPrice: card.MaxPrice, Currency: card.Currency, Rating: rating,
		Availability: catalog.AvailabilityOf(card.Status, card.TotalStock > 0),
		Visible:      card.Visible,
	}
}

type buyerSkus struct{ catalog *catalog.Module }

func (a buyerSkus) RestockSku(ctx context.Context, skuID uuid.UUID) (httpbuyer.RestockSku, bool, error) {
	snapshots, err := a.catalog.CheckoutSnapshot(ctx, []uuid.UUID{skuID})
	if err != nil {
		return httpbuyer.RestockSku{}, false, err
	}
	snapshot, ok := snapshots[skuID]
	if !ok || snapshot.Deleted {
		return httpbuyer.RestockSku{}, false, nil
	}
	cards, err := a.catalog.ProductCards(ctx, time.Now(), []uuid.UUID{snapshot.ProductID}, true)
	if err != nil {
		return httpbuyer.RestockSku{}, false, err
	}
	card, found := cards[snapshot.ProductID]
	if !found || !card.Visible {
		return httpbuyer.RestockSku{}, false, nil
	}
	purchase := snapshot.Purchase(1)
	availability := catalog.AvailabilityOutOfStock
	switch purchase.Status {
	case catalog.PurchaseOK:
		availability = catalog.AvailabilityInStock
	case catalog.PurchaseNotPurchasable:
		availability = catalog.AvailabilityDiscontinued
	case catalog.PurchaseOutOfStock, catalog.PurchaseInsufficientStock:
		availability = catalog.AvailabilityOutOfStock
	}
	return httpbuyer.RestockSku{ProductID: snapshot.ProductID, Availability: availability}, true, nil
}

type catalogSKUGuard struct{ module *catalog.Module }

func (g *catalogSKUGuard) bind(module *catalog.Module) { g.module = module }

func (g *catalogSKUGuard) LockForSubscription(ctx context.Context, productID, skuID uuid.UUID) (bool, error) {
	if g.module == nil {
		return false, errors.New("app: catalog SKU guard is not bound")
	}
	return g.module.LockSKUForSubscription(ctx, productID, skuID)
}

type buyerOrders struct{ reads *ordering.Reader }

func (a buyerOrders) MerchantSummary(ctx context.Context, buyerID int64) ([]httpbuyer.MerchantSummary, error) {
	items, err := a.reads.BuyerMerchantSummary(ctx, buyerID)
	if err != nil {
		return nil, err
	}
	out := make([]httpbuyer.MerchantSummary, 0, len(items))
	for _, item := range items {
		out = append(out, httpbuyer.MerchantSummary{StoreID: item.StoreID, Spent: item.Spent, Refunded: item.Refunded})
	}
	return out, nil
}

func (a buyerOrders) SpendingRecords(ctx context.Context, buyerID, storeID int64, after *httpbuyer.SpendingPosition, size int) (httpbuyer.SpendingPage, error) {
	var cursor *ordering.OrderCursor
	if after != nil {
		cursor = &ordering.OrderCursor{PlacedAt: after.PlacedAt, ID: after.ID}
	}
	response, err := a.reads.BuyerOrdersForSeller(ctx, buyerID, storeID, cursor, size)
	if err != nil {
		return httpbuyer.SpendingPage{}, err
	}
	out := httpbuyer.SpendingPage{Records: make([]httpbuyer.SpendingRecord, 0, len(response.Records))}
	if response.Next != nil {
		out.Next = &httpbuyer.SpendingPosition{PlacedAt: response.Next.PlacedAt, ID: response.Next.ID}
	}
	for _, record := range response.Records {
		out.Records = append(out.Records, httpbuyer.SpendingRecord{OrderNo: record.OrderNo, OrderTime: record.PlacedAt, Amount: record.Amount, Refunded: record.Refunded, CouponApplied: record.CouponApplied})
	}
	return out, nil
}
