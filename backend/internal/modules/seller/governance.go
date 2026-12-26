package seller

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
)

type Severity = model.Severity

type Outcome = model.Outcome

type Decision = model.Decision

type CaseCloseReason = model.CaseCloseReason

type ReportState = model.ReportState

type CaseState = model.CaseState

type ReportBlock = model.ReportBlock

type CaseBlock = model.CaseBlock

type CaseAction = model.CaseAction

type InquiryKind = model.InquiryKind

type InquiryReplyChannel = model.InquiryReplyChannel

type InquiryWithdrawCause = model.InquiryWithdrawCause

type InquiryState = model.InquiryState

type InquiryBlock = model.InquiryBlock

type ViolationStatus = model.ViolationStatus

type RevokeReason = model.RevokeReason

type EvidenceKind = model.EvidenceKind

type MeasureKind = model.MeasureKind

type ContentKind = model.ContentKind

type MeasureBasis = model.Basis

type MeasureDerivation = model.MeasureDerivation

type AutomatedDecision = model.AutomatedDecision

type RiskGround = model.RiskGround

type MeasureStatus = model.MeasureStatus

type MatchReviewStatus = model.MatchReviewStatus

type MatchReviewDecision = model.MatchReviewDecision

type MatchReview = model.MatchReview

type AssessRepostInput = model.AssessRepostInput

type AssessRepostAction = model.AssessRepostAction

type AssessRepostResult = model.AssessRepostResult

type ResolveMatchReviewInput = model.ResolveMatchReviewInput

type ResolveMatchReviewResult = model.ResolveMatchReviewResult

type MeasureState = model.MeasureState

type RequestKind = model.RequestKind

type RequestState = model.RequestState

type RequestCloseCause = model.RequestCloseCause

type RemediationUnavailableReason = model.RemediationUnavailableReason

type AppealUnavailableReason = model.AppealUnavailableReason

type AppealUnavailability = model.AppealUnavailability

type RemediationUnavailability = model.RemediationUnavailability

type MeasureActionUnavailableReason = model.MeasureActionUnavailableReason

type MeasureAction = model.MeasureAction

type TerminationGround = model.TerminationGround

type TerminationViolationRequirement = model.TerminationViolationRequirement

type LinkedIdentity = model.LinkedIdentity

var ErrCalendarCoverage = model.ErrCalendarCoverage

