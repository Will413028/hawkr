package model

import (
	"cmp"
	"errors"
	"slices"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"uuid"
)

type MeasureKind string

const (
	MeasureWarning MeasureKind = "WARNING"

	MeasureSuspension MeasureKind = "SUSPENSION"

	MeasureTermination MeasureKind = "TERMINATION"

	MeasureContentTakedown MeasureKind = "CONTENT_TAKEDOWN"
)

func MeasureKindValues() []MeasureKind {
	return []MeasureKind{MeasureWarning, MeasureSuspension, MeasureTermination, MeasureContentTakedown}
}

func (k MeasureKind) Restrictive() bool { return k == MeasureSuspension || k == MeasureTermination }

func (k MeasureKind) HasEndTime() bool { return k == MeasureSuspension || k == MeasureTermination }

type ContentKind = contentkind.Kind

const (
	ContentPost = contentkind.Post

	ContentComment = contentkind.Comment

	ContentForumEntry = contentkind.ForumEntry

	ContentChatMessage = contentkind.ChatMessage

	ContentReviewReply = contentkind.ReviewReply
	ContentProduct     = contentkind.Product
)

func ContentKindValues() []ContentKind { return contentkind.Values() }

type ContentRef struct {
	Kind ContentKind
	ID   uuid.UUID
}

type SnapshotState string

const (
	SnapshotCaptured  SnapshotState = "CAPTURED"
	SnapshotCleared   SnapshotState = "CLEARED"
	SnapshotOwnerHeld SnapshotState = "OWNER_HELD"
)

func SnapshotStateValues() []SnapshotState {
	return []SnapshotState{SnapshotCaptured, SnapshotCleared, SnapshotOwnerHeld}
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
	ContentRef
	EvidenceRef *EvidenceSnapshotRef
}

type MeasureContent struct {
	ContentRef
	EvidenceRef *EvidenceSnapshotRef
}

type EvidenceOwnerKind string

const (
	EvidenceOwnerSocial  EvidenceOwnerKind = "SOCIAL"
	EvidenceOwnerIM      EvidenceOwnerKind = "IM"
	EvidenceOwnerReview  EvidenceOwnerKind = "REVIEW"
	EvidenceOwnerCatalog EvidenceOwnerKind = "CATALOG"
)

type EvidenceSnapshotRef struct {
	OwnerKind  EvidenceOwnerKind
	SnapshotID uuid.UUID
}

func EvidenceRefOf(ownerKind *string, snapshotID *uuid.UUID) *EvidenceSnapshotRef {
	if ownerKind == nil || snapshotID == nil {
		return nil
	}
	return &EvidenceSnapshotRef{OwnerKind: EvidenceOwnerKind(*ownerKind), SnapshotID: *snapshotID}
}

const MaxTakedownContents = 20

