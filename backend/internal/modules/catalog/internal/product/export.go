package product

import (
	"context"
	"strings"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func checkBatch[I comparable](ids []I) error {
	if len(ids) > model.MaxBatchIDs {
		return model.Invalid("IDs", model.ReasonTooMany)
	}
	var zero I
	for _, id := range ids {
		if id == zero {
			return model.Invalid("IDs", model.ReasonInvalid)
		}
	}
	return nil
}

func (s *Service) Cards(ctx context.Context, at time.Time, ids []uuid.UUID, includeInactive bool) (map[uuid.UUID]model.ProductCard, error) {
	if err := checkBatch(ids); err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]model.ProductCard, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.q(ctx).GetProductCards(ctx, store.GetProductCardsParams{Ids: ids, IncludeInactive: includeInactive, At: at})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.ID] = model.ProductCard{ProductSummary: cardSummary(r), Visible: r.Visible}
	}
	return out, nil
}

func (s *Service) VerifyLinkable(ctx context.Context, productID uuid.UUID, storeID uuid.UUID) error {
	cards, err := s.Cards(ctx, s.d.Now(), []uuid.UUID{productID}, false)
	if err != nil {
		return err
	}
	card, ok := cards[productID]
	switch {
	case !ok:
		return model.ErrLinkProductUnavailable
	case card.StoreID != storeID:
		return model.ErrLinkProductNotOwned
	}
	return nil
}

func (s *Service) StoreIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
	if err := checkBatch(ids); err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]uuid.UUID, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.q(ctx).GetProductStoreIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.ID] = r.StoreID
	}
	return out, nil
}

func (s *Service) StoresWithPublicProducts(ctx context.Context, at time.Time) ([]uuid.UUID, error) {
	ids, err := s.q(ctx).ListStoresWithPublicProducts(ctx, at)
	if err != nil {
		return nil, err
	}
	return nonNil(ids), nil
}

func (s *Service) SkuSnapshots(ctx context.Context, skuIDs []ids.SkuID) (map[ids.SkuID]model.SkuSnapshot, error) {
	if err := checkBatch(skuIDs); err != nil {
		return nil, err
	}
	out := make(map[ids.SkuID]model.SkuSnapshot, len(skuIDs))
	if len(skuIDs) == 0 {
		return out, nil
	}
	rows, err := s.q(ctx).GetSkuSnapshots(ctx, store.GetSkuSnapshotsParams{At: s.d.Now(), Ids: ids.UUIDs(skuIDs)})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		deleted := r.ProductDeleted || r.SkuDeleted
		status := model.ProductStatus(r.Status)
		out[r.SkuID] = model.SkuSnapshot{
			SkuID: r.SkuID, ProductID: r.ProductID, StoreID: r.StoreID, ShippingProfileID: r.ShippingProfileID, ProductTitle: r.Title,
			SkuName:  skuName(r.Option1Value, r.Option2Value),
			CoverKey: r.CoverKey, Price: r.Price, CompareAtPrice: r.CompareAtPrice, Currency: r.Currency, StockQty: r.StockQty,
			Status: status, Deleted: deleted,
			Active: r.ProductVisible && !r.SkuDeleted,
			Public: r.ProductPublic,
		}
	}
	return out, nil
}

func cardSummary(r store.GetProductCardsRow) model.ProductSummary {
	return summaryRow{
		ID: r.ID, StoreID: r.StoreID, CategoryID: r.CategoryID, Title: r.Title, Status: r.Status, FirstPublishedAt: r.FirstPublishedAt,
		MinPrice: r.MinPrice, MaxPrice: r.MaxPrice, Currency: r.Currency, SalesCount: r.SalesCount, FavoriteCount: r.FavoriteCount, RatingAverage: r.RatingAverage,
		ReviewCount: r.ReviewCount, LowStockThreshold: r.LowStockThreshold, ContentVersion: r.ContentVersion, CreatedAt: r.CreatedAt,
		CoverKey: r.CoverKey, TotalStock: r.TotalStock, CompareAtMinPrice: r.CompareAtMinPrice, CompareAtMaxPrice: r.CompareAtMaxPrice, SingleSkuID: r.SingleSkuID, SortKey: r.SortKey,
	}.summary()
}

func skuName(o1, o2 *string) string {
	var parts []string
	for _, o := range []*string{o1, o2} {
		if o != nil && *o != "" {
			parts = append(parts, *o)
		}
	}
	return strings.Join(parts, " / ")
}

func (s *Service) AddFavorite(ctx context.Context, productID uuid.UUID) error {
	return s.favorite(ctx, productID, true)
}

func (s *Service) RemoveFavorite(ctx context.Context, productID uuid.UUID) error {
	return s.favorite(ctx, productID, false)
}

func (s *Service) favorite(ctx context.Context, productID uuid.UUID, add bool) error {
	if productID == uuid.Nil() {
		return model.Invalid("ProductID", model.ReasonRequired)
	}
	var n int64
	var err error
	if add {
		n, err = s.q(ctx).IncrementProductFavorites(ctx, store.IncrementProductFavoritesParams{ID: productID, Now: s.d.Now()})
	} else {
		n, err = s.q(ctx).DecrementProductFavorites(ctx, store.DecrementProductFavoritesParams{ID: productID, Now: s.d.Now()})
	}
	if err != nil {
		return err
	}
	if n == 0 {
		return model.ErrProductNotFound
	}
	return nil
}
