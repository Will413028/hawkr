package moderation

import (
	"context"
	"embed"
	"io/fs"
	"log/slog"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/preservation"

	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/accountsuspension"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/handle"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/report"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/retention"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/view"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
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

	CaseDetail = model.CaseDetail

	SubmitInput = model.SubmitInput

	SubmitResult = model.SubmitResult

	DecideInput = model.DecideInput

	ReverseInput = model.ReverseInput

	ReportReceived = model.ReportReceived

	CaseClosedEvent = model.CaseClosedEvent

	Reporter = model.Reporter

	ReporterPage = model.ReporterPage

	ReporterSide = model.ReporterSide

	Reversal = model.Reversal

	ReportItem = model.ReportItem

	ReportCursor = model.ReportCursor

	ReportPage = model.ReportPage

	CaseState = model.CaseState

	CaseFilter = model.CaseFilter

	CaseCursor = model.CaseCursor

	CasePage = model.CasePage
)

const MyReportsMaxPageSize = model.MaxPageSize

const (
	TargetPost          = model.TargetPost
	TargetComment       = model.TargetComment
	TargetForumEntry    = model.TargetForumEntry
	TargetBuyer         = model.TargetBuyer
	TargetReview        = model.TargetReview
	TargetChatMessage   = model.TargetChatMessage
	TargetReviewReply   = model.TargetReviewReply
	DecisionViolation   = model.DecisionViolation
	DecisionNoViolation = model.DecisionNoViolation
	ActionHide          = model.ActionHide
	ActionWarn          = model.ActionWarn
	ActionBan           = model.ActionBan
	ActionTakedown      = model.ActionTakedown
	OutcomeNone         = model.OutcomeNone
	OutcomeViolation    = model.OutcomeViolation
	OutcomeNoViolation  = model.OutcomeNoViolation
	ReporterSideBuyer   = model.ReporterSideBuyer
	ReporterSideStore   = model.ReporterSideStore
	CaseOpen            = model.CaseOpen
	CaseClosed          = model.CaseClosed

	ChatContextWindow = model.ChatContextWindow

	DailyReportLimit = model.DailyReportLimit

	SourceRefPrefix = handle.SourceRefPrefix
)

type Deps struct {
	Jobs       jobs.Enqueuer
	DB         *db.DB
	Events     *events.Bus
	Social     *social.Module
	Review     *review.Module
	IM         *im.Module
	Seller     *seller.Module
	Buyer      *buyer.Module
	Suspension *accountsuspension.Module
	Parties    preservation.PartyAccounts
	NewID      func() uuid.UUID
	Now        func() time.Time
	Logger     *slog.Logger
}

type Module struct {
	d         Deps
	report    *report.Service
	handle    *handle.Service
	retention *Retention
	view      view.Reader
}

func New(d Deps) *Module {
	if d.DB == nil || d.Jobs == nil || d.Events == nil || d.Social == nil || d.Review == nil || d.IM == nil || d.Seller == nil || d.Buyer == nil || d.Suspension == nil || d.NewID == nil || d.Now == nil {
		panic("moderation: missing dependency")
	}
	ret := NewRetention(RetentionDeps{DB: d.DB, Jobs: d.Jobs, Buyer: d.Buyer, Seller: d.Seller, Parties: d.Parties, Now: d.Now, Logger: d.Logger})
	return &Module{
		d:         d,
		report:    report.New(report.Deps{DB: d.DB, Events: d.Events, Social: d.Social, Review: d.Review, IM: d.IM, Seller: d.Seller, Buyer: d.Buyer, NewID: d.NewID, Now: d.Now}),
		handle:    handle.New(handle.Deps{DB: d.DB, Events: d.Events, NewID: d.NewID, Social: d.Social, Review: d.Review, IM: d.IM, Seller: d.Seller, Buyer: d.Buyer, Suspension: d.Suspension, Audit: adminaudit.New(d.DB, d.Now), Now: d.Now}),
		retention: ret,
		view:      view.Reader{DB: d.DB},
	}
}

