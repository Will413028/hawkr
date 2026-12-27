package moderation

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/handle"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
)

type MeasureBasis = seller.MeasureBasis

type TerminationGround = seller.TerminationGround

type LinkedIdentity = seller.LinkedIdentity

type FileContent = seller.FileContent

type Severity = sanction.Severity

type StoreOutcome = sanction.Outcome

type StoreDecision = sanction.Decision

type CaseCloseReason = sanction.CaseCloseReason

type ReportState = sanction.ReportState

type StoreCaseState = sanction.CaseState

type ReportBlock = sanction.ReportBlock

type CaseBlock = sanction.CaseBlock

type CaseAction = sanction.CaseAction

type InquiryKind = sanction.InquiryKind

type InquiryReplyChannel = sanction.InquiryReplyChannel

type InquiryWithdrawCause = sanction.InquiryWithdrawCause

type InquiryState = sanction.InquiryState

type InquiryBlock = sanction.InquiryBlock

type ViolationStatus = sanction.ViolationStatus

type RevokeReason = sanction.RevokeReason

type EvidenceKind = sanction.EvidenceKind

type MeasureKind = sanction.MeasureKind

type MeasureDerivation = sanction.MeasureDerivation

type AutomatedDecision = sanction.AutomatedDecision

type MeasureStatus = sanction.MeasureStatus

type MatchReviewStatus = sanction.MatchReviewStatus

type MatchReviewDecision = sanction.MatchReviewDecision

type MatchReview = sanction.MatchReview

type AssessRepostInput = sanction.AssessRepostInput

type AssessRepostAction = sanction.AssessRepostAction

type AssessRepostResult = sanction.AssessRepostResult

type ResolveMatchReviewInput = sanction.ResolveMatchReviewInput

type ResolveMatchReviewResult = sanction.ResolveMatchReviewResult

type MeasureState = sanction.MeasureState

type RequestKind = sanction.RequestKind

type RequestState = sanction.RequestState

type RequestCloseCause = sanction.RequestCloseCause

type RemediationUnavailableReason = sanction.RemediationUnavailableReason

type AppealUnavailableReason = sanction.AppealUnavailableReason

type AppealUnavailability = sanction.AppealUnavailability

type RemediationUnavailability = sanction.RemediationUnavailability

type MeasureActionUnavailableReason = sanction.MeasureActionUnavailableReason

type MeasureAction = sanction.MeasureAction

var ErrCalendarCoverage = sanction.ErrCalendarCoverage