const (
	SeverityLow                      = model.SeverityLow
	SeverityMedium                   = model.SeverityMedium
	SeverityHigh                     = model.SeverityHigh
	SeverityCritical                 = model.SeverityCritical
	OutcomeActionTaken               = model.OutcomeActionTaken
	OutcomeNoViolation               = model.OutcomeNoViolation
	OutcomeInsufficient              = model.OutcomeInsufficient
	OutcomeDuplicate                 = model.OutcomeDuplicate
	OutcomeAbusive                   = model.OutcomeAbusive
	DecisionActionTaken              = model.DecisionActionTaken
	DecisionNoAction                 = model.DecisionNoAction
	CaseClosedDecided                = model.CaseClosedDecided
	CaseClosedNoReports              = model.CaseClosedNoReports
	ReportStateAwaitingTriage        = model.ReportStateAwaitingTriage
	ReportStateInCase                = model.ReportStateInCase
	ReportStateResolved              = model.ReportStateResolved
	CaseStateOpen                    = model.CaseStateOpen
	CaseStateClosed                  = model.CaseStateClosed
	ReportBlockResolved              = model.ReportBlockResolved
	ReportBlockAlreadyTriaged        = model.ReportBlockAlreadyTriaged
	ReportBlockNeedsCase             = model.ReportBlockNeedsCase
	ReportBlockNoActionBasis         = model.ReportBlockNoActionBasis
	ReportBlockNotInOpenCase         = model.ReportBlockNotInOpenCase
	ReportBlockFindingSource         = model.ReportBlockFindingSource
	ReportBlockLastReportWithMeasure = model.ReportBlockLastReportWithMeasure
	ReportBlockNegated               = model.ReportBlockNegated
	ReportBlockStoreClosed           = model.ReportBlockStoreClosed
	CaseBlockClosed                  = model.CaseBlockClosed
	CaseBlockNoActionBasis           = model.CaseBlockNoActionBasis
	CaseBlockUnrevokedMeasureExists  = model.CaseBlockUnrevokedMeasureExists
	CaseBlockReportActionTaken       = model.CaseBlockReportActionTaken
	CaseBlockStoreClosed             = model.CaseBlockStoreClosed
	CaseBlockInquiryOpen             = model.CaseBlockInquiryOpen
	CaseBlockStorePurged             = model.CaseBlockStorePurged
	InquiryKindRecords               = model.InquiryKindRecords
	InquiryKindExplanation           = model.InquiryKindExplanation
	InquiryChannelPhone              = model.InquiryChannelPhone
	InquiryChannelEmail              = model.InquiryChannelEmail
	InquiryChannelMessaging          = model.InquiryChannelMessaging
	InquiryChannelOther              = model.InquiryChannelOther
	InquiryChannelSellerCenter       = model.InquiryChannelSellerCenter
	InquiryWithdrawAdmin             = model.InquiryWithdrawAdmin
	InquiryWithdrawCaseClosed        = model.InquiryWithdrawCaseClosed
	InquiryStateOpen                 = model.InquiryStateOpen
	InquiryStateReplied              = model.InquiryStateReplied
	InquiryStateWithdrawn            = model.InquiryStateWithdrawn
	InquiryBlockWithdrawn            = model.InquiryBlockWithdrawn
	InquiryBlockReplied              = model.InquiryBlockReplied
	CaseActionDecide                 = model.CaseActionDecide
	CaseActionChangeSeverity         = model.CaseActionChangeSeverity
	CaseActionLinkMeasure            = model.CaseActionLinkMeasure
	CaseActionCreateMeasure          = model.CaseActionCreateMeasure
	CaseActionCreateInquiry          = model.CaseActionCreateInquiry
	ViolationStatusEnforced          = model.ViolationStatusEnforced
	ViolationStatusRevoked           = model.ViolationStatusRevoked
	RevokeAppealAccepted             = model.RevokeAppealAccepted
	RevokeAdminCorrection            = model.RevokeAdminCorrection
	RevokeExternalDecision           = model.RevokeExternalDecision
	RevokeOther                      = model.RevokeOther
	RevokeCascaded                   = model.RevokeCascaded
	EvidenceReport                   = model.EvidenceReport
	EvidenceRequest                  = model.EvidenceRequest
	EvidenceInquiry                  = model.EvidenceInquiry
	MeasureWarning                   = model.MeasureWarning
	MeasureSuspension                = model.MeasureSuspension
	MeasureTermination               = model.MeasureTermination
	MeasureContentTakedown           = model.MeasureContentTakedown
	MeasureDerivationLinkedAccount   = model.MeasureDerivationLinkedAccount
	MeasureDerivationContentMatch    = model.MeasureDerivationContentMatch
	AutomatedDecisionFully           = model.AutomatedDecisionFully
	AutomatedDecisionPartially       = model.AutomatedDecisionPartially
	AutomatedDecisionNot             = model.AutomatedDecisionNot

	ExcerptRunes = model.ExcerptRunes

	MaxTakedownContents            = model.MaxTakedownContents
	SnapshotCaptured               = model.SnapshotCaptured
	SnapshotCleared                = model.SnapshotCleared
	SnapshotOwnerHeld              = model.SnapshotOwnerHeld
	ContentPost                    = model.ContentPost
	ContentComment                 = model.ContentComment
	ContentForumEntry              = model.ContentForumEntry
	ContentProduct                 = model.ContentProduct
	BasisViolation                 = model.BasisViolation
	BasisRisk                      = model.BasisRisk
	BasisContract                  = model.BasisContract
	MatchReviewOpen                = model.MatchReviewOpen
	MatchReviewReleased            = model.MatchReviewReleased
	MatchReviewConfirmed           = model.MatchReviewConfirmed
	MatchReviewVoided              = model.MatchReviewVoided
	MatchReviewConfirm             = model.MatchReviewConfirm
	MatchReviewRelease             = model.MatchReviewRelease
	AssessActionNone               = model.AssessActionNone
	AssessActionAutoTakedown       = model.AssessActionAutoTakedown
	AssessActionPendingReview      = model.AssessActionPendingReview
	GroundNotice                   = model.GroundNotice
	GroundMaterialBreach           = model.GroundMaterialBreach
	GroundCeasedBusiness           = model.GroundCeasedBusiness
	GroundDissolution              = model.GroundDissolution
	GroundBankruptcy               = model.GroundBankruptcy
	GroundLicenseRevoked           = model.GroundLicenseRevoked
	GroundFoodSafetyIncident       = model.GroundFoodSafetyIncident
	GroundFraud                    = model.GroundFraud
	GroundPlatformSecurity         = model.GroundPlatformSecurity
	GroundOtherSerious             = model.GroundOtherSerious
	GroundLinkedAccount            = model.GroundLinkedAccount
	AppealReasonRevoked            = model.AppealReasonRevoked
	AppealReasonAlreadyAppealed    = model.AppealReasonAlreadyAppealed
	AppealReasonWindowEnded        = model.AppealReasonWindowEnded
	AppealReasonRequestPending     = model.AppealReasonRequestPending
	MeasureSystemCauseStoreClosed  = model.MeasureSystemCauseStoreClosed
	MeasureSystemCauseContentMatch = model.MeasureSystemCauseContentMatch
	MeasureSystemCauseMeasureEnded = model.MeasureSystemCauseMeasureEnded
	LinkedUBN                      = model.LinkedUBN
	LinkedBankAccount              = model.LinkedBankAccount
	RiskTransaction                = model.RiskTransaction
	RiskFoodSafety                 = model.RiskFoodSafety
	RiskFraud                      = model.RiskFraud
	RiskPersonalData               = model.RiskPersonalData
	RiskInfringement               = model.RiskInfringement
	RiskSecurity                   = model.RiskSecurity
	RiskFulfillment                = model.RiskFulfillment
	RiskExternalOrder              = model.RiskExternalOrder
	MeasureStatusEnforced          = model.MeasureStatusEnforced
	MeasureStatusRevoked           = model.MeasureStatusRevoked
	StateIssued                    = model.StateIssued
	StateActive                    = model.StateActive
	StateEnded                     = model.StateEnded
	StateRevoked                   = model.StateRevoked
	StateScheduled                 = model.StateScheduled
	RequestKindAppeal              = model.RequestKindAppeal
	RequestKindRemediation         = model.RequestKindRemediation
	CloseCauseRevoked              = model.CloseCauseRevoked
	CloseCauseEnded                = model.CloseCauseEnded
	RequestPending                 = model.RequestPending
	RequestAccepted                = model.RequestAccepted
	RequestRejected                = model.RequestRejected
	RequestClosed                  = model.RequestClosed
	ReasonRemediationPending       = model.ReasonRemediationPending
	ReasonAppealPending            = model.ReasonAppealPending
	ReasonCooldown                 = model.ReasonCooldown
	ReasonNotRisk                  = model.ReasonNotRisk
	ReasonNotActive                = model.ReasonNotActive
	MeasureActionUpdateStatement   = model.MeasureActionUpdateStatement
	MeasureActionExtend            = model.MeasureActionExtend
	MeasureActionShorten           = model.MeasureActionShorten
	MeasureActionRevoke            = model.MeasureActionRevoke
	MeasureActionEnd               = model.MeasureActionEnd

	ReportMaxPageSize = model.ReportMaxPageSize

	MaxSupplements = model.MaxSupplements

	ReviewWindow = model.ReviewWindow

	NoticePeriod = model.NoticePeriod

	AppealWindow = model.AppealWindow

	MaterialBreachCure = model.MaterialBreachCure

	StoreRetireAfter = model.StoreRetireAfter

	InquiryDefaultDue = model.InquiryDefaultDue

	InquiryMinDue = model.InquiryMinDue
	InquiryMaxDue = model.InquiryMaxDue

	MaxEvidence = model.MaxEvidence
)