type RetentionDeps struct {
	DB      *db.DB
	Jobs    jobs.Enqueuer
	Buyer   *buyer.Module
	Seller  *seller.Module
	Parties preservation.PartyAccounts
	Now     func() time.Time
	Logger  *slog.Logger
}

type Retention struct{ svc *retention.Service }

func NewRetention(d RetentionDeps) *Retention {
	if d.DB == nil || d.Jobs == nil || d.Buyer == nil || d.Seller == nil || d.Now == nil {
		panic("moderation: missing retention dependency")
	}
	return &Retention{svc: retention.New(retention.Deps{DB: d.DB, Jobs: d.Jobs, Buyer: d.Buyer, Seller: d.Seller, Parties: d.Parties, Now: d.Now, Logger: d.Logger})}
}

func (r *Retention) PurgeExpiredReports(ctx context.Context) error {
	return r.svc.PurgeExpiredReports(ctx)
}

func (r *Retention) OnStoreRetired(ctx context.Context, e seller.StoreRetired) error {
	return r.svc.OnStoreRetired(ctx, e)
}

func (r *Retention) OnBuyerErasable(ctx context.Context, e buyer.BuyerErasable) error {
	return r.svc.OnBuyerErasable(ctx, e)
}

func (r *Retention) EraseReporter(ctx context.Context, buyerID, accountID int64) error {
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

func (m *Module) MyReports(ctx context.Context, buyerID int64, after *ReportCursor, size int32) (ReportPage, error) {
	return m.report.MyReports(ctx, buyerID, after, size)
}

func (m *Module) MyStoreReports(ctx context.Context, storeID int64, after *ReportCursor, size int32) (ReportPage, error) {
	return m.report.MyStoreReports(ctx, storeID, after, size)
}

func (m *Module) DecideCase(ctx context.Context, in DecideInput) (CaseDetail, error) {
	return m.handle.Decide(ctx, in)
}

func (m *Module) ReverseHide(ctx context.Context, in ReverseInput) (CaseDetail, error) {
	return m.handle.Reverse(ctx, in)
}

func (m *Module) CaseReporters(ctx context.Context, caseID uuid.UUID, side ReporterSide, afterID int64, size int32) (ReporterPage, error) {
	return m.view.CaseReporters(ctx, caseID, side, afterID, size)
}

type CaseReader struct{ view view.Reader }

func NewCaseReader(d *db.DB) *CaseReader { return &CaseReader{view: view.Reader{DB: d}} }

func (r *CaseReader) CaseReporters(ctx context.Context, caseID uuid.UUID, side ReporterSide, afterID int64, size int32) (ReporterPage, error) {
	return r.view.CaseReporters(ctx, caseID, side, afterID, size)
}

func (m *Module) Case(ctx context.Context, id uuid.UUID) (CaseDetail, error) {
	return m.view.Case(ctx, id)
}

func (m *Module) Cases(ctx context.Context, f CaseFilter, after *CaseCursor, size int32) (CasePage, error) {
	return m.view.Cases(ctx, f, after, size)
}

func (m *Module) OpenReportCounts(ctx context.Context, postIDs []uuid.UUID) (map[uuid.UUID]int64, error) {
	return m.view.OpenReportCounts(ctx, postIDs)
}

func (m *Module) Retention() *Retention { return m.retention }

func (m *Module) PurgeExpiredReports(ctx context.Context) error {
	return m.retention.PurgeExpiredReports(ctx)
}

func (m *Module) SweepReporters(ctx context.Context) (int, error) {
	return m.retention.SweepReporters(ctx)
}

func (m *Module) AddWorkers(workers *river.Workers) { m.retention.AddWorkers(workers) }

func (m *Module) PeriodicJobs() []*river.PeriodicJob { return m.retention.PeriodicJobs() }