const (
	SeverityLow                      = sanction.SeverityLow
	SeverityMedium                   = sanction.SeverityMedium
	SeverityHigh                     = sanction.SeverityHigh
	SeverityCritical                 = sanction.SeverityCritical
	OutcomeActionTaken               = sanction.OutcomeActionTaken
	StoreOutcomeNoViolation          = sanction.OutcomeNoViolation
	OutcomeInsufficient              = sanction.OutcomeInsufficient
	OutcomeDuplicate                 = sanction.OutcomeDuplicate
	OutcomeAbusive                   = sanction.OutcomeAbusive
	DecisionActionTaken              = sanction.DecisionActionTaken
	DecisionNoAction                 = sanction.DecisionNoAction
	CaseClosedDecided                = sanction.CaseClosedDecided
	CaseClosedNoReports              = sanction.CaseClosedNoReports
	ReportStateAwaitingTriage        = sanction.ReportStateAwaitingTriage
	ReportStateInCase                = sanction.ReportStateInCase
	ReportStateResolved              = sanction.ReportStateResolved
	CaseStateOpen                    = sanction.CaseStateOpen
	CaseStateClosed                  = sanction.CaseStateClosed
	ReportBlockResolved              = sanction.ReportBlockResolved
	ReportBlockAlreadyTriaged        = sanction.ReportBlockAlreadyTriaged
	ReportBlockNeedsCase             = sanction.ReportBlockNeedsCase
	ReportBlockNoActionBasis         = sanction.ReportBlockNoActionBasis
	ReportBlockNotInOpenCase         = sanction.ReportBlockNotInOpenCase
	ReportBlockFindingSource         = sanction.ReportBlockFindingSource
	ReportBlockLastReportWithMeasure = sanction.ReportBlockLastReportWithMeasure
	ReportBlockNegated               = sanction.ReportBlockNegated
	ReportBlockStoreClosed           = sanction.ReportBlockStoreClosed
	CaseBlockClosed                  = sanction.CaseBlockClosed
	CaseBlockNoActionBasis           = sanction.CaseBlockNoActionBasis
	CaseBlockUnrevokedMeasureExists  = sanction.CaseBlockUnrevokedMeasureExists
	CaseBlockReportActionTaken       = sanction.CaseBlockReportActionTaken
	CaseBlockStoreClosed             = sanction.CaseBlockStoreClosed
	CaseBlockInquiryOpen             = sanction.CaseBlockInquiryOpen
	CaseBlockStorePurged             = sanction.CaseBlockStorePurged
	InquiryKindRecords               = sanction.InquiryKindRecords
	InquiryKindExplanation           = sanction.InquiryKindExplanation
	InquiryChannelPhone              = sanction.InquiryChannelPhone
	InquiryChannelEmail              = sanction.InquiryChannelEmail
	InquiryChannelMessaging          = sanction.InquiryChannelMessaging
	InquiryChannelOther              = sanction.InquiryChannelOther
	InquiryChannelSellerCenter       = sanction.InquiryChannelSellerCenter
	InquiryWithdrawAdmin             = sanction.InquiryWithdrawAdmin
	InquiryWithdrawCaseClosed        = sanction.InquiryWithdrawCaseClosed
	InquiryStateOpen                 = sanction.InquiryStateOpen
	InquiryStateReplied              = sanction.InquiryStateReplied
	InquiryStateWithdrawn            = sanction.InquiryStateWithdrawn
	InquiryBlockWithdrawn            = sanction.InquiryBlockWithdrawn
	InquiryBlockReplied              = sanction.InquiryBlockReplied
	CaseActionDecide                 = sanction.CaseActionDecide
	CaseActionChangeSeverity         = sanction.CaseActionChangeSeverity
	CaseActionLinkMeasure            = sanction.CaseActionLinkMeasure
	CaseActionCreateMeasure          = sanction.CaseActionCreateMeasure
	CaseActionCreateInquiry          = sanction.CaseActionCreateInquiry
	ViolationStatusEnforced          = sanction.ViolationStatusEnforced
	ViolationStatusRevoked           = sanction.ViolationStatusRevoked
	RevokeAppealAccepted             = sanction.RevokeAppealAccepted
	RevokeAdminCorrection            = sanction.RevokeAdminCorrection
	RevokeExternalDecision           = sanction.RevokeExternalDecision
	RevokeOther                      = sanction.RevokeOther
	RevokeCascaded                   = sanction.RevokeCascaded
	EvidenceReport                   = sanction.EvidenceReport
	EvidenceRequest                  = sanction.EvidenceRequest
	EvidenceInquiry                  = sanction.EvidenceInquiry
	MeasureWarning                   = sanction.MeasureWarning
	MeasureSuspension                = sanction.MeasureSuspension
	MeasureTermination               = sanction.MeasureTermination
	MeasureContentTakedown           = sanction.MeasureContentTakedown
	MeasureDerivationLinkedAccount   = sanction.MeasureDerivationLinkedAccount
	MeasureDerivationContentMatch    = sanction.MeasureDerivationContentMatch
	AutomatedDecisionFully           = sanction.AutomatedDecisionFully
	AutomatedDecisionPartially       = sanction.AutomatedDecisionPartially
	AutomatedDecisionNot             = sanction.AutomatedDecisionNot
	ExcerptRunes                     = sanction.ExcerptRunes
	MaxTakedownContents              = sanction.MaxTakedownContents
	SnapshotCaptured                 = sanction.SnapshotCaptured
	SnapshotCleared                  = sanction.SnapshotCleared
	SnapshotOwnerHeld                = sanction.SnapshotOwnerHeld
	BasisViolation                   = sanction.BasisViolation
	BasisRisk                        = sanction.BasisRisk
	BasisContract                    = sanction.BasisContract
	MatchReviewOpen                  = sanction.MatchReviewOpen
	MatchReviewReleased              = sanction.MatchReviewReleased
	MatchReviewConfirmed             = sanction.MatchReviewConfirmed
	MatchReviewVoided                = sanction.MatchReviewVoided
	MatchReviewConfirm               = sanction.MatchReviewConfirm
	MatchReviewRelease               = sanction.MatchReviewRelease
	AssessActionNone                 = sanction.AssessActionNone
	AssessActionAutoTakedown         = sanction.AssessActionAutoTakedown
	AssessActionPendingReview        = sanction.AssessActionPendingReview
	AppealReasonRevoked              = sanction.AppealReasonRevoked
	AppealReasonAlreadyAppealed      = sanction.AppealReasonAlreadyAppealed
	AppealReasonWindowEnded          = sanction.AppealReasonWindowEnded
	AppealReasonRequestPending       = sanction.AppealReasonRequestPending
	MeasureSystemCauseStoreClosed    = sanction.MeasureSystemCauseStoreClosed
	MeasureSystemCauseContentMatch   = sanction.MeasureSystemCauseContentMatch
	MeasureSystemCauseMeasureEnded   = sanction.MeasureSystemCauseMeasureEnded
	MeasureSystemCauseAccountDeleted = sanction.MeasureSystemCauseAccountDeleted
	MeasureStatusEnforced            = sanction.MeasureStatusEnforced
	MeasureStatusRevoked             = sanction.MeasureStatusRevoked
	StateIssued                      = sanction.StateIssued
	StateActive                      = sanction.StateActive
	StateEnded                       = sanction.StateEnded
	StateRevoked                     = sanction.StateRevoked
	StateScheduled                   = sanction.StateScheduled
	RequestKindAppeal                = sanction.RequestKindAppeal
	RequestKindRemediation           = sanction.RequestKindRemediation
	CloseCauseRevoked                = sanction.CloseCauseRevoked
	CloseCauseEnded                  = sanction.CloseCauseEnded
	RequestPending                   = sanction.RequestPending
	RequestAccepted                  = sanction.RequestAccepted
	RequestRejected                  = sanction.RequestRejected
	RequestClosed                    = sanction.RequestClosed
	ReasonRemediationPending         = sanction.ReasonRemediationPending
	ReasonAppealPending              = sanction.ReasonAppealPending
	ReasonCooldown                   = sanction.ReasonCooldown
	ReasonNotRisk                    = sanction.ReasonNotRisk
	ReasonNotActive                  = sanction.ReasonNotActive
	MeasureActionUpdateStatement     = sanction.MeasureActionUpdateStatement
	MeasureActionExtend              = sanction.MeasureActionExtend
	MeasureActionShorten             = sanction.MeasureActionShorten
	MeasureActionRevoke              = sanction.MeasureActionRevoke
	MeasureActionEnd                 = sanction.MeasureActionEnd
	ReportMaxPageSize                = sanction.ReportMaxPageSize
	MaxSupplements                   = sanction.MaxSupplements
	ReviewWindow                     = sanction.ReviewWindow
	NoticePeriod                     = sanction.NoticePeriod
	AppealWindow                     = sanction.AppealWindow
	InquiryDefaultDue                = sanction.InquiryDefaultDue
	InquiryMinDue                    = sanction.InquiryMinDue
	InquiryMaxDue                    = sanction.InquiryMaxDue
	MaxEvidence                      = sanction.MaxEvidence
)

