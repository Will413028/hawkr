package buyeragent

import (
	"context"
	"errors"
	"time"
)

var ErrOrderNotFound = errors.New("buyeragent：找不到訂單")

type Orders interface {
	MyOrders(ctx context.Context, buyerID int64, q OrderQuery) (OrderList, error)

	OrderDetail(ctx context.Context, buyerID int64, orderNo string) (Order, error)
}

type OrderQuery struct {
	Statuses   []string
	PlacedFrom time.Time
	Keyword    string
	Limit      int32
}

type OrderList struct {
	Orders []Order
	More   bool
}

type Order struct {
	OrderNo        string
	Status         string
	SellerName     string
	Amount         int64
	ShippingFee    int64
	ShippingMethod string
	PlacedAt       time.Time
	HandlingDueAt  *time.Time
	CompletedAt    *time.Time
	CancelledAt    *time.Time
	Items          []OrderItem
	Shipments      []Shipment
	AfterSale      *AfterSale
}

type OrderItem struct {
	Title    string
	SKU      string
	Quantity string
	Unit     string
	Amount   int64
}

type Shipment struct {
	Carrier     string
	CarrierName string
	TrackingNo  string
	ShippedAt   time.Time
}

type AfterSale struct {
	Kind           string
	Status         string
	RequestedAt    time.Time
	RespondDueAt   time.Time
	IfUnanswered   string
	ItemSentBack   bool
	RejectReason   string
	ShipBackDueAt  *time.Time
	ConfirmDueAt   *time.Time
	RefundAmount   *int64
	ClosedAt       *time.Time
	RefundCanceled bool
}
