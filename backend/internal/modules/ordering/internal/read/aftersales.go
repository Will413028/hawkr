package read

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type afterSaleKey struct {
	id      ids.AfterSaleCaseID
	orderID ids.OrderID
}

func (s *Service) BuyerAfterSales(ctx context.Context, buyerID ids.BuyerID, openOnly bool, after *model.AfterSaleCursor, size int32) (model.AfterSalePage, error) {
	if err := checkAfterSalePage(buyerID, size); err != nil {
		return model.AfterSalePage{}, err
	}
	at, id := seekAfterSale(after)
	rows, err := s.q(ctx).ListBuyerAfterSalePage(ctx, store.ListBuyerAfterSalePageParams{
		BuyerID: buyerID, OpenOnly: openOnly, AfterCreatedAt: at, AfterID: id, PageLimit: size + 1,
	})
	if err != nil {
		return model.AfterSalePage{}, err
	}
	keys := make([]afterSaleKey, len(rows))
	for i, r := range rows {
		keys[i] = afterSaleKey{id: r.ID, orderID: r.OrderID}
	}
	return s.afterSalePage(ctx, keys, size)
}

func (s *Service) StoreAfterSales(ctx context.Context, storeID ids.StoreID, openOnly bool, after *model.AfterSaleCursor, size int32) (model.AfterSalePage, error) {
	if err := checkAfterSalePage(storeID, size); err != nil {
		return model.AfterSalePage{}, err
	}
	at, id := seekAfterSale(after)
	rows, err := s.q(ctx).ListStoreAfterSalePage(ctx, store.ListStoreAfterSalePageParams{
		StoreID: storeID, OpenOnly: openOnly, AfterCreatedAt: at, AfterID: id, PageLimit: size + 1,
	})
	if err != nil {
		return model.AfterSalePage{}, err
	}
	keys := make([]afterSaleKey, len(rows))
	for i, r := range rows {
		keys[i] = afterSaleKey{id: r.ID, orderID: r.OrderID}
	}
	page, err := s.afterSalePage(ctx, keys, size)
	if err != nil {
		return model.AfterSalePage{}, err
	}
	for i := range page.Items {
		maskForStore(&page.Items[i].Order)
	}
	return page, nil
}

func seekAfterSale(after *model.AfterSaleCursor) (time.Time, uuid.UUID) {
	if after == nil {
		return latestPlacedAt, lastAfterSaleID
	}
	return after.CreatedAt, after.ID.UUID()
}

func checkAfterSalePage[I comparable](owner I, size int32) error {
	var zero I
	if owner == zero || size < 1 || size > model.MaxAfterSalePageSize {
		return fmt.Errorf("ordering/read: invalid after-sale page owner %v size %d", owner, size)
	}
	return nil
}

func (s *Service) afterSalePage(ctx context.Context, keys []afterSaleKey, size int32) (model.AfterSalePage, error) {
	more := len(keys) > int(size)
	if more {
		keys = keys[:size]
	}
	views, err := s.afterSaleViews(ctx, keys)
	if err != nil {
		return model.AfterSalePage{}, err
	}
	out := model.AfterSalePage{Items: views}
	if more && len(views) > 0 {
		last := views[len(views)-1].AfterSale
		out.Next = &model.AfterSaleCursor{CreatedAt: last.CreatedAt, ID: last.ID}
	}
	return out, nil
}

func (s *Service) AfterSale(ctx context.Context, id ids.AfterSaleCaseID) (model.AfterSaleView, error) {
	ref, err := s.q(ctx).GetAfterSaleOrder(ctx, id.UUID())
	if errors.Is(err, pgx.ErrNoRows) {
		return model.AfterSaleView{}, afterSaleNotFound(ctx)
	}
	if err != nil {
		return model.AfterSaleView{}, err
	}
	views, err := s.afterSaleViews(ctx, []afterSaleKey{{id: id, orderID: ref.OrderID}})
	if err != nil {
		return model.AfterSaleView{}, err
	}
	if len(views) != 1 {
		return model.AfterSaleView{}, afterSaleNotFound(ctx)
	}
	return views[0], nil
}

func (s *Service) BuyerAfterSale(ctx context.Context, buyerID ids.BuyerID, id ids.AfterSaleCaseID) (model.AfterSaleView, error) {
	v, err := s.AfterSale(ctx, id)
	if err == nil && v.Order.BuyerID != buyerID {
		return model.AfterSaleView{}, afterSaleNotFound(ctx)
	}
	return v, err
}

func (s *Service) StoreAfterSale(ctx context.Context, storeID ids.StoreID, id ids.AfterSaleCaseID) (model.AfterSaleView, error) {
	v, err := s.AfterSale(ctx, id)
	if err == nil && v.Order.StoreID != storeID {
		return model.AfterSaleView{}, afterSaleNotFound(ctx)
	}
	if err == nil {
		maskForStore(&v.Order)
	}
	return v, err
}

func (s *Service) afterSaleViews(ctx context.Context, keys []afterSaleKey) ([]model.AfterSaleView, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	orderIDs := make([]ids.OrderID, 0, len(keys))
	for _, k := range keys {
		if !slices.Contains(orderIDs, k.orderID) {
			orderIDs = append(orderIDs, k.orderID)
		}
	}
	rows, err := s.q(ctx).ListOrdersByIDs(ctx, ids.UUIDs(orderIDs))
	if err != nil {
		return nil, err
	}
	orders := make(map[ids.OrderID]model.Order, len(rows))
	for _, r := range rows {
		orders[r.OrderingOrder.ID] = toOrder(r.OrderingOrder)
	}
	afterSales, err := s.OrderAfterSales(ctx, orderIDs)
	if err != nil {
		return nil, err
	}
	out := make([]model.AfterSaleView, 0, len(keys))
	for _, k := range keys {
		o := orders[k.orderID]
		entries := afterSales[k.orderID].Entries(o.ID, o.OrderNo)
		if i := slices.IndexFunc(entries, func(a model.AfterSale) bool { return a.ID == k.id }); i >= 0 {
			out = append(out, model.AfterSaleView{AfterSale: entries[i], Order: o})
		}
	}
	return out, nil
}

func (s *Service) EvidenceAsset(ctx context.Context, evidenceID ids.AfterSaleEvidenceID) (assetID ids.AssetID, buyerID ids.BuyerID, storeID ids.StoreID, err error) {
	row, err := s.q(ctx).GetAfterSaleEvidenceOwner(ctx, evidenceID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ids.AssetID{}, ids.BuyerID{}, ids.StoreID{}, afterSaleNotFound(ctx)
	}
	if err != nil {
		return ids.AssetID{}, ids.BuyerID{}, ids.StoreID{}, err
	}
	return row.AssetID, row.BuyerID, row.StoreID, nil
}

func (s *Service) EvidenceOrder(ctx context.Context, evidenceID ids.AfterSaleEvidenceID) (ids.OrderID, error) {
	row, err := s.q(ctx).GetAfterSaleEvidenceOwner(ctx, evidenceID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ids.OrderID{}, afterSaleNotFound(ctx)
	}
	if err != nil {
		return ids.OrderID{}, err
	}
	return row.OrderID, nil
}