func MatchReviewStatusValues() []MatchReviewStatus { return sanction.MatchReviewStatusValues() }

func MatchReviewDecisionValues() []MatchReviewDecision { return sanction.MatchReviewDecisionValues() }

func SeverityValues() []Severity { return sanction.SeverityValues() }

func OutcomeValues() []StoreOutcome { return sanction.OutcomeValues() }

func DecisionValues() []StoreDecision { return sanction.DecisionValues() }

func CaseCloseReasonValues() []CaseCloseReason { return sanction.CaseCloseReasonValues() }

func ReportStateValues() []ReportState { return sanction.ReportStateValues() }

func CaseStateValues() []StoreCaseState { return sanction.CaseStateValues() }

func ReportBlockValues() []ReportBlock { return sanction.ReportBlockValues() }

func CaseBlockValues() []CaseBlock { return sanction.CaseBlockValues() }

func InquiryKindValues() []InquiryKind { return sanction.InquiryKindValues() }

func InquiryReplyChannelValues() []InquiryReplyChannel { return sanction.InquiryReplyChannelValues() }

func InquiryWithdrawCauseValues() []InquiryWithdrawCause {
	return sanction.InquiryWithdrawCauseValues()
}

func InquiryStateValues() []InquiryState { return sanction.InquiryStateValues() }

