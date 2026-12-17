package qualify

import (
	"context"
	"fmt"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type StoreFact struct {
	StoreID         int64
	Currency        string
	Exists          bool
	Closed          bool
	FirstExposed    bool
	Suspended       bool
	PendingDeletion bool
}

type StoreFacts interface {
	StoreFacts(ctx context.Context, storeID int64) (StoreFact, error)
}

type Deps struct {
	DB         *db.DB
	StoreFacts StoreFacts
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

type storeCache struct {
	inner StoreFacts
	facts map[int64]StoreFact
}

func (c *storeCache) StoreFacts(ctx context.Context, storeID int64) (StoreFact, error) {
	if v, ok := c.facts[storeID]; ok {
		return v, nil
	}
	v, err := c.inner.StoreFacts(ctx, storeID)
	if err != nil {
		return StoreFact{}, err
	}
	c.facts[storeID] = v
	return v, nil
}

func (s *Service) StoreFacts(ctx context.Context, storeID int64) (StoreFact, error) {
	return s.d.StoreFacts.StoreFacts(ctx, storeID)
}

func (s *Service) PerRequest() *Service {
	d := s.d
	d.StoreFacts = &storeCache{inner: s.d.StoreFacts, facts: map[int64]StoreFact{}}
	return &Service{d: d}
}

func RequireStoreExists(ctx context.Context, stores StoreFacts, storeID int64) (StoreFact, error) {
	fact, err := stores.StoreFacts(ctx, storeID)
	if err != nil {
		return StoreFact{}, err
	}
	if !fact.Exists {
		return StoreFact{}, model.NotFound(ctx, model.ReasonStoreNotFound)
	}
	return fact, nil
}

func RequireCampaignStore(ctx context.Context, stores StoreFacts, storeID int64, rejectClosed bool) (StoreFact, error) {
	fact, err := RequireStoreExists(ctx, stores, storeID)
	if err != nil {
		return StoreFact{}, err
	}
	if rejectClosed && fact.Closed {
		return StoreFact{}, model.Invalid(ctx, "StoreID", model.InvalidStoreClosed)
	}
	if !fact.FirstExposed {
		return StoreFact{}, model.Precondition(ctx, model.ReasonStoreNotPublic)
	}
	return fact, nil
}

func (s *Service) Check(ctx context.Context, c model.Campaign, buyerID int64, now time.Time) error {
	if c.Status != model.StatusActive {
		return model.Precondition(ctx, model.ReasonCampaignNotActive)
	}
	if now.Before(c.StartAt) || c.Expired(now) {
		return model.Precondition(ctx, model.ReasonOutsideWindow)
	}
	if c.IssuerStoreID != nil {
		fact, err := RequireStoreExists(ctx, s, *c.IssuerStoreID)
		if err != nil {
			return fmt.Errorf("coupon：讀店家 %d 的停權狀態：%w", *c.IssuerStoreID, err)
		}
		if fact.Suspended || fact.PendingDeletion {
			return model.Precondition(ctx, model.ReasonStoreSuspended)
		}
	}
	ok, err := s.targets(ctx, c, buyerID)
	if err != nil {
		return err
	}
	if !ok {
		return model.Precondition(ctx, model.ReasonNotEligible)
	}
	return nil
}

func (s *Service) targets(ctx context.Context, c model.Campaign, buyerID int64) (bool, error) {
	switch c.TargetType {
	case model.TargetAll:
		return true, nil
	case model.TargetMember:
		if c.StoreID == nil {
			return false, nil
		}
		ok, err := store.New(s.d.DB.Conn(ctx)).HasMembership(ctx, store.HasMembershipParams{StoreID: *c.StoreID, BuyerID: buyerID})
		if err != nil {
			return false, fmt.Errorf("coupon：讀買家 %d 在店家 %d 的消費紀錄：%w", buyerID, *c.StoreID, err)
		}
		return ok, nil
	case model.TargetDesignated, model.TargetCompensation:
		return store.New(s.d.DB.Conn(ctx)).HasTargetAccount(ctx, store.HasTargetAccountParams{CampaignID: c.ID, BuyerID: buyerID})
	default:
		return false, nil
	}
}

func Fit(ctx context.Context, c model.Campaign, storeID int64, orderCurrency string, orderAmount int64) (int64, error) {
	if storeID <= 0 {
		return 0, model.Invalid(ctx, "StoreID", model.InvalidStoreInvalid)
	}
	if orderAmount <= 0 || orderAmount > model.MaxOrderAmount {
		return 0, model.Invalid(ctx, "OrderAmount", model.InvalidOrderAmountInvalid)
	}
	if orderCurrency == "" {
		return 0, model.Invalid(ctx, "OrderCurrency", model.InvalidOrderCurrencyRequired)
	}
	if c.StoreID != nil && *c.StoreID != storeID {
		return 0, model.Precondition(ctx, model.ReasonNotApplicableToStore)
	}
	if orderCurrency != c.Currency {
		return 0, model.Precondition(ctx, model.ReasonNotApplicableToStore)
	}
	if orderAmount < c.ThresholdAmount {
		return 0, model.Precondition(ctx, model.ReasonBelowThreshold)
	}
	return model.Discount(c, orderAmount), nil
}

func RequireDiscount(ctx context.Context, discount int64) error {
	if discount <= 0 {
		return model.Precondition(ctx, model.ReasonNoDiscount)
	}
	return nil
}
