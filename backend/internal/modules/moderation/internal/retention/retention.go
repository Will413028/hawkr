package retention

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	platformretention "github.com/Will413028/hawkr/backend/internal/platform/retention"
)

const batchSize = 500

// Deps 是保留期清理的依賴，全部必填（Logger 可為空）。
type Deps struct {
	DB     *db.DB
	Buyer  *buyer.Module
	Now    func() time.Time
	Logger *slog.Logger
}

// Service 是保留期清理與檢舉人資料清除的 use case。
type Service struct{ d Deps }

// New 建立服務。
func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) PurgeExpiredReports(ctx context.Context) error {
	cutoff := s.d.Now().UTC().Add(-platformretention.Period(platformretention.Appeal))
	if err := s.drain(ctx, "清除過期的檢舉說明", func(q *store.Queries) (int64, error) {
		return q.ClearExpiredDescriptionsBatch(ctx, store.ClearExpiredDescriptionsBatchParams{Cutoff: &cutoff, MaxRows: batchSize})
	}); err != nil {
		return err
	}
	return s.drain(ctx, "刪除過期的檢舉冪等紀錄", func(q *store.Queries) (int64, error) {
		return q.DeleteExpiredReportRequestsBatch(ctx, store.DeleteExpiredReportRequestsBatchParams{Cutoff: &cutoff, MaxRows: batchSize})
	})
}

func (s *Service) drain(ctx context.Context, what string, batch func(q *store.Queries) (int64, error)) error {
	for {
		var n int64
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			var err error
			n, err = batch(store.New(s.d.DB.Conn(ctx)))
			return err
		})
		if err != nil {
			return fmt.Errorf("moderation：%s：%w", what, err)
		}
		if n < batchSize {
			return nil
		}
	}
}

// OnBuyerDeletionRequested 是買家進入刪除中時同 transaction 的訂閱者（單體規則 4 的原子狀態變更）：清掉這位檢舉人（含同一帳號的歷史身分）全部檢舉的說明、冪等紀錄與每日計數列；
// 檢舉列與 reporter_buyer_id 留著。冪等。
func (s *Service) OnBuyerDeletionRequested(ctx context.Context, e buyer.BuyerDeletionRequested) error {
	return s.clearReporter(ctx, e.BuyerID, e.AccountID)
}

// OnBuyerDeleted 是買家關閉時同 transaction 的訂閱者：同 OnBuyerDeletionRequested（沒有開啟中的訂單時買家直接關閉，只發這個事件）。
func (s *Service) OnBuyerDeleted(ctx context.Context, e buyer.BuyerDeleted) error {
	return s.clearReporter(ctx, e.BuyerID, e.AccountID)
}

// OnStoreRetired 是店家退場時同 transaction 的訂閱者：清掉該店以檢舉人身分送出的全部檢舉的說明、冪等紀錄與每日計數列（店家額度與買家分開計）；
// 檢舉列與 reporter_store_id 留著。冪等。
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

type PurgeExpiredReportsArgs struct{}

// Kind 是 River 的 job 種類。
func (PurgeExpiredReportsArgs) Kind() string { return "moderation.purge_expired_reports" }

// InsertOpts 讓同一個時段內的排程與重啟合併。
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

// AddWorkers 登記清除的 worker。
func (s *Service) AddWorkers(workers *river.Workers) { river.AddWorker(workers, &purgeWorker{svc: s}) }

func (s *Service) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{river.NewPeriodicJob(
		river.PeriodicInterval(24*time.Hour),
		func() (river.JobArgs, *river.InsertOpts) { return PurgeExpiredReportsArgs{}, nil },
		&river.PeriodicJobOpts{ID: "moderation.purge_expired_reports", RunOnStart: true},
	)}
}