func InquiryBlockValues() []InquiryBlock { return sanction.InquiryBlockValues() }

func ViolationStatusValues() []ViolationStatus { return sanction.ViolationStatusValues() }

func RevokeReasonValues() []RevokeReason { return sanction.RevokeReasonValues() }

func ManualRevokeReasonValues() []RevokeReason { return sanction.ManualRevokeReasonValues() }

func Excerpt(body string) string { return sanction.Excerpt(body) }

func SnapshotStateValues() []SnapshotState { return sanction.SnapshotStateValues() }

func MeasureKindValues() []MeasureKind { return sanction.MeasureKindValues() }

func StoredMeasureKindValues() []MeasureKind { return sanction.StoredMeasureKindValues() }

func BasisValues() []MeasureBasis { return sanction.BasisValues() }

func MeasureStateValues() []MeasureState { return sanction.MeasureStateValues() }

func RequestKindValues() []RequestKind { return sanction.RequestKindValues() }

func RequestStateValues() []RequestState { return sanction.RequestStateValues() }

func TerminationGroundValues() []TerminationGround { return sanction.TerminationGroundValues() }

func AppealUnavailableReasonValues() []AppealUnavailableReason {
	return sanction.AppealUnavailableReasonValues()
}

func MeasureActionUnavailableReasonValues() []MeasureActionUnavailableReason {
	return sanction.MeasureActionUnavailableReasonValues()
}

func MeasureActionValues() []MeasureAction { return sanction.MeasureActionValues() }

func ActionUnavailableText(reason MeasureActionUnavailableReason, action MeasureAction) uitext.Message {
	return sanction.ActionUnavailableText(reason, action)
}

func MeasureSystemCauseValues() []MeasureSystemCause { return sanction.MeasureSystemCauseValues() }

func MatchReviewSystemCauseValues() []MeasureSystemCause {
	return sanction.MatchReviewSystemCauseValues()
}

func MeasureCreatorSystemCauseValues() []MeasureSystemCause {
	return sanction.MeasureCreatorSystemCauseValues()
}

func MeasureRevisionSystemCauseValues() []MeasureSystemCause {
	return sanction.MeasureRevisionSystemCauseValues()
}

func LinkedIdentityValues() []LinkedIdentity { return sanction.LinkedIdentityValues() }

func RemediationUnavailableReasonValues() []RemediationUnavailableReason {
	return sanction.RemediationUnavailableReasonValues()
}

func RequestCloseCauseValues() []RequestCloseCause { return sanction.RequestCloseCauseValues() }

