package qualify

import (
	"cmp"
	"context"
	"fmt"
	"math/bits"
	"slices"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type StoreFact struct {
	StoreID      ids.StoreID
	Currency     string
	Exists       bool
	Closed       bool
	FirstExposed bool
	Suspended    bool
	Closing      bool
}

type StoreFacts interface {
	StoreFacts(ctx context.Context, storeID ids.StoreID) (StoreFact, error)
}

type Deps struct {
	DB         *db.DB
	StoreFacts StoreFacts
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

type storeCache struct {
	inner StoreFacts
	facts map[ids.StoreID]StoreFact
}

func (c *storeCache) StoreFacts(ctx context.Context, storeID ids.StoreID) (StoreFact, error) {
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

func (s *Service) StoreFacts(ctx context.Context, storeID ids.StoreID) (StoreFact, error) {
	return s.d.StoreFacts.StoreFacts(ctx, storeID)
}

func (s *Service) PerRequest() *Service {
	d := s.d
	d.StoreFacts = &storeCache{inner: s.d.StoreFacts, facts: map[ids.StoreID]StoreFact{}}
	return &Service{d: d}
}

func RequireStoreExists(ctx context.Context, stores StoreFacts, storeID ids.StoreID) (StoreFact, error) {
	fact, err := stores.StoreFacts(ctx, storeID)
	if err != nil {
		return StoreFact{}, err
	}
	if !fact.Exists {
		return StoreFact{}, model.NotFound(ctx, model.ReasonStoreNotFound)
	}
	return fact, nil
}

func RequireCampaignStore(ctx context.Context, stores StoreFacts, storeID ids.StoreID, rejectClosed bool) (StoreFact, error) {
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

func (s *Service) Check(ctx context.Context, c model.Campaign, buyerID ids.BuyerID, members model.MemberStores, now time.Time) error {
	if c.Status != model.StatusActive {
		return model.Precondition(ctx, model.ReasonCampaignNotActive)
	}
	if now.Before(c.StartAt) || c.Expired(now) {
		return model.Precondition(ctx, model.ReasonOutsideWindow)
	}
	if c.IssuerStoreID != nil {
		fact, err := RequireStoreExists(ctx, s, *c.IssuerStoreID)
		if err != nil {
			return fmt.Errorf("coupon：讀店家 %s 的停權狀態：%w", *c.IssuerStoreID, err)
		}
		if fact.Suspended || fact.Closing {
			return model.Precondition(ctx, model.ReasonStoreSuspended)
		}
	}
	ok, err := s.targets(ctx, c, buyerID, members)
	if err != nil {
		return err
	}
	if !ok {
		return model.Precondition(ctx, model.ReasonNotEligible)
	}
	return nil
}

func (s *Service) Offer(ctx context.Context, c model.Campaign, buyerID ids.BuyerID, members model.MemberStores, now time.Time, orderCurrency string, orders []OrderShare) (int64, []OrderDiscount, error) {
	if err := s.Check(ctx, c, buyerID, members, now); err != nil {
		return 0, nil, err
	}
	discount, alloc, err := Allocate(ctx, c, orderCurrency, orders)
	if err != nil {
		return 0, nil, err
	}
	if err := RequireDiscount(ctx, discount); err != nil {
		return 0, nil, err
	}
	return discount, alloc, nil
}

func (s *Service) targets(ctx context.Context, c model.Campaign, buyerID ids.BuyerID, members model.MemberStores) (bool, error) {
	if buyerID.IsZero() && c.TargetType != model.TargetAll {
		return false, nil
	}
	switch c.TargetType {
	case model.TargetAll:
		return true, nil
	case model.TargetMember:
		if c.StoreID == nil {
			return false, nil
		}
		ok, err := members.Spent(buyerID, *c.StoreID)
		if err != nil {
			return false, fmt.Errorf("coupon：讀買家 %s 在店家 %s 的消費紀錄：%w", buyerID, *c.StoreID, err)
		}
		return ok, nil
	case model.TargetDesignated:
		return store.New(s.d.DB.Conn(ctx)).HasTargetAccount(ctx, store.HasTargetAccountParams{CampaignID: c.ID, BuyerID: buyerID})
	default:
		return false, nil
	}
}

type OrderShare struct {
	OrderNo string
	StoreID ids.StoreID
	Amount  int64
}

type OrderDiscount struct {
	OrderNo  string
	StoreID  ids.StoreID
	Discount int64
}

func Allocate(ctx context.Context, c model.Campaign, orderCurrency string, orders []OrderShare) (int64, []OrderDiscount, error) {
	if len(orders) == 0 {
		return 0, nil, model.Invalid(ctx, "Orders", model.InvalidOrderAmountInvalid)
	}
	if orderCurrency == "" {
		return 0, nil, model.Invalid(ctx, "OrderCurrency", model.InvalidOrderCurrencyRequired)
	}
	seenStores := make(map[ids.StoreID]struct{}, len(orders))
	sorted := slices.Clone(orders)
	for _, o := range sorted {
		if o.StoreID.IsZero() {
			return 0, nil, model.Invalid(ctx, "StoreID", model.InvalidStoreInvalid)
		}
		if _, dup := seenStores[o.StoreID]; dup {
			return 0, nil, model.Invalid(ctx, "StoreID", model.InvalidStoreInvalid)
		}
		seenStores[o.StoreID] = struct{}{}
		if o.Amount <= 0 || o.Amount > model.MaxOrderAmount {
			return 0, nil, model.Invalid(ctx, "OrderAmount", model.InvalidOrderAmountInvalid)
		}
	}
	slices.SortFunc(sorted, func(a, b OrderShare) int {
		if d := a.StoreID.Compare(b.StoreID); d != 0 {
			return d
		}
		return cmp.Compare(a.OrderNo, b.OrderNo)
	})
	if orderCurrency != c.Currency {
		return 0, nil, model.Precondition(ctx, model.ReasonNotApplicableToStore)
	}
	if c.StoreID != nil {
		for _, o := range sorted {
			if o.StoreID == *c.StoreID {
				if o.Amount < c.ThresholdAmount {
					return 0, nil, model.Precondition(ctx, model.ReasonBelowThreshold)
				}
				d := model.Discount(c, o.Amount)
				return d, []OrderDiscount{{OrderNo: o.OrderNo, StoreID: o.StoreID, Discount: d}}, nil
			}
		}
		return 0, nil, model.Precondition(ctx, model.ReasonNotApplicableToStore)
	}
	var totalAmount int64
	for _, o := range sorted {
		if o.Amount > model.MaxOrderAmount-totalAmount {
			return 0, nil, model.Invalid(ctx, "OrderAmount", model.InvalidOrderAmountInvalid)
		}
		totalAmount += o.Amount
	}
	if totalAmount < c.ThresholdAmount {
		return 0, nil, model.Precondition(ctx, model.ReasonBelowThreshold)
	}
	totalDiscount := model.Discount(c, totalAmount)
	out := allocateProportionally(sorted, totalAmount, totalDiscount)
	return totalDiscount, out, nil
}

func allocateProportionally(sorted []OrderShare, totalAmount, totalDiscount int64) []OrderDiscount {
	type remEntry struct {
		idx     int
		rem     uint64
		storeID ids.StoreID
		orderNo string
	}
	out := make([]OrderDiscount, len(sorted))
	rems := make([]remEntry, len(sorted))
	var assigned int64
	for i, o := range sorted {
		hi, lo := bits.Mul64(uint64(totalDiscount), uint64(o.Amount)) //nolint:gosec // totalDiscount >= 0 且 o.Amount > 0
		q, rem := bits.Div64(hi, lo, uint64(totalAmount))             //nolint:gosec // totalAmount > 0
		base := int64(q)                                              //nolint:gosec // q <= totalDiscount <= MaxOrderAmount
		out[i] = OrderDiscount{OrderNo: o.OrderNo, StoreID: o.StoreID, Discount: base}
		rems[i] = remEntry{idx: i, rem: rem, storeID: o.StoreID, orderNo: o.OrderNo}
		assigned += base
	}
	leftover := totalDiscount - assigned
	slices.SortFunc(rems, func(a, b remEntry) int {
		if d := cmp.Compare(b.rem, a.rem); d != 0 {
			return d
		}
		if d := a.storeID.Compare(b.storeID); d != 0 {
			return d
		}
		return cmp.Compare(a.orderNo, b.orderNo)
	})
	for i := int64(0); i < leftover; i++ {
		out[rems[i].idx].Discount++
	}
	return out
}

func RequireDiscount(ctx context.Context, discount int64) error {
	if discount <= 0 {
		return model.Precondition(ctx, model.ReasonNoDiscount)
	}
	return nil
}
