package sanction

import (
	"cmp"
	"errors"
	"slices"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type MeasureKind string

const (
	MeasureWarning MeasureKind = "WARNING"

	MeasureSuspension MeasureKind = "SUSPENSION"

	MeasureTermination MeasureKind = "TERMINATION"

	MeasureContentTakedown MeasureKind = "CONTENT_TAKEDOWN"

	MeasureBuyerRestriction MeasureKind = "BUYER_RESTRICTION"

	MeasureAccountSuspension MeasureKind = "ACCOUNT_SUSPENSION"
)

func MeasureKindValues() []MeasureKind {
	return []MeasureKind{MeasureWarning, MeasureSuspension, MeasureTermination, MeasureContentTakedown}
}

func StoredMeasureKindValues() []MeasureKind {
	return append(MeasureKindValues(), MeasureBuyerRestriction, MeasureAccountSuspension)
}

func (k MeasureKind) Restrictive() bool { return k == MeasureSuspension || k == MeasureTermination }

func (k MeasureKind) HasEndTime() bool { return k == MeasureSuspension || k == MeasureTermination }

type SnapshotState string

const (
	SnapshotCaptured SnapshotState = "CAPTURED"
	SnapshotCleared  SnapshotState = "CLEARED"
)

func SnapshotStateValues() []SnapshotState {
	return []SnapshotState{SnapshotCaptured, SnapshotCleared}
}

const ExcerptRunes = 120

func Excerpt(body string) string {
	r := []rune(body)
	if len(r) <= ExcerptRunes {
		return body
	}
	return string(r[:ExcerptRunes]) + "…"
}

type TakedownContent struct {
	contentkind.ContentRef
	EvidenceRef  *contentkind.EvidenceSnapshotRef
	SeenIdentity string
	Images       *contentaction.ImageChoice
}

type MeasureContent struct {
	contentkind.ContentRef
	EvidenceRef *contentkind.EvidenceSnapshotRef
}

func EvidenceRefOf(ownerKind *string, snapshotID *uuid.UUID) *contentkind.EvidenceSnapshotRef {
	if ownerKind == nil || snapshotID == nil {
		return nil
	}
	return &contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerKind(*ownerKind), SnapshotID: *snapshotID}
}

const MaxTakedownContents = 20

func ValidateContentTargets(field string, targets []TakedownContent) error {
	refs := make([]contentkind.ContentRef, len(targets))
	for i, t := range targets {
		refs[i] = t.ContentRef
	}
	if err := ValidateContentRefs(field, refs); err != nil {
		return err
	}
	for i, t := range targets {
		if !t.Kind.StoreTakedown() {
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "a review body can only be taken down from a case").On(apperr.IndexedField(field, i))
		}
		if t.EvidenceRef == nil {
			continue
		}
		want := contentkind.EvidenceOwnerKind("")
		switch t.Kind {
		case contentkind.Post, contentkind.Comment, contentkind.ForumEntry:
			want = contentkind.EvidenceOwnerSocial
		case contentkind.ChatMessage:
			want = contentkind.EvidenceOwnerIM
		case contentkind.ReviewReply:
			want = contentkind.EvidenceOwnerReview
		case contentkind.Product:
			want = contentkind.EvidenceOwnerCatalog
		case contentkind.Review, contentkind.Buyer, contentkind.Store:
		}
		if want == "" || t.EvidenceRef.OwnerKind != want {
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "content evidence owner module does not match").On(apperr.IndexedField(field, i))
		}
		if t.EvidenceRef.SnapshotID == uuid.Nil() {
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "evidence snapshot id is required").On(apperr.IndexedField(field, i))
		}
	}
	return nil
}

func ValidateContentRefs(field string, refs []contentkind.ContentRef) error {
	if n := len(refs); n == 0 || n > MaxTakedownContents {
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureTakedownContentCount(text.MeasureTakedownContentCountArgs{Max: MaxTakedownContents})).On(field)
	}
	seen := make(map[contentkind.ContentRef]bool, len(refs))
	for i, r := range refs {
		at := apperr.IndexedField(field, i)
		switch {
		case !r.Kind.Valid():
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "content kind is invalid").On(at)
		case r.ID == uuid.Nil():
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "content id is required").On(at)
		case seen[r]:
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "content targets must be unique").On(at)
		}
		seen[r] = true
	}
	return nil
}

const (
	BasisViolation seller.MeasureBasis = "VIOLATION"

	BasisRisk seller.MeasureBasis = "RISK"

	BasisContract seller.MeasureBasis = "CONTRACT"
)

func BasisValues() []seller.MeasureBasis {
	return []seller.MeasureBasis{BasisViolation, BasisRisk, BasisContract}
}

func TerminationGroundValues() []seller.TerminationGround {
	return []seller.TerminationGround{
		seller.GroundNotice, seller.GroundMaterialBreach, seller.GroundCeasedBusiness, seller.GroundDissolution, seller.GroundBankruptcy, seller.GroundLicenseRevoked,
		seller.GroundFoodSafetyIncident, seller.GroundFraud, seller.GroundPlatformSecurity, seller.GroundOtherSerious, seller.GroundLinkedAccount,
	}
}

type MeasureStatus string

const (
	MeasureStatusEnforced MeasureStatus = "ENFORCED"

	MeasureStatusRevoked MeasureStatus = "REVOKED"
)

func MeasureStatusValues() []MeasureStatus {
	return []MeasureStatus{MeasureStatusEnforced, MeasureStatusRevoked}
}