type (
	Evidence                       = sanction.Evidence
	ReadEvidenceInput              = sanction.ReadEvidenceInput
	CaseInquiry                    = sanction.CaseInquiry
	InquiryReply                   = sanction.InquiryReply
	InquiryWithdrawal              = sanction.InquiryWithdrawal
	InquiryAvailability            = sanction.InquiryAvailability
	AdminInquiry                   = sanction.AdminInquiry
	CreateCaseInquiryInput         = sanction.CreateCaseInquiryInput
	CreateCaseInquiryResult        = sanction.CreateCaseInquiryResult
	RecordCaseInquiryReplyInput    = sanction.RecordCaseInquiryReplyInput
	RecordCaseInquiryReplyResult   = sanction.RecordCaseInquiryReplyResult
	WithdrawCaseInquiryInput       = sanction.WithdrawCaseInquiryInput
	WithdrawCaseInquiryResult      = sanction.WithdrawCaseInquiryResult
	SellerInquiry                  = sanction.SellerInquiry
	SellerInquiryPage              = sanction.SellerInquiryPage
	AccountInquiryListInput        = sanction.AccountInquiryListInput
	ReplyToInquiryInput            = sanction.ReplyToInquiryInput
	InquiryCursor                  = sanction.InquiryCursor
	CaseInquiryListInput           = sanction.CaseInquiryListInput
	AdminInquiryPage               = sanction.AdminInquiryPage
	StoreReport                    = sanction.Report
	Supplement                     = sanction.Supplement
	StoreCase                      = sanction.Case
	ReportMove                     = sanction.ReportMove
	ReportFacts                    = sanction.ReportFacts
	CaseFacts                      = sanction.CaseFacts
	ReportAvailability             = sanction.ReportAvailability
	CaseAvailability               = sanction.CaseAvailability
	AdminReport                    = sanction.AdminReport
	TriageTarget                   = sanction.TriageTarget
	CaseTarget                     = sanction.CaseTarget
	JoinCase                       = sanction.JoinCase
	AdminCase                      = sanction.AdminCase
	SubmitReportInput              = sanction.SubmitReportInput
	SubmitReportResult             = sanction.SubmitReportResult
	TriageReportInput              = sanction.TriageReportInput
	MarkSupplementsSeenInput       = sanction.MarkSupplementsSeenInput
	ResolveReportInput             = sanction.ResolveReportInput
	MoveReportInput                = sanction.MoveReportInput
	MoveReportResult               = sanction.MoveReportResult
	DecideCaseInput                = sanction.DecideCaseInput
	ChangeCaseSeverityInput        = sanction.ChangeCaseSeverityInput
	StoreReportCursor              = sanction.ReportCursor
	ReportListInput                = sanction.ReportListInput
	AddSupplementInput             = sanction.AddSupplementInput
	BuyerReportListInput           = sanction.BuyerReportListInput
	StoreReportPage                = sanction.ReportPage
	AdminReportPage                = sanction.AdminReportPage
	StoreCaseCursor                = sanction.CaseCursor
	CaseListInput                  = sanction.CaseListInput
	AdminCasePage                  = sanction.AdminCasePage
	MeasureRequest                 = sanction.MeasureRequest
	Violation                      = sanction.Violation
	ViolationCursor                = sanction.ViolationCursor
	ViolationListInput             = sanction.ViolationListInput
	ViolationPage                  = sanction.ViolationPage
	Measure                        = sanction.Measure
	MeasureRevision                = sanction.MeasureRevision
	MeasureActor                   = sanction.MeasureActor
	MeasureSystemCause             = sanction.MeasureSystemCause
	GovernanceNote                 = sanction.GovernanceNote
	SeverityChange                 = sanction.SeverityChange
	NoteCursor                     = sanction.NoteCursor
	MeasureNoteListInput           = sanction.MeasureNoteListInput
	CaseNoteListInput              = sanction.CaseNoteListInput
	NotePage                       = sanction.NotePage
	CreateMeasureNoteInput         = sanction.CreateMeasureNoteInput
	CreateCaseNoteInput            = sanction.CreateCaseNoteInput
	CreateMeasureInput             = sanction.CreateMeasureInput
	CreateContentMatchMeasureInput = sanction.CreateContentMatchMeasureInput
	CreateMeasureResult            = sanction.CreateMeasureResult
	ViolationBasis                 = sanction.ViolationBasis
	NewFinding                     = sanction.NewFinding
	RiskBasis                      = sanction.RiskBasis
	TerminationBasis               = sanction.TerminationBasis
	ContentTakedown                = sanction.ContentTakedown
	TakedownContent                = sanction.TakedownContent
	MeasureContent                 = sanction.MeasureContent
	SnapshotState                  = sanction.SnapshotState
	TerminationEffect              = sanction.TerminationEffect
	LinkedAccount                  = sanction.LinkedAccount
	MarkLinkedAccountReviewedInput = sanction.MarkLinkedAccountReviewedInput
	UpdateMeasureInput             = sanction.UpdateMeasureInput
	EndMeasureInput                = sanction.EndMeasureInput
	RevokeMeasureInput             = sanction.RevokeMeasureInput
	ScheduleReviewInput            = sanction.ScheduleReviewInput
	SubmitAppealInput              = sanction.SubmitAppealInput
	DecideAppealInput              = sanction.DecideAppealInput
	RequestRemediationInput        = sanction.RequestRemediationInput
	DecideRemediationInput         = sanction.DecideRemediationInput
	MeasureCursor                  = sanction.MeasureCursor
	AdminMeasureListInput          = sanction.AdminMeasureListInput
	AccountMeasureListInput        = sanction.AccountMeasureListInput
	MeasurePage                    = sanction.MeasurePage
	StoreMeasures                  = sanction.StoreMeasures
)

