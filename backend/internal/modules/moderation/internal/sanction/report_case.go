package sanction

import (
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Outcome string

const (
	OutcomeActionTaken Outcome = "ACTION_TAKEN"

	OutcomeNoViolation Outcome = "NO_VIOLATION"

	OutcomeInsufficient Outcome = "INSUFFICIENT"

	OutcomeDuplicate Outcome = "DUPLICATE"

	OutcomeAbusive Outcome = "ABUSIVE"
)

func OutcomeValues() []Outcome {
	return []Outcome{OutcomeActionTaken, OutcomeNoViolation, OutcomeInsufficient, OutcomeDuplicate, OutcomeAbusive}
}

func (o Outcome) Negates() bool {
	return o == OutcomeNoViolation || o == OutcomeInsufficient || o == OutcomeAbusive
}

type Decision string

const (
	DecisionActionTaken Decision = "ACTION_TAKEN"

	DecisionNoAction Decision = "NO_ACTION"
)

func DecisionValues() []Decision { return []Decision{DecisionActionTaken, DecisionNoAction} }

func (d Decision) DefaultOutcome() Outcome {
	if d == DecisionActionTaken {
		return OutcomeActionTaken
	}
	return OutcomeNoViolation
}

type CaseCloseReason string

const (
	CaseClosedDecided CaseCloseReason = "DECIDED"

	CaseClosedNoReports CaseCloseReason = "NO_REPORTS"
)

func CaseCloseReasonValues() []CaseCloseReason {
	return []CaseCloseReason{CaseClosedDecided, CaseClosedNoReports}
}

type ReportState string

const (
	ReportStateAwaitingTriage ReportState = "AWAITING_TRIAGE"

	ReportStateInCase ReportState = "IN_CASE"

	ReportStateResolved ReportState = "RESOLVED"
)

func ReportStateValues() []ReportState {
	return []ReportState{ReportStateAwaitingTriage, ReportStateInCase, ReportStateResolved}
}

type CaseState string

const (
	CaseStateOpen CaseState = "OPEN"

	CaseStateClosed CaseState = "CLOSED"
)

func CaseStateValues() []CaseState { return []CaseState{CaseStateOpen, CaseStateClosed} }

const (
	ReportDefaultPageSize int32 = 20
	ReportMaxPageSize     int32 = 100

	MaxSupplements = 10

	MaxReportEvidence = MaxEvidence * (1 + MaxSupplements)
)

type Supplement struct {
	ID                uuid.UUID
	Description       string
	EvidencePositions []int
	CreatedAt         time.Time
}

type Report struct {
	ID                 uuid.UUID
	StoreID            int64
	StoreName          *string
	ProductID, OrderNo *string
	Category           policy.Category
	Description        string
	ReporterBuyerID    int64
	CaseID             *uuid.UUID
	AssessedCategory   *policy.Category
	TriagedAt          *time.Time
	TriagedByAdminID   *int64
	Outcome            *Outcome
	ResolvedAt         *time.Time
	ResolvedByAdminID  *int64
	ResolutionNote     *string
	Version            int64
	SupplementCount    int

	LatestSupplementSeq int
	LatestSupplementAt  *time.Time

	SupplementsSeenSeq   int
	Supplements          []Supplement
	Evidence             []Evidence
	CreatedAt, UpdatedAt time.Time

	TriageDeadline *seller.Deadline
}

func (r Report) State() ReportState {
	switch {
	case r.Outcome != nil:
		return ReportStateResolved
	case r.CaseID != nil:
		return ReportStateInCase
	}
	return ReportStateAwaitingTriage
}

func (r Report) EffectiveCategory() policy.Category {
	if r.AssessedCategory != nil {
		return *r.AssessedCategory
	}
	return r.Category
}

func (r Report) HasUnseenSupplements() bool {
	return r.Outcome == nil && r.LatestSupplementSeq > r.SupplementsSeenSeq
}

func (r Report) Supporting() bool { return r.Outcome == nil || !r.Outcome.Negates() }

type SupplementBlock int

const (
	SupplementAllowed SupplementBlock = iota

	SupplementBlockedByOutcome

	SupplementBlockedByLimit
)

func SupplementBlockOf(hasOutcome bool, supplementCount int) SupplementBlock {
	switch {
	case hasOutcome:
		return SupplementBlockedByOutcome
	case supplementCount >= MaxSupplements:
		return SupplementBlockedByLimit
	}
	return SupplementAllowed
}

func (r Report) SupplementBlock() SupplementBlock {
	return SupplementBlockOf(r.Outcome != nil, r.SupplementCount)
}

func (r Report) CanSupplement() bool { return r.SupplementBlock() == SupplementAllowed }

type ReportMove struct {
	ReportID, FromCaseID, ToCaseID uuid.UUID
	AdminID                        int64
	MovedAt                        time.Time
}

type Case struct {
	ID                      uuid.UUID
	StoreID                 int64
	StoreName               *string
	Category                policy.Category
	Severity                Severity
	Version                 int64
	OpenedAt                time.Time
	OpenedByAdminID         int64
	ClosedAt                *time.Time
	ClosedByAdminID         *int64
	CloseReason             *CaseCloseReason
	Decision                *Decision
	DecisionNote            *string
	ReportCount             int
	UnresolvedReportCount   int
	UnseenSupplementReports int
	Moves                   []ReportMove
	UpdatedAt               time.Time

	OpenInquiryID *uuid.UUID

	DecideDeadline *seller.Deadline
}

func (c Case) Open() bool { return c.ClosedAt == nil }

func (c Case) State() CaseState {
	if c.Open() {
		return CaseStateOpen
	}
	return CaseStateClosed
}

func (c Case) AwaitingSeller() bool { return c.Open() && c.OpenInquiryID != nil }

type ReportBlock string

const (
	ReportBlockResolved ReportBlock = "RESOLVED"

	ReportBlockAlreadyTriaged ReportBlock = "ALREADY_TRIAGED"

	ReportBlockNeedsCase ReportBlock = "NEEDS_CASE"

	ReportBlockNoActionBasis ReportBlock = "NO_ACTION_BASIS"

	ReportBlockNotInOpenCase ReportBlock = "NOT_IN_OPEN_CASE"

	ReportBlockFindingSource ReportBlock = "FINDING_SOURCE"

	ReportBlockLastReportWithMeasure ReportBlock = "LAST_REPORT_WITH_MEASURE"

	ReportBlockNegated ReportBlock = "NEGATED"

	ReportBlockStoreClosed ReportBlock = "STORE_CLOSED"
)

func ReportBlockValues() []ReportBlock {
	return []ReportBlock{
		ReportBlockResolved, ReportBlockAlreadyTriaged, ReportBlockNeedsCase, ReportBlockNoActionBasis, ReportBlockNotInOpenCase,
		ReportBlockFindingSource, ReportBlockLastReportWithMeasure, ReportBlockNegated, ReportBlockStoreClosed,
	}
}

func (b ReportBlock) Text() uitext.Message {
	switch b {
	case ReportBlockResolved:
		return text.ReportUnavailableResolved()
	case ReportBlockAlreadyTriaged:
		return text.ReportUnavailableAlreadyTriaged()
	case ReportBlockNeedsCase:
		return text.ReportUnavailableNeedsCase()
	case ReportBlockNoActionBasis:
		return text.ReportUnavailableNoActionBasis()
	case ReportBlockNotInOpenCase:
		return text.ReportUnavailableNotInOpenCase()
	case ReportBlockFindingSource:
		return text.ReportUnavailableFindingSource()
	case ReportBlockLastReportWithMeasure:
		return text.ReportUnavailableLastReportWithMeasure()
	case ReportBlockNegated:
		return text.SourceReportNegated()
	case ReportBlockStoreClosed:
		return seller.StoreActionUnavailableText(seller.StoreReasonStoreClosed, seller.StoreActionCreateMeasure)
	}
	return uitext.Message{}
}

type CaseBlock string

const (
	CaseBlockClosed CaseBlock = "CLOSED"

	CaseBlockNoActionBasis CaseBlock = "NO_ACTION_BASIS"

	CaseBlockUnrevokedMeasureExists CaseBlock = "UNREVOKED_MEASURE_EXISTS"

	CaseBlockReportActionTaken CaseBlock = "REPORT_ACTION_TAKEN"

	CaseBlockStoreClosed CaseBlock = "STORE_CLOSED"

	CaseBlockInquiryOpen CaseBlock = "INQUIRY_OPEN"

	CaseBlockStorePurged CaseBlock = "STORE_PURGED"
)

func CaseBlockValues() []CaseBlock {
	return []CaseBlock{
		CaseBlockClosed, CaseBlockNoActionBasis, CaseBlockUnrevokedMeasureExists, CaseBlockReportActionTaken, CaseBlockStoreClosed,
		CaseBlockInquiryOpen, CaseBlockStorePurged,
	}
}

type CaseAction string

const (
	CaseActionDecide CaseAction = "DECIDE"

	CaseActionChangeSeverity CaseAction = "CHANGE_SEVERITY"

	CaseActionLinkMeasure CaseAction = "LINK_MEASURE"

	CaseActionCreateMeasure CaseAction = "CREATE_MEASURE"

	CaseActionCreateInquiry CaseAction = "CREATE_INQUIRY"
)

func (b CaseBlock) Text(action CaseAction) uitext.Message {
	switch b {
	case CaseBlockClosed:
		if action == CaseActionLinkMeasure {
			return text.MeasureSourceCaseClosed()
		}
		return text.CaseUnavailableClosed()
	case CaseBlockNoActionBasis:
		return text.CaseUnavailableNoActionBasis()
	case CaseBlockUnrevokedMeasureExists:
		return text.CaseUnavailableUnrevokedMeasureExists()
	case CaseBlockReportActionTaken:
		return text.CaseUnavailableReportActionTaken()
	case CaseBlockStoreClosed:
		return seller.StoreActionUnavailableText(seller.StoreReasonStoreClosed, seller.StoreActionCreateMeasure)
	case CaseBlockInquiryOpen:
		return text.CaseUnavailableInquiryOpen()
	case CaseBlockStorePurged:
		return text.CaseUnavailableStorePurged()
	}
	return uitext.Message{}
}

type CaseFacts struct {
	Case               Case
	StoreClosed        bool
	StorePurged        bool
	ActionTakenReports int
	ResultingMeasures  int
	UnrevokedMeasures  int
}

func (f CaseFacts) ActionTakenSupported() bool {
	return f.ResultingMeasures > 0 || f.ActionTakenReports > 0
}

type CaseAvailability struct {
	Decide                                     map[Decision][]CaseBlock
	ChangeSeverity, LinkMeasure, CreateMeasure []CaseBlock

	CreateInquiry []CaseBlock
}

func (a CaseAvailability) DecisionOptions() []Decision {
	var out []Decision
	for _, d := range DecisionValues() {
		if len(a.Decide[d]) == 0 {
			out = append(out, d)
		}
	}
	return out
}

func (f CaseFacts) Availability() CaseAvailability {
	c := f.Case
	a := CaseAvailability{Decide: make(map[Decision][]CaseBlock, 2)}
	var closed []CaseBlock
	if !c.Open() {
		closed = []CaseBlock{CaseBlockClosed}
	}
	for _, d := range DecisionValues() {
		blocks := append([]CaseBlock(nil), closed...)
		switch d {
		case DecisionActionTaken:
			if !f.ActionTakenSupported() {
				blocks = append(blocks, CaseBlockNoActionBasis)
			}
		case DecisionNoAction:
			if f.UnrevokedMeasures > 0 {
				blocks = append(blocks, CaseBlockUnrevokedMeasureExists)
			}
			if f.ActionTakenReports > 0 {
				blocks = append(blocks, CaseBlockReportActionTaken)
			}
		}
		a.Decide[d] = blocks
	}
	a.ChangeSeverity = append([]CaseBlock(nil), closed...)
	a.LinkMeasure = append([]CaseBlock(nil), closed...)
	a.CreateMeasure = append([]CaseBlock(nil), closed...)
	if !(seller.TerminationTarget{Closed: f.StoreClosed}).AllowsMeasure() {
		a.CreateMeasure = append(a.CreateMeasure, CaseBlockStoreClosed)
	}
	a.CreateInquiry = append([]CaseBlock(nil), closed...)
	if f.StorePurged {
		a.CreateInquiry = append(a.CreateInquiry, CaseBlockStorePurged)
	}
	if c.OpenInquiryID != nil {
		a.CreateInquiry = append(a.CreateInquiry, CaseBlockInquiryOpen)
	}
	return a
}

type ReportFacts struct {
	Report        Report
	StoreClosed   bool
	Case          *CaseFacts
	FindingSource bool
}

type ReportAvailability struct {
	Triage, Move, CiteAsSource []ReportBlock
	Resolve                    map[Outcome][]ReportBlock
}

func (a ReportAvailability) AvailableOutcomes() []Outcome {
	var out []Outcome
	for _, o := range OutcomeValues() {
		if len(a.Resolve[o]) == 0 {
			out = append(out, o)
		}
	}
	return out
}

func (f ReportFacts) Availability() ReportAvailability {
	r := f.Report
	resolved := r.Outcome != nil
	a := ReportAvailability{Resolve: make(map[Outcome][]ReportBlock, len(OutcomeValues()))}
	if resolved {
		a.Triage = append(a.Triage, ReportBlockResolved)
	}
	if r.CaseID != nil {
		a.Triage = append(a.Triage, ReportBlockAlreadyTriaged)
	}
	for _, o := range OutcomeValues() {
		var blocks []ReportBlock
		if resolved {
			blocks = append(blocks, ReportBlockResolved)
		}
		if o == OutcomeActionTaken {
			switch {
			case r.CaseID == nil:
				blocks = append(blocks, ReportBlockNeedsCase)
			case f.Case == nil || !f.Case.ActionTakenSupported():
				blocks = append(blocks, ReportBlockNoActionBasis)
			}
		}
		a.Resolve[o] = blocks
	}
	if resolved {
		a.Move = append(a.Move, ReportBlockResolved)
	}
	if f.Case == nil || !f.Case.Case.Open() {
		a.Move = append(a.Move, ReportBlockNotInOpenCase)
	}
	if f.FindingSource {
		a.Move = append(a.Move, ReportBlockFindingSource)
	}
	if f.Case != nil && f.Case.Case.ReportCount == 1 {
		if f.Case.ResultingMeasures > 0 {
			a.Move = append(a.Move, ReportBlockLastReportWithMeasure)
		}
	}
	if !r.Supporting() {
		a.CiteAsSource = append(a.CiteAsSource, ReportBlockNegated)
	}
	if !(seller.TerminationTarget{Closed: f.StoreClosed}).AllowsMeasure() {
		a.CiteAsSource = append(a.CiteAsSource, ReportBlockStoreClosed)
	}
	return a
}

type TriageTarget struct {
	Category policy.Category
	Case     *Case
}

type AdminReport struct {
	Report
	Availability ReportAvailability
	Targets      []TriageTarget
}

type AdminCase struct {
	Case
	Availability CaseAvailability
}

type SubmitReportInput struct {
	StoreID            int64
	ProductID, OrderNo string
	Category           policy.Category
	Description        string
	ReporterBuyerID    int64
	AccountID          int64
	EvidenceTokens     []string
}

type AddSupplementInput struct {
	ReportID       uuid.UUID
	BuyerID        int64
	AccountID      int64
	Description    string
	EvidenceTokens []string
}

type SubmitReportResult struct {
	ReportID     uuid.UUID
	Report       *Report
	Supplemented bool

	Notice uitext.Message
}

type CaseTarget struct {
	Join    *JoinCase
	OpenNew *Severity
}

type JoinCase struct {
	CaseID          uuid.UUID
	ExpectedVersion int64
}

type TriageReportInput struct {
	ReportID         uuid.UUID
	AdminID          int64
	AssessedCategory policy.Category
	Target           CaseTarget
	ExpectedVersion  int64
}

type ResolveReportInput struct {
	ReportID        uuid.UUID
	AdminID         int64
	Outcome         Outcome
	Note            string
	ExpectedVersion int64
}

type MarkSupplementsSeenInput struct {
	ReportID        uuid.UUID
	ExpectedVersion int64
}

type MoveReportInput struct {
	ReportID         uuid.UUID
	AdminID          int64
	AssessedCategory policy.Category
	Target           CaseTarget
	ExpectedVersion  int64
}

type MoveReportResult struct {
	Report           AdminReport
	SourceCaseClosed bool
}

type DecideCaseInput struct {
	CaseID          uuid.UUID
	AdminID         int64
	Decision        Decision
	Note            string
	ExpectedVersion int64
}

type ChangeCaseSeverityInput struct {
	CaseID          uuid.UUID
	AdminID         int64
	Severity        Severity
	Note            string
	ExpectedVersion int64
}

type ReportCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

func (c ReportCursor) Valid() bool { return c.ID != uuid.Nil() && !c.CreatedAt.IsZero() }

type ReportListInput struct {
	State           *ReportState
	Category        *policy.Category
	StoreID         int64
	CaseID          *uuid.UUID
	CitableAsSource bool
	PageSize        int32
	After           *ReportCursor
}

func (in ReportListInput) OldestFirst() bool {
	return in.CaseID != nil || (in.State != nil && *in.State == ReportStateAwaitingTriage)
}

type BuyerReportListInput struct {
	BuyerID  int64
	PageSize int32
	After    *ReportCursor
}

type ReportPage struct {
	Items []Report
	Next  *ReportCursor
}

type AdminReportPage struct {
	Items []AdminReport
	Next  *ReportCursor
}

type CaseCursor struct {
	OpenedAt time.Time
	ID       uuid.UUID
}

func (c CaseCursor) Valid() bool { return c.ID != uuid.Nil() && !c.OpenedAt.IsZero() }

type CaseListInput struct {
	State    *CaseState
	Category *policy.Category
	StoreID  int64

	AwaitingSeller bool
	PageSize       int32
	After          *CaseCursor
}

type AdminCasePage struct {
	Items []AdminCase
	Next  *CaseCursor
}

type StoreReportReceived struct {
	OccurredAt      time.Time
	EventID         uuid.UUID
	ReportID        uuid.UUID
	SupplementID    *uuid.UUID
	StoreID         int64
	ReporterBuyerID int64
	Category        policy.Category
}

type ReportResolved struct {
	OccurredAt      time.Time
	EventID         uuid.UUID
	ReportID        uuid.UUID
	StoreID         int64
	ReporterBuyerID int64
	Outcome         Outcome
	CaseID          *uuid.UUID
}