type MeasureState string

const (
	StateIssued MeasureState = "ISSUED"

	StateActive MeasureState = "ACTIVE"

	StateEnded MeasureState = "ENDED"

	StateRevoked MeasureState = "REVOKED"

	StateScheduled MeasureState = "SCHEDULED"
)

func MeasureStateValues() []MeasureState {
	return []MeasureState{StateIssued, StateActive, StateEnded, StateRevoked, StateScheduled}
}

func StateOf(status MeasureStatus, kind MeasureKind, startsAt time.Time, endsAt *time.Time, now time.Time) MeasureState {
	now = now.UTC().Truncate(time.Microsecond)
	if status == MeasureStatusRevoked {
		return StateRevoked
	}
	switch {
	case kind == MeasureWarning || kind == MeasureContentTakedown:
		return StateIssued
	case kind == MeasureBuyerRestriction || kind == MeasureAccountSuspension:
		if endsAt != nil && !endsAt.After(now) {
			return StateEnded
		}
		return StateActive
	case !kind.Restrictive():
		panic("seller/model：StateOf 遇到不認得的措施種類 " + string(kind))
	case endsAt != nil && !endsAt.After(now):
		return StateEnded
	case startsAt.After(now):
		return StateScheduled
	}
	return StateActive
}

type RequestKind string

const (
	RequestKindAppeal RequestKind = "APPEAL"

	RequestKindRemediation RequestKind = "REMEDIATION"
)

func RequestKindValues() []RequestKind {
	return []RequestKind{RequestKindAppeal, RequestKindRemediation}
}

type RequestState string

const (
	RequestPending RequestState = "PENDING"

	RequestAccepted RequestState = "ACCEPTED"

	RequestRejected RequestState = "REJECTED"

	RequestClosed RequestState = "CLOSED"
)

type RequestCloseCause string

const (
	CloseCauseRevoked RequestCloseCause = "REVOKED"

	CloseCauseEnded RequestCloseCause = "ENDED"
)

func RequestCloseCauseValues() []RequestCloseCause {
	return []RequestCloseCause{CloseCauseRevoked, CloseCauseEnded}
}

const (
	RemediationFreeRejections = 2
	RemediationCooldownBase   = 7 * 24 * time.Hour
	RemediationCooldownMax    = 28 * 24 * time.Hour
)

func CooldownAfterRejections(n int) time.Duration {
	if n <= RemediationFreeRejections {
		return 0
	}
	d := RemediationCooldownBase
	for i := RemediationFreeRejections + 1; i < n && d < RemediationCooldownMax; i++ {
		d *= 2
	}
	return min(d, RemediationCooldownMax)
}

func RequestStateValues() []RequestState {
	return []RequestState{RequestPending, RequestAccepted, RequestRejected, RequestClosed}
}

const ReviewWindow = 30 * 24 * time.Hour

const MaxCitedFindings = 20

type MeasureRequest struct {
	ID             ids.MeasureRequestID
	Kind           RequestKind
	State          RequestState
	Reason         string
	Revision       int32
	SubmittedAt    time.Time
	DecisionReason *string
	Decider        *MeasureActor
	DecidedAt      *time.Time
	CloseCause     *RequestCloseCause
	Evidence       []Evidence

	DecideDeadline *seller.Deadline
}

type MeasureRevision struct {
	Revision  int32
	Statement string
	EndsAt    *time.Time
	Author    MeasureActor
	CreatedAt time.Time
}

type MeasureSystemCause string

const (
	MeasureSystemCauseStoreClosed    MeasureSystemCause = "STORE_CLOSED"
	MeasureSystemCauseContentMatch   MeasureSystemCause = "CONTENT_MATCH"
	MeasureSystemCauseMeasureEnded   MeasureSystemCause = "MEASURE_ENDED"
	MeasureSystemCauseAccountDeleted MeasureSystemCause = "ACCOUNT_DELETED"
)

type MeasureActor struct {
	AdminID     *ids.AdminID
	SystemCause *MeasureSystemCause
}

type MeasureDerivation string

const (
	MeasureDerivationLinkedAccount MeasureDerivation = "LINKED_ACCOUNT"
	MeasureDerivationContentMatch  MeasureDerivation = "CONTENT_MATCH"
)

type AutomatedDecision string

const (
	AutomatedDecisionFully     AutomatedDecision = "FULLY"
	AutomatedDecisionPartially AutomatedDecision = "PARTIALLY"
	AutomatedDecisionNot       AutomatedDecision = "NOT"
)

func MeasureSystemCauseValues() []MeasureSystemCause {
	return append(MatchReviewSystemCauseValues(), MeasureSystemCauseAccountDeleted)
}

func MatchReviewSystemCauseValues() []MeasureSystemCause {
	return []MeasureSystemCause{MeasureSystemCauseStoreClosed, MeasureSystemCauseContentMatch, MeasureSystemCauseMeasureEnded}
}

func MeasureCreatorSystemCauseValues() []MeasureSystemCause {
	return []MeasureSystemCause{MeasureSystemCauseContentMatch}
}

func MeasureRevisionSystemCauseValues() []MeasureSystemCause {
	return []MeasureSystemCause{MeasureSystemCauseStoreClosed, MeasureSystemCauseContentMatch, MeasureSystemCauseAccountDeleted}
}

type GovernanceNote struct {
	ID             uuid.UUID
	AdminID        ids.AdminID
	Body           string
	SeverityChange *SeverityChange
	CreatedAt      time.Time
}

type SeverityChange struct{ From, To Severity }

