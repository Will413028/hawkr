package model

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type DiscountType string

const (
	DiscountCash    DiscountType = "CASH"
	DiscountPercent DiscountType = "PERCENT"
)

type TargetType string

const (
	TargetAll TargetType = "ALL"

	TargetMember TargetType = "MEMBER"

	TargetDesignated TargetType = "DESIGNATED"

	TargetCompensation TargetType = "COMPENSATION"
)

type CampaignStatus string

const (
	StatusDraft  CampaignStatus = "DRAFT"
	StatusActive CampaignStatus = "ACTIVE"
	StatusEnded  CampaignStatus = "ENDED"
)

type VoucherStatus string

const (
	VoucherAvailable VoucherStatus = "AVAILABLE"
	VoucherLocked    VoucherStatus = "LOCKED"
	VoucherRedeemed  VoucherStatus = "REDEEMED"
	VoucherVoided    VoucherStatus = "VOIDED"
)

type Origin string

const (
	OriginClaim        Origin = "CLAIM"
	OriginGrant        Origin = "GRANT"
	OriginCompensation Origin = "COMPENSATION"
)

type SourceType string

const (
	SourceAftersalesCase SourceType = "AFTERSALES_CASE"
)

func (s SourceType) Valid() bool {
	return s == SourceAftersalesCase
}

const (
	MaxTitleRunes = 100

	MaxReasonRunes = 255

	MaxOrderNoLen = 128

	MaxSourceIDLen = 128

	MaxIssueBatch = 500

	MaxIssueRequestBuyers = 2 * MaxIssueBatch

	MaxTargetBuyers = 500

	DefaultSellerQuota = 5

	MaxOrderAmount = math.MaxInt64 / 100
)

type Campaign struct {
	ID                uuid.UUID
	Title             string
	DiscountType      DiscountType
	DiscountAmount    int64
	DiscountPercent   int32
	MaxDiscountAmount int64
	ThresholdAmount   int64
	Currency          string
	TargetType        TargetType

	StoreID *int64

	IssuerAdminID *int64
	IssuerStoreID *int64
	StartAt       time.Time
	EndAt         time.Time

	TotalLimit  *int32
	IssuedCount int32
	Status      CampaignStatus
	EndedAt     *time.Time
	CreatedAt   time.Time
}

type Voucher struct {
	ID         uuid.UUID
	CampaignID uuid.UUID
	BuyerID    int64
	Origin     Origin
	Status     VoucherStatus

	LockKey    string
	OrderNos   []string
	LockedAt   *time.Time
	RedeemedAt *time.Time
	VoidedAt   *time.Time
	CreatedAt  time.Time
}

func (c Campaign) Expired(now time.Time) bool { return now.After(c.EndAt) }

type Reason string

const (
	ReasonCampaignNotFound          Reason = "COUPON_CAMPAIGN_NOT_FOUND"
	ReasonStoreNotFound             Reason = "COUPON_STORE_NOT_FOUND"
	ReasonVoucherNotFound           Reason = "COUPON_VOUCHER_NOT_FOUND"
	ReasonCampaignNotActive         Reason = "COUPON_CAMPAIGN_NOT_ACTIVE"
	ReasonOutsideWindow             Reason = "COUPON_OUTSIDE_WINDOW"
	ReasonNotEligible               Reason = "COUPON_NOT_ELIGIBLE"
	ReasonStoreSuspended            Reason = "COUPON_STORE_SUSPENDED"
	ReasonIssueLimitReached         Reason = "COUPON_ISSUE_LIMIT_REACHED"
	ReasonVoucherUnavailable        Reason = "COUPON_VOUCHER_UNAVAILABLE"
	ReasonVoucherLockedByOtherOrder Reason = "COUPON_VOUCHER_LOCKED_BY_OTHER_ORDER"
	ReasonOrderHoldsAnotherVoucher  Reason = "COUPON_ORDER_HOLDS_ANOTHER_VOUCHER"
	ReasonNotApplicableToStore      Reason = "COUPON_NOT_APPLICABLE_TO_STORE"
	ReasonBelowThreshold            Reason = "COUPON_BELOW_THRESHOLD"
	ReasonQuotaExceeded             Reason = "COUPON_QUOTA_EXCEEDED"
	ReasonStoreNotPublic            Reason = "COUPON_STORE_NOT_PUBLIC"
	ReasonNotDesignated             Reason = "COUPON_NOT_DESIGNATED"
	ReasonInvalidStatus             Reason = "COUPON_INVALID_STATUS"
	ReasonNoVoucherForOrder         Reason = "COUPON_NO_VOUCHER_FOR_ORDER"
	ReasonNoDiscount                Reason = "COUPON_NO_DISCOUNT"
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

var reasonText = map[Reason]func(uitext.Locale) uitext.Message{
	ReasonCampaignNotFound:          text.ReasonCampaignNotFound,
	ReasonVoucherNotFound:           text.ReasonVoucherNotFound,
	ReasonVoucherUnavailable:        text.ReasonVoucherUnavailable,
	ReasonVoucherLockedByOtherOrder: text.ReasonVoucherLockedByOtherOrder,
	ReasonOrderHoldsAnotherVoucher:  text.ReasonOrderHoldsAnotherVoucher,
	ReasonNotApplicableToStore:      text.ReasonNotApplicableToStore,
	ReasonBelowThreshold:            text.ReasonBelowThreshold,
	ReasonNotDesignated:             text.ReasonNotDesignated,
	ReasonInvalidStatus:             text.ReasonInvalidStatus,
	ReasonNoVoucherForOrder:         text.ReasonNoVoucherForOrder,
	ReasonNoDiscount:                text.ReasonNoDiscount,
}

func devMessage(r Reason) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimPrefix(string(r), "COUPON_"), "_", " "))
}

