package purge

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type Deps struct {
	DB  *db.DB
	Now func() time.Time
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

const logReason = "BUYER_DELETED"

func (s *Service) EraseBuyer(ctx context.Context, buyerID int64) error {
	if buyerID <= 0 {
		return model.Invalid(ctx, "BuyerID", model.InvalidBuyerIDInvalid)
	}
	q := store.New(s.d.DB.Conn(ctx))
	now := s.d.Now()
	voided, err := q.VoidAvailableVouchersByBuyer(ctx, store.VoidAvailableVouchersByBuyerParams{BuyerID: buyerID, Now: &now})
	if err != nil {
		return err
	}
	reason := logReason
	for _, v := range voided {
		b := buyerID
		if err := q.InsertLog(ctx, store.InsertLogParams{CampaignID: v.CampaignID, VoucherID: pgtype.UUID{Bytes: v.ID, Valid: true}, BuyerID: &b, Action: "VOID", Reason: &reason, Now: now}); err != nil {
			return err
		}
	}
	if _, err := q.DeleteTargetAccountsByBuyer(ctx, buyerID); err != nil {
		return err
	}
	_, err = q.DeleteMembershipsByBuyer(ctx, buyerID)
	return err
}