type Measure struct {
	ID                          ids.MeasureID
	AccountID                   ids.AccountID
	StoreID                     ids.StoreID
	BuyerID                     ids.BuyerID
	Kind                        MeasureKind
	Basis                       seller.MeasureBasis
	RiskGround                  *seller.RiskGround
	ReviewBy                    *time.Time
	Status                      MeasureStatus
	Version                     int64
	CurrentRevision             int32
	Creator                     MeasureActor
	AutomatedDetection          bool
	AutomatedDecision           AutomatedDecision
	CreatedAt, UpdatedAt        time.Time
	RevokedReason               *RevokeReason
	RevokedBy                   MeasureActor
	RevokedAt                   *time.Time
	RevokedCascadeFromMeasureID *ids.MeasureID
	Statement                   string
	StartsAt                    time.Time
	EndsAt                      *time.Time
	TerminationGround           *seller.TerminationGround
	DerivedFromMeasureID        *ids.MeasureID
	CancelUnshippedOrders       bool
	Derivation                  *MeasureDerivation
	State                       MeasureState
	ReadAt                      time.Time

	ReviewDeadline *seller.Deadline

	StoreName string
	Findings  []Violation

	Contents  []MeasureContent
	Requests  []MeasureRequest
	Revisions []MeasureRevision

	LinkedAccounts []LinkedAccount
}

func LinkedIdentityValues() []seller.LinkedIdentity {
	return []seller.LinkedIdentity{seller.LinkedUBN, seller.LinkedBankAccount}
}

type LinkedAccount struct {
	AccountID                  ids.AccountID
	StoreID                    ids.StoreID
	StoreCode                  int64
	Matched                    seller.LinkedIdentity
	LinkedMeasureID            *ids.MeasureID
	CanCreateLinkedTermination bool

	TerminationEffect *TerminationEffect

	SharedBankAccountPending bool
	ReviewedAt               *time.Time
}

type MarkLinkedAccountReviewedInput struct {
	Action    string
	MeasureID ids.MeasureID
	AccountID ids.AccountID
	AdminID   ids.AdminID
}

func AvailableTerminationGrounds(t seller.TerminationTarget) []seller.TerminationGround {
	var out []seller.TerminationGround
	for _, g := range TerminationGroundValues() {
		if g != seller.GroundLinkedAccount && t.BlockFor(g) == "" {
			out = append(out, g)
		}
	}
	return out
}

type LinkedSourceBlock string

const (
	LinkedSourceRevoked LinkedSourceBlock = "REVOKED"

	LinkedSourceNotEligible LinkedSourceBlock = "NOT_ELIGIBLE"

	LinkedSourceSameAccount LinkedSourceBlock = "SAME_ACCOUNT"
)

type LinkedSource struct {
	Status    MeasureStatus
	Kind      MeasureKind
	Ground    *seller.TerminationGround
	AccountID ids.AccountID
}

func LinkedSourceOf(status, kind string, ground *string, accountID ids.AccountID) LinkedSource {
	src := LinkedSource{Status: MeasureStatus(status), Kind: MeasureKind(kind), AccountID: accountID}
	if ground != nil {
		g := seller.TerminationGround(*ground)
		src.Ground = &g
	}
	return src
}

func (s LinkedSource) BlockFor(targetAccountID ids.AccountID) LinkedSourceBlock {
	switch {
	case s.Status != MeasureStatusEnforced:
		return LinkedSourceRevoked
	case s.Kind != MeasureTermination || s.Ground == nil || s.Ground.ContractOnly():
		return LinkedSourceNotEligible
	case s.AccountID == targetAccountID:
		return LinkedSourceSameAccount
	}
	return ""
}

func CanCreateLinkedTermination(source LinkedSource, targetAccountID ids.AccountID, groundHit, alreadyLinked bool, target seller.TerminationTarget) bool {
	return groundHit && source.BlockFor(targetAccountID) == "" && !alreadyLinked && target.BlockFor(seller.GroundLinkedAccount) == ""
}

type RemediationUnavailableReason string

const (
	ReasonRemediationPending RemediationUnavailableReason = "REMEDIATION_PENDING"

	ReasonAppealPending RemediationUnavailableReason = "APPEAL_PENDING"

	ReasonCooldown RemediationUnavailableReason = "COOLDOWN"

	ReasonNotRisk RemediationUnavailableReason = "NOT_RISK"

	ReasonNotActive RemediationUnavailableReason = "NOT_ACTIVE"
)

func RemediationUnavailableReasonValues() []RemediationUnavailableReason {
	return []RemediationUnavailableReason{ReasonRemediationPending, ReasonAppealPending, ReasonCooldown, ReasonNotRisk, ReasonNotActive}
}

func (m Measure) SellerVersion() int64 { return int64(m.CurrentRevision) }

func (m Measure) EffectiveRequest(r MeasureRequest) MeasureRequest {
	if !m.moot(r) {
		return r
	}
	cause := CloseCauseEnded
	at := r.SubmittedAt
	if m.EndsAt != nil {
		at = *m.EndsAt
	}
	r.State, r.CloseCause, r.DecidedAt = RequestClosed, &cause, &at
	r.DecisionReason = nil
	systemCause := MeasureSystemCauseMeasureEnded
	r.Decider = &MeasureActor{SystemCause: &systemCause}
	return r
}

func (m Measure) moot(r MeasureRequest) bool {
	return r.Kind == RequestKindRemediation && r.State == RequestPending && m.State != StateActive
}