func (m *Module) SubmitStoreReport(ctx context.Context, in SubmitReportInput) (SubmitReportResult, error) {
	if in.StoreID > 0 {
		cards, err := m.d.Seller.StoreCards(ctx, []int64{in.StoreID})
		if err != nil {
			return SubmitReportResult{}, err
		}
		if len(cards) == 0 {
			return SubmitReportResult{}, seller.ErrStoreNotFound(ctx)
		}
	}
	return m.governance.Submit(ctx, in)
}

func (m *Module) TriageReport(ctx context.Context, in TriageReportInput) (AdminReport, error) {
	return m.governance.Triage(ctx, in)
}

func (m *Module) MarkReportSupplementsSeen(ctx context.Context, in MarkSupplementsSeenInput) (AdminReport, error) {
	return m.governance.MarkSupplementsSeen(ctx, in)
}

func (m *Module) ResolveReport(ctx context.Context, in ResolveReportInput) (AdminReport, error) {
	return m.governance.Resolve(ctx, in)
}

func (m *Module) MoveReport(ctx context.Context, in MoveReportInput) (MoveReportResult, error) {
	return m.governance.Move(ctx, in)
}

func (m *Module) DecideStoreCase(ctx context.Context, in DecideCaseInput) (AdminCase, error) {
	return m.governance.Decide(ctx, in)
}

func (m *Module) ChangeCaseSeverity(ctx context.Context, in ChangeCaseSeverityInput) (AdminCase, error) {
	return m.governance.ChangeSeverity(ctx, in)
}

func (m *Module) CreateCaseInquiry(ctx context.Context, in CreateCaseInquiryInput) (CreateCaseInquiryResult, error) {
	return m.governance.CreateInquiry(ctx, in)
}

func (m *Module) RecordCaseInquiryReply(ctx context.Context, in RecordCaseInquiryReplyInput) (RecordCaseInquiryReplyResult, error) {
	return m.governance.RecordInquiryReply(ctx, in)
}

func (m *Module) WithdrawCaseInquiry(ctx context.Context, in WithdrawCaseInquiryInput) (WithdrawCaseInquiryResult, error) {
	return m.governance.WithdrawInquiry(ctx, in)
}

func (m *Module) CaseInquiries(ctx context.Context, in CaseInquiryListInput) (AdminInquiryPage, error) {
	return m.governance.Inquiries(ctx, in)
}

func (m *Module) AccountInquiries(ctx context.Context, in AccountInquiryListInput) (SellerInquiryPage, error) {
	return m.governance.AccountInquiries(ctx, in)
}

func (m *Module) AccountInquiry(ctx context.Context, accountID int64, inquiryID uuid.UUID) (SellerInquiry, error) {
	return m.governance.AccountInquiry(ctx, accountID, inquiryID)
}

