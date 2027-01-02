package moderation

import (
	"context"
	"embed"
	"io/fs"

	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/buyermeasure"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/governance"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/handle"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/measure"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/report"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/retain"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/retention"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/view"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
)

//go:embed db/migrations/*.sql db/migrations/atlas.sum
var migrationFiles embed.FS

func Migrations() fs.FS {
	sub, err := fs.Sub(migrationFiles, "db/migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

type (
	TargetKind = model.TargetKind

	Target = model.Target

	Decision = model.Decision

	Action = model.Action

	Outcome = model.Outcome

	Case = model.Case

	Report = model.Report

	Submission = model.Submission

	CaseDetail = model.CaseDetail

	CaseSnapshot = model.CaseSnapshot

	CaseReportListInput = model.CaseReportListInput

	CaseReportPage = model.CaseReportPage

	SubmitInput = model.SubmitInput

	SubmitResult = model.SubmitResult

	DecideInput   = model.DecideInput
	SubmissionRef = model.SubmissionRef

	ReportMark = model.ReportMark

	MarkReportInput = model.MarkReportInput

	ChangeSeverityInput = model.ChangeSeverityInput

	CreateInquiryResult = model.CreateInquiryResult

	RecordInquiryReplyResult = model.RecordInquiryReplyResult

	WithdrawInquiryResult = model.WithdrawInquiryResult

	CaseOrder = model.CaseOrder

	SubmissionFile = model.SubmissionFile

	CaseFinding = model.CaseFinding

	CaseMeasure = model.CaseMeasure

	CaseRelation = model.CaseRelation

	ReportReceived = model.ReportReceived

	CaseClosedEvent = model.CaseClosedEvent

	ReportMarkedInsufficient = model.ReportMarkedInsufficient

	Reporter = model.Reporter

	ReporterPage = model.ReporterPage

	ReporterSide = model.ReporterSide

	MyReport   = model.MyReport
	ReportItem = model.ReportItem

	ReportCursor = model.ReportCursor

	ReportPage = model.ReportPage

	CaseState = model.CaseState

	CaseFilter = model.CaseFilter

	ReportEntry       = model.ReportEntry
	ReportEntryFilter = model.ReportEntryFilter
	ReportEntryPage   = model.ReportEntryPage

	EnforcedBuyer       = buyermeasure.EnforcedBuyer
	EnforcedBuyerCursor = buyermeasure.EnforcedCursor
	EnforcedBuyerFilter = buyermeasure.EnforcedFilter
	EnforcedBuyerPage   = buyermeasure.EnforcedPage
	EnforcedMeasure     = buyermeasure.EnforcedMeasure

	CaseCursor = model.CaseCursor

	CasePage = model.CasePage
)

const (
	MyReportsMaxPageSize = model.MaxPageSize
	MaxSupplements       = model.MaxSupplements
)

const (
	TargetPost          = model.TargetPost
	TargetComment       = model.TargetComment
	TargetForumEntry    = model.TargetForumEntry
	TargetBuyer         = model.TargetBuyer
	TargetReview        = model.TargetReview
	TargetChatMessage   = model.TargetChatMessage
	TargetReviewReply   = model.TargetReviewReply
	TargetProduct       = model.TargetProduct
	TargetStore         = model.TargetStore
	DecisionViolation   = model.DecisionViolation
	DecisionNoViolation = model.DecisionNoViolation
	ActionWarn          = model.ActionWarn
	ActionRestrict      = model.ActionRestrict
	ActionBan           = model.ActionBan
	ActionTakedown      = model.ActionTakedown
	ActionBuyerTakedown = model.ActionBuyerTakedown
	OutcomeNone         = model.OutcomeNone
	OutcomeViolation    = model.OutcomeViolation
	OutcomeNoViolation  = model.OutcomeNoViolation

	CaseOutcomeInsufficient = model.OutcomeInsufficient
	CaseOutcomeDuplicate    = model.OutcomeDuplicate
	CaseOutcomeAbusive      = model.OutcomeAbusive
	MarkInsufficient        = model.MarkInsufficient
	MarkDuplicate           = model.MarkDuplicate
	MarkAbusive             = model.MarkAbusive
	CaseOrderCreateTime     = model.CaseOrderCreateTime
	CaseOrderDueTime        = model.CaseOrderDueTime
	ReporterSideBuyer       = model.ReporterSideBuyer
	ReporterSideStore       = model.ReporterSideStore
	CaseOpen                = model.CaseOpen
	CaseClosed              = model.CaseClosed

	ChatContextWindow = model.ChatContextWindow

	DailyReportLimit = model.DailyReportLimit

	RelationCreated = model.RelationCreated
	RelationReused  = model.RelationReused
	RelationLinked  = model.RelationLinked
)

type Module struct {
	d          ports
	governance *governance.Service
	measure    *measure.Service
	buyers     *buyermeasure.Service
	sanctions  *Sanctions
	report     *report.Service
	handle     *handle.Service
	retention  *Retention
	view       view.Reader
}

func New(d Deps) *Module {
	required.Deps("moderation.New", map[string]bool{"DB": d.DB == nil, "Jobs": d.Jobs == nil, "Events": d.Events == nil, "Social": d.Social == nil, "Review": d.Review == nil, "IM": d.IM == nil, "Seller": d.Seller == nil, "Buyer": d.Buyer == nil, "Catalog": d.Catalog == nil, "Identity": d.Identity == nil, "Media": d.Media == nil, "Payment": d.Payment == nil, "Calendar": d.Calendar == nil, "ContentMatch": d.ContentMatch == nil, "Orders": d.Orders == nil, "NewID": d.NewID == nil, "Now": d.Now == nil, "Preservation": d.Preservation == nil})
	return newModule(portsOf(d), contentOwners{catalog: d.Catalog, review: d.Review, im: d.IM, social: d.Social}, orderEvidence{catalog: d.Catalog})
}

func newModule(d ports, content measure.Content, evidence governance.OrderEvidence) *Module {
	if d.Audit == nil {
		d.Audit = adminaudit.New(d.DB, d.Now)
	}
	required.Deps("moderation.newModule", map[string]bool{"Logger": d.Logger == nil})
	sanctions := newSanctions(sanctionsPorts{
		Preservation: d.Preservation,
		Jobs:         d.Jobs, DB: d.DB, Events: d.Events, Social: d.Social, Review: d.Review, IM: d.IM, Seller: d.Seller, Catalog: d.Catalog, Identity: d.Identity,
		Media: d.Media, Payment: d.Payment, Calendar: d.Calendar, ContentMatch: d.ContentMatch, Audit: d.Audit, Now: d.Now, Logger: d.Logger,
		Buyer: d.Buyer,
	}, content)
	measures := sanctions.measure
	buyers := sanctions.buyers
	ret := newRetention(retentionPorts{Preservation: d.Preservation, DB: d.DB, Jobs: d.Jobs, Buyer: d.Buyer, Seller: d.Seller, Media: d.Media, Parties: d.Parties, Now: d.Now, Logger: d.Logger})
	return &Module{
		d:         d,
		sanctions: sanctions,
		measure:   measures,
		buyers:    buyers,
		governance: governance.New(governance.Deps{
			Preservation: d.Preservation,
			DB:           d.DB, Events: d.Events, Audit: d.Audit, Media: d.Media, Identity: d.Identity, Stores: d.Seller, Now: d.Now, Evidence: evidence,
			Snapshots: snapshotImages{social: d.Social, review: d.Review, im: d.IM, catalog: d.Catalog, buyer: d.Buyer, seller: d.Seller},
		}),
		report:    report.New(report.Deps{DB: d.DB, Events: d.Events, Social: d.Social, Review: d.Review, IM: d.IM, Seller: d.Seller, Buyer: d.Buyer, Catalog: d.Catalog, Orders: d.Orders, Media: d.Media, NewID: d.NewID, Now: d.Now}),
		handle:    handle.New(handle.Deps{DB: d.DB, Events: d.Events, NewID: d.NewID, Catalog: d.Catalog, Social: d.Social, Review: d.Review, IM: d.IM, Seller: d.Seller, Buyers: d.Buyer, Measures: measures, BuyerMeasures: buyers, Retain: retain.New(d.DB, d.Now, d.Preservation), Audit: d.Audit, Now: d.Now}),
		retention: ret,
		view:      view.Reader{DB: d.DB, Now: d.Now},
	}
}

type Retention struct{ svc *retention.Service }

func NewRetention(d RetentionDeps) *Retention {
	required.Deps("moderation.NewRetention", map[string]bool{"DB": d.DB == nil, "Jobs": d.Jobs == nil, "Buyer": d.Buyer == nil, "Seller": d.Seller == nil, "Media": d.Media == nil, "Now": d.Now == nil, "Preservation": d.Preservation == nil})
	return newRetention(retentionPortsOf(d))
}

func newRetention(d retentionPorts) *Retention {
	if d.DB == nil || d.Jobs == nil || d.Buyer == nil || d.Seller == nil || d.Media == nil || d.Now == nil {
		panic("moderation: missing retention dependency")
	}
	return &Retention{svc: retention.New(retention.Deps{Preservation: d.Preservation, DB: d.DB, Jobs: d.Jobs, Buyer: d.Buyer, Seller: d.Seller, Media: d.Media, Parties: d.Parties, Now: d.Now, Logger: d.Logger})}
}

func (r *Retention) PurgeExpiredReports(ctx context.Context) error {
	return r.svc.PurgeExpiredReports(ctx)
}

func (r *Retention) OnBuyerErasable(ctx context.Context, e buyer.BuyerErasable) error {
	return r.svc.OnBuyerErasable(ctx, e)
}

func (r *Retention) EraseReporter(ctx context.Context, buyerID ids.BuyerID, accountID ids.AccountID) error {
	return r.svc.EraseReporter(ctx, buyerID, accountID)
}

func (r *Retention) SweepReporters(ctx context.Context) (int, error) {
	return r.svc.SweepReporters(ctx)
}

func (r *Retention) AddWorkers(workers *river.Workers) { r.svc.AddWorkers(workers) }

func (r *Retention) PeriodicJobs() []*river.PeriodicJob { return r.svc.PeriodicJobs() }

func (m *Module) SubmitReport(ctx context.Context, in SubmitInput) (SubmitResult, error) {
	return m.report.Submit(ctx, in)
}

func (m *Module) CountsTowardReportLimit(ctx context.Context, in SubmitInput) (bool, error) {
	return m.report.CountsTowardReportLimit(ctx, in)
}

func (m *Module) MyReport(ctx context.Context, buyerID ids.BuyerID, id ids.ReportID) (MyReport, error) {
	return m.report.MyReport(ctx, buyerID, id)
}

func (m *Module) MyReports(ctx context.Context, buyerID ids.BuyerID, after *ReportCursor, size int32) (ReportPage, error) {
	return m.report.MyReports(ctx, buyerID, after, size)
}

func (m *Module) MyStoreReports(ctx context.Context, storeID ids.StoreID, after *ReportCursor, size int32) (ReportPage, error) {
	return m.report.MyStoreReports(ctx, storeID, after, size)
}

func (m *Module) CreateBuyerMeasure(ctx context.Context, in CreateBuyerMeasureInput) (CreateBuyerMeasureResult, error) {
	if in.CaseID == nil {
		return m.buyers.Create(ctx, in)
	}
	if err := m.requireCaseSubject(ctx, *in.CaseID, social.ActorBuyer, in.BuyerID.UUID()); err != nil {
		return CreateBuyerMeasureResult{}, err
	}
	return m.buyers.CreateForCase(ctx, in, m.handle.LockCaseForMeasure(*in.CaseID))
}

func (m *Module) UpdateBuyerMeasure(ctx context.Context, in UpdateBuyerMeasureInput) (BuyerMeasure, error) {
	return m.buyers.Update(ctx, in)
}

func (m *Module) RevokeBuyerMeasure(ctx context.Context, in RevokeBuyerMeasureInput) (BuyerMeasure, error) {
	return m.buyers.Revoke(ctx, in)
}

func (m *Module) BuyerMeasure(ctx context.Context, measureID ids.MeasureID) (BuyerMeasure, error) {
	return m.buyers.Measure(ctx, measureID)
}

func (m *Module) DecideCase(ctx context.Context, in DecideInput) (CaseDetail, error) {
	return m.handle.Decide(ctx, in)
}

func (m *Module) CaseReporters(ctx context.Context, caseID ids.CaseID, side ReporterSide, afterID uuid.UUID, size int32) (ReporterPage, error) {
	return m.view.CaseReporters(ctx, caseID, side, afterID, size)
}

type CaseReader struct{ view view.Reader }

func NewCaseReader(d *db.DB) *CaseReader { return &CaseReader{view: view.Reader{DB: d}} }

func (r *CaseReader) CaseReporters(ctx context.Context, caseID ids.CaseID, side ReporterSide, afterID uuid.UUID, size int32) (ReporterPage, error) {
	return r.view.CaseReporters(ctx, caseID, side, afterID, size)
}

func (m *Module) Case(ctx context.Context, id ids.CaseID) (CaseDetail, error) {
	return m.view.Case(ctx, id)
}

func (m *Module) CaseReports(ctx context.Context, in CaseReportListInput) (CaseReportPage, error) {
	return m.view.CaseReports(ctx, in)
}

func (m *Module) Cases(ctx context.Context, f CaseFilter, after *CaseCursor, size int32) (CasePage, error) {
	return m.view.Cases(ctx, f, after, size)
}

func (m *Module) ReportEntries(ctx context.Context, f ReportEntryFilter, after *ReportCursor, size int32) (ReportEntryPage, error) {
	return m.view.ReportEntries(ctx, f, after, size)
}

func (m *Module) EnforcedBuyers(ctx context.Context, f EnforcedBuyerFilter, after *EnforcedBuyerCursor, size int32) (EnforcedBuyerPage, error) {
	return m.buyers.EnforcedBuyers(ctx, f, after, size)
}

func (m *Module) CreatableMeasureKinds(ctx context.Context, c Case) ([]MeasureKind, error) {
	if !c.Open() {
		return nil, nil
	}
	if !c.SubjectBuyerID.IsZero() {
		return m.CreatableBuyerMeasureKinds(ctx, c.SubjectBuyerID)
	}
	return m.measure.CreatableKinds(ctx, c.SubjectStoreID, c.Target.Kind.TakedownOutsideDecision())
}

func (m *Module) CreatableBuyerMeasureKinds(ctx context.Context, buyerID ids.BuyerID) ([]MeasureKind, error) {
	kinds, err := m.buyers.CreatableKinds(ctx, buyerID)
	if err != nil {
		return nil, err
	}
	out := make([]MeasureKind, len(kinds))
	for i, k := range kinds {
		out[i] = MeasureKind(k)
	}
	return out, nil
}

func (m *Module) LiveBuyerAccountID(ctx context.Context, buyerID ids.BuyerID) (ids.AccountID, error) {
	return m.buyers.LiveAccountID(ctx, buyerID)
}

func (m *Module) OpenReportCounts(ctx context.Context, postIDs []uuid.UUID) (map[uuid.UUID]int64, error) {
	return m.view.OpenReportCounts(ctx, postIDs)
}

func (m *Module) Retention() *Retention { return m.retention }

func (m *Module) Sanctions() *Sanctions { return m.sanctions }

func (m *Module) PurgeExpiredReports(ctx context.Context) error {
	return m.retention.PurgeExpiredReports(ctx)
}

func (m *Module) SweepReporters(ctx context.Context) (int, error) {
	return m.retention.SweepReporters(ctx)
}

func InquiryWarning(c Case) string {
	if !c.WarnsBeforeInquiry() {
		return ""
	}
	return text.CaseInquiryChatWarning().String()
}