func newError(ctx context.Context, build func(string, ...any) *apperr.Error, r Reason) error {
	if f, ok := reasonText[r]; ok {
		return WithReason(build("%s", f(uitext.LocaleFrom(ctx))), r)
	}
	return WithReason(build("%s", "coupon: "+devMessage(r)), r)
}

func NotFound(ctx context.Context, r Reason) error {
	return newError(ctx, apperr.NotFound, r)
}

func Precondition(ctx context.Context, r Reason) error {
	return newError(ctx, apperr.FailedPrecondition, r)
}

type InvalidKey string

const (
	InvalidTitleLength                      InvalidKey = "invalid.title_length"
	InvalidReasonLength                     InvalidKey = "invalid.reason_length"
	InvalidCashDiscountPositive             InvalidKey = "invalid.cash_discount_positive"
	InvalidCashDiscountNoPercent            InvalidKey = "invalid.cash_discount_no_percent"
	InvalidDiscountAboveThreshold           InvalidKey = "invalid.discount_above_threshold"
	InvalidPercentOutOfRange                InvalidKey = "invalid.percent_out_of_range"
	InvalidPercentNeedsCap                  InvalidKey = "invalid.percent_needs_cap"
	InvalidPercentNoAmount                  InvalidKey = "invalid.percent_no_amount"
	InvalidUnknownDiscountType              InvalidKey = "invalid.unknown_discount_type"
	InvalidThresholdNegative                InvalidKey = "invalid.threshold_negative"
	InvalidPeriodOrder                      InvalidKey = "invalid.period_order"
	InvalidEndInPast                        InvalidKey = "invalid.end_in_past"
	InvalidIDPositive                       InvalidKey = "invalid.id_positive"
	InvalidIssuerInvalid                    InvalidKey = "invalid.issuer_invalid"
	InvalidTotalLimitNegative               InvalidKey = "invalid.total_limit_negative"
	InvalidStoreOrTargetInvalid             InvalidKey = "invalid.store_or_target_invalid"
	InvalidAdminMemberTarget                InvalidKey = "invalid.admin_member_target"
	InvalidCompensationNotCreatable         InvalidKey = "invalid.compensation_not_creatable"
	InvalidTargetTypeInvalid                InvalidKey = "invalid.target_type_invalid"
	InvalidTargetListOnlyDesignated         InvalidKey = "invalid.target_list_only_designated"
	InvalidDesignatedNeedsBuyers            InvalidKey = "invalid.designated_needs_buyers"
	InvalidOwnStoreOnly                     InvalidKey = "invalid.own_store_only"
	InvalidQuotaInvalid                     InvalidKey = "invalid.quota_invalid"
	InvalidOrderNoInvalid                   InvalidKey = "invalid.order_no_invalid"
	InvalidBuyerIDInvalid                   InvalidKey = "invalid.buyer_id_invalid"
	InvalidAdminIDInvalid                   InvalidKey = "invalid.admin_id_invalid"
	InvalidBuyerCountInvalid                InvalidKey = "invalid.buyer_count_invalid"
	InvalidSourceInvalid                    InvalidKey = "invalid.source_invalid"
	InvalidBuyerStoreIssuerInvalid          InvalidKey = "invalid.buyer_store_issuer_invalid"
	InvalidAmountInvalid                    InvalidKey = "invalid.amount_invalid"
	InvalidCompensationRuleInvalid          InvalidKey = "invalid.compensation_rule_invalid"
	InvalidSellerCompensationNeedsThreshold InvalidKey = "invalid.seller_compensation_needs_threshold"
	InvalidSourceOtherBuyer                 InvalidKey = "invalid.source_other_buyer"
	InvalidStoreInvalid                     InvalidKey = "invalid.store_invalid"
	InvalidOrderAmountInvalid               InvalidKey = "invalid.order_amount_invalid"
	InvalidBuyerNotFound                    InvalidKey = "invalid.buyer_not_found"
	InvalidStoreNotFound                    InvalidKey = "invalid.store_not_found"
	InvalidStoreClosed                      InvalidKey = "invalid.store_closed"
	InvalidCurrencyUnsupported              InvalidKey = "invalid.currency_unsupported"
	InvalidCurrencyStoreMismatch            InvalidKey = "invalid.currency_store_mismatch"
	InvalidOrderCurrencyRequired            InvalidKey = "invalid.order_currency_required"
)

