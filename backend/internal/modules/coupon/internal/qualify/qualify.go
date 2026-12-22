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

type Spending interface {
	HasStoreSpending(ctx context.Context, buyerID, storeID int64) (bool, error)
}

type Deps struct {
	DB         *db.DB
	StoreFacts StoreFacts
	Spending   Spending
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

type spendingKey struct{ buyerID, storeID int64 }

type spendingCache struct {
	inner Spending
	known map[spendingKey]bool
}

func (c *spendingCache) HasStoreSpending(ctx context.Context, buyerID, storeID int64) (bool, error) {
	key := spendingKey{buyerID: buyerID, storeID: storeID}
	if v, ok := c.known[key]; ok {
		return v, nil
	}
	v, err := c.inner.HasStoreSpending(ctx, buyerID, storeID)
	if err != nil {
		return false, err
	}
	c.known[key] = v
	return v, nil
}

func (s *Service) StoreFacts(ctx context.Context, storeID int64) (StoreFact, error) {
	return s.d.StoreFacts.StoreFacts(ctx, storeID)
}

func (s *Service) PerRequest() *Service {
	d := s.d
	d.StoreFacts = &storeCache{inner: s.d.StoreFacts, facts: map[int64]StoreFact{}}
	d.Spending = &spendingCache{inner: s.d.Spending, known: map[spendingKey]bool{}}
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
		ok, err := s.d.Spending.HasStoreSpending(ctx, buyerID, *c.StoreID)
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

type OrderShare struct {
	OrderNo string
	StoreID int64
	Amount  int64
}

type OrderDiscount struct {
	OrderNo  string
	StoreID  int64
	Discount int64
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

func Allocate(ctx context.Context, c model.Campaign, orderCurrency string, orders []OrderShare) (int64, []OrderDiscount, error) {
	if len(orders) == 0 {
		return 0, nil, model.Invalid(ctx, "Orders", model.InvalidOrderAmountInvalid)
	}
	if orderCurrency == "" {
		return 0, nil, model.Invalid(ctx, "OrderCurrency", model.InvalidOrderCurrencyRequired)
	}
	seenStores := make(map[int64]struct{}, len(orders))
	sorted := slices.Clone(orders)
	for _, o := range sorted {
		if o.StoreID <= 0 {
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
		if d := cmp.Compare(a.StoreID, b.StoreID); d != 0 {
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
		storeID int64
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
		if d := cmp.Compare(a.storeID, b.storeID); d != 0 {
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
