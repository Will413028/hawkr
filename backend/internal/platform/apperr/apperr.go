package apperr

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Kind int

const (
	KindInternal Kind = iota

	KindInvalidInput

	KindNotFound

	KindVersionConflict

	KindAlreadyExists

	KindFailedPrecondition

	KindUnauthenticated

	KindPermissionDenied

	KindUnavailable

	KindResourceExhausted
)

func (k Kind) String() string {
	switch k {
	case KindInvalidInput:
		return "invalid_input"
	case KindNotFound:
		return "not_found"
	case KindVersionConflict:
		return "version_conflict"
	case KindAlreadyExists:
		return "already_exists"
	case KindFailedPrecondition:
		return "failed_precondition"
	case KindUnauthenticated:
		return "unauthenticated"
	case KindPermissionDenied:
		return "permission_denied"
	case KindUnavailable:
		return "unavailable"
	case KindResourceExhausted:
		return "resource_exhausted"
	case KindInternal:
		return "internal"
	default:
		return "internal"
	}
}

type Reason struct{ name string }

func (r Reason) String() string { return r.name }

var reasons []Reason

func newReason(name string) Reason {
	r := Reason{name}
	reasons = append(reasons, r)
	return r
}

func Recorded(kind, reason string) (*Error, bool) {
	for k := KindInternal; k <= KindResourceExhausted; k++ {
		if k.String() != kind {
			continue
		}
		e := &Error{kind: k}
		if reason == "" {
			return e, true
		}
		for _, r := range reasons {
			if r.name == reason {
				return e.WithReason(r), true
			}
		}
		return nil, false
	}
	return nil, false
}

func Reasons() []Reason { return append([]Reason(nil), reasons...) }

var ReasonVersionConflict = newReason("VERSION_CONFLICT")

var ReasonSellerSuspended = newReason("SELLER_SUSPENDED")

var ReasonProspectMatchFound = newReason("PROSPECT_MATCH_FOUND")

var ReasonProspectTaxIDHeld = newReason("PROSPECT_TAX_ID_HELD")

var ReasonAgreementOutdated = newReason("AGREEMENT_OUTDATED")

var ReasonSellerRequirementMissing = newReason("SELLER_REQUIREMENT_MISSING")

var ReasonStoreOpeningSuspended = newReason("STORE_OPENING_SUSPENDED")

var ReasonStoreOpeningTerminated = newReason("STORE_OPENING_TERMINATED")

var ReasonAccountHasStore = newReason("ACCOUNT_HAS_STORE")

var ReasonAccountSuspended = newReason("ACCOUNT_SUSPENDED")

var ReasonIdentityAlreadyLinked = newReason("IDENTITY_ALREADY_LINKED")

var ReasonReauthenticationRequired = newReason("REAUTHENTICATION_REQUIRED")

var ReasonContactEmailRequired = newReason("CONTACT_EMAIL_REQUIRED")

var ReasonContentTakedownActive = newReason("CONTENT_TAKEDOWN_ACTIVE")

var ReasonReviewAlreadyExists = newReason("REVIEW_ALREADY_EXISTS")

var ReasonOrderNotReviewable = newReason("ORDER_NOT_REVIEWABLE")

var ReasonReviewWindowExpired = newReason("REVIEW_WINDOW_EXPIRED")

var ReasonReviewNotReplyable = newReason("REVIEW_NOT_REPLYABLE")

var ReasonSelfMessageNotAllowed = newReason("SELF_MESSAGE_NOT_ALLOWED")

var ReasonStoreClosed = newReason("STORE_CLOSED")

var ReasonChatBlocked = newReason("CHAT_BLOCKED")

var ReasonReceiverDeleted = newReason("RECEIVER_DELETED")

var ReasonCrmTagNameTaken = newReason("CRM_TAG_NAME_TAKEN")

var ReasonCrmTagLimit = newReason("CRM_TAG_LIMIT")

var ReasonReplayCursorExpired = newReason("REPLAY_CURSOR_EXPIRED")

var ReasonReplayCursorAhead = newReason("REPLAY_CURSOR_AHEAD")

var ReasonRequirementNotReady = newReason("REQUIREMENT_NOT_READY")

var ReasonApprovalPending = newReason("APPROVAL_PENDING")

var ReasonApprovalAlreadyResolved = newReason("APPROVAL_ALREADY_RESOLVED")

var ReasonRunNotActive = newReason("RUN_NOT_ACTIVE")

var ReasonRfqResponseExpired = newReason("RFQ_RESPONSE_EXPIRED")

var ReasonRfqRecipientClosed = newReason("RFQ_RECIPIENT_CLOSED")

var ReasonRfqCheckoutAlreadyActive = newReason("RFQ_CHECKOUT_ALREADY_ACTIVE")

var ReasonAgentMonthlyQuotaExceeded = newReason("AGENT_MONTHLY_QUOTA_EXCEEDED")

var ReasonImageQuotaExceeded = newReason("IMAGE_QUOTA_EXCEEDED")

var ReasonImageSafetyBlocked = newReason("IMAGE_SAFETY_BLOCKED")

var ReasonImageRecitationBlocked = newReason("IMAGE_RECITATION_BLOCKED")

var ReasonImageNotProduced = newReason("IMAGE_NOT_PRODUCED")

var ReasonProcurementRunInProgress = newReason("PROCUREMENT_RUN_IN_PROGRESS")