func (m Measure) EffectiveRequests() []MeasureRequest {
	out := make([]MeasureRequest, len(m.Requests))
	for i, r := range m.Requests {
		out[i] = m.EffectiveRequest(r)
	}
	return out
}

func (m Measure) MootRemediation() *MeasureRequest {
	for i := range m.Requests {
		if m.moot(m.Requests[i]) {
			return &m.Requests[i]
		}
	}
	return nil
}

func ActorOf(adminID *ids.AdminID, systemCause *string) MeasureActor {
	if adminID != nil {
		return MeasureActor{AdminID: adminID}
	}
	if systemCause != nil {
		cause := MeasureSystemCause(*systemCause)
		return MeasureActor{SystemCause: &cause}
	}
	return MeasureActor{}
}

func (m Measure) Appeal() *MeasureRequest { return m.request(RequestKindAppeal) }

func (m Measure) request(kind RequestKind) *MeasureRequest {
	for _, r := range m.Requests {
		if r.Kind == kind {
			e := m.EffectiveRequest(r)
			return &e
		}
	}
	return nil
}

func (m Measure) Pending() *MeasureRequest {
	for _, r := range m.Requests {
		if e := m.EffectiveRequest(r); e.State == RequestPending {
			return &e
		}
	}
	return nil
}

func (m Measure) PendingRemediation() *MeasureRequest {
	if p := m.Pending(); p != nil && p.Kind == RequestKindRemediation {
		return p
	}
	return nil
}

func (m Measure) rejections() (count int, latest time.Time) {
	for _, r := range m.Requests {
		if r.State != RequestRejected || r.DecidedAt == nil {
			continue
		}
		count++
		if r.DecidedAt.After(latest) {
			latest = *r.DecidedAt
		}
	}
	return count, latest
}

func (m Measure) NextRemediationTime() *time.Time {
	if m.Basis != BasisRisk || m.State != StateActive {
		return nil
	}
	n, latest := m.rejections()
	d := CooldownAfterRejections(n)
	if d == 0 {
		return nil
	}
	end := latest.Add(d)
	if !end.After(m.ReadAt) {
		return nil
	}
	return &end
}

func (m Measure) RejectionCooldown() time.Duration {
	if m.Basis != BasisRisk || m.State != StateActive {
		return 0
	}
	n, _ := m.rejections()
	return CooldownAfterRejections(n + 1)
}

type MeasureActionUnavailableReason string

const (
	ActionReasonRevoked MeasureActionUnavailableReason = "REVOKED"

	ActionReasonNotActive MeasureActionUnavailableReason = "NOT_ACTIVE"

	ActionReasonKindHasNoEndTime MeasureActionUnavailableReason = "KIND_HAS_NO_END_TIME"

	ActionReasonTerminationRecreate MeasureActionUnavailableReason = "TERMINATION_RECREATE"

	ActionReasonRequestPendingFrozen MeasureActionUnavailableReason = "REQUEST_PENDING_FROZEN"

	ActionReasonAppealPending MeasureActionUnavailableReason = "APPEAL_PENDING"

	ActionReasonViolationBasis MeasureActionUnavailableReason = "VIOLATION_BASIS"

	ActionReasonRemediationPending MeasureActionUnavailableReason = "REMEDIATION_PENDING"

	ActionReasonContentTakedownRevokeOnly MeasureActionUnavailableReason = "CONTENT_TAKEDOWN_REVOKE_ONLY"

	ActionReasonBuyerStatementFixed MeasureActionUnavailableReason = "BUYER_STATEMENT_FIXED"
)

func MeasureActionUnavailableReasonValues() []MeasureActionUnavailableReason {
	return []MeasureActionUnavailableReason{
		ActionReasonRevoked, ActionReasonNotActive, ActionReasonKindHasNoEndTime, ActionReasonTerminationRecreate,
		ActionReasonRequestPendingFrozen, ActionReasonAppealPending, ActionReasonViolationBasis, ActionReasonRemediationPending,
		ActionReasonContentTakedownRevokeOnly, ActionReasonBuyerStatementFixed,
	}
}

type MeasureAction string

const (
	MeasureActionUpdateStatement MeasureAction = "UPDATE_STATEMENT"

	MeasureActionExtend MeasureAction = "EXTEND"

	MeasureActionShorten MeasureAction = "SHORTEN"

	MeasureActionRevoke MeasureAction = "REVOKE"

	MeasureActionEnd MeasureAction = "END"
)

func MeasureActionValues() []MeasureAction {
	return []MeasureAction{MeasureActionUpdateStatement, MeasureActionExtend, MeasureActionShorten, MeasureActionRevoke, MeasureActionEnd}
}

func (m Measure) ActionUnavailableReasons(action MeasureAction) []MeasureActionUnavailableReason {
	switch action {
	case MeasureActionUpdateStatement:
		return m.UpdateStatementUnavailableReasons()
	case MeasureActionExtend:
		return m.ExtendUnavailableReasons()
	case MeasureActionShorten:
		return m.ShortenUnavailableReasons()
	case MeasureActionRevoke:
		return m.RevokeUnavailableReasons()
	case MeasureActionEnd:
		return m.EndUnavailableReasons()
	}
	return nil
}

