package model

import (
	"slices"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Kind string

const (
	CaseInquiryOverdue    Kind = "CASE_INQUIRY_OVERDUE"
	AuthorityOrder        Kind = "AUTHORITY_ORDER"
	AuthorityTargetNotice Kind = "AUTHORITY_TARGET_NOTICE"
	MeasureAppeal         Kind = "MEASURE_APPEAL"
	MeasureLiftRequest    Kind = "MEASURE_LIFT_REQUEST"
	MeasureReview         Kind = "MEASURE_REVIEW"
	KYCApplication        Kind = "KYC_APPLICATION"

	PaymentAccountCreateFailed Kind = "PAYMENT_ACCOUNT_CREATE_FAILED"

	PaymentAccountPurgeStuck Kind = "PAYMENT_ACCOUNT_PURGE_STUCK"

	SharedBankAccount Kind = "SHARED_BANK_ACCOUNT"

	ModerationCase Kind = "MODERATION_CASE"
	ContentMatch   Kind = "CONTENT_MATCH"

	PaymentRefundNeedsAction Kind = "PAYMENT_REFUND_NEEDS_ACTION"
	PaymentRefundDuplicate   Kind = "PAYMENT_REFUND_DUPLICATE"

	PaymentDisputeNeedsAssignment Kind = "PAYMENT_DISPUTE_NEEDS_ASSIGNMENT"
	PaymentDisputeDebitUnreadable Kind = "PAYMENT_DISPUTE_DEBIT_UNREADABLE"
	PaymentEarningsMismatch       Kind = "PAYMENT_EARNINGS_MISMATCH"
)

var Kinds = []Kind{
	CaseInquiryOverdue, AuthorityOrder, AuthorityTargetNotice,
	MeasureAppeal, MeasureLiftRequest, MeasureReview, KYCApplication, PaymentAccountCreateFailed, PaymentAccountPurgeStuck, SharedBankAccount, ModerationCase, ContentMatch,
	PaymentRefundNeedsAction, PaymentRefundDuplicate, PaymentDisputeNeedsAssignment, PaymentDisputeDebitUnreadable, PaymentEarningsMismatch,
}

func (k Kind) Valid() bool { return slices.Contains(Kinds, k) }

type Item struct {
	Kind             Kind
	ItemID           string
	CaseID           *ids.CaseID
	InquiryID        *ids.CaseInquiryID
	AuthorityOrderID *ids.AuthorityOrderID
	TargetPosition   *int16
	AccountID        *ids.AccountID
	MeasureID        *ids.MeasureID
	RequestID        *ids.MeasureRequestID
	KYCApplicationID *uuid.UUID
	MatchReviewID    *ids.MatchReviewID
	OrderNo          *string
	StoreID          *ids.StoreID
	StoreName        string
	Start            time.Time
	Due              time.Time
}

type Cursor struct {
	Due   time.Time
	Start time.Time
	Kind  Kind
	ID    string
}

func CursorOf(item Item) Cursor {
	return Cursor{Due: item.Due, Start: item.Start, Kind: item.Kind, ID: item.ItemID}
}

func (c Cursor) Valid() bool {
	return !c.Due.IsZero() && c.Due.Equal(c.Due.Truncate(time.Microsecond)) &&
		!c.Start.IsZero() && c.Start.Equal(c.Start.Truncate(time.Microsecond)) &&
		c.Kind.Valid() && c.ID != ""
}