func MatchReviewStatusValues() []MatchReviewStatus { return model.MatchReviewStatusValues() }

func MatchReviewDecisionValues() []MatchReviewDecision { return model.MatchReviewDecisionValues() }

func SeverityValues() []Severity { return model.SeverityValues() }

func OutcomeValues() []Outcome { return model.OutcomeValues() }

func DecisionValues() []Decision { return model.DecisionValues() }

func CaseCloseReasonValues() []CaseCloseReason { return model.CaseCloseReasonValues() }

func ReportStateValues() []ReportState { return model.ReportStateValues() }

func CaseStateValues() []CaseState { return model.CaseStateValues() }

func ReportBlockValues() []ReportBlock { return model.ReportBlockValues() }

func CaseBlockValues() []CaseBlock { return model.CaseBlockValues() }

func InquiryKindValues() []InquiryKind { return model.InquiryKindValues() }

func InquiryReplyChannelValues() []InquiryReplyChannel { return model.InquiryReplyChannelValues() }

func InquiryWithdrawCauseValues() []InquiryWithdrawCause { return model.InquiryWithdrawCauseValues() }

func InquiryStateValues() []InquiryState { return model.InquiryStateValues() }

func InquiryBlockValues() []InquiryBlock { return model.InquiryBlockValues() }