func ActionUnavailableText(reason MeasureActionUnavailableReason, action MeasureAction) uitext.Message {
	switch reason {
	case ActionReasonRevoked:
		return text.ActionUnavailableRevoked()
	case ActionReasonNotActive:
		return text.ActionUnavailableNotActive()
	case ActionReasonKindHasNoEndTime:
		return text.ActionUnavailableKindHasNoEndTime()
	case ActionReasonTerminationRecreate:
		return text.ActionUnavailableTerminationRecreate()
	case ActionReasonRequestPendingFrozen:
		switch action {
		case MeasureActionUpdateStatement:
			return text.ActionUnavailableRequestPendingFrozenUpdateStatement()
		case MeasureActionExtend:
			return text.ActionUnavailableRequestPendingFrozenExtend()
		case MeasureActionShorten, MeasureActionRevoke, MeasureActionEnd:
		}
	case ActionReasonAppealPending:
		return text.ActionUnavailableAppealPending()
	case ActionReasonViolationBasis:
		return text.ActionUnavailableViolationBasis()
	case ActionReasonRemediationPending:
		return text.ActionUnavailableRemediationPending()
	case ActionReasonContentTakedownRevokeOnly:
		return text.ActionUnavailableContentTakedownRevokeOnly()
	case ActionReasonBuyerStatementFixed:
		return text.ActionUnavailableBuyerStatementFixed()
	}
	return uitext.Message{}
}

func (m Measure) frozenByRequest() bool {
	return m.BuyerID.IsZero() && (m.Appeal() != nil || m.PendingRemediation() != nil)
}

func (m Measure) UpdateStatementUnavailableReasons() []MeasureActionUnavailableReason {
	var out []MeasureActionUnavailableReason
	if m.Status != MeasureStatusEnforced {
		out = append(out, ActionReasonRevoked)
	}
	if m.State != StateIssued && m.State != StateActive && m.State != StateScheduled {
		out = append(out, ActionReasonNotActive)
	}
	if m.frozenByRequest() {
		out = append(out, ActionReasonRequestPendingFrozen)
	}
	if !m.BuyerID.IsZero() {
		out = append(out, ActionReasonBuyerStatementFixed)
	}
	return out
}

func (m Measure) CanUpdateStatement() bool { return len(m.UpdateStatementUnavailableReasons()) == 0 }

func (m Measure) takedownRevokeOnly(out []MeasureActionUnavailableReason) []MeasureActionUnavailableReason {
	if m.Status == MeasureStatusEnforced {
		out = append(out, ActionReasonContentTakedownRevokeOnly)
	}
	return out
}

func (m Measure) endTimeUnavailableReasons() []MeasureActionUnavailableReason {
	var out []MeasureActionUnavailableReason
	if m.Status != MeasureStatusEnforced {
		out = append(out, ActionReasonRevoked)
	}
	if m.Kind == MeasureContentTakedown {
		return m.takedownRevokeOnly(out)
	}
	if m.Kind == MeasureWarning {
		out = append(out, ActionReasonKindHasNoEndTime)
	}
	if m.Kind == MeasureTermination && m.Status == MeasureStatusEnforced {
		out = append(out, ActionReasonTerminationRecreate)
	}
	if m.State != StateActive {
		out = append(out, ActionReasonNotActive)
	}
	return out
}

func (m Measure) ExtendUnavailableReasons() []MeasureActionUnavailableReason {
	out := m.endTimeUnavailableReasons()
	if m.frozenByRequest() && m.Kind != MeasureContentTakedown {
		out = append(out, ActionReasonRequestPendingFrozen)
	}
	return out
}

func (m Measure) CanExtend() bool { return len(m.ExtendUnavailableReasons()) == 0 }

func (m Measure) ShortenUnavailableReasons() []MeasureActionUnavailableReason {
	return m.endTimeUnavailableReasons()
}

func (m Measure) CanShorten() bool { return len(m.ShortenUnavailableReasons()) == 0 }

func (m Measure) EndUnavailableReasons() []MeasureActionUnavailableReason {
	var out []MeasureActionUnavailableReason
	if m.Status != MeasureStatusEnforced {
		out = append(out, ActionReasonRevoked)
	}
	if m.Kind == MeasureContentTakedown {
		return m.takedownRevokeOnly(out)
	}
	if m.State != StateActive {
		out = append(out, ActionReasonNotActive)
	}
	if m.Basis != BasisRisk {
		if m.Kind == MeasureTermination {
			out = append(out, ActionReasonTerminationRecreate)
		} else {
			out = append(out, ActionReasonViolationBasis)
		}
	}
	if m.PendingRemediation() != nil {
		out = append(out, ActionReasonRemediationPending)
	}
	return out
}

func (m Measure) CanEnd() bool { return len(m.EndUnavailableReasons()) == 0 }

func (m Measure) RevokeUnavailableReasons() []MeasureActionUnavailableReason {
	var out []MeasureActionUnavailableReason
	if m.Status != MeasureStatusEnforced {
		out = append(out, ActionReasonRevoked)
	}
	if pending := m.Pending(); m.BuyerID.IsZero() && pending != nil && pending.Kind == RequestKindAppeal {
		out = append(out, ActionReasonAppealPending)
	}
	return out
}

func LiftReasonRequired(kind MeasureKind, derivation *MeasureDerivation) bool {
	return kind == MeasureContentTakedown && derivation != nil && *derivation == MeasureDerivationContentMatch
}

func (m Measure) LiftReasonRequired() bool { return LiftReasonRequired(m.Kind, m.Derivation) }

func (m Measure) CanRevoke() bool { return len(m.RevokeUnavailableReasons()) == 0 }

