package model

import (
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
)

const (
	DefaultOrderPageSize = 20
	MaxOrderPageSize     = 50
	MaxOrderKeywordRunes = 100
	MaxOrderNoRunes      = 64
)

type OrderCursor struct {
	PlacedAt time.Time
	ID       ids.OrderID
}

type AfterSaleCursor struct {
	CreatedAt time.Time
	ID        ids.AfterSaleCaseID
}

type OrderFilter struct {
	Statuses   []Status
	PlacedFrom time.Time
	Keyword    string
}

type SellerOrderFilter struct {
	Statuses       []Status
	BuyerID        ids.BuyerID
	PlacedFrom     time.Time
	PlacedTo       time.Time
	Keyword        string
	MatchRecipient bool
}

type SearchOrderFilter struct {
	OrderNo  string
	BuyerID  ids.BuyerID
	StoreID  ids.StoreID
	Statuses []Status
}

type OrderPage struct {
	Orders []Order
	Next   *OrderCursor
}

type Recipient struct {
	Name    string
	Phone   string
	Address postaladdr.Address
}

type OrderLine struct {
	ID           ids.OrderItemID
	SkuID        *ids.SkuID
	ProductID    *ids.ProductID
	ProductTitle string
	SkuName      string
	Quantity     int32
	Unit         string
	UnitPrice    *int64
	LineTotal    int64
}

type Order struct {
	ID                 ids.OrderID
	OrderNo            string
	BuyerID            ids.BuyerID
	StoreID            ids.StoreID
	Source             SourceKind
	Status             Status
	Currency           string
	ItemsSubtotal      int64
	ShippingFee        int64
	DiscountAmount     int64
	PayableAmount      int64
	Recipient          Recipient
	BuyerNote          string
	ShippingOptionName string
	HandlingDays       int32
	PlacedAt           time.Time
	PaymentDueAt       time.Time
	PaidAt             *time.Time
	HandlingDueAt      *time.Time
	ShippedAt          *time.Time
	ReceiptConfirmedAt *time.Time
	CompletionDueAt    *time.Time
	CompletedAt        *time.Time
	CancelledAt        *time.Time
	FullyRefunded      bool
	Items              []OrderLine

	PersonalDataClearedAt *time.Time
	RecipientHiddenAt     *time.Time
}

type OrderShipment struct {
	Carrier     Carrier
	CarrierName string
	TrackingNo  string
	ShippedAt   time.Time
}

type OrderCancellation struct {
	Role      CancellationRole
	Reason    CancellationReason
	Remark    string
	CreatedAt time.Time
}

type ReturnRequest struct {
	ID                ids.ReturnRequestID
	Status            ReturnStatus
	Reason            ReturnReasonCode
	Description       string
	RequestedAt       time.Time
	RespondDueAt      time.Time
	RespondedAt       *time.Time
	RejectReason      string
	ShipBackDueAt     *time.Time
	ReturnCarrier     Carrier
	ReturnTrackingNo  string
	ShippedBackAt     *time.Time
	ConfirmDueAt      *time.Time
	ReceivedAt        *time.Time
	RefundAmount      *int64
	ShortRefundReason string
	ClosedAt          *time.Time
	RefundRevoked     bool

	ReturnAddress     *ShippingRecipient
	ShippingPayer     ReturnShippingPayer
	ReturnCarrierName string
	ConfirmExtendedAt *time.Time
	ReceivedBy        ReturnReceivedBy
	Evidence          []AfterSaleEvidence
	Label             *AfterSaleEvidence
}

type AfterSaleEvidence struct {
	ID      ids.AfterSaleEvidenceID
	AssetID ids.AssetID
	Role    EvidenceRole
}

type SellerRefund struct {
	ID        ids.SellerRefundID
	Amount    int64
	Reason    string
	CreatedAt time.Time
}

type NotReceivedReport struct {
	ID            ids.NotReceivedReportID
	Status        NotReceivedStatus
	ReasonCode    string
	Description   string
	ReportedAt    time.Time
	RespondDueAt  time.Time
	RespondedAt   *time.Time
	RejectReason  string
	ClosedAt      *time.Time
	RefundAmount  *int64
	RefundRevoked bool
}

type OrderDetail struct {
	Order
	Shipments    []OrderShipment
	Cancellation *OrderCancellation
}

type AfterSales struct {
	ReturnRequests     []ReturnRequest
	NotReceivedReports []NotReceivedReport
	SellerRefunds      []SellerRefund
}

type AdminOrderDetail struct {
	OrderDetail
	AfterSales
}

type AfterSaleView struct {
	AfterSale AfterSale
	Order     Order
}

type AfterSalePage struct {
	Items []AfterSaleView
	Next  *AfterSaleCursor
}
