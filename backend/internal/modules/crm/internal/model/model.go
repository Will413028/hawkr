package model

import (
	"errors"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

const RequiredCapability = seller.CapMarketing

const (
	MaxTagNameRunes = 50

	MaxTagsPerCall = 20

	MaxTagsPerStore    = 200
	MaxTagsPerCustomer = 20

	MaxStoreIDs = 100

	MaxBuyerIDs = 500

	DefaultPageSize = 20
	MaxPageSize     = 100

	MaxEventKeyLen = 120

	MaxOrderNoLen = 128
)

type CustomerType string

const (
	TypeNormal CustomerType = "NORMAL"
	TypeVIP    CustomerType = "VIP"
)

func (t CustomerType) Valid() bool { return t == TypeNormal || t == TypeVIP }

type SortBy int

const (
	SortFirstOrderAt SortBy = iota
	SortTotalSpent
	SortOrderCount
)

func (s SortBy) Valid() bool { return s >= SortFirstOrderAt && s <= SortOrderCount }

type Tag struct {
	ID   uuid.UUID
	Name string
}

type Customer struct {
	StoreID      int64
	BuyerID      int64
	Type         CustomerType
	TotalSpent   int64
	Currency     string
	OrderCount   int32
	FirstOrderAt time.Time
	Tags         []Tag
}

type CustomerCursor struct {
	Number  int64
	At      time.Time
	BuyerID int64
}

type CustomerListInput struct {
	StoreID int64
	Type    *CustomerType
	TagID   *uuid.UUID
	Sort    SortBy
	Desc    bool
	After   *CustomerCursor

	Size int32
}

type CustomerPage struct {
	Customers []Customer
	Next      *CustomerCursor
}

type OrderCompleted struct {
	EventID string
	OrderNo string
	StoreID int64
	BuyerID int64

	Amount int64
}

type RefundOutcome string

const (
	RefundPartial RefundOutcome = "PARTIAL_REFUND"
	RefundFull    RefundOutcome = "FULL_REFUND"
)

func (o RefundOutcome) Valid() bool { return o == RefundPartial || o == RefundFull }

type Refund struct {
	Key     string
	OrderNo string
	StoreID int64
	BuyerID int64
	Outcome RefundOutcome

	Amount int64
}

type Reason string

const (
	ReasonCustomerNotFound Reason = "CRM_CUSTOMER_NOT_FOUND"
	ReasonTagNotFound      Reason = "CRM_TAG_NOT_FOUND"
	ReasonTagNameTaken     Reason = "CRM_TAG_NAME_TAKEN"
	ReasonStoreTagLimit    Reason = "CRM_STORE_TAG_LIMIT"
	ReasonCustomerTagLimit Reason = "CRM_CUSTOMER_TAG_LIMIT"
)

type reasoned struct {
	err    *apperr.Error
	reason Reason
}

func (e *reasoned) Error() string { return e.err.Error() }
func (e *reasoned) Unwrap() error { return e.err }

func WithReason(err *apperr.Error, r Reason) error { return &reasoned{err: err, reason: r} }

func ReasonOf(err error) Reason {
	var r *reasoned
	if errors.As(err, &r) {
		return r.reason
	}
	return ""
}

var ErrInvalidEvent = errors.New("crm：投影事件不合法")

var ErrPartiesMismatch = errors.New("crm：同一單號的買家或店家與已記錄的不同")