func (m Measure) CanRevokeFindings() bool {
	if m.Basis != BasisViolation || !m.BuyerID.IsZero() {
		return false
	}
	for _, f := range m.Findings {
		if f.OriginMeasureID == m.ID && f.Status == ViolationStatusEnforced {
			return true
		}
	}
	return false
}

func (m Measure) CanScheduleReview() bool { return m.State == StateActive && m.Basis == BasisRisk }

func (m Measure) CanDecideAppeal() bool {
	appeal := m.Appeal()
	return appeal != nil && appeal.State == RequestPending
}

func (m Measure) CanDecideRemediation() bool {
	return m.State == StateActive && m.PendingRemediation() != nil
}

type AppealUnavailableReason string

const (
	AppealReasonRevoked AppealUnavailableReason = "REVOKED"

	AppealReasonAlreadyAppealed AppealUnavailableReason = "ALREADY_APPEALED"

	AppealReasonWindowEnded AppealUnavailableReason = "APPEAL_WINDOW_ENDED"

	AppealReasonRequestPending AppealUnavailableReason = "REQUEST_PENDING"
)

func AppealUnavailableReasonValues() []AppealUnavailableReason {
	return []AppealUnavailableReason{AppealReasonRevoked, AppealReasonAlreadyAppealed, AppealReasonWindowEnded, AppealReasonRequestPending}
}

func AppealDeadline(kind MeasureKind, createdAt, startsAt time.Time) time.Time {
	if kind == MeasureTermination {
		return startsAt.Add(AppealWindow)
	}
	return createdAt.Add(AppealWindow)
}

func (m Measure) AppealDeadline() time.Time { return AppealDeadline(m.Kind, m.CreatedAt, m.StartsAt) }

func (m Measure) AppealUnavailableReasons() []AppealUnavailableReason {
	var out []AppealUnavailableReason
	if m.Status != MeasureStatusEnforced {
		out = append(out, AppealReasonRevoked)
	}
	if m.Appeal() != nil {
		out = append(out, AppealReasonAlreadyAppealed)
	}
	if !m.ReadAt.Before(m.AppealDeadline()) {
		out = append(out, AppealReasonWindowEnded)
	}
	if m.Pending() != nil {
		out = append(out, AppealReasonRequestPending)
	}
	return out
}

func (m Measure) CanAppeal() bool { return len(m.AppealUnavailableReasons()) == 0 }

func (m Measure) RemediationUnavailableReasons() []RemediationUnavailableReason {
	var out []RemediationUnavailableReason
	if m.Basis != BasisRisk {
		out = append(out, ReasonNotRisk)
	}
	if m.State != StateActive {
		out = append(out, ReasonNotActive)
	}
	if p := m.Pending(); p != nil {
		if p.Kind == RequestKindAppeal {
			out = append(out, ReasonAppealPending)
		} else {
			out = append(out, ReasonRemediationPending)
		}
	}
	if m.NextRemediationTime() != nil {
		out = append(out, ReasonCooldown)
	}
	return out
}

func (m Measure) CanRequestRemediation() bool { return len(m.RemediationUnavailableReasons()) == 0 }

type ViolationBasis struct {
	Finding         *NewFinding
	CitedFindingIDs []uuid.UUID
}

type NewFinding struct {
	Category                policy.Category
	Severity                Severity
	SourceAuthorityOrderIDs []ids.AuthorityOrderID
}

type RiskBasis struct{ Ground seller.RiskGround }

type CreateMeasureInput struct {
	Action    string
	AdminID   ids.AdminID
	RequestID *uuid.UUID
	StoreID   ids.StoreID
	Kind      MeasureKind
	Statement string
	EndsAt    *time.Time
	ReviewBy  *time.Time
	Note      string
	Violation *ViolationBasis
	Risk      *RiskBasis

	CaseID *ids.CaseID

	SourceAuthorityOrderID *ids.AuthorityOrderID

	Termination *TerminationBasis

	Takedown             *ContentTakedown
	DerivedFromMeasureID *ids.MeasureID
	Derivation           *MeasureDerivation
	PrimaryCategory      policy.Category
	AutomatedDetection   bool
	AutomatedDecision    *AutomatedDecision
}

var ErrCalendarCoverage = errors.New("seller: calendar does not cover match review deadline")

type MatchReviewStatus string

const (
	MatchReviewOpen      MatchReviewStatus = "OPEN"
	MatchReviewReleased  MatchReviewStatus = "RELEASED"
	MatchReviewConfirmed MatchReviewStatus = "CONFIRMED"
	MatchReviewVoided    MatchReviewStatus = "VOIDED"
)

func MatchReviewStatusValues() []MatchReviewStatus {
	return []MatchReviewStatus{MatchReviewOpen, MatchReviewReleased, MatchReviewConfirmed, MatchReviewVoided}
}

type MatchReviewDecision string

const (
	MatchReviewConfirm MatchReviewDecision = "CONFIRM"
	MatchReviewRelease MatchReviewDecision = "RELEASE"
)

func MatchReviewDecisionValues() []MatchReviewDecision {
	return []MatchReviewDecision{MatchReviewConfirm, MatchReviewRelease}
}

type MatchReview struct {
	ID               ids.MatchReviewID
	MatchEventID     ids.MatchEventID
	Version          int64
	Status           MatchReviewStatus
	StoreID          ids.StoreID
	StoreName        string
	AccountID        ids.AccountID
	SourceMeasureID  ids.MeasureID
	EntryMeasureID   ids.MeasureID
	EntryContentKind contentkind.Kind
	EntryContentID   uuid.UUID
	ContentKind      contentkind.Kind
	ContentID        uuid.UUID
	MeasureID        *ids.MeasureID
	EvidenceRef      *contentkind.EvidenceSnapshotRef
	EntryEvidenceRef *contentkind.EvidenceSnapshotRef
	PDQDistance      int16
	TitleJaccard     float64
	OpenedAt         time.Time
	DueAt            time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
	ClosedAt         *time.Time
	ClosedBy         MeasureActor
	CanResolve       bool
}

