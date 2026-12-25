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
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	platformretention "github.com/Will413028/hawkr/backend/internal/platform/retention"
)

const batchSize = 500

type Deps struct {
	DB      *db.DB
	Jobs    jobs.Enqueuer
	Buyer   *buyer.Module
	Seller  *seller.Module
	Parties preservation.PartyAccounts
	Now     func() time.Time
	Logger  *slog.Logger
}

type Service struct {
	d    Deps
	gate preservation.Gate
}

func New(d Deps) *Service {
	return &Service{d: d, gate: preservation.NewGate(preservation.New(d.DB, d.Now), d.Parties)}
}

var expiredReportHolds = preservation.Policy[reporterRow]{
	Job:    "moderation.purge_expired_reports",
	Buyers: func(r reporterRow) []int64 { return preservation.Optional(r.buyer) },
	Stores: func(r reporterRow) []int64 { return preservation.Optional(r.store) },
}

var eraseReporterHolds = preservation.Policy[int64]{Job: "moderation.erase_reporter", Accounts: preservation.Self}

func (s *Service) PurgeExpiredReports(ctx context.Context) error {
	cutoff := s.d.Now().UTC().Add(-platformretention.Period(platformretention.Appeal))
	if err := s.drain(ctx, "清除過期的檢舉說明", func(ctx context.Context, q *store.Queries, after uuid.UUID) ([]reporterRow, func([]uuid.UUID) error, error) {
		rows, err := q.ListExpiredDescriptions(ctx, store.ListExpiredDescriptionsParams{Cutoff: &cutoff, AfterID: after, MaxRows: batchSize})
		out := make([]reporterRow, len(rows))
		for i, r := range rows {
			out[i] = reporterRow{id: r.ID, buyer: r.ReporterBuyerID, store: r.ReporterStoreID}
		}
		return out, func(ids []uuid.UUID) error {
			_, err := q.ClearDescriptionsByID(ctx, ids)
			return err
		}, err
	}); err != nil {
		return err
	}
	return s.drain(ctx, "刪除過期的檢舉冪等紀錄", func(ctx context.Context, q *store.Queries, after uuid.UUID) ([]reporterRow, func([]uuid.UUID) error, error) {
		rows, err := q.ListExpiredReportRequests(ctx, store.ListExpiredReportRequestsParams{Cutoff: &cutoff, AfterID: after, MaxRows: batchSize})
		out := make([]reporterRow, len(rows))
		for i, r := range rows {
			out[i] = reporterRow{id: r.ReportID, buyer: r.ReporterBuyerID, store: r.ReporterStoreID}
		}
		return out, func(ids []uuid.UUID) error {
			_, err := q.DeleteReportRequestsByReport(ctx, ids)
			return err
		}, err
	})
}

type reporterRow struct {
	id           uuid.UUID
	buyer, store *int64
}

type expiredBatch func(ctx context.Context, q *store.Queries, after uuid.UUID) ([]reporterRow, func([]uuid.UUID) error, error)

func (s *Service) drain(ctx context.Context, what string, batch expiredBatch) error {
	var after uuid.UUID
	for {
		var n int
		var last uuid.UUID
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			n, last = 0, after
			rows, remove, err := batch(ctx, store.New(s.d.DB.Conn(ctx)), after)
			if err != nil || len(rows) == 0 {
				return err
			}
			n, last = len(rows), rows[len(rows)-1].id
			ids, err := s.unheld(ctx, rows)
			if err != nil || len(ids) == 0 {
				return err
			}
			return remove(ids)
		})
		if err != nil {
			return fmt.Errorf("moderation：%s：%w", what, err)
		}
		if n < batchSize {
			return nil
		}
		after = last
	}
}

func (s *Service) unheld(ctx context.Context, rows []reporterRow) ([]uuid.UUID, error) {
	free, _, err := expiredReportHolds.Split(ctx, s.gate, rows)
	if err != nil {
		return nil, fmt.Errorf("moderation：讀取依法保留：%w", err)
	}
	out := make([]uuid.UUID, len(free))
	for i, r := range free {
		out[i] = r.id
	}
	return out, nil
}

type EraseReporterArgs struct {
	BuyerID   int64 `json:"buyer_id" river:"unique"`
	AccountID int64 `json:"account_id" river:"unique"`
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

func (s *Service) EraseReporter(ctx context.Context, buyerID, accountID int64) error {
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

func (s *Service) OnStoreRetired(ctx context.Context, e seller.StoreRetired) error {
	q := store.New(s.d.DB.Conn(ctx))
	if _, err := q.ClearStoreReporterDescriptions(ctx, &e.StoreID); err != nil {
		return fmt.Errorf("moderation：清除店家檢舉人 %d 的說明：%w", e.StoreID, err)
	}
	if _, err := q.DeleteStoreReporterRequests(ctx, &e.StoreID); err != nil {
		return fmt.Errorf("moderation：刪除店家檢舉人 %d 的冪等紀錄：%w", e.StoreID, err)
	}
	if _, err := q.DeleteStoreReporterDailyCount(ctx, &e.StoreID); err != nil {
		return fmt.Errorf("moderation：刪除店家檢舉人 %d 的每日計數：%w", e.StoreID, err)
	}
	return nil
}

func (s *Service) clearReporter(ctx context.Context, buyerID, accountID int64) error {
	releasable, err := eraseReporterHolds.Releasable(ctx, s.gate, accountID)
	if err != nil || !releasable {
		return err
	}
	ids, err := s.d.Buyer.BuyerIDsByAccount(ctx, accountID)
	if err != nil {
		return err
	}
	if !slices.Contains(ids, buyerID) {
		ids = append(ids, buyerID)
	}
	q := store.New(s.d.DB.Conn(ctx))
	for _, id := range ids {
		if _, err := q.ClearReporterDescriptions(ctx, &id); err != nil {
			return fmt.Errorf("moderation：清除檢舉人 %d 的說明：%w", id, err)
		}
		if _, err := q.DeleteReporterRequests(ctx, &id); err != nil {
			return fmt.Errorf("moderation：刪除檢舉人 %d 的冪等紀錄：%w", id, err)
		}
		if _, err := q.DeleteReporterDailyCount(ctx, &id); err != nil {
			return fmt.Errorf("moderation：刪除檢舉人 %d 的每日計數：%w", id, err)
		}
	}
	return nil
}

const reporterSweepInterval = 15 * time.Minute

const reporterSweepBatch int32 = 100

func (s *Service) SweepReporters(ctx context.Context) (int, error) {
	total := 0
	var after int64
	var failures []error
	for {
		ids, err := store.New(s.d.DB.Conn(ctx)).ListErasableBuyersWithReporterData(ctx, store.ListErasableBuyersWithReporterDataParams{AfterID: after, MaxRows: reporterSweepBatch})
		if err != nil {
			return total, errors.Join(append(failures, fmt.Errorf("moderation：列出待清除的檢舉人：%w", err))...)
		}
		for _, id := range ids {
			after = id
			if err := s.enqueueReporter(ctx, id); err != nil {
				failures = append(failures, fmt.Errorf("moderation：補排檢舉人 %d：%w", id, err))
				continue
			}
			total++
		}
		if len(ids) < int(reporterSweepBatch) {
			return total, errors.Join(failures...)
		}
	}
}

func (s *Service) enqueueReporter(ctx context.Context, buyerID int64) error {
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
