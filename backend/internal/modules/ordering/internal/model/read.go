package model

import (
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

var ErrOrderNotFound = apperr.NotFound("找不到這張訂單")

type OrderParties struct {
	OrderNo string
	BuyerID int64
	StoreID int64
	Status  Status
}

type ReviewOrder struct {
	OrderNo     string
	BuyerID     int64
	StoreID     int64
	Status      Status
	Currency    string
	CompletedAt time.Time
	Items       []ReviewOrderItem
}

type ReviewOrderItem struct {
	OrderItemID uuid.UUID
	ProductID   *uuid.UUID
	SkuName     string
	Price       int64
}

type MerchantSummary struct {
	StoreID  int64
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
	Total   int64
}

type SellerOrderStatusCounts struct {
	PendingShipment int64
	InProgress      int64
	Closed          int64
	Aftersales      int64
}

type StoreOrderStats struct {
	StoreID               int64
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

type BuyerOrderSummary struct {
	OrderNo       string
	Status        Status
	StoreID       int64
	Currency      string
	PayableAmount int64
	PlacedAt      time.Time
	ItemCount     int64
}

type BuyerOrderDetail struct {
	OrderNo            string
	Status             Status
	StoreID            int64
	Currency           string
	PayableAmount      int64
	ShippingFee        int64
	ShippingOptionName string
	ReceiverName       string
	PlacedAt           time.Time
}