func CompareContentNotice(a, b contentkind.ContentRef) int {
	return cmp.Or(cmp.Compare(contentNoticeRank(a.Kind), contentNoticeRank(b.Kind)), a.ID.Compare(b.ID))
}

func contentNoticeRank(kind contentkind.Kind) int {
	if kind == contentkind.Product {
		return 0
	}
	return 1
}

type AssessRepostAction string

const (
	AssessActionNone          AssessRepostAction = "NONE"
	AssessActionAutoTakedown  AssessRepostAction = "AUTO_TAKEDOWN"
	AssessActionPendingReview AssessRepostAction = "PENDING_REVIEW"
)

type AssessRepostInput struct {
	StoreID        ids.StoreID
	Content        contentkind.ContentRef
	Identity       string
	EvidenceRef    *contentkind.EvidenceSnapshotRef
	Candidate      contentmatch.Candidate
	PDQDistance    int16
	TitleJaccard   float64
	ReviewOnly     bool
	ContentAssetID ids.AssetID
}

type RepostScreenArgs struct {
	ContentKind contentkind.Kind `json:"content_kind"`
	ContentID   uuid.UUID        `json:"content_id"`
	MeasureID   ids.MeasureID    `json:"measure_id,omitzero"`
}

func (RepostScreenArgs) Kind() string { return "moderation.screen_content" }

func (a RepostScreenArgs) Backfilled() bool { return !a.MeasureID.IsZero() }

type RepostBackfillArgs struct {
	MeasureID   ids.MeasureID    `json:"measure_id"`
	ContentKind contentkind.Kind `json:"content_kind"`
	After       uuid.UUID        `json:"after"`
}

func (RepostBackfillArgs) Kind() string { return "moderation.backfill_repost" }

type AssessRepostResult struct {
	Action  AssessRepostAction
	Measure *Measure
	Review  *MatchReview
}

type ResolveMatchReviewInput struct {
	Actor           adminaudit.Actor
	ReviewID        ids.MatchReviewID
	ExpectedVersion int64
	Decision        MatchReviewDecision
	Category        policy.Category
	Severity        Severity
	Statement       string
	Note            string
	Images          *contentaction.ImageChoice
	SeenSnapshotID  *uuid.UUID
	Correction      CorrectionInput
}

type ResolveMatchReviewResult struct {
	Review  MatchReview
	Measure *Measure
}

type CreateContentMatchMeasureInput struct {
	MatchEventID         ids.MatchEventID
	StoreID              ids.StoreID
	Statement            string
	DerivedFromMeasureID ids.MeasureID
	Takedown             ContentTakedown
}

type ContentTakedown struct{ Contents []TakedownContent }

type TerminationBasis struct {
	Ground                seller.TerminationGround
	Violation             *ViolationBasis
	SourceMeasureID       *ids.MeasureID
	CancelUnshippedOrders *bool
}

func (t TerminationBasis) CancelsUnshippedOrders(sourceCancels bool) bool {
	switch {
	case t.CancelUnshippedOrders != nil:
		return *t.CancelUnshippedOrders
	case t.Ground == seller.GroundLinkedAccount:
		return sourceCancels
	}
	return slices.Contains([]seller.TerminationGround{seller.GroundFraud, seller.GroundFoodSafetyIncident, seller.GroundPlatformSecurity, seller.GroundLicenseRevoked}, t.Ground)
}

type CreateMeasureResult struct {
	Measure  Measure
	Replayed bool
}

type UpdateMeasureInput struct {
	Action          string
	MeasureID       ids.MeasureID
	AdminID         ids.AdminID
	ExpectedVersion int64
	Statement       *string
	ChangeEndsAt    bool
	EndsAt          *time.Time
}

type EndMeasureInput struct {
	Action          string
	MeasureID       ids.MeasureID
	AdminID         ids.AdminID
	ExpectedVersion int64
}

type RevokeMeasureInput struct {
	Action          string
	MeasureID       ids.MeasureID
	AdminID         ids.AdminID
	Revoker         MeasureActor
	ExpectedVersion int64
	Reason          RevokeReason
	RevokeFindings  bool
	Correction      CorrectionInput
}

type ScheduleReviewInput struct {
	Action          string
	MeasureID       ids.MeasureID
	AdminID         ids.AdminID
	ExpectedVersion int64
	ReviewBy        time.Time
	Note            string
}

type SubmitAppealInput struct {
	AccountID       ids.AccountID
	MeasureID       ids.MeasureID
	ExpectedVersion int64
	Reason          string
	EvidenceTokens  []string
}

type DecideAppealInput struct {
	Action          string
	RequestID       ids.MeasureRequestID
	AdminID         ids.AdminID
	ExpectedVersion int64
	Outcome         RequestState
	Reason          string
	RevokeFindings  bool
	Correction      CorrectionInput
}

type RequestRemediationInput struct {
	AccountID       ids.AccountID
	MeasureID       ids.MeasureID
	ExpectedVersion int64
	Reason          string
	EvidenceTokens  []string
}

