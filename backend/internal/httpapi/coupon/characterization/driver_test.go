package characterization

import (
	"errors"
	"time"
)

const (
	StoreSeller  = "1009"
	StoreSeller2 = "1004"

	AccountBuyer  = "019a0000-0000-7000-8000-000000002001"
	AccountBuyer2 = "019a0000-0000-7000-8000-000000002002"
	BuyerID2      = "52002"
)

var (
	ErrQuotaExceeded = errors.New("賣家模板配額已滿")
	ErrSoldOut       = errors.New("發行上限已達")
	ErrWrongStatus   = errors.New("狀態不允許此操作")
	ErrNotActive     = errors.New("活動不是進行中")
	ErrOutOfWindow   = errors.New("不在有效期間")
	ErrNotClaimable  = errors.New("此券不需要領取")
	ErrNotEligible   = errors.New("買家不符合活動的資格")
)

type CouponType string

const (
	TypeCash    CouponType = "CASH"
	TypePercent CouponType = "PERCENT"
)

type Target string

const (
	TargetAll        Target = "ALL"
	TargetMember     Target = "MEMBER"
	TargetDesignated Target = "DESIGNATED"
)

type Status string

const (
	StatusDraft    Status = "DRAFT"
	StatusActive   Status = "ACTIVE"
	StatusInactive Status = "INACTIVE"
	StatusExpired  Status = "EXPIRED"

	StatusEnded Status = "ENDED"
)

type Issuer string

const (
	IssuerAdmin  Issuer = "ADMIN"
	IssuerSeller Issuer = "SELLER"
)

type TemplateInput struct {
	Title           string
	Type            CouponType
	Target          Target
	Threshold       int64
	DiscountAmount  int64
	DiscountPercent int
	MaxDiscount     int64
	StartAt         time.Time
	EndAt           time.Time

	BuyerAccounts   []string
	TotalIssueLimit int

	ClaimRequired *bool
}

type Template struct {
	ID              string
	Title           string
	Type            CouponType
	Target          Target
	Status          Status
	Issuer          Issuer
	StoreID         string
	IssuerStoreID   string
	Threshold       int64
	DiscountAmount  int64
	DiscountPercent int
	MaxDiscount     int64
	TotalIssueLimit int
	IssuedCount     int
	ClaimRequired   bool
	Claimed         bool

	TargetBuyers []string
}

type TemplateList struct {
	Records []Template
	Total   int
}

type Page struct {
	Number int
	Size   int
}

type ListQuery struct {
	Status string
	Page   Page
}

type Instance struct {
	ID         string
	TemplateID string
	Status     string
}

type MyCoupons struct {
	Available []Template
	Used      []Instance
	Total     int
}

type AvailableQuery struct {
	StoreID     string
	OrderAmount int64
	Page        Page
}

type AvailableCoupon struct {
	Template          Template
	EstimatedDiscount int64
}

type AvailableList struct {
	Records []AvailableCoupon
	Total   int
}

type ClaimResult struct {
	ClaimedAt string
	VoucherID string
}

type SellerDetail struct {
	Template Template
	Used     int
	Reserved int
}

type IssueResult struct {
	Issued int
}
