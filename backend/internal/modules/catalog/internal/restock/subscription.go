package restock

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func positive(buyerID ids.BuyerID) error {
	if buyerID.IsZero() {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "ids must be positive")
	}
	return nil
}

func nonNil[I comparable](values ...I) error {
	var zero I
	for _, id := range values {
		if id == zero {
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "ids are required")
		}
	}
	return nil
}

func (s *Service) Subscribe(ctx context.Context, buyerID ids.BuyerID, productID ids.ProductID, skuID ids.SkuID) error {
	if err := positive(buyerID); err != nil {
		return err
	}
	if err := nonNil(productID); err != nil {
		return err
	}
	if err := nonNil(skuID); err != nil {
		return err
	}
	if err := s.d.BuyerNotClosed(ctx, buyerID); err != nil {
		return err
	}
	found, err := s.q(ctx).IsSubscribableSku(ctx, store.IsSubscribableSkuParams{SkuID: skuID, ProductID: productID})
	if err != nil {
		return err
	}
	if !found {
		return apperr.ForUser(apperr.KindNotFound, text.SkuNotFound(uitext.LocaleFrom(ctx)))
	}
	return s.q(ctx).SubscribeRestock(ctx, store.SubscribeRestockParams{BuyerID: buyerID, SkuID: skuID, ProductID: productID, CreatedAt: s.d.Now().UTC()})
}

func (s *Service) Unsubscribe(ctx context.Context, buyerID ids.BuyerID, skuID ids.SkuID) error {
	if err := positive(buyerID); err != nil {
		return err
	}
	if err := nonNil(skuID); err != nil {
		return err
	}
	if err := s.d.BuyerNotClosed(ctx, buyerID); err != nil {
		return err
	}
	return s.q(ctx).UnsubscribeRestock(ctx, store.UnsubscribeRestockParams{BuyerID: buyerID, SkuID: skuID})
}

func (s *Service) BatchCheck(ctx context.Context, buyerID ids.BuyerID, productIDs []ids.ProductID) (map[ids.ProductID]bool, error) {
	if err := positive(buyerID); err != nil {
		return nil, err
	}
	if len(productIDs) > model.MaxRestockBatch {
		return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, "a batch accepts at most 100 ids")
	}
	if err := nonNil(productIDs...); err != nil {
		return nil, err
	}
	rows, err := s.q(ctx).ListRestockSubscribedProducts(ctx, store.ListRestockSubscribedProductsParams{BuyerID: buyerID, ProductIds: ids.UUIDs(productIDs)})
	if err != nil {
		return nil, err
	}
	result := map[ids.ProductID]bool{}
	for _, id := range productIDs {
		result[id] = false
	}
	for _, id := range rows {
		result[id] = true
	}
	return result, nil
}

func (s *Service) List(ctx context.Context, input model.RestockListInput) (model.RestockPage, error) {
	if err := positive(input.BuyerID); err != nil {
		return model.RestockPage{}, err
	}
	count, err := pagination.PageSize(input.PageSize, 20, 100)
	if err != nil {
		return model.RestockPage{}, err
	}
	cursor := model.RestockCursor{}
	if input.After != nil {
		if err := nonNil(input.After.ID); err != nil {
			return model.RestockPage{}, err
		}
		cursor = *input.After
	}
	rows, err := s.q(ctx).ListRestockSubscriptions(ctx, store.ListRestockSubscriptionsParams{
		BuyerID: input.BuyerID, HasAfter: input.After != nil, AfterTime: cursor.Time, AfterID: cursor.ID.UUID(), PageLimit: count + 1,
	})
	if err != nil {
		return model.RestockPage{}, err
	}
	result := model.RestockPage{Items: make([]model.Restock, 0, len(rows))}
	for _, row := range rows {
		result.Items = append(result.Items, model.Restock{BuyerID: row.BuyerID, ProductID: row.ProductID, SKUID: row.SkuID, CreatedAt: row.CreatedAt})
	}
	if len(result.Items) > int(count) {
		result.Items = result.Items[:count]
		last := result.Items[len(result.Items)-1]
		result.Next = &model.RestockCursor{Time: last.CreatedAt, ID: last.SKUID}
	}
	return result, nil
}

func (s *Service) EnqueueBuyerPurge(ctx context.Context, buyerID ids.BuyerID) error {
	if err := positive(buyerID); err != nil {
		return err
	}
	opts := PurgeBuyerArgs{}.InsertOpts()
	return s.d.Jobs.Enqueue(ctx, PurgeBuyerArgs{BuyerID: buyerID}, &opts)
}

func (s *Service) PurgeBuyer(ctx context.Context, buyerID ids.BuyerID) error {
	if err := positive(buyerID); err != nil {
		return err
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		locked, err := q.LockRestockSubscriptionsOfBuyer(ctx, buyerID)
		if err != nil || len(locked) == 0 {
			return err
		}
		releasable, err := buyerPurgeHolds.Releasable(ctx, s.gate, buyerID)
		if err != nil || !releasable {
			return err
		}
		return q.DeleteRestockSubscriptionsOfBuyer(ctx, buyerID)
	})
}

func (s *Service) SweepBuyerPurge(ctx context.Context) (int, error) {
	return jobs.EnqueuePages(ctx, s.d.DB, buyerSweepBatch, func(ctx context.Context, after ids.BuyerID) ([]ids.BuyerID, error) {
		return s.q(ctx).ListErasableBuyersWithRestockSubscriptions(ctx, store.ListErasableBuyersWithRestockSubscriptionsParams{AfterBuyerID: after.UUID(), MaxRows: buyerSweepBatch})
	}, s.EnqueueBuyerPurge)
}