var invalidText = map[InvalidKey]func(uitext.Locale) uitext.Message{
	InvalidTitleLength:                      text.InvalidTitleLength,
	InvalidReasonLength:                     text.InvalidReasonLength,
	InvalidCashDiscountPositive:             text.InvalidCashDiscountPositive,
	InvalidCashDiscountNoPercent:            text.InvalidCashDiscountNoPercent,
	InvalidDiscountAboveThreshold:           text.InvalidDiscountAboveThreshold,
	InvalidPercentOutOfRange:                text.InvalidPercentOutOfRange,
	InvalidPercentNeedsCap:                  text.InvalidPercentNeedsCap,
	InvalidPercentNoAmount:                  text.InvalidPercentNoAmount,
	InvalidUnknownDiscountType:              text.InvalidUnknownDiscountType,
	InvalidThresholdNegative:                text.InvalidThresholdNegative,
	InvalidPeriodOrder:                      text.InvalidPeriodOrder,
	InvalidEndInPast:                        text.InvalidEndInPast,
	InvalidIDPositive:                       text.InvalidIdPositive,
	InvalidIssuerInvalid:                    text.InvalidIssuerInvalid,
	InvalidTotalLimitNegative:               text.InvalidTotalLimitNegative,
	InvalidStoreOrTargetInvalid:             text.InvalidStoreOrTargetInvalid,
	InvalidAdminMemberTarget:                text.InvalidAdminMemberTarget,
	InvalidCompensationNotCreatable:         text.InvalidCompensationNotCreatable,
	InvalidTargetTypeInvalid:                text.InvalidTargetTypeInvalid,
	InvalidTargetListOnlyDesignated:         text.InvalidTargetListOnlyDesignated,
	InvalidDesignatedNeedsBuyers:            text.InvalidDesignatedNeedsBuyers,
	InvalidOwnStoreOnly:                     text.InvalidOwnStoreOnly,
	InvalidQuotaInvalid:                     text.InvalidQuotaInvalid,
	InvalidOrderNoInvalid:                   text.InvalidOrderNoInvalid,
	InvalidBuyerIDInvalid:                   text.InvalidBuyerIdInvalid,
	InvalidAdminIDInvalid:                   text.InvalidAdminIdInvalid,
	InvalidBuyerCountInvalid:                text.InvalidBuyerCountInvalid,
	InvalidSourceInvalid:                    text.InvalidSourceInvalid,
	InvalidBuyerStoreIssuerInvalid:          text.InvalidBuyerStoreIssuerInvalid,
	InvalidAmountInvalid:                    text.InvalidAmountInvalid,
	InvalidCompensationRuleInvalid:          text.InvalidCompensationRuleInvalid,
	InvalidSellerCompensationNeedsThreshold: text.InvalidSellerCompensationNeedsThreshold,
	InvalidSourceOtherBuyer:                 text.InvalidSourceOtherBuyer,
	InvalidStoreInvalid:                     text.InvalidStoreInvalid,
	InvalidOrderAmountInvalid:               text.InvalidOrderAmountInvalid,
	InvalidBuyerNotFound:                    text.InvalidBuyerNotFound,
	InvalidStoreNotFound:                    text.InvalidStoreNotFound,
	InvalidStoreClosed:                      text.InvalidStoreClosed,
	InvalidCurrencyUnsupported:              text.InvalidCurrencyUnsupported,
	InvalidCurrencyStoreMismatch:            text.InvalidCurrencyStoreMismatch,
	InvalidOrderCurrencyRequired:            text.InvalidOrderCurrencyRequired,
}