type DecideRemediationInput struct {
	Action          string
	MeasureID       ids.MeasureID
	AdminID         ids.AdminID
	ExpectedVersion int64
	Outcome         RequestState
	Reason          string
}

type CreateMeasureNoteInput struct {
	MeasureID ids.MeasureID
	AdminID   ids.AdminID
	Action    string
	Body      string
}

type CreateCaseNoteInput struct {
	CaseID  ids.CaseID
	AdminID ids.AdminID
	Action  string
	Body    string
}

type NoteCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

func (c NoteCursor) Valid() bool { return c.ID != uuid.Nil() && !c.CreatedAt.IsZero() }

type MeasureNoteListInput struct {
	MeasureID ids.MeasureID
	PageSize  int32
	After     *NoteCursor
}

type CaseNoteListInput struct {
	CaseID   ids.CaseID
	PageSize int32
	After    *NoteCursor
}

type NotePage struct {
	Items []GovernanceNote
	Next  *NoteCursor
}

type MeasureCursor struct {
	SortAt time.Time
	ID     ids.MeasureID
}

func (c MeasureCursor) Valid() bool { return !c.ID.IsZero() && !c.SortAt.IsZero() }

type SubjectKind string

const (
	SubjectStore SubjectKind = "STORE"
	SubjectBuyer SubjectKind = "BUYER"
)

func SubjectKindValues() []SubjectKind { return []SubjectKind{SubjectStore, SubjectBuyer} }

type AdminMeasureListInput struct {
	StoreID      ids.StoreID
	AccountID    ids.AccountID
	BuyerID      ids.BuyerID
	SubjectKind  *SubjectKind
	State        *MeasureState
	Basis        *seller.MeasureBasis
	RequestState *RequestState
	RequestKind  *RequestKind
	ReviewDue    bool

	SourceAuthorityOrderID *ids.AuthorityOrderID
	PageSize               int32
	After                  *MeasureCursor
}

type AccountMeasureListInput struct {
	AccountID ids.AccountID
	State     *MeasureState
	PageSize  int32
	After     *MeasureCursor
}

type MeasurePage struct {
	Items []Measure
	Next  *MeasureCursor
}

type MeasureCreated struct {
	OccurredAt           time.Time
	EventID              uuid.UUID
	MeasureID            ids.MeasureID
	DerivedFromMeasureID *ids.MeasureID
	StoreID              ids.StoreID
	AccountID            ids.AccountID
	Kind                 MeasureKind
	Basis                seller.MeasureBasis
	PrimaryCategory      policy.Category
	RiskGround           *seller.RiskGround
	TerminationGround    *seller.TerminationGround
	StartsAt             time.Time
	EndsAt               *time.Time
	AppealDeadline       time.Time

	Contents          []contentkind.ContentRef
	EvidenceSnapshots map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef
}

type MeasureRevised struct {
	OccurredAt time.Time
	EventID    uuid.UUID
	MeasureID  ids.MeasureID
	StoreID    ids.StoreID
	AccountID  ids.AccountID
	Revision   int32
	EndsAt     *time.Time
}

type SuspensionAfter string

const (
	SuspensionUnaffected SuspensionAfter = ""
	SuspensionContinues  SuspensionAfter = "CONTINUES"
	SuspensionLifted     SuspensionAfter = "LIFTED"
)

type TerminationTookEffect struct {
	OccurredAt     time.Time
	EventID        uuid.UUID
	MeasureID      ids.MeasureID
	StoreID        ids.StoreID
	AccountID      ids.AccountID
	AppealDeadline *time.Time
}

type MeasureEnded struct {
	OccurredAt time.Time
	EventID    uuid.UUID
	MeasureID  ids.MeasureID
	StoreID    ids.StoreID
	AccountID  ids.AccountID

	RequestID  ids.MeasureRequestID
	Suspension SuspensionAfter
}

type MeasureRevoked struct {
	OccurredAt time.Time
	EventID    uuid.UUID
	MeasureID  ids.MeasureID
	StoreID    ids.StoreID
	AccountID  ids.AccountID
	Reason     RevokeReason

	ReplacedByMeasureID ids.MeasureID

	Contents          []contentkind.ContentRef
	EvidenceSnapshots map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef
	Suspension        SuspensionAfter
}

type MeasureRequestSubmitted struct {
	OccurredAt time.Time
	EventID    uuid.UUID
	MeasureID  ids.MeasureID
	RequestID  ids.MeasureRequestID
	Kind       RequestKind
	StoreID    ids.StoreID
	AccountID  ids.AccountID
}

type MeasureRequestDecided struct {
	OccurredAt time.Time
	EventID    uuid.UUID
	MeasureID  ids.MeasureID
	RequestID  ids.MeasureRequestID
	Kind       RequestKind
	StoreID    ids.StoreID
	AccountID  ids.AccountID
	Outcome    RequestState
	Suspension SuspensionAfter
}

type MeasureRequestClosed struct {
	OccurredAt time.Time
	EventID    uuid.UUID
	MeasureID  ids.MeasureID
	RequestID  ids.MeasureRequestID
	Kind       RequestKind
	Cause      RequestCloseCause
	StoreID    ids.StoreID
	AccountID  ids.AccountID
}

type StoreMeasures struct {
	Store  seller.Store
	Active []Measure

	Terminations []TerminationEffect

	CreateMeasure []seller.StoreActionUnavailableReason
}

const NoticePeriod = 720 * time.Hour

const AppealWindow = retention.AppealPeriod

const AppealWindowHours = int32(AppealWindow / time.Hour)
