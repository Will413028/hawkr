package read

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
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

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return model.ErrOrderNotFound
	}
	return err
}

func pageBounds(page, size int) (limit int32, offset int64, err error) {
	if page < 1 || size < 1 || size > maxPageSize {
		return 0, 0, fmt.Errorf("ordering/read: invalid page %d size %d", page, size)
	}
	return int32(size), int64(page-1) * int64(size), nil
}

func (s *Service) OwnsOrder(ctx context.Context, orderNo string) (bool, error) {
	return s.q(ctx).OwnsOrder(ctx, orderNo)
}

func (s *Service) OrderParties(ctx context.Context, orderNo string) (model.OrderParties, error) {
	row, err := s.q(ctx).GetOrderParties(ctx, orderNo)
	if err != nil {
		return model.OrderParties{}, notFound(err)
	}
	return model.OrderParties{OrderNo: row.OrderNo, BuyerID: row.BuyerID, StoreID: row.StoreID, Status: model.Status(row.Status)}, nil
}

func (s *Service) OrderForReview(ctx context.Context, orderNo string) (model.ReviewOrder, error) {
	q := s.q(ctx)
	row, err := q.GetOrderForReview(ctx, orderNo)
	if err != nil {
		return model.ReviewOrder{}, notFound(err)
	}
	items, err := q.ListReviewItems(ctx, row.ID)
	if err != nil {
		return model.ReviewOrder{}, err
	}
	out := model.ReviewOrder{
		OrderNo: row.OrderNo, BuyerID: row.BuyerID, StoreID: row.StoreID, Status: model.Status(row.Status), Currency: row.Currency,
		Items: make([]model.ReviewOrderItem, 0, len(items)),
	}
	if row.CompletedAt != nil {
		out.CompletedAt = row.CompletedAt.UTC()
	}
	for _, it := range items {
		out.Items = append(out.Items, model.ReviewOrderItem{OrderItemID: it.ID, ProductID: it.ProductID, SkuName: it.SkuName, Price: it.UnitPrice})
	}
	return out, nil
}

func (s *Service) BuyerMerchantSummary(ctx context.Context, buyerID int64) ([]model.MerchantSummary, error) {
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

func (s *Service) BuyerOrdersForSeller(ctx context.Context, buyerID, storeID int64, page, size int) (model.SpendingPage, error) {
	limit, offset, err := pageBounds(page, size)
	if err != nil {
		return model.SpendingPage{}, err
	}
	q := s.q(ctx)
	total, err := q.CountBuyerStoreSpendingOrders(ctx, store.CountBuyerStoreSpendingOrdersParams{BuyerID: buyerID, StoreID: storeID})
	if err != nil {
		return model.SpendingPage{}, err
	}
	rows, err := q.ListBuyerStoreSpendingOrders(ctx, store.ListBuyerStoreSpendingOrdersParams{BuyerID: buyerID, StoreID: storeID, PageLimit: limit, PageOffset: offset})
	if err != nil {
		return model.SpendingPage{}, err
	}
	out := model.SpendingPage{Total: total, Records: make([]model.SpendingRecord, 0, len(rows))}
	for _, r := range rows {
		out.Records = append(out.Records, model.SpendingRecord{
			OrderNo: r.OrderNo, PlacedAt: r.PlacedAt.UTC(), Amount: r.PayableAmount, Refunded: r.Refunded, CouponApplied: r.DiscountAmount > 0,
		})
	}
	return out, nil
}

func (s *Service) HasOrderBetween(ctx context.Context, buyerID, storeID int64) (bool, error) {
	return s.q(ctx).HasOrderInProgressBetween(ctx, store.HasOrderInProgressBetweenParams{BuyerID: buyerID, StoreID: storeID})
}

func (s *Service) HasOpenOrders(ctx context.Context, buyerID int64) (bool, error) {
	return s.q(ctx).HasOpenBuyerOrders(ctx, buyerID)
}

func (s *Service) HasOpenStoreOrders(ctx context.Context, storeID int64) (bool, error) {
	return s.q(ctx).HasOpenStoreOrders(ctx, storeID)
}

func (s *Service) SellerOrderStatusCounts(ctx context.Context, storeID int64) (model.SellerOrderStatusCounts, error) {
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

func (s *Service) StorePeriodOrderStats(ctx context.Context, storeID int64, windows []model.StatsWindow) ([]model.PeriodOrderStats, error) {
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

func (s *Service) BuyerOrders(ctx context.Context, buyerID int64, statuses []model.Status, page, size int) ([]model.BuyerOrderSummary, error) {
	limit, offset, err := pageBounds(page, size)
	if err != nil {
		return nil, err
	}
	filter := make([]string, 0, len(statuses))
	for _, status := range statuses {
		filter = append(filter, string(status))
	}
	rows, err := s.q(ctx).ListBuyerOrderSummaries(ctx, store.ListBuyerOrderSummariesParams{BuyerID: buyerID, Statuses: filter, PageLimit: limit, PageOffset: offset})
	if err != nil {
		return nil, err
	}
	out := make([]model.BuyerOrderSummary, 0, len(rows))
	for _, r := range rows {
		out = append(out, model.BuyerOrderSummary{
			OrderNo: r.OrderNo, Status: model.Status(r.Status), StoreID: r.StoreID, Currency: r.Currency,
			PayableAmount: r.PayableAmount, PlacedAt: r.PlacedAt.UTC(), ItemCount: r.ItemCount,
		})
	}
	return out, nil
}

func (s *Service) BuyerOrder(ctx context.Context, buyerID int64, orderNo string) (model.BuyerOrderDetail, error) {
	r, err := s.q(ctx).GetBuyerOrderSummary(ctx, store.GetBuyerOrderSummaryParams{BuyerID: buyerID, OrderNo: orderNo})
	if err != nil {
		return model.BuyerOrderDetail{}, notFound(err)
	}
	out := model.BuyerOrderDetail{
		OrderNo: r.OrderNo, Status: model.Status(r.Status), StoreID: r.StoreID, Currency: r.Currency,
		PayableAmount: r.PayableAmount, ShippingFee: r.ShippingFee, ReceiverName: r.ReceiverName, PlacedAt: r.PlacedAt.UTC(),
	}
	if r.ShippingOptionName != nil {
		out.ShippingOptionName = *r.ShippingOptionName
	}
	return out, nil
}