func Invalid(ctx context.Context, field string, key InvalidKey) error {
	f, ok := invalidText[key]
	if !ok {
		panic("coupon：沒有欄位錯誤句子：" + string(key))
	}
	return apperr.InvalidInputOn([]string{field}, "%s", f(uitext.LocaleFrom(ctx)))
}

type Issuer struct {
	AdminID int64
	StoreID int64
}

func (i Issuer) Valid() bool {
	return (i.AdminID > 0) != (i.StoreID > 0) && i.AdminID >= 0 && i.StoreID >= 0
}

type CampaignSpec struct {
	Title             string
	DiscountType      DiscountType
	DiscountAmount    int64
	DiscountPercent   int32
	MaxDiscountAmount int64
	ThresholdAmount   int64
	StartAt           time.Time
	EndAt             time.Time
}

func NormalizeTitle(ctx context.Context, title string) (string, error) {
	t := trimtext.Trim(title)
	if n := utf8.RuneCountInString(t); n < 1 || n > MaxTitleRunes {
		return "", Invalid(ctx, "Title", InvalidTitleLength)
	}
	return t, nil
}

func NormalizeReason(ctx context.Context, reason string) (string, error) {
	r := trimtext.Trim(reason)
	if utf8.RuneCountInString(r) > MaxReasonRunes {
		return "", Invalid(ctx, "Reason", InvalidReasonLength)
	}
	return r, nil
}

func (s CampaignSpec) Validate(ctx context.Context) (string, error) {
	title, err := NormalizeTitle(ctx, s.Title)
	if err != nil {
		return "", err
	}
	switch s.DiscountType {
	case DiscountCash:
		if s.DiscountAmount <= 0 {
			return "", Invalid(ctx, "DiscountAmount", InvalidCashDiscountPositive)
		}
		if s.DiscountPercent != 0 || s.MaxDiscountAmount != 0 {
			return "", Invalid(ctx, "DiscountPercent", InvalidCashDiscountNoPercent)
		}
		if s.ThresholdAmount != 0 && s.DiscountAmount > s.ThresholdAmount {
			return "", Invalid(ctx, "DiscountAmount", InvalidDiscountAboveThreshold)
		}
	case DiscountPercent:
		if s.DiscountPercent < 1 || s.DiscountPercent > 99 {
			return "", Invalid(ctx, "DiscountPercent", InvalidPercentOutOfRange)
		}
		if s.MaxDiscountAmount <= 0 {
			return "", Invalid(ctx, "MaxDiscountAmount", InvalidPercentNeedsCap)
		}
		if s.DiscountAmount != 0 {
			return "", Invalid(ctx, "DiscountAmount", InvalidPercentNoAmount)
		}
	default:
		return "", Invalid(ctx, "DiscountType", InvalidUnknownDiscountType)
	}
	if s.ThresholdAmount < 0 {
		return "", Invalid(ctx, "ThresholdAmount", InvalidThresholdNegative)
	}
	if s.StartAt.IsZero() || s.EndAt.IsZero() || s.StartAt.After(s.EndAt) {
		return "", Invalid(ctx, "EndAt", InvalidPeriodOrder)
	}
	return title, nil
}

func Discount(c Campaign, orderAmount int64) int64 {
	if c.DiscountType == DiscountCash {
		return min(c.DiscountAmount, orderAmount)
	}
	return min(orderAmount*int64(c.DiscountPercent)/100, c.MaxDiscountAmount)
}

func PositiveUnique(ctx context.Context, field string, ids []int64) ([]int64, error) {
	seen := make(map[int64]struct{}, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return nil, Invalid(ctx, field, InvalidIDPositive)
		}
		if _, dup := seen[id]; !dup {
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	return out, nil
}

const ExpiringHandler = "coupon.voucher-expiring"

type VoucherExpiring struct {
	EventID       uuid.UUID
	OccurredAt    time.Time
	BuyerID       int64
	VoucherID     uuid.UUID
	CampaignID    uuid.UUID
	CampaignTitle string

	ExpiresAt time.Time
}
