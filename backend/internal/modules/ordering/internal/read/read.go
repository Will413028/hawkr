package read

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const maxPageSize = 1000

type Deps struct {
	DB  *db.DB
	Now func() time.Time
}

type Service struct {
	d     Deps
	audit *adminaudit.Log
}

func New(d Deps) *Service {
	if d.DB == nil {
		panic("ordering/read: missing DB")
	}
	if d.Now == nil {
		panic("ordering/read: missing Now")
	}
	return &Service{d: d, audit: adminaudit.New(d.DB, d.Now)}
}

func (s *Service) q(ctx context.Context) *store.Queries {
	return store.New(s.d.DB.Conn(ctx))
}

func notFound(ctx context.Context, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return orderNotFound(ctx)
	}
	return err
}

func (s *Service) StoresWithSpending(ctx context.Context, buyerID ids.BuyerID) ([]ids.StoreID, error) {
	return s.q(ctx).ListBuyerStoresWithSpending(ctx, buyerID)
}

func (s *Service) OrderForReview(ctx context.Context, orderNo string) (model.ReviewOrder, error) {
	q := s.q(ctx)
	row, err := q.GetOrderForReview(ctx, orderNo)
	if err != nil {
		return model.ReviewOrder{}, notFound(ctx, err)
	}
	items, err := q.ListReviewItems(ctx, row.ID)
	if err != nil {
		return model.ReviewOrder{}, err
	}
	out := model.ReviewOrder{
		OrderNo: row.OrderNo, BuyerID: row.BuyerID, StoreID: row.StoreID, Status: model.Status(row.Status), Currency: row.Currency,
		FullyRefunded: row.FullyRefunded,
		Items:         make([]model.ReviewOrderItem, 0, len(items)),
	}
	if row.CompletedAt != nil {
		out.CompletedAt = row.CompletedAt.UTC()
	}
	for _, it := range items {
		item := model.ReviewOrderItem{OrderItemID: it.ID, ProductID: it.ProductID, SkuName: it.SkuName}
		if it.UnitPrice != nil {
			item.Price = *it.UnitPrice
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

func (s *Service) BuyerMerchantSummary(ctx context.Context, buyerID ids.BuyerID) ([]model.MerchantSummary, error) {
	rows, err := s.q(ctx).ListBuyerMerchantSummaries(ctx, buyerID)
	if err != nil {
		return nil, err
	}
	out := make([]model.MerchantSummary, 0, len(rows))
	for _, r := range rows {
		out = append(out, model.MerchantSummary{StoreID: r.StoreID, Spent: r.Spent, Refunded: r.Refunded})
	}
	return out, nil
}

func (s *Service) BuyerOrdersForSeller(ctx context.Context, buyerID ids.BuyerID, storeID ids.StoreID, after *model.OrderCursor, size int) (model.SpendingPage, error) {
	if size < 1 || size > maxPageSize {
		return model.SpendingPage{}, fmt.Errorf("ordering/read: invalid page size %d", size)
	}
	at, id := seek(after)
	rows, err := s.q(ctx).ListBuyerStoreSpendingOrders(ctx, store.ListBuyerStoreSpendingOrdersParams{BuyerID: buyerID, StoreID: storeID, AfterPlacedAt: at, AfterID: id.UUID(), PageLimit: int32(size) + 1})
	if err != nil {
		return model.SpendingPage{}, err
	}
	var out model.SpendingPage
	if len(rows) > size {
		rows = rows[:size]
		out.Next = &model.OrderCursor{PlacedAt: rows[size-1].PlacedAt.UTC(), ID: rows[size-1].ID}
	}
	out.Records = make([]model.SpendingRecord, 0, len(rows))
	for _, r := range rows {
		out.Records = append(out.Records, model.SpendingRecord{
			OrderNo: r.OrderNo, PlacedAt: r.PlacedAt.UTC(), Amount: r.PayableAmount, Refunded: r.Refunded, CouponApplied: r.DiscountAmount > 0,
		})
	}
	return out, nil
}

func (s *Service) HasOrderBetween(ctx context.Context, buyerID ids.BuyerID, storeID ids.StoreID) (bool, error) {
	return s.q(ctx).HasOrderInProgressBetween(ctx, store.HasOrderInProgressBetweenParams{BuyerID: buyerID, StoreID: storeID})
}

func (s *Service) HasPaidOrderBetween(ctx context.Context, buyerID ids.BuyerID, storeID ids.StoreID) (bool, error) {
	return s.q(ctx).HasPaidOrderBetween(ctx, store.HasPaidOrderBetweenParams{BuyerID: buyerID, StoreID: storeID})
}

func (s *Service) HasUnsettledOrders(ctx context.Context, buyerID ids.BuyerID, storeID ids.StoreID) (bool, error) {
	n, err := s.CountUnsettledOrders(ctx, buyerID, storeID)
	return n > 0, err
}

func (s *Service) CountUnsettledOrders(ctx context.Context, buyerID ids.BuyerID, storeID ids.StoreID) (int32, error) {
	return s.q(ctx).CountUnsettledOrders(ctx, store.CountUnsettledOrdersParams{BuyerID: buyerID, StoreID: storeID})
}

func (s *Service) SellerOrderStatusCounts(ctx context.Context, storeID ids.StoreID) (model.SellerOrderStatusCounts, error) {
	row, err := s.q(ctx).CountSellerOrderStatuses(ctx, storeID)
	if err != nil {
		return model.SellerOrderStatusCounts{}, err
	}
	return model.SellerOrderStatusCounts(row), nil
}

func (s *Service) StoreOrderStats(ctx context.Context, days int) ([]model.StoreOrderStats, error) {
	if days < 1 {
		return nil, fmt.Errorf("ordering/read: days must be positive: %d", days)
	}
	rows, err := s.q(ctx).ListStoreOrderStats(ctx, s.d.Now().UTC().AddDate(0, 0, -days))
	if err != nil {
		return nil, err
	}
	out := make([]model.StoreOrderStats, 0, len(rows))
	for _, r := range rows {
		out = append(out, model.StoreOrderStats(r))
	}
	return out, nil
}

func (s *Service) StorePeriodOrderStats(ctx context.Context, storeID ids.StoreID, windows []model.StatsWindow) ([]model.PeriodOrderStats, error) {
	q := s.q(ctx)
	out := make([]model.PeriodOrderStats, 0, len(windows))
	for _, w := range windows {
		row, err := q.GetStorePeriodOrderStats(ctx, store.GetStorePeriodOrderStatsParams{StoreID: storeID, WindowStart: w.Start, WindowEnd: w.End})
		if err != nil {
			return nil, err
		}
		out = append(out, model.PeriodOrderStats(row))
	}
	return out, nil
}

func orderNotFound(ctx context.Context) error {
	return model.Missing(model.ErrOrderNotFound, apperr.ForUser(apperr.KindNotFound, text.OrderingOrderNotFound(uitext.LocaleFrom(ctx))))
}

func afterSaleNotFound(ctx context.Context) error {
	return model.Missing(model.ErrAfterSaleNotFound, apperr.ForUser(apperr.KindNotFound, text.OrderingAfterSaleNotFound(uitext.LocaleFrom(ctx))))
}
