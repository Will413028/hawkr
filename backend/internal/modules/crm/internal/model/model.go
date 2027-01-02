package model

import (
	"errors"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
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
	ID   ids.CustomerTagID
	Name string
}

type Customer struct {
	StoreID      ids.StoreID
	BuyerID      ids.BuyerID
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
	BuyerID ids.BuyerID
}

type CustomerListInput struct {
	StoreID ids.StoreID
	Type    *CustomerType
	TagID   *ids.CustomerTagID
	Sort    SortBy
	Desc    bool
	After   *CustomerCursor

	Size int32
}

type CustomerPage struct {
	Customers []Customer
	Next      *CustomerCursor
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
