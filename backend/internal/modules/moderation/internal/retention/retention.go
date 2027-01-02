package retention

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/retain"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	platformretention "github.com/Will413028/hawkr/backend/internal/platform/retention"
)

const batchSize = 500

type Deps struct {
	DB           *db.DB
	Jobs         jobs.Enqueuer
	Buyer        *buyer.Module
	Seller       *seller.Module
	Media        media.Vault
	Parties      platformretention.PartyAccounts
	Now          func() time.Time
	Logger       *slog.Logger
	Preservation *preservation.Module
}

type Service struct {
	d      Deps
	gate   platformretention.Gate
	retain *retain.Retainer
}

func New(d Deps) *Service {
	return &Service{d: d, gate: platformretention.NewGate(d.Preservation, d.Parties), retain: retain.New(d.DB, d.Now, d.Preservation)}
}

var expiredReportHolds = platformretention.Policy[purgeRow]{
	Job: "moderation.purge_expired_reports",
	Buyers: func(r purgeRow) []ids.BuyerID {
		return append(platformretention.Optional(r.reporterBuyer), platformretention.Optional(r.subjectBuyer)...)
	},
	Stores: func(r purgeRow) []ids.StoreID {
		return append(platformretention.Optional(r.reporterStore), platformretention.Optional(r.subjectStore)...)
	},
}

var eraseReporterHolds = platformretention.Policy[ids.AccountID]{Job: "moderation.erase_reporter", Accounts: platformretention.Self[ids.AccountID]}

type purgeRow struct {
	id            ids.ReportID
	caseID        ids.CaseID
	reporterBuyer *ids.BuyerID
	reporterStore *ids.StoreID
	subjectBuyer  *ids.BuyerID
	subjectStore  *ids.StoreID
}

func (s *Service) PurgeExpiredReports(ctx context.Context) error {
	closedBy := s.d.Now().UTC().Add(-platformretention.Period(platformretention.Appeal))
	_, err := platformretention.Drain(ctx, s.d.DB, s.gate, expiredReportHolds, batchSize,
		func(ctx context.Context, after uuid.UUID) ([]purgeRow, error) {
			return s.lockPurgeRows(ctx, closedBy, after)
		},
		func(r purgeRow) uuid.UUID { return r.id.UUID() },
		s.purgeClearable)
	if err != nil {
		return fmt.Errorf("moderation：清除過期的檢舉資料：%w", err)
	}
	return nil
}

func (s *Service) lockPurgeRows(ctx context.Context, closedBy time.Time, after uuid.UUID) ([]purgeRow, error) {
	q := store.New(s.d.DB.Conn(ctx))
	candidates, err := q.ListPurgeCandidates(ctx, store.ListPurgeCandidatesParams{ClosedBy: closedBy, AfterID: after, MaxRows: batchSize})
	if err != nil || len(candidates) == 0 {
		return nil, err
	}
	idList, caseIDs := make([]ids.ReportID, len(candidates)), make([]ids.CaseID, len(candidates))
	for i, c := range candidates {
		idList[i], caseIDs[i] = c.ID, c.CaseID
	}
	if _, err := q.LockCasesByID(ctx, ids.UUIDs(caseIDs)); err != nil {
		return nil, err
	}
	locked, err := q.LockPurgeReports(ctx, ids.UUIDs(idList))
	if err != nil {
		return nil, err
	}
	out := make([]purgeRow, len(locked))
	for i, r := range locked {
		out[i] = purgeRow{id: r.ID, caseID: r.CaseID, reporterBuyer: r.ReporterBuyerID, reporterStore: r.ReporterStoreID, subjectBuyer: r.SubjectBuyerID, subjectStore: r.SubjectStoreID}
	}
	return out, nil
}