func (m *Module) ReplyToInquiry(ctx context.Context, in ReplyToInquiryInput) (SellerInquiry, error) {
	return m.governance.ReplyToInquiry(ctx, in)
}

func (m *Module) Report(ctx context.Context, reportID uuid.UUID) (AdminReport, error) {
	return m.governance.Report(ctx, reportID)
}

func (m *Module) StoreCase(ctx context.Context, caseID uuid.UUID) (AdminCase, error) {
	return m.governance.Case(ctx, caseID)
}

func (m *Module) AdminReports(ctx context.Context, in ReportListInput) (AdminReportPage, error) {
	return m.governance.AdminReports(ctx, in)
}

func (m *Module) AdminCases(ctx context.Context, in CaseListInput) (AdminCasePage, error) {
	return m.governance.AdminCases(ctx, in)
}

func (m *Module) BuyerReport(ctx context.Context, buyerID int64, reportID uuid.UUID) (StoreReport, error) {
	return m.governance.BuyerReport(ctx, buyerID, reportID)
}

func (m *Module) AddReportSupplement(ctx context.Context, in AddSupplementInput) (StoreReport, error) {
	return m.governance.AddSupplement(ctx, in)
}

func (m *Module) BuyerReports(ctx context.Context, in BuyerReportListInput) (StoreReportPage, error) {
	return m.governance.BuyerReports(ctx, in)
}

func (m *Module) CreateCaseNote(ctx context.Context, in CreateCaseNoteInput) (GovernanceNote, error) {
	return m.governance.CreateCaseNote(ctx, in)
}

func (m *Module) CaseNotes(ctx context.Context, in CaseNoteListInput) (NotePage, error) {
	return m.governance.CaseNotes(ctx, in)
}

func (m *Module) CreateMeasure(ctx context.Context, in CreateMeasureInput) (CreateMeasureResult, error) {
	if in.CaseID == nil {
		return m.measure.Create(ctx, in)
	}
	if err := m.requireCaseSubject(ctx, *in.CaseID, social.ActorStore, in.StoreID); err != nil {
		return CreateMeasureResult{}, err
	}
	return m.measure.CreateForCase(ctx, in, m.handle.LockCaseForMeasure(*in.CaseID))
}

func (m *Module) requireCaseSubject(ctx context.Context, caseID uuid.UUID, kind social.ActorKind, id int64) error {
	subject, err := m.handle.CaseSubject(ctx, caseID)
	if err != nil {
		return err
	}
	return handle.CheckCaseSubject(subject, kind, id)
}

func (m *Module) CreateMeasureInTx(ctx context.Context, in CreateMeasureInput) (CreateMeasureResult, error) {
	return m.measure.CreateInTx(ctx, in, nil)
}

func (m *Module) ActiveTakedownOfContent(ctx context.Context, ref contentkind.ContentRef) (*uuid.UUID, error) {
	return m.measure.ActiveTakedownOfContent(ctx, ref)
}

func ValidateContentRefs(field string, refs []contentkind.ContentRef) error {
	return sanction.ValidateContentRefs(field, refs)
}

func (m *Module) CreateMeasureNote(ctx context.Context, in CreateMeasureNoteInput) (GovernanceNote, error) {
	return m.measure.CreateNote(ctx, in)
}

func (m *Module) MeasureNotes(ctx context.Context, in MeasureNoteListInput) (NotePage, error) {
	return m.measure.Notes(ctx, in)
}

func (m *Module) CurrentMeasure(ctx context.Context, measureID uuid.UUID) (Measure, error) {
	if out, ok, err := m.buyers.View(ctx, measureID); err != nil || ok {
		return out, err
	}
	return m.measure.Current(ctx, measureID)
}

func (m *Module) UpdateMeasure(ctx context.Context, in UpdateMeasureInput) (Measure, error) {
	if current, ok, err := m.buyers.View(ctx, in.MeasureID); err != nil {
		return Measure{}, err
	} else if ok {
		return m.buyers.AdminUpdate(ctx, in, current)
	}
	return m.measure.Update(ctx, in)
}