var ReasonAssistantTurnInProgress = newReason("ASSISTANT_TURN_IN_PROGRESS")

var ReasonAssistantTurnFailed = newReason("ASSISTANT_TURN_FAILED")

var ReasonCouponCampaignNotActive = newReason("COUPON_CAMPAIGN_NOT_ACTIVE")

var ReasonCouponOutsideWindow = newReason("COUPON_OUTSIDE_WINDOW")

var ReasonCouponNotEligible = newReason("COUPON_NOT_ELIGIBLE")

var ReasonCouponStoreSuspended = newReason("COUPON_STORE_SUSPENDED")

var ReasonCouponIssueLimitReached = newReason("COUPON_ISSUE_LIMIT_REACHED")

var ReasonCouponQuotaExceeded = newReason("COUPON_QUOTA_EXCEEDED")

var ReasonCouponStoreNotFound = newReason("COUPON_STORE_NOT_FOUND")

var ReasonCouponStoreNotPublic = newReason("COUPON_STORE_NOT_PUBLIC")

var ReasonRestockSKUInStock = newReason("RESTOCK_SKU_IN_STOCK")

var ReasonProductNotPublished = newReason("PRODUCT_NOT_PUBLISHED")

var ReasonProductNotPurchasable = newReason("PRODUCT_NOT_PURCHASABLE")

var ReasonShippingFeeNotConfigured = newReason("SHIPPING_FEE_NOT_CONFIGURED")

var ReasonProductHasActiveMeasure = newReason("PRODUCT_HAS_ACTIVE_MEASURE")

var ReasonContentMatchReviewPending = newReason("CONTENT_MATCH_REVIEW_PENDING")

var ReasonInsufficientStock = newReason("INSUFFICIENT_STOCK")

var ReasonCartLineLimitReached = newReason("CART_LINE_LIMIT_REACHED")
var ReasonRestockProductDiscontinued = newReason("RESTOCK_PRODUCT_DISCONTINUED")
var ReasonIdempotencyKeyReused = newReason("IDEMPOTENCY_KEY_REUSED")
var ReasonRequestInProgress = newReason("REQUEST_IN_PROGRESS")

type FieldViolation struct {
	Field   string
	Message string
}

func IndexedField(field string, i int) string { return fmt.Sprintf("%s[%d]", field, i) }

type Error struct {
	kind       Kind
	Message    string
	Reason     Reason
	violations []FieldViolation
	RetryAfter time.Duration
	Metadata   map[string]string
	locale     uitext.Locale
}

func (e *Error) Locale() uitext.Locale {
	if e.locale == "" {
		return uitext.ZhTW
	}
	return e.locale
}

func newError(kind Kind, format string, args []any) *Error {
	e := &Error{kind: kind, Message: fmt.Sprintf(format, args...)}
	for _, a := range args {
		if m, ok := a.(uitext.Message); ok {
			e.locale = m.Locale
			break
		}
	}
	return e
}

func (e *Error) WithReason(r Reason) *Error {
	e.Reason = r
	return e
}

func (e *Error) WithMetadata(key, value string) *Error {
	if e.Metadata == nil {
		e.Metadata = map[string]string{}
	}
	e.Metadata[key] = value
	return e
}

func (e *Error) FieldViolations() []FieldViolation { return slices.Clone(e.violations) }

func (e *Error) Kind() Kind { return e.kind }

func (e *Error) Error() string { return e.kind.String() + ": " + e.Message }

func InvalidInput(format string, args ...any) *Error {
	return newError(KindInvalidInput, format, args)
}

func InvalidInputOn(fields []string, format string, args ...any) *Error {
	e := InvalidInput(format, args...)
	for _, f := range fields {
		e.violations = append(e.violations, FieldViolation{Field: f, Message: e.Message})
	}
	return e
}

func InvalidInputFields(violations []FieldViolation, format string, args ...any) *Error {
	e := InvalidInput(format, args...)
	e.violations = slices.Clone(violations)
	return e
}

func NotFound(format string, args ...any) *Error {
	return newError(KindNotFound, format, args)
}

func VersionConflict(format string, args ...any) *Error {
	return newError(KindVersionConflict, format, args).WithReason(ReasonVersionConflict)
}

func AlreadyExists(format string, args ...any) *Error {
	return newError(KindAlreadyExists, format, args)
}

func FailedPrecondition(format string, args ...any) *Error {
	return newError(KindFailedPrecondition, format, args)
}

func Unauthenticated(format string, args ...any) *Error {
	return newError(KindUnauthenticated, format, args)
}

func PermissionDenied(format string, args ...any) *Error {
	return newError(KindPermissionDenied, format, args)
}

func Unavailable(format string, args ...any) *Error {
	return newError(KindUnavailable, format, args)
}

func ResourceExhausted(retryAfter time.Duration, format string, args ...any) *Error {
	e := newError(KindResourceExhausted, format, args)
	e.RetryAfter = retryAfter
	return e
}

func KindOf(err error) Kind {
	var e *Error
	if errors.As(err, &e) {
		return e.kind
	}
	return KindInternal
}

func WithCause(public, cause error) error {
	if cause == nil {
		return public
	}
	return &causedError{public: public, cause: cause}
}

type causedError struct{ public, cause error }

func (e *causedError) Error() string { return e.public.Error() + "：" + e.cause.Error() }
func (e *causedError) Unwrap() error { return e.public }