func (s *Service) purgeClearable(ctx context.Context, free, held []purgeRow) (int64, error) {
	var caseIDs []ids.CaseID
	for _, r := range slices.Concat(free, held) {
		caseIDs = append(caseIDs, r.caseID)
	}
	if len(caseIDs) == 0 {
		return 0, nil
	}
	clocks, err := s.retain.CaseClocks(ctx, caseIDs)
	if err != nil {
		return 0, err
	}
	now := s.d.Now().UTC()
	var idList []ids.ReportID
	for i, r := range slices.Concat(free, held) {
		clock := clocks[r.caseID]
		clock.LegalHold = i >= len(free)
		if retain.ClearableBy(clock, now) {
			idList = append(idList, r.id)
		}
	}
	if len(idList) == 0 {
		return 0, nil
	}
	q := store.New(s.d.DB.Conn(ctx))
	if _, err := q.ClearDescriptionsByID(ctx, store.ClearDescriptionsByIDParams{Now: now, Ids: ids.UUIDs(idList)}); err != nil {
		return 0, err
	}
	assets, err := q.ClearEvidenceByID(ctx, store.ClearEvidenceByIDParams{Now: now, Ids: ids.UUIDs(idList)})
	if err != nil {
		return 0, err
	}
	if err := s.d.Media.MarkDeleted(ctx, ids.FromSlice[ids.AssetID](assets)); err != nil {
		return 0, err
	}
	if _, err := q.DeleteReportRequestsByReport(ctx, ids.UUIDs(idList)); err != nil {
		return 0, err
	}
	return int64(len(idList)), nil
}

type EraseReporterArgs struct {
	BuyerID   ids.BuyerID   `json:"buyer_id" river:"unique"`
	AccountID ids.AccountID `json:"account_id" river:"unique"`
}

func (EraseReporterArgs) Kind() string { return "moderation.erase_reporter" }

func (EraseReporterArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(10)
}

func (s *Service) OnBuyerErasable(ctx context.Context, e buyer.BuyerErasable) error {
	args := EraseReporterArgs{BuyerID: e.BuyerID, AccountID: e.AccountID}
	opts := args.InsertOpts()
	return s.d.Jobs.Enqueue(ctx, args, &opts)
}

func (s *Service) EraseReporter(ctx context.Context, buyerID ids.BuyerID, accountID ids.AccountID) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		return s.clearReporter(ctx, buyerID, accountID)
	})
}

type eraseReporterWorker struct {
	river.WorkerDefaults[EraseReporterArgs]
	svc *Service
}

func (w *eraseReporterWorker) Work(ctx context.Context, job *river.Job[EraseReporterArgs]) error {
	return w.svc.EraseReporter(ctx, job.Args.BuyerID, job.Args.AccountID)
}

func ClearStoreReporterRecords(ctx context.Context, d *db.DB, storeID ids.StoreID) error {
	q := store.New(d.Conn(ctx))
	if _, err := q.DeleteStoreReporterDailyCount(ctx, &storeID); err != nil {
		return fmt.Errorf("moderation：刪除店家檢舉人 %s 的每日計數：%w", storeID, err)
	}
	if _, err := q.DeleteStoreReporterRequests(ctx, &storeID); err != nil {
		return fmt.Errorf("moderation：刪除店家檢舉人 %s 的冪等紀錄：%w", storeID, err)
	}
	return nil
}

func (s *Service) clearReporter(ctx context.Context, buyerID ids.BuyerID, accountID ids.AccountID) error {
	releasable, err := eraseReporterHolds.Releasable(ctx, s.gate, accountID)
	if err != nil || !releasable {
		return err
	}
	idList, err := s.d.Buyer.BuyerIDsByAccount(ctx, accountID)
	if err != nil {
		return err
	}
	if !slices.Contains(idList, buyerID) {
		idList = append(idList, buyerID)
	}
	q := store.New(s.d.DB.Conn(ctx))
	for _, id := range idList {
		if _, err := q.DeleteReporterDailyCount(ctx, &id); err != nil {
			return fmt.Errorf("moderation：刪除檢舉人 %s 的每日計數：%w", id, err)
		}
		if _, err := q.DeleteReporterRequests(ctx, &id); err != nil {
			return fmt.Errorf("moderation：刪除檢舉人 %s 的冪等紀錄：%w", id, err)
		}
	}
	return nil
}

