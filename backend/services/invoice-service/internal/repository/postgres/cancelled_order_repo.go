package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/repository/postgres/gen"
)

type CancelledOrderRepository struct {
	baseRepo
}

func NewCancelledOrderRepository(pool *pgxpool.Pool) *CancelledOrderRepository {
	return &CancelledOrderRepository{baseRepo: baseRepo{pool: pool}}
}

var _ domain.CancelledOrderRepository = (*CancelledOrderRepository)(nil)

func (r *CancelledOrderRepository) Insert(ctx context.Context, in domain.CancelledOrder) (bool, error) {
	rows, err := r.q(ctx).InsertCancelledOrder(ctx, gen.InsertCancelledOrderParams{
		OrderNo:      in.OrderNo,
		BuyerID:      in.BuyerID,
		CancelReason: nilIfBlank(in.CancelReason),
		OccurredAt:   ts(in.OccurredAt),
		Now:          ts(in.Now),
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *CancelledOrderRepository) IsCancelledForBuyer(ctx context.Context, orderNo string, buyerID int64) (bool, error) {
	return r.q(ctx).IsOrderCancelledForBuyer(ctx, gen.IsOrderCancelledForBuyerParams{
		OrderNo: orderNo,
		BuyerID: buyerID,
	})
}
