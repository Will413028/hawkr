package model

import (
	"slices"
	"time"
	"uuid"
)

type Kind string

const (
	ReportTriage          Kind = "REPORT_TRIAGE"
	CaseDecision          Kind = "CASE_DECISION"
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
	ReportTriage, CaseDecision, CaseInquiryOverdue, AuthorityOrder, AuthorityTargetNotice,
	MeasureAppeal, MeasureLiftRequest, MeasureReview, KYCApplication, PaymentAccountCreateFailed, PaymentAccountPurgeStuck, SharedBankAccount, ModerationCase, ContentMatch,
	PaymentRefundNeedsAction, PaymentRefundDuplicate, PaymentDisputeNeedsAssignment, PaymentDisputeDebitUnreadable, PaymentEarningsMismatch,
}

func (k Kind) Valid() bool { return slices.Contains(Kinds, k) }

type Item struct {
	Kind             Kind
	ItemID           string
	ReportID         *uuid.UUID
	CaseID           *uuid.UUID
	InquiryID        *uuid.UUID
	AuthorityOrderID *uuid.UUID
	TargetPosition   *int16
	AccountID        *int64
	MeasureID        *uuid.UUID
	RequestID        *uuid.UUID
	KYCApplicationID *uuid.UUID
	MatchReviewID    *uuid.UUID
	OrderNo          *string
	StoreID          *int64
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