const reporterSweepInterval = 15 * time.Minute

const reporterSweepBatch int32 = 100

func (s *Service) SweepReporters(ctx context.Context) (int, error) {
	total := 0
	var after ids.BuyerID
	var failures []error
	for {
		idList, err := store.New(s.d.DB.Conn(ctx)).ListErasableBuyersWithReporterData(ctx, store.ListErasableBuyersWithReporterDataParams{AfterID: after.UUID(), MaxRows: reporterSweepBatch})
		if err != nil {
			return total, errors.Join(append(failures, fmt.Errorf("moderation：列出待清除的檢舉人：%w", err))...)
		}
		for _, id := range idList {
			after = id
			if err := s.enqueueReporter(ctx, id); err != nil {
				failures = append(failures, fmt.Errorf("moderation：補排檢舉人 %s：%w", id, err))
				continue
			}
			total++
		}
		if len(idList) < int(reporterSweepBatch) {
			return total, errors.Join(failures...)
		}
	}
}

func (s *Service) enqueueReporter(ctx context.Context, buyerID ids.BuyerID) error {
	accountID, err := s.d.Buyer.AccountIDByBuyerID(ctx, buyerID)
	if err != nil {
		return err
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		return s.OnBuyerErasable(ctx, buyer.BuyerErasable{BuyerID: buyerID, AccountID: accountID})
	})
}

type SweepReportersArgs struct{}

func (SweepReportersArgs) Kind() string { return "moderation.erase_reporter_sweep" }

func (SweepReportersArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(reporterSweepInterval)
	o.MaxAttempts = 1
	return o
}

type sweepReportersWorker struct {
	river.WorkerDefaults[SweepReportersArgs]
	svc *Service
}

func (w *sweepReportersWorker) Work(ctx context.Context, _ *river.Job[SweepReportersArgs]) error {
	_, err := w.svc.SweepReporters(ctx)
	return err
}

func (w *sweepReportersWorker) Timeout(*river.Job[SweepReportersArgs]) time.Duration {
	return 10 * time.Minute
}

type PurgeExpiredReportsArgs struct{}

func (PurgeExpiredReportsArgs) Kind() string { return "moderation.purge_expired_reports" }

func (PurgeExpiredReportsArgs) InsertOpts() river.InsertOpts {
	return jobs.SweepOpts(12 * time.Hour)
}

type purgeWorker struct {
	river.WorkerDefaults[PurgeExpiredReportsArgs]
	svc *Service
}

func (w *purgeWorker) Work(ctx context.Context, _ *river.Job[PurgeExpiredReportsArgs]) error {
	return w.svc.PurgeExpiredReports(ctx)
}

func (w *purgeWorker) Timeout(*river.Job[PurgeExpiredReportsArgs]) time.Duration {
	return 30 * time.Minute
}

func (s *Service) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &purgeWorker{svc: s})
	river.AddWorker(workers, &eraseReporterWorker{svc: s})
	river.AddWorker(workers, &sweepReportersWorker{svc: s})
}

func (s *Service) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{river.NewPeriodicJob(
		river.PeriodicInterval(24*time.Hour),
		func() (river.JobArgs, *river.InsertOpts) { return PurgeExpiredReportsArgs{}, nil },
		&river.PeriodicJobOpts{ID: "moderation.purge_expired_reports", RunOnStart: true},
	), river.NewPeriodicJob(
		river.PeriodicInterval(reporterSweepInterval),
		func() (river.JobArgs, *river.InsertOpts) { return SweepReportersArgs{}, nil },
		&river.PeriodicJobOpts{ID: "moderation.erase_reporter_sweep", RunOnStart: true},
	)}
}