func ValidateContentTargets(field string, targets []TakedownContent) error {
	refs := make([]ContentRef, len(targets))
	for i, t := range targets {
		refs[i] = t.ContentRef
	}
	if err := ValidateContentRefs(field, refs); err != nil {
		return err
	}
	for i, t := range targets {
		if t.EvidenceRef == nil {
			continue
		}
		want := EvidenceOwnerKind("")
		switch t.Kind {
		case contentkind.Post, contentkind.Comment, contentkind.ForumEntry:
			want = EvidenceOwnerSocial
		case contentkind.ChatMessage:
			want = EvidenceOwnerIM
		case contentkind.ReviewReply:
			want = EvidenceOwnerReview
		case contentkind.Product:
			want = EvidenceOwnerCatalog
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

func ValidateContentRefs(field string, refs []ContentRef) error {
	if n := len(refs); n == 0 || n > MaxTakedownContents {
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureTakedownContentCount(text.MeasureTakedownContentCountArgs{Max: MaxTakedownContents})).On(field)
	}
	seen := make(map[ContentRef]bool, len(refs))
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

type Basis string

const (
	BasisViolation Basis = "VIOLATION"

	BasisRisk Basis = "RISK"

	BasisContract Basis = "CONTRACT"
)

func BasisValues() []Basis { return []Basis{BasisViolation, BasisRisk, BasisContract} }

type TerminationGround string

const (
	GroundNotice TerminationGround = "NOTICE"

	GroundMaterialBreach TerminationGround = "MATERIAL_BREACH"

	GroundCeasedBusiness TerminationGround = "CEASED_BUSINESS"

	GroundDissolution TerminationGround = "DISSOLUTION"

	GroundBankruptcy TerminationGround = "BANKRUPTCY"

	GroundLicenseRevoked TerminationGround = "LICENSE_REVOKED"

	GroundFoodSafetyIncident TerminationGround = "FOOD_SAFETY_INCIDENT"

	GroundFraud TerminationGround = "FRAUD"

	GroundPlatformSecurity TerminationGround = "PLATFORM_SECURITY"

	GroundOtherSerious TerminationGround = "OTHER_SERIOUS"

	GroundLinkedAccount TerminationGround = "LINKED_ACCOUNT"
)

func TerminationGroundValues() []TerminationGround {
	return []TerminationGround{
		GroundNotice, GroundMaterialBreach, GroundCeasedBusiness, GroundDissolution, GroundBankruptcy, GroundLicenseRevoked,
		GroundFoodSafetyIncident, GroundFraud, GroundPlatformSecurity, GroundOtherSerious, GroundLinkedAccount,
	}
}

func (g TerminationGround) ContractOnly() bool { return g == GroundNotice || g == GroundLinkedAccount }

type TerminationViolationRequirement string

const (
	ViolationForbidden TerminationViolationRequirement = "FORBIDDEN"

	ViolationRequired TerminationViolationRequirement = "REQUIRED"

	ViolationOptional TerminationViolationRequirement = "OPTIONAL"
)

func TerminationViolationRequirementValues() []TerminationViolationRequirement {
	return []TerminationViolationRequirement{ViolationRequired, ViolationOptional, ViolationForbidden}
}

func (g TerminationGround) CitedFindingMinAge() time.Duration {
	if g.ViolationRequirement() == ViolationRequired {
		return MaterialBreachCure
	}
	return 0
}

func (g TerminationGround) ViolationRequirement() TerminationViolationRequirement {
	switch {
	case g.ContractOnly():
		return ViolationForbidden
	case g == GroundMaterialBreach:
		return ViolationRequired
	default:
		return ViolationOptional
	}
}

const (
	NoticePeriod = 720 * time.Hour

	AppealWindow = retention.AppealPeriod

	MaterialBreachCure = 7 * 24 * time.Hour

	StoreRetireAfter = 720 * time.Hour
)

const (
	AppealWindowHours     = int32(AppealWindow / time.Hour)
	StoreRetireAfterHours = int32(StoreRetireAfter / time.Hour)
)

type RiskGround string

const (
	RiskTransaction RiskGround = "TRANSACTION"

	RiskFoodSafety RiskGround = "FOOD_SAFETY"

	RiskFraud RiskGround = "FRAUD"

	RiskPersonalData RiskGround = "PERSONAL_DATA"

	RiskInfringement RiskGround = "INFRINGEMENT"

	RiskSecurity RiskGround = "SECURITY"

	RiskFulfillment RiskGround = "FULFILLMENT"

	RiskExternalOrder RiskGround = "EXTERNAL_ORDER"
)

func RiskGroundValues() []RiskGround {
	return []RiskGround{
		RiskTransaction, RiskFoodSafety, RiskFraud, RiskPersonalData, RiskInfringement, RiskSecurity, RiskFulfillment, RiskExternalOrder,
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

const MaxSourceModerationReports = 20

const MaxSourceReports = 20

type MeasureRequest struct {
	ID             uuid.UUID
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

	DecideDeadline *Deadline
}

type MeasureRevision struct {
	Revision          int32
	StatementToSeller string
	EndsAt            *time.Time
	Author            MeasureActor
	CreatedAt         time.Time
}

type MeasureSystemCause string

const (
	MeasureSystemCauseStoreClosed  MeasureSystemCause = "STORE_CLOSED"
	MeasureSystemCauseContentMatch MeasureSystemCause = "CONTENT_MATCH"
	MeasureSystemCauseMeasureEnded MeasureSystemCause = "MEASURE_ENDED"
)

type MeasureActor struct {
	AdminID     *int64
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
	return []MeasureSystemCause{MeasureSystemCauseStoreClosed, MeasureSystemCauseContentMatch, MeasureSystemCauseMeasureEnded}
}

func MeasureCreatorSystemCauseValues() []MeasureSystemCause {
	return []MeasureSystemCause{MeasureSystemCauseContentMatch}
}

func MeasureRevisionSystemCauseValues() []MeasureSystemCause {
	return []MeasureSystemCause{MeasureSystemCauseStoreClosed, MeasureSystemCauseContentMatch}
}

type GovernanceNote struct {
	ID             uuid.UUID
	AdminID        int64
	Body           string
	SeverityChange *SeverityChange
	CreatedAt      time.Time
}

type SeverityChange struct{ From, To Severity }

type EffectiveMeasure struct {
	MeasureID         uuid.UUID
	Kind              MeasureKind
	TerminationGround *TerminationGround
	Basis             Basis
	RiskGround        *RiskGround
}

type RestrictionKind string

const (
	RestrictionSuspended RestrictionKind = "SUSPENDED"

	RestrictionTerminated RestrictionKind = "TERMINATED"
)

func RestrictionKindValues() []RestrictionKind {
	return []RestrictionKind{RestrictionSuspended, RestrictionTerminated}
}

func (k RestrictionKind) MeasureKind() MeasureKind {
	switch k {
	case RestrictionSuspended:
		return MeasureSuspension
	case RestrictionTerminated:
		return MeasureTermination
	}
	panic("seller/model：不認得的限制種類 " + string(k))
}

type RestrictionSource string

const RestrictionFromMeasure RestrictionSource = "MEASURE"

func RestrictionSourceValues() []RestrictionSource {
	return []RestrictionSource{RestrictionFromMeasure}
}

type Measure struct {
	ID                          uuid.UUID
	AccountID, StoreID          int64
	Kind                        MeasureKind
	Basis                       Basis
	RiskGround                  *RiskGround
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
	RevokedCascadeFromMeasureID *uuid.UUID
	StatementToSeller           string
	StartsAt                    time.Time
	EndsAt                      *time.Time
	TerminationGround           *TerminationGround
	DerivedFromMeasureID        *uuid.UUID
	CancelUnshippedOrders       bool
	Derivation                  *MeasureDerivation
	State                       MeasureState
	ReadAt                      time.Time

	ReviewDeadline *Deadline

	StoreName string
	Findings  []Violation

	Contents  []MeasureContent
	Requests  []MeasureRequest
	Revisions []MeasureRevision

	LinkedAccounts []LinkedAccount
}

type LinkedIdentity string

const (
	LinkedUBN LinkedIdentity = "UBN"

	LinkedBankAccount LinkedIdentity = "BANK_ACCOUNT"
)

func LinkedIdentityValues() []LinkedIdentity {
	return []LinkedIdentity{LinkedUBN, LinkedBankAccount}
}

func (i LinkedIdentity) CountsAsGround() bool { return i != LinkedBankAccount }

type LinkedHit struct {
	AccountID int64
	Identity  LinkedIdentity
}

type LinkedAccount struct {
	AccountID, StoreID, StoreCode int64
	Matched                       LinkedIdentity
	LinkedMeasureID               *uuid.UUID
	CanCreateLinkedTermination    bool

	TerminationEffect *TerminationEffect

	SharedBankAccountPending bool
	ReviewedAt               *time.Time
}

type MarkLinkedAccountReviewedInput struct {
	MeasureID uuid.UUID
	AccountID int64
	AdminID   int64
}

type TerminationTarget struct {
	Closed, LatestOfAccount bool
}

func (t TerminationTarget) AllowsMeasure() bool { return !t.Closed }

type TerminationBlock string

const (
	TerminationBlockStoreClosed TerminationBlock = "STORE_CLOSED"

	TerminationBlockStoreSuperseded TerminationBlock = "STORE_SUPERSEDED"
)

func (t TerminationTarget) BlockFor(g TerminationGround) TerminationBlock {
	switch {
	case !t.Closed:
		return ""
	case g == GroundNotice:
		return TerminationBlockStoreClosed
	case !t.LatestOfAccount:
		return TerminationBlockStoreSuperseded
	}
	return ""
}

func AvailableTerminationGrounds(t TerminationTarget) []TerminationGround {
	var out []TerminationGround
	for _, g := range TerminationGroundValues() {
		if g != GroundLinkedAccount && t.BlockFor(g) == "" {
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
	Ground    *TerminationGround
	AccountID int64
}

func LinkedSourceOf(status, kind string, ground *string, accountID int64) LinkedSource {
	src := LinkedSource{Status: MeasureStatus(status), Kind: MeasureKind(kind), AccountID: accountID}
	if ground != nil {
		g := TerminationGround(*ground)
		src.Ground = &g
	}
	return src
}

func (s LinkedSource) BlockFor(targetAccountID int64) LinkedSourceBlock {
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

func CanCreateLinkedTermination(source LinkedSource, targetAccountID int64, groundHit, alreadyLinked bool, target TerminationTarget) bool {
	return groundHit && source.BlockFor(targetAccountID) == "" && !alreadyLinked && target.BlockFor(GroundLinkedAccount) == ""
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
)

func MeasureActionUnavailableReasonValues() []MeasureActionUnavailableReason {
	return []MeasureActionUnavailableReason{
		ActionReasonRevoked, ActionReasonNotActive, ActionReasonKindHasNoEndTime, ActionReasonTerminationRecreate,
		ActionReasonRequestPendingFrozen, ActionReasonAppealPending, ActionReasonViolationBasis, ActionReasonRemediationPending,
		ActionReasonContentTakedownRevokeOnly,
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
	}
	return uitext.Message{}
}

func (m Measure) frozenByRequest() bool { return m.Appeal() != nil || m.PendingRemediation() != nil }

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
	if pending := m.Pending(); pending != nil && pending.Kind == RequestKindAppeal {
		out = append(out, ActionReasonAppealPending)
	}
	return out
}

func (m Measure) CanRevoke() bool { return len(m.RevokeUnavailableReasons()) == 0 }

func (m Measure) CanRevokeFindings() bool {
	if m.Basis != BasisViolation {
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

func (m Measure) AppealDeadline() *time.Time {
	if m.Kind != MeasureTermination {
		return nil
	}
	d := m.StartsAt.Add(AppealWindow)
	return &d
}

func (m Measure) AppealUnavailableReasons() []AppealUnavailableReason {
	var out []AppealUnavailableReason
	if m.Status != MeasureStatusEnforced {
		out = append(out, AppealReasonRevoked)
	}
	if m.Appeal() != nil {
		out = append(out, AppealReasonAlreadyAppealed)
	}
	if d := m.AppealDeadline(); d != nil && !m.ReadAt.Before(*d) {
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
	Category        policy.Category
	Severity        Severity
	SourceReportIDs []uuid.UUID

	SourceAuthorityOrderIDs []uuid.UUID

	SourceModerationReportIDs []uuid.UUID
}

type RiskBasis struct{ Ground RiskGround }

type CreateMeasureInput struct {
	AdminID           int64
	RequestID         *uuid.UUID
	StoreID           int64
	Kind              MeasureKind
	StatementToSeller string
	EndsAt            *time.Time
	ReviewBy          *time.Time
	Note              string
	Violation         *ViolationBasis
	Risk              *RiskBasis

	SourceCaseID *uuid.UUID

	SourceAuthorityOrderID *uuid.UUID

	Termination *TerminationBasis

	Takedown             *ContentTakedown
	DerivedFromMeasureID *uuid.UUID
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
	ID               uuid.UUID
	MatchEventID     uuid.UUID
	Version          int64
	Status           MatchReviewStatus
	StoreID          int64
	StoreName        string
	AccountID        int64
	SourceMeasureID  uuid.UUID
	EntryMeasureID   uuid.UUID
	EntryContentKind contentkind.Kind
	EntryContentID   uuid.UUID
	ContentKind      contentkind.Kind
	ContentID        uuid.UUID
	MeasureID        *uuid.UUID
	EvidenceRef      *EvidenceSnapshotRef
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

type MatchReviewOpened struct {
	EventID           uuid.UUID
	OccurredAt        time.Time
	ReviewID          uuid.UUID
	StoreID           int64
	AccountID         int64
	Content           ContentRef
	MeasureID         *uuid.UUID
	EvidenceSnapshots map[ContentRef]EvidenceSnapshotRef
	Reopened          bool
}

func CompareContentNotice(a, b ContentRef) int {
	return cmp.Or(cmp.Compare(contentNoticeRank(a.Kind), contentNoticeRank(b.Kind)), a.ID.Compare(b.ID))
}

func contentNoticeRank(kind ContentKind) int {
	if kind == ContentProduct {
		return 0
	}
	return 1
}

type MatchReviewClosed struct {
	EventID     uuid.UUID
	OccurredAt  time.Time
	ReviewID    uuid.UUID
	StoreID     int64
	AccountID   int64
	Content     ContentRef
	Status      MatchReviewStatus
	MeasureID   *uuid.UUID
	EvidenceRef *EvidenceSnapshotRef
}

type ContentReleased struct {
	EventID       uuid.UUID
	OccurredAt    time.Time
	Measures      []MeasureRevoked
	ReviewsClosed []MatchReviewClosed
	ReviewsOpened []MatchReviewOpened
}

type AssessRepostAction string

const (
	AssessActionNone          AssessRepostAction = "NONE"
	AssessActionAutoTakedown  AssessRepostAction = "AUTO_TAKEDOWN"
	AssessActionPendingReview AssessRepostAction = "PENDING_REVIEW"
)

type AssessRepostInput struct {
	StoreID      int64
	Content      ContentRef
	EvidenceRef  *EvidenceSnapshotRef
	Candidate    contentmatch.Candidate
	PDQDistance  int16
	TitleJaccard float64
}

type AssessRepostResult struct {
	Action  AssessRepostAction
	Measure *Measure
	Review  *MatchReview
}

type ResolveMatchReviewInput struct {
	Actor           adminaudit.Actor
	ReviewID        uuid.UUID
	ExpectedVersion int64
	Decision        MatchReviewDecision
	Category        policy.Category
	Severity        Severity
	Statement       string
	Note            string
}

type ResolveMatchReviewResult struct {
	Review  MatchReview
	Measure *Measure
}

type CreateContentMatchMeasureInput struct {
	MatchEventID         uuid.UUID
	StoreID              int64
	StatementToSeller    string
	DerivedFromMeasureID uuid.UUID
	Takedown             ContentTakedown
}

type ContentTakedown struct{ Contents []TakedownContent }

type TerminationBasis struct {
	Ground                TerminationGround
	Violation             *ViolationBasis
	SourceMeasureID       *uuid.UUID
	CancelUnshippedOrders *bool
}

func (t TerminationBasis) CancelsUnshippedOrders(sourceCancels bool) bool {
	switch {
	case t.CancelUnshippedOrders != nil:
		return *t.CancelUnshippedOrders
	case t.Ground == GroundLinkedAccount:
		return sourceCancels
	}
	return slices.Contains([]TerminationGround{GroundFraud, GroundFoodSafetyIncident, GroundPlatformSecurity, GroundLicenseRevoked}, t.Ground)
}

type CreateMeasureResult struct {
	Measure  Measure
	Replayed bool
}

type UpdateMeasureInput struct {
	MeasureID         uuid.UUID
	AdminID           int64
	ExpectedVersion   int64
	StatementToSeller *string
	ChangeEndsAt      bool
	EndsAt            *time.Time
}

type EndMeasureInput struct {
	MeasureID       uuid.UUID
	AdminID         int64
	ExpectedVersion int64
}

type RevokeMeasureInput struct {
	MeasureID       uuid.UUID
	AdminID         int64
	Revoker         MeasureActor
	ExpectedVersion int64
	Reason          RevokeReason
	RevokeFindings  bool
}

type ScheduleReviewInput struct {
	MeasureID       uuid.UUID
	AdminID         int64
	ExpectedVersion int64
	ReviewBy        time.Time
	Note            string
}

type SubmitAppealInput struct {
	AccountID       int64
	MeasureID       uuid.UUID
	ExpectedVersion int64
	Reason          string
	EvidenceTokens  []string
}

type DecideAppealInput struct {
	MeasureID       uuid.UUID
	AdminID         int64
	ExpectedVersion int64
	Outcome         RequestState
	Reason          string
	RevokeFindings  bool
}

type RequestRemediationInput struct {
	AccountID       int64
	MeasureID       uuid.UUID
	ExpectedVersion int64
	Reason          string
	EvidenceTokens  []string
}

type DecideRemediationInput struct {
	MeasureID       uuid.UUID
	AdminID         int64
	ExpectedVersion int64
	Outcome         RequestState
	Reason          string
}

type CreateMeasureNoteInput struct {
	MeasureID uuid.UUID
	AdminID   int64
	Body      string
}

type CreateCaseNoteInput struct {
	CaseID  uuid.UUID
	AdminID int64
	Body    string
}

type NoteCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

func (c NoteCursor) Valid() bool { return c.ID != uuid.Nil() && !c.CreatedAt.IsZero() }

type MeasureNoteListInput struct {
	MeasureID uuid.UUID
	PageSize  int32
	After     *NoteCursor
}

type CaseNoteListInput struct {
	CaseID   uuid.UUID
	PageSize int32
	After    *NoteCursor
}

type NotePage struct {
	Items []GovernanceNote
	Next  *NoteCursor
}

type MeasureCursor struct {
	SortAt time.Time
	ID     uuid.UUID
}

func (c MeasureCursor) Valid() bool { return c.ID != uuid.Nil() && !c.SortAt.IsZero() }

type AdminMeasureListInput struct {
	StoreID, AccountID int64
	State              *MeasureState
	Basis              *Basis
	RequestState       *RequestState
	RequestKind        *RequestKind
	ReviewDue          bool

	SourceCaseID, SourceReportID *uuid.UUID

	SourceAuthorityOrderID *uuid.UUID
	PageSize               int32
	After                  *MeasureCursor
}

type AccountMeasureListInput struct {
	AccountID int64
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
	MeasureID            uuid.UUID
	DerivedFromMeasureID *uuid.UUID
	StoreID, AccountID   int64
	Kind                 MeasureKind
	Basis                Basis
	PrimaryCategory      policy.Category
	RiskGround           *RiskGround
	TerminationGround    *TerminationGround
	StartsAt             time.Time
	EndsAt               *time.Time

	Contents          []ContentRef
	EvidenceSnapshots map[ContentRef]EvidenceSnapshotRef
}

type MeasureRevised struct {
	OccurredAt         time.Time
	EventID            uuid.UUID
	MeasureID          uuid.UUID
	StoreID, AccountID int64
	Revision           int32
	EndsAt             *time.Time
}

type MeasureEnded struct {
	OccurredAt         time.Time
	EventID            uuid.UUID
	MeasureID          uuid.UUID
	StoreID, AccountID int64

	RequestID uuid.UUID
}

type MeasureRevoked struct {
	OccurredAt         time.Time
	EventID            uuid.UUID
	MeasureID          uuid.UUID
	StoreID, AccountID int64
	Reason             RevokeReason

	Contents          []ContentRef
	EvidenceSnapshots map[ContentRef]EvidenceSnapshotRef
}

type MeasureRequestSubmitted struct {
	OccurredAt         time.Time
	EventID            uuid.UUID
	MeasureID          uuid.UUID
	RequestID          uuid.UUID
	Kind               RequestKind
	StoreID, AccountID int64
}

type MeasureRequestDecided struct {
	OccurredAt         time.Time
	EventID            uuid.UUID
	MeasureID          uuid.UUID
	RequestID          uuid.UUID
	Kind               RequestKind
	StoreID, AccountID int64
	Outcome            RequestState
}

type MeasureRequestClosed struct {
	OccurredAt         time.Time
	EventID            uuid.UUID
	MeasureID          uuid.UUID
	RequestID          uuid.UUID
	Kind               RequestKind
	Cause              RequestCloseCause
	StoreID, AccountID int64
}

type StoreMeasures struct {
	Store  Store
	Active []Measure

	Terminations []TerminationEffect

	CreateMeasure []StoreActionUnavailableReason
}