func ViolationStatusValues() []ViolationStatus { return model.ViolationStatusValues() }

func RevokeReasonValues() []RevokeReason { return model.RevokeReasonValues() }

func ManualRevokeReasonValues() []RevokeReason { return model.ManualRevokeReasonValues() }

func Excerpt(body string) string { return model.Excerpt(body) }

func SnapshotStateValues() []SnapshotState { return model.SnapshotStateValues() }

func ContentKindValues() []ContentKind { return model.ContentKindValues() }

func MeasureKindValues() []MeasureKind { return model.MeasureKindValues() }

func BasisValues() []MeasureBasis { return model.BasisValues() }

func RiskGroundValues() []RiskGround { return model.RiskGroundValues() }

func MeasureStateValues() []MeasureState { return model.MeasureStateValues() }

func RequestKindValues() []RequestKind { return model.RequestKindValues() }

func RequestStateValues() []RequestState { return model.RequestStateValues() }

func TerminationGroundValues() []TerminationGround { return model.TerminationGroundValues() }

func TerminationViolationRequirementValues() []TerminationViolationRequirement {
	return model.TerminationViolationRequirementValues()
}

func AppealUnavailableReasonValues() []AppealUnavailableReason {
	return model.AppealUnavailableReasonValues()
}

func MeasureActionUnavailableReasonValues() []MeasureActionUnavailableReason {
	return model.MeasureActionUnavailableReasonValues()
}

func MeasureActionValues() []MeasureAction { return model.MeasureActionValues() }

func ActionUnavailableText(reason MeasureActionUnavailableReason, action MeasureAction) uitext.Message {
	return model.ActionUnavailableText(reason, action)
}

func MeasureSystemCauseValues() []MeasureSystemCause { return model.MeasureSystemCauseValues() }

func MeasureCreatorSystemCauseValues() []MeasureSystemCause {
	return model.MeasureCreatorSystemCauseValues()
}

func MeasureRevisionSystemCauseValues() []MeasureSystemCause {
	return model.MeasureRevisionSystemCauseValues()
}

func LinkedIdentityValues() []LinkedIdentity { return model.LinkedIdentityValues() }

func RemediationUnavailableReasonValues() []RemediationUnavailableReason {
	return model.RemediationUnavailableReasonValues()
}

func RequestCloseCauseValues() []RequestCloseCause { return model.RequestCloseCauseValues() }

