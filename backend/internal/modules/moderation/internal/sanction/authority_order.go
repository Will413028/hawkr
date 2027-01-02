package sanction

import (
	"fmt"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type AuthorityOrderKind string

const (
	AuthorityRestrictProduct AuthorityOrderKind = "RESTRICT_PRODUCT"

	AuthorityDataRequest AuthorityOrderKind = "DATA_REQUEST"

	AuthoritySuspendAccount AuthorityOrderKind = "SUSPEND_ACCOUNT"

	AuthorityOther AuthorityOrderKind = "OTHER"
)

func AuthorityOrderKindValues() []AuthorityOrderKind {
	return []AuthorityOrderKind{AuthorityRestrictProduct, AuthorityDataRequest, AuthoritySuspendAccount, AuthorityOther}
}

func DefaultAuthorityDue(kind AuthorityOrderKind) time.Duration {
	switch kind {
	case AuthorityRestrictProduct, AuthoritySuspendAccount:
		return 48 * time.Hour
	case AuthorityDataRequest, AuthorityOther:
		return 72 * time.Hour
	}
	return 72 * time.Hour
}

func (k AuthorityOrderKind) MeasureCanNotify() bool {
	return k == AuthoritySuspendAccount || k == AuthorityRestrictProduct
}

const (
	AuthorityDueMin = time.Hour
	AuthorityDueMax = 30 * 24 * time.Hour

	AuthorityReceiveLookback = 365 * 24 * time.Hour

	MaxAuthorityTargets        = 20
	MaxAuthorityTargetProducts = 50

	MaxSourceAuthorityOrders = 5

	AuthorityAgencyMaxRunes     = 100
	AuthorityDocumentNoMaxRunes = 100
	AuthoritySummaryMaxRunes    = 4000
	AuthorityNoteMaxRunes       = 2000
)

type AuthorityOrderState string

const (
	AuthorityStateOpen AuthorityOrderState = "OPEN"

	AuthorityStateCompleted AuthorityOrderState = "COMPLETED"

	AuthorityStateRevoked AuthorityOrderState = "REVOKED"
)

func AuthorityOrderStateValues() []AuthorityOrderState {
	return []AuthorityOrderState{AuthorityStateOpen, AuthorityStateCompleted, AuthorityStateRevoked}
}

type AuthorityNoticeKind string

const (
	AuthorityNoticeNotified AuthorityNoticeKind = "NOTIFIED"

	AuthorityNoticeWithheld AuthorityNoticeKind = "WITHHELD"

	AuthorityNoticeMeasure AuthorityNoticeKind = "MEASURE_IS_NOTICE"
)

func AuthorityNoticeKindValues() []AuthorityNoticeKind {
	return []AuthorityNoticeKind{AuthorityNoticeNotified, AuthorityNoticeWithheld, AuthorityNoticeMeasure}
}

type AuthorityNotice struct {
	Kind              AuthorityNoticeKind
	NotifiedAt        *time.Time
	Note              string
	RecheckOn         *time.Time
	RecordedAt        time.Time
	RecordedByAdminID ids.AdminID
}

type HoldExtensionCause string

const (
	HoldExtensionAdmin HoldExtensionCause = "ADMIN"

	HoldExtensionDataProvided HoldExtensionCause = "DATA_PROVIDED"
)

func HoldExtensionCauseValues() []HoldExtensionCause {
	return []HoldExtensionCause{HoldExtensionAdmin, HoldExtensionDataProvided}
}

type AuthorityHoldExtension struct {
	From, To  time.Time
	Cause     HoldExtensionCause
	Reason    string
	AdminID   ids.AdminID
	CreatedAt time.Time
}

type StoreCoverage string

const (
	CoverageHeld StoreCoverage = "HELD"

	CoveragePurgedBeforeRegistration StoreCoverage = "PURGED_BEFORE_REGISTRATION"

	CoverageHoldEnded StoreCoverage = "HOLD_ENDED"

	CoveragePurgedAfterHoldEnded StoreCoverage = "PURGED_AFTER_HOLD_ENDED"

	CoverageHoldReleasedByRevocation StoreCoverage = "HOLD_RELEASED_BY_REVOCATION"
)

type AuthorityTargetStore struct {
	StoreID              ids.StoreID
	StoreName            *string
	PurgedAt             *time.Time
	Coverage             StoreCoverage
	Target               seller.TerminationTarget
	CanCreateMeasure     bool
	CanCreateTermination bool
}

type AuthorityOrderTarget struct {
	Position        int
	AccountID       ids.AccountID
	StoreID         *ids.StoreID
	ProductIDs      []string
	Stores          []AuthorityTargetStore
	NoSellerData    bool
	ClearingStarted bool
	Notice          *AuthorityNotice
}

func (t AuthorityOrderTarget) Names(accountID ids.AccountID, storeID ids.StoreID) bool {
	return t.AccountID == accountID && (t.StoreID == nil || *t.StoreID == storeID)
}

type AuthorityCompletion struct {
	At      time.Time
	AdminID ids.AdminID
	Summary string
}

type AuthorityRevocation struct {
	At      time.Time
	AdminID ids.AdminID
	Reason  string
}

type AuthorityOrder struct {
	ID                  ids.AuthorityOrderID
	Agency, DocumentNo  string
	ReceivedAt          time.Time
	Kind                AuthorityOrderKind
	Summary             string
	DueAt               time.Time
	HoldUntil           time.Time
	RegisteredAt        time.Time
	RegisteredByAdminID ids.AdminID
	Completed           *AuthorityCompletion
	Revoked             *AuthorityRevocation
	Version             int64
	Targets             []AuthorityOrderTarget
	HoldExtensions      []AuthorityHoldExtension

	MissingEvidenceProductIDs []string

	Deadline *seller.Deadline
}

func (o AuthorityOrder) Open() bool { return o.Completed == nil && o.Revoked == nil }

func (o AuthorityOrder) State() AuthorityOrderState {
	switch {
	case o.Revoked != nil:
		return AuthorityStateRevoked
	case o.Completed != nil:
		return AuthorityStateCompleted
	}
	return AuthorityStateOpen
}

func (o AuthorityOrder) HoldActive(now time.Time) bool {
	return o.Revoked == nil && now.Before(o.HoldUntil)
}

func DefaultHoldUntil(receivedAt time.Time) time.Time {
	return receivedAt.Add(retention.Period(retention.AuthorityOrder))
}

func HoldAfterProvision(current, provideTime time.Time) (time.Time, bool) {
	candidate := provideTime.Add(retention.Period(retention.AuthorityOrder))
	if candidate.After(current) {
		return candidate, true
	}
	return current, false
}

func (o AuthorityOrder) StoreCoverageOf(purgedAt *time.Time, purgedAtRegistration bool, now time.Time) StoreCoverage {
	switch {
	case purgedAtRegistration:
		return CoveragePurgedBeforeRegistration
	case o.Revoked != nil:
		return CoverageHoldReleasedByRevocation
	case purgedAt != nil:
		return CoveragePurgedAfterHoldEnded
	case o.HoldActive(now):
		return CoverageHeld
	}
	return CoverageHoldEnded
}

type AuthorityOrderBlock string

const (
	AuthorityBlockRevoked AuthorityOrderBlock = "REVOKED"

	AuthorityBlockCompleted AuthorityOrderBlock = "COMPLETED"

	AuthorityBlockNoticeNotWithheld AuthorityOrderBlock = "NOTICE_NOT_WITHHELD"
)

func AuthorityOrderBlockValues() []AuthorityOrderBlock {
	return []AuthorityOrderBlock{AuthorityBlockRevoked, AuthorityBlockCompleted, AuthorityBlockNoticeNotWithheld}
}

func (b AuthorityOrderBlock) Text() uitext.Message {
	switch b {
	case AuthorityBlockRevoked:
		return text.AuthorityOrderUnavailableRevoked()
	case AuthorityBlockCompleted:
		return text.AuthorityOrderUnavailableCompleted()
	case AuthorityBlockNoticeNotWithheld:
		return text.AuthorityOrderNoticeNotWithheld()
	}
	return uitext.Message{}
}

type AuthorityOrderAvailability struct {
	Complete, ExtendHold, Revoke []AuthorityOrderBlock
	RecordNotice                 [][]AuthorityOrderBlock
}

func (o AuthorityOrder) Availability() AuthorityOrderAvailability {
	var a AuthorityOrderAvailability
	switch {
	case o.Revoked != nil:
		revoked := []AuthorityOrderBlock{AuthorityBlockRevoked}
		a.Complete, a.ExtendHold, a.Revoke = revoked, revoked, revoked
	case o.Completed != nil:
		a.Complete = []AuthorityOrderBlock{AuthorityBlockCompleted}
		a.Revoke = []AuthorityOrderBlock{AuthorityBlockCompleted}
	}
	a.RecordNotice = make([][]AuthorityOrderBlock, len(o.Targets))
	for i, t := range o.Targets {
		switch {
		case o.Revoked != nil:
			a.RecordNotice[i] = []AuthorityOrderBlock{AuthorityBlockRevoked}
		case t.Notice == nil || t.Notice.Kind != AuthorityNoticeWithheld:
			a.RecordNotice[i] = []AuthorityOrderBlock{AuthorityBlockNoticeNotWithheld}
		}
	}
	return a
}

func (o AuthorityOrder) CanCreateMeasureOn(st AuthorityTargetStore) bool {
	return o.Revoked == nil && st.Target.AllowsMeasure()
}

func (o AuthorityOrder) CanCreateTerminationOn(st AuthorityTargetStore) bool {
	return o.Revoked == nil && len(AvailableTerminationGrounds(st.Target)) > 0
}

type AdminAuthorityOrder struct {
	AuthorityOrder
	Availability AuthorityOrderAvailability
	HoldActive   bool
}

type AuthorityTargetInput struct {
	AccountID  ids.AccountID
	StoreID    *ids.StoreID
	ProductIDs []string
}

type AuthorityOrderTargetEventError struct {
	TargetPosition int
	Err            error
}

func (e *AuthorityOrderTargetEventError) Error() string {
	return fmt.Sprintf("seller: authority order target %d event failed: %v", e.TargetPosition, e.Err)
}

func (e *AuthorityOrderTargetEventError) Unwrap() error { return e.Err }

type CreateAuthorityOrderInput struct {
	AdminID    ids.AdminID
	Action     string
	RequestID  *uuid.UUID
	Agency     string
	DocumentNo string
	ReceivedAt time.Time
	Kind       AuthorityOrderKind
	Summary    string
	Targets    []AuthorityTargetInput
	DueAt      *time.Time
}

type CreateAuthorityOrderResult struct {
	Order    AdminAuthorityOrder
	Replayed bool
}

type AuthorityNoticeInput struct {
	Kind       AuthorityNoticeKind
	NotifiedAt *time.Time
	Note       string
	RecheckOn  *time.Time
}

type TargetNoticeInput struct {
	Position int
	Notice   AuthorityNoticeInput
}

type CompleteAuthorityOrderInput struct {
	ID                ids.AuthorityOrderID
	AdminID           ids.AdminID
	Action            string
	ExpectedVersion   int64
	ResolutionSummary string
	ProvideTime       *time.Time
	TargetNotices     []TargetNoticeInput
}

type ExtendAuthorityOrderHoldInput struct {
	ID              ids.AuthorityOrderID
	AdminID         ids.AdminID
	Action          string
	ExpectedVersion int64
	HoldUntil       time.Time
	Reason          string
}

type RevokeAuthorityOrderInput struct {
	ID              ids.AuthorityOrderID
	AdminID         ids.AdminID
	Action          string
	ExpectedVersion int64
	Reason          string
}

type RevokeAuthorityOrderResult struct {
	Order          AdminAuthorityOrder
	AlreadyRevoked bool
}

type RecordAuthorityTargetNoticeInput struct {
	ID              ids.AuthorityOrderID
	AdminID         ids.AdminID
	Action          string
	ExpectedVersion int64
	Position        int
	Notice          AuthorityNoticeInput
}

type AuthorityCursor struct {
	At time.Time
	ID ids.AuthorityOrderID
}

func (c AuthorityCursor) Valid() bool { return !c.ID.IsZero() && !c.At.IsZero() }

type AuthorityOrderListInput struct {
	State     *AuthorityOrderState
	AccountID ids.AccountID
	PageSize  int32
	After     *AuthorityCursor
}

type AdminAuthorityOrderPage struct {
	Items []AdminAuthorityOrder
	Next  *AuthorityCursor
}
