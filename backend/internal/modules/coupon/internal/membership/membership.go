package membership

import (
	"context"
	"slices"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type Buyers interface {
	Existing(ctx context.Context, ids []int64) ([]int64, error)
}

type Deps struct {
	DB     *db.DB
	Buyers Buyers
	Now    func() time.Time
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) Record(ctx context.Context, storeID, buyerID int64) (recorded bool, err error) {
	if storeID <= 0 {
		return false, model.Invalid(ctx, "StoreID", model.InvalidStoreInvalid)
	}
	if buyerID <= 0 {
		return false, model.Invalid(ctx, "BuyerID", model.InvalidBuyerIDInvalid)
	}
	existing, err := s.d.Buyers.Existing(ctx, []int64{buyerID})
	if err != nil {
		return false, err
	}
	if !slices.Contains(existing, buyerID) {
		return false, nil
	}
	n, err := store.New(s.d.DB.Conn(ctx)).UpsertMembership(ctx, store.UpsertMembershipParams{StoreID: storeID, BuyerID: buyerID, Now: s.d.Now()})
	return n > 0, err
}