type (
	Evidence = model.Evidence

	ReadEvidenceInput = model.ReadEvidenceInput

	FileContent = model.FileContent

	CaseInquiry = model.CaseInquiry

	InquiryReply = model.InquiryReply

	InquiryWithdrawal = model.InquiryWithdrawal

	InquiryAvailability = model.InquiryAvailability

	AdminInquiry = model.AdminInquiry

	CreateCaseInquiryInput = model.CreateCaseInquiryInput

	CreateCaseInquiryResult = model.CreateCaseInquiryResult

	RecordCaseInquiryReplyInput = model.RecordCaseInquiryReplyInput

	RecordCaseInquiryReplyResult = model.RecordCaseInquiryReplyResult

	WithdrawCaseInquiryInput = model.WithdrawCaseInquiryInput

	WithdrawCaseInquiryResult = model.WithdrawCaseInquiryResult

	SellerInquiry = model.SellerInquiry

	SellerInquiryPage = model.SellerInquiryPage

	AccountInquiryListInput = model.AccountInquiryListInput

	ReplyToInquiryInput = model.ReplyToInquiryInput

	InquiryCursor = model.InquiryCursor

	CaseInquiryListInput = model.CaseInquiryListInput

	AdminInquiryPage = model.AdminInquiryPage

	Report = model.Report

	Supplement = model.Supplement

	Case = model.Case

	ReportMove = model.ReportMove

	ReportFacts = model.ReportFacts

	CaseFacts = model.CaseFacts

	ReportAvailability = model.ReportAvailability

	CaseAvailability = model.CaseAvailability

	Deadline = model.Deadline

	AdminReport = model.AdminReport

	TriageTarget = model.TriageTarget

	CaseTarget = model.CaseTarget

	JoinCase = model.JoinCase

	AdminCase = model.AdminCase

	SubmitReportInput = model.SubmitReportInput

	SubmitReportResult = model.SubmitReportResult

	TriageReportInput = model.TriageReportInput

	MarkSupplementsSeenInput = model.MarkSupplementsSeenInput

	ResolveReportInput = model.ResolveReportInput

	MoveReportInput = model.MoveReportInput

	MoveReportResult = model.MoveReportResult

	DecideCaseInput = model.DecideCaseInput

	ChangeCaseSeverityInput = model.ChangeCaseSeverityInput

	ReportCursor = model.ReportCursor

	ReportListInput = model.ReportListInput

	AddSupplementInput = model.AddSupplementInput

	BuyerReportListInput = model.BuyerReportListInput

	ReportPage = model.ReportPage

	AdminReportPage = model.AdminReportPage

	CaseCursor = model.CaseCursor

	CaseListInput = model.CaseListInput

	AdminCasePage = model.AdminCasePage

	MeasureRequest = model.MeasureRequest

	Violation = model.Violation

	ViolationCursor = model.ViolationCursor

	ViolationListInput = model.ViolationListInput

	ViolationPage = model.ViolationPage

	Measure = model.Measure

	MeasureRevision    = model.MeasureRevision
	MeasureActor       = model.MeasureActor
	MeasureSystemCause = model.MeasureSystemCause

	GovernanceNote = model.GovernanceNote

	SeverityChange = model.SeverityChange

	NoteCursor = model.NoteCursor

	MeasureNoteListInput = model.MeasureNoteListInput

	CaseNoteListInput = model.CaseNoteListInput

	NotePage = model.NotePage

	CreateMeasureNoteInput = model.CreateMeasureNoteInput

	CreateCaseNoteInput = model.CreateCaseNoteInput

	CreateMeasureInput             = model.CreateMeasureInput
	CreateContentMatchMeasureInput = model.CreateContentMatchMeasureInput

	CreateMeasureResult = model.CreateMeasureResult

	ViolationBasis = model.ViolationBasis

	NewFinding = model.NewFinding

	RiskBasis = model.RiskBasis

	TerminationBasis = model.TerminationBasis

	ContentTakedown = model.ContentTakedown

	ContentRef          = model.ContentRef
	TakedownContent     = model.TakedownContent
	MeasureContent      = model.MeasureContent
	EvidenceSnapshotRef = model.EvidenceSnapshotRef
	EvidenceOwnerKind   = model.EvidenceOwnerKind

	SnapshotState = model.SnapshotState

	TerminationEffect = model.TerminationEffect

	LinkedAccount = model.LinkedAccount

	MarkLinkedAccountReviewedInput = model.MarkLinkedAccountReviewedInput

	UpdateMeasureInput = model.UpdateMeasureInput

	EndMeasureInput = model.EndMeasureInput

	RevokeMeasureInput = model.RevokeMeasureInput

	ScheduleReviewInput = model.ScheduleReviewInput

	SubmitAppealInput = model.SubmitAppealInput

	DecideAppealInput = model.DecideAppealInput

	RequestRemediationInput = model.RequestRemediationInput

	DecideRemediationInput = model.DecideRemediationInput

	MeasureCursor = model.MeasureCursor

	AdminMeasureListInput = model.AdminMeasureListInput

	AccountMeasureListInput = model.AccountMeasureListInput

	MeasurePage = model.MeasurePage

	StoreMeasures = model.StoreMeasures

	EffectiveMeasure = model.EffectiveMeasure
)

const (
	EvidenceOwnerSocial  = model.EvidenceOwnerSocial
	EvidenceOwnerIM      = model.EvidenceOwnerIM
	EvidenceOwnerReview  = model.EvidenceOwnerReview
	EvidenceOwnerCatalog = model.EvidenceOwnerCatalog
)