func (m *Module) EndMeasure(ctx context.Context, in EndMeasureInput) (Measure, error) {
	return m.measure.End(ctx, in)
}

func (m *Module) RevokeMeasure(ctx context.Context, in RevokeMeasureInput) (Measure, error) {
	if _, ok, err := m.buyers.View(ctx, in.MeasureID); err != nil {
		return Measure{}, err
	} else if ok {
		return m.buyers.AdminRevoke(ctx, in)
	}
	return m.measure.Revoke(ctx, in)
}

func (m *Module) LockRepostParties(ctx context.Context, storeID int64, candidate contentmatch.Candidate) (bool, error) {
	return m.measure.LockRepostParties(ctx, storeID, candidate)
}

func (m *Module) AssessRepostInTx(ctx context.Context, in AssessRepostInput) (AssessRepostResult, error) {
	return m.measure.AssessRepostInTx(ctx, in)
}

func (m *Module) GetMatchReview(ctx context.Context, reviewID uuid.UUID) (MatchReview, error) {
	return m.measure.GetMatchReview(ctx, reviewID)
}

func (m *Module) ResolveMatchReview(ctx context.Context, in ResolveMatchReviewInput) (ResolveMatchReviewResult, error) {
	return m.measure.ResolveMatchReview(ctx, in)
}

func (m *Module) ScheduleMeasureReview(ctx context.Context, in ScheduleReviewInput) (Measure, error) {
	return m.measure.ScheduleReview(ctx, in)
}

func (m *Module) MarkLinkedAccountReviewed(ctx context.Context, in MarkLinkedAccountReviewedInput) error {
	return m.measure.MarkLinkedAccountReviewed(ctx, in)
}

func (m *Module) SubmitAppeal(ctx context.Context, in SubmitAppealInput) (Measure, error) {
	return m.measure.SubmitAppeal(ctx, in)
}

func (m *Module) DecideAppeal(ctx context.Context, in DecideAppealInput) (DecideAppealResult, error) {
	return m.decideAppeal(ctx, in)
}

func (m *Module) RequestRemediation(ctx context.Context, in RequestRemediationInput) (Measure, error) {
	return m.measure.RequestRemediation(ctx, in)
}

func (m *Module) DecideRemediation(ctx context.Context, in DecideRemediationInput) (Measure, error) {
	return m.measure.DecideRemediation(ctx, in)
}

func (m *Module) Measure(ctx context.Context, measureID uuid.UUID) (Measure, error) {
	if out, ok, err := m.buyers.View(ctx, measureID); err != nil || ok {
		return out, err
	}
	return m.measure.Measure(ctx, measureID)
}

func (m *Module) AccountMeasure(ctx context.Context, accountID int64, measureID uuid.UUID) (Measure, error) {
	return m.measure.AccountMeasure(ctx, accountID, measureID)
}

func (m *Module) AdminMeasures(ctx context.Context, in AdminMeasureListInput) (MeasurePage, error) {
	return m.measure.AdminMeasures(ctx, in)
}

func (m *Module) AccountMeasures(ctx context.Context, in AccountMeasureListInput) (MeasurePage, error) {
	return m.measure.AccountMeasures(ctx, in)
}

func (m *Module) StoreWithActiveMeasures(ctx context.Context, storeID int64) (StoreMeasures, error) {
	return m.measure.StoreWithActive(ctx, storeID)
}

func (m *Module) Violation(ctx context.Context, violationID uuid.UUID) (Violation, error) {
	return m.measure.Violation(ctx, violationID)
}

func (m *Module) AdminViolations(ctx context.Context, in ViolationListInput) (ViolationPage, error) {
	return m.measure.Violations(ctx, in)
}

func (m *Module) ReadEvidence(ctx context.Context, in ReadEvidenceInput) (FileContent, error) {
	return m.governance.ReadEvidence(ctx, in)
}
