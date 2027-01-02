package model

import (
	"slices"
	"time"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

const (
	DailyReportLimit = 20

	MaxDescriptionRunes = 2000

	MaxSupplements = 10

	MaxReportAttachments = 20

	MaxOrderNoRunes = 64

	ChatContextWindow = 5
)

type TargetKind string

const (
	TargetPost       TargetKind = "POST"
	TargetComment    TargetKind = "COMMENT"
	TargetForumEntry TargetKind = "FORUM_ENTRY"
	TargetBuyer      TargetKind = "BUYER"

	TargetReview      TargetKind = "REVIEW"
	TargetChatMessage TargetKind = "CHAT_MESSAGE"

	TargetReviewReply TargetKind = "REVIEW_REPLY"

	TargetProduct TargetKind = "PRODUCT"
	TargetStore   TargetKind = "STORE"
)

func TargetKinds() []TargetKind {
	return []TargetKind{TargetPost, TargetComment, TargetForumEntry, TargetBuyer, TargetReview, TargetChatMessage, TargetReviewReply, TargetProduct, TargetStore}
}

func (k TargetKind) Valid() bool { return slices.Contains(TargetKinds(), k) }

type Target struct {
	Kind      TargetKind
	ContentID uuid.UUID
	BuyerID   ids.BuyerID
	StoreID   ids.StoreID
}

func (t Target) ContentIDPtr() *uuid.UUID {
	if t.Kind == TargetBuyer || t.Kind == TargetStore {
		return nil
	}
	return &t.ContentID
}

func (t Target) BuyerIDPtr() *ids.BuyerID {
	if t.Kind != TargetBuyer {
		return nil
	}
	return &t.BuyerID
}

func (t Target) StoreIDPtr() *ids.StoreID {
	if t.Kind != TargetStore {
		return nil
	}
	return &t.StoreID
}

func (t Target) Validate() bool {
	if !t.Kind.Valid() {
		return false
	}
	switch t.Kind {
	case TargetBuyer:
		return !t.BuyerID.IsZero() && t.StoreID.IsZero() && t.ContentID == uuid.UUID{}
	case TargetStore:
		return !t.StoreID.IsZero() && t.BuyerID.IsZero() && t.ContentID == uuid.UUID{}
	case TargetPost, TargetComment, TargetForumEntry, TargetReview, TargetChatMessage, TargetReviewReply, TargetProduct:
	}
	return t.ContentID != uuid.UUID{} && t.BuyerID.IsZero() && t.StoreID.IsZero()
}

func (k TargetKind) OwnsStoreReportFields() bool { return k == TargetProduct || k == TargetStore }

type EvidenceOwner string

const (
	EvidenceSocial  EvidenceOwner = "SOCIAL"
	EvidenceIM      EvidenceOwner = "IM"
	EvidenceReview  EvidenceOwner = "REVIEW"
	EvidenceBuyer   EvidenceOwner = "BUYER"
	EvidenceCatalog EvidenceOwner = "CATALOG"
	EvidenceSeller  EvidenceOwner = "SELLER"
)

func EvidenceOwners() []EvidenceOwner {
	return []EvidenceOwner{EvidenceSocial, EvidenceIM, EvidenceReview, EvidenceBuyer, EvidenceCatalog, EvidenceSeller}
}

type Decision string

const (
	DecisionViolation Decision = "VIOLATION"

	DecisionNoViolation Decision = "NO_VIOLATION"
)

const MaxDecisionNoteRunes = 2000

type CaseRelation string

const (
	RelationCreated CaseRelation = "CREATED"
	RelationReused  CaseRelation = "REUSED"
	RelationLinked  CaseRelation = "LINKED"
)

func CaseRelations() []CaseRelation {
	return []CaseRelation{RelationCreated, RelationReused, RelationLinked}
}

type Action string

const (
	ActionWarn Action = "WARN"

	ActionRestrict Action = "RESTRICT"

	ActionBan Action = "BAN"

	ActionTakedown Action = "TAKEDOWN"

	ActionBuyerTakedown Action = "BUYER_CONTENT_TAKEDOWN"
)

func Actions() []Action {
	return []Action{ActionWarn, ActionRestrict, ActionBan, ActionTakedown, ActionBuyerTakedown}
}

func (a Action) HasPeriod() bool { return a == ActionRestrict || a == ActionBan }

func (a Action) AllowedOn(k TargetKind) bool {
	switch a {
	case ActionBuyerTakedown:
		return k == TargetComment || k == TargetForumEntry || k == TargetChatMessage || k == TargetReview
	case ActionWarn, ActionRestrict, ActionBan:
		return k == TargetComment || k == TargetForumEntry || k == TargetBuyer || k == TargetReview || k == TargetChatMessage
	case ActionTakedown:
		return contentkind.Kind(k).StoreTakedown()
	}
	return false
}

func (k TargetKind) TakedownNeedsSubmission() bool { return k == TargetProduct }

func (k TargetKind) TakedownAcceptsSubmission() bool { return k == TargetProduct || k == TargetPost }

func (k TargetKind) TakedownOutsideDecision() bool {
	return ActionTakedown.AllowedOn(k) && !k.TakedownNeedsSubmission()
}

func (a Action) TakedownCategoryAllowed(c policy.Category, kind contentkind.Kind) bool {
	return a == ActionTakedown && c.AppliesTo(kind)
}

type Outcome string

const (
	OutcomeNone Outcome = ""

	OutcomeViolation Outcome = "VIOLATION"

	OutcomeNoViolation Outcome = "NO_VIOLATION"

	OutcomeInsufficient Outcome = "INSUFFICIENT"

	OutcomeDuplicate Outcome = "DUPLICATE"

	OutcomeAbusive Outcome = "ABUSIVE"
)

type ReportMark string

const (
	MarkInsufficient ReportMark = "INSUFFICIENT"

	MarkDuplicate ReportMark = "DUPLICATE"

	MarkAbusive ReportMark = "ABUSIVE"
)

func ReportMarks() []ReportMark {
	return []ReportMark{MarkDuplicate, MarkInsufficient, MarkAbusive}
}

func OutcomeFor(mark ReportMark, decision *string) Outcome {
	switch mark {
	case MarkInsufficient:
		return OutcomeInsufficient
	case MarkDuplicate:
		if decision != nil {
			return OutcomeDuplicate
		}
	case MarkAbusive:
		if decision != nil {
			return OutcomeAbusive
		}
	}
	return OutcomeOf(decision)
}

func OutcomeOf(decision *string) Outcome {
	switch {
	case decision == nil:
		return OutcomeNone
	case Decision(*decision) == DecisionViolation:
		return OutcomeViolation
	default:
		return OutcomeNoViolation
	}
}

type Case struct {
	ID             ids.CaseID
	Target         Target
	Version        int64
	OpenedAt       time.Time
	Decision       *Decision
	DecisionNote   string
	DecidedByAdmin *ids.AdminID
	ClosedAt       *time.Time
	Severity       policy.Severity
	SeveritySetAt  *time.Time
	DueAt          time.Time
	PausedAt       *time.Time

	ReportCount        int64
	SupplementCount    int64
	Categories         []policy.Category
	SubjectStoreID     ids.StoreID
	SubjectBuyerID     ids.BuyerID
	AwaitingSeller     bool
	StorePurged        bool
	EvidenceOwnerKind  string
	EvidenceSnapshotID uuid.UUID
}

func (c Case) Open() bool { return c.ClosedAt == nil }

func (c Case) CanCreateInquiry() bool {
	return c.Open() && !c.SubjectStoreID.IsZero() && !c.StorePurged && !c.AwaitingSeller
}

func (c Case) WarnsBeforeInquiry() bool {
	return c.CanCreateInquiry() && c.Target.Kind == TargetChatMessage
}

type CaseFinding struct {
	ID        uuid.UUID
	Category  policy.Category
	Severity  string
	Enforced  bool
	CreatedAt time.Time
	MeasureID *ids.MeasureID
}

type CaseMeasure struct {
	MeasureID ids.MeasureID
	Relation  CaseRelation
	Kind      string
	State     string
	EndsAt    *time.Time
	StoreID   ids.StoreID
	BuyerID   ids.BuyerID
	Category  policy.Category
}

type SubmissionFile struct {
	Position int32
	Cleared  bool
}

type Submission struct {
	Files              []SubmissionFile
	Seq                int32
	Category           policy.Category
	Description        string
	OrderNo            string
	EvidenceOwnerKind  string
	EvidenceSnapshotID uuid.UUID
	CreatedAt          time.Time
}

type Report struct {
	ID     ids.ReportID
	CaseID ids.CaseID

	ReporterBuyerID    ids.BuyerID
	ReporterStoreID    ids.StoreID
	Category           policy.Category
	Description        string
	EvidenceOwnerKind  string
	EvidenceSnapshotID uuid.UUID
	CreatedAt          time.Time
	Outcome            Outcome
	Submissions        []Submission
	Mark               ReportMark
	MarkedAt           *time.Time
	MarkedByAdmin      ids.AdminID
}

type SubmitInput struct {
	ReporterBuyerID ids.BuyerID
	ReporterStoreID ids.StoreID
	Target          Target
	Category        policy.Category
	Description     string
	OrderNo         string
	EvidenceTokens  []string

	RequestID *uuid.UUID
	ReportID  *ids.ReportID
}

type MyReport struct {
	Item           ReportItem
	EvidenceCounts map[int32]int32
	CanSupplement  bool
}

type SubmitResult struct {
	Report       Report
	Case         Case
	Created      bool
	Supplemented bool
}

type DecideInput struct {
	CaseID  ids.CaseID
	Version int64

	Actor    adminaudit.Actor
	Decision Decision
	Note     string

	Action      Action
	Category    policy.Category
	Severity    string
	Text        string
	EndsAt      *time.Time
	UntilLifted bool

	Submission     *SubmissionRef
	Images         *contentaction.ImageChoice
	SeenSnapshotID *uuid.UUID
}

type SubmissionRef struct {
	ReportID ids.ReportID
	Seq      int32
}

type MarkReportInput struct {
	ReportID ids.ReportID
	Version  int64
	Actor    adminaudit.Actor
	Mark     *ReportMark
}

type ChangeSeverityInput struct {
	CaseID   ids.CaseID
	Version  int64
	Actor    adminaudit.Actor
	Severity policy.Severity
	Note     string
}

type CreateInquiryResult struct {
	Inquiry  sanction.AdminInquiry
	Case     Case
	Replayed bool
}

type RecordInquiryReplyResult struct {
	Inquiry         sanction.AdminInquiry
	Case            Case
	AlreadyRecorded bool
}

type WithdrawInquiryResult struct {
	Inquiry          sanction.AdminInquiry
	Case             Case
	AlreadyWithdrawn bool
}

type CaseSnapshot struct {
	OwnerKind       string
	SnapshotID      uuid.UUID
	ReportID        ids.ReportID
	Seq             int32
	ReporterBuyerID ids.BuyerID
	ReporterStoreID ids.StoreID
	CreatedAt       time.Time
}

type CaseReportListInput struct {
	CaseID   ids.CaseID
	PageSize int32
	After    *ReportCursor
}

type CaseReportPage struct {
	Case  Case
	Items []Report
	Next  *ReportCursor
}

type CaseDetail struct {
	Case      Case
	Snapshots []CaseSnapshot
	Findings  []CaseFinding
	Measures  []CaseMeasure
}

const (
	DefaultPageSize int32 = 20
	MaxPageSize     int32 = 50

	CaseReportDefaultPageSize int32 = 20
	CaseReportMaxPageSize     int32 = 100
)

type ReportItem struct {
	Report       Report
	Target       Target
	ClosedAt     *time.Time
	ProductName  string
	StoreName    string
	DecisionNote string
}

var (
	cursorTimeMax = time.Date(9999, 12, 31, 23, 59, 59, 999999000, time.UTC)
	cursorIDMax   = ids.MustParse[ids.ReportID]("ffffffff-ffff-ffff-ffff-ffffffffffff")
)

func TrimPage[T any](rows []T, size int32) (page []T, more bool) {
	if len(rows) > int(size) {
		return rows[:size], true
	}
	return rows, false
}

type ReportCursor struct {
	CreatedAt time.Time
	ID        ids.ReportID
}

func (c ReportCursor) Valid() bool { return !c.CreatedAt.IsZero() && !c.ID.IsZero() }

func (c *ReportCursor) Key() (time.Time, ids.ReportID) {
	if c == nil {
		return cursorTimeMax, cursorIDMax
	}
	return c.CreatedAt, c.ID
}

type ReportPage struct {
	Items []ReportItem
	Next  *ReportCursor
}

type CaseState string

const (
	CaseOpen   CaseState = "OPEN"
	CaseClosed CaseState = "CLOSED"
)

func CaseStates() []CaseState { return []CaseState{CaseOpen, CaseClosed} }

type CaseOrder string

const (
	CaseOrderCreateTime CaseOrder = "CREATE_TIME"
	CaseOrderDueTime    CaseOrder = "DUE_TIME"
)

func CaseOrders() []CaseOrder { return []CaseOrder{CaseOrderCreateTime, CaseOrderDueTime} }

type ReportEntryFilter struct {
	State       CaseState
	TargetKinds []TargetKind
	Categories  []policy.Category
	Marks       []ReportMark
}

type ReportEntry struct {
	ID         ids.ReportID
	CaseID     ids.CaseID
	Target     Target
	Categories []policy.Category
	Mark       ReportMark
	Outcome    Outcome
	CreatedAt  time.Time

	EvidenceOwnerKind  string
	EvidenceSnapshotID uuid.UUID
}

type ReportEntryPage struct {
	Items []ReportEntry
	Next  *ReportCursor
}

type CaseFilter struct {
	State          CaseState
	TargetKinds    []TargetKind
	Categories     []policy.Category
	Severities     []policy.Severity
	StoreID        ids.StoreID
	BuyerID        ids.BuyerID
	AwaitingSeller bool
	Order          CaseOrder
}

type CaseCursor struct {
	At time.Time
	ID ids.CaseID
}

func (c CaseCursor) Valid() bool { return !c.At.IsZero() && !c.ID.IsZero() }

type CasePage struct {
	Cases []Case
	Next  *CaseCursor
}

type ReportReceived struct {
	EventID         uuid.UUID
	OccurredAt      time.Time
	ReportID        ids.ReportID
	SubmissionSeq   int32
	CaseID          ids.CaseID
	Target          Target
	ReporterBuyerID ids.BuyerID
	ReporterStoreID ids.StoreID
	Category        policy.Category
}

type ReportMarkedInsufficient struct {
	EventID         uuid.UUID
	OccurredAt      time.Time
	ReportID        ids.ReportID
	SubmissionSeq   int32
	ReporterBuyerID ids.BuyerID
	ReporterStoreID ids.StoreID
}

type CaseClosedEvent struct {
	EventID    uuid.UUID
	OccurredAt time.Time
	CaseID     ids.CaseID
	TargetKind TargetKind
	Outcome    Outcome
	Categories []policy.Category
}

type Reporter struct {
	ReportID ids.ReportID
	BuyerID  ids.BuyerID
	StoreID  ids.StoreID
	Mark     ReportMark
}

type ReporterSide string

const (
	ReporterSideBuyer ReporterSide = "BUYER"
	ReporterSideStore ReporterSide = "STORE"
)

type ReporterPage struct {
	Items []Reporter
	Next  uuid.UUID
}