func (m *Module) SubmitReport(ctx context.Context, in SubmitReportInput) (SubmitReportResult, error) {
	if in.StoreID > 0 {
		cards, err := m.StoreCards(ctx, []int64{in.StoreID})
		if err != nil {
			return SubmitReportResult{}, err
		}
		if len(cards) == 0 {
			return SubmitReportResult{}, apperr.ForUser(apperr.KindNotFound, text.StoreNotFound(uitext.LocaleFrom(ctx)))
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

func (m *Module) DecideCase(ctx context.Context, in DecideCaseInput) (AdminCase, error) {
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

func (m *Module) Case(ctx context.Context, caseID uuid.UUID) (AdminCase, error) {
	return m.governance.Case(ctx, caseID)
}

func (m *Module) AdminReports(ctx context.Context, in ReportListInput) (AdminReportPage, error) {
	return m.governance.AdminReports(ctx, in)
}

func (m *Module) AdminCases(ctx context.Context, in CaseListInput) (AdminCasePage, error) {
	return m.governance.AdminCases(ctx, in)
}

func (m *Module) BuyerReport(ctx context.Context, buyerID int64, reportID uuid.UUID) (Report, error) {
	return m.governance.BuyerReport(ctx, buyerID, reportID)
}

func (m *Module) AddReportSupplement(ctx context.Context, in AddSupplementInput) (Report, error) {
	return m.governance.AddSupplement(ctx, in)
}

func (m *Module) BuyerReports(ctx context.Context, in BuyerReportListInput) (ReportPage, error) {
	return m.governance.BuyerReports(ctx, in)
}

func (m *Module) CreateCaseNote(ctx context.Context, in CreateCaseNoteInput) (GovernanceNote, error) {
	return m.governance.CreateCaseNote(ctx, in)
}

func (m *Module) CaseNotes(ctx context.Context, in CaseNoteListInput) (NotePage, error) {
	return m.governance.CaseNotes(ctx, in)
}

func (m *Module) CreateMeasure(ctx context.Context, in CreateMeasureInput) (CreateMeasureResult, error) {
	return m.measure.Create(ctx, in)
}

func (m *Module) CreateMeasureInTx(ctx context.Context, in CreateMeasureInput) (CreateMeasureResult, error) {
	return m.measure.CreateInTx(ctx, in)
}

func (m *Module) CreateContentMatchMeasureInTx(ctx context.Context, in CreateContentMatchMeasureInput) (CreateMeasureResult, error) {
	return m.measure.CreateContentMatchInTx(ctx, in)
}

func (m *Module) ActiveTakedownOfContent(ctx context.Context, ref ContentRef) (*uuid.UUID, error) {
	return m.measure.ActiveTakedownOfContent(ctx, ref)
}

func ValidateContentRefs(field string, refs []ContentRef) error {
	return model.ValidateContentRefs(field, refs)
}

func (m *Module) CreateMeasureNote(ctx context.Context, in CreateMeasureNoteInput) (GovernanceNote, error) {
	return m.measure.CreateNote(ctx, in)
}

func (m *Module) MeasureNotes(ctx context.Context, in MeasureNoteListInput) (NotePage, error) {
	return m.measure.Notes(ctx, in)
}

func (m *Module) CurrentMeasure(ctx context.Context, measureID uuid.UUID) (Measure, error) {
	return m.measure.Current(ctx, measureID)
}

func (m *Module) UpdateMeasure(ctx context.Context, in UpdateMeasureInput) (Measure, error) {
	return m.measure.Update(ctx, in)
}

func (m *Module) EndMeasure(ctx context.Context, in EndMeasureInput) (Measure, error) {
	return m.measure.End(ctx, in)
}

func (m *Module) RevokeMeasure(ctx context.Context, in RevokeMeasureInput) (Measure, error) {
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

func (m *Module) DecideAppeal(ctx context.Context, in DecideAppealInput) (Measure, error) {
	return m.measure.DecideAppeal(ctx, in)
}

func (m *Module) RequestRemediation(ctx context.Context, in RequestRemediationInput) (Measure, error) {
	return m.measure.RequestRemediation(ctx, in)
}

func (m *Module) DecideRemediation(ctx context.Context, in DecideRemediationInput) (Measure, error) {
	return m.measure.DecideRemediation(ctx, in)
}

func (m *Module) Measure(ctx context.Context, measureID uuid.UUID) (Measure, error) {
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
