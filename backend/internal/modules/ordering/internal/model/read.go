package model

import (
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

var ErrOrderNotFound = apperr.DeveloperOnly(apperr.KindNotFound, "order not found")

var ErrAfterSaleNotFound = apperr.DeveloperOnly(apperr.KindNotFound, "after-sale not found")

type ReviewOrder struct {
	OrderNo       string
	BuyerID       ids.BuyerID
	StoreID       ids.StoreID
	Status        Status
	Currency      string
	CompletedAt   time.Time
	FullyRefunded bool
	Items         []ReviewOrderItem
}

type ReviewOrderItem struct {
	OrderItemID uuid.UUID
	ProductID   *ids.ProductID
	SkuName     string
	Price       int64
}

type MerchantSummary struct {
	StoreID  ids.StoreID
	Spent    int64
	Refunded int64
}

type SpendingRecord struct {
	OrderNo       string
	PlacedAt      time.Time
	Amount        int64
	Refunded      int64
	CouponApplied bool
}

type SpendingPage struct {
	Records []SpendingRecord
	Next    *OrderCursor
}

type SellerOrderStatusCounts struct {
	PendingShipment int64
	InProgress      int64
	Closed          int64
	Aftersales      int64
}

type StoreOrderStats struct {
	StoreID               ids.StoreID
	DistinctBuyers        int64
	QualifyingOrders      int64
	SellerCancelledOrders int64
}

type StatsWindow struct {
	Start time.Time
	End   time.Time
}

type PeriodOrderStats struct {
	QualifyingOrders int64
	DistinctBuyers   int64
	Revenue          int64
}

func Missing(sentinel, public *apperr.Error) error {
	return &missing{public: public, sentinel: sentinel}
}

type missing struct{ public, sentinel *apperr.Error }

func (m *missing) Error() string { return m.public.Error() }

func (m *missing) Unwrap() []error { return []error{m.public, m.sentinel} }
