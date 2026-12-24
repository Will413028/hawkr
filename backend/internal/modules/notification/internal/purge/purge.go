package purge

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const retentionDays = 180

const batchSize = 500

const SweepInterval = 24 * time.Hour

type Deps struct {
	DB       *db.DB
	Jobs     jobs.Enqueuer
	Now      func() time.Time
	Logger   *slog.Logger
	Departed func(ctx context.Context, audience model.Audience, accountID, storeID int64) (Departure, error)
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

type Swept struct{ Deliveries, Intents, InboxItems int64 }

func (s *Service) Sweep(ctx context.Context) (Swept, error) {
	cutoff := s.d.Now().UTC().Add(-retentionDays * 24 * time.Hour)
	var out Swept
	steps := []struct {
		name string
		n    *int64
		run  func(q *store.Queries) (int64, error)
	}{
		{"投遞紀錄", &out.Deliveries, func(q *store.Queries) (int64, error) {
			return q.DeleteExpiredDeliveries(ctx, store.DeleteExpiredDeliveriesParams{Cutoff: cutoff, MaxRows: batchSize})
		}},
		{"意圖", &out.Intents, func(q *store.Queries) (int64, error) {
			return q.DeleteExpiredIntents(ctx, store.DeleteExpiredIntentsParams{Cutoff: cutoff, MaxRows: batchSize})
		}},
		{"收件匣", &out.InboxItems, func(q *store.Queries) (int64, error) {
			return q.DeleteExpiredInboxItems(ctx, store.DeleteExpiredInboxItemsParams{Cutoff: cutoff, MaxRows: batchSize})
		}},
	}
	for _, step := range steps {
		n, err := s.batches(ctx, step.run)
		*step.n = n
		if err != nil {
			return out, fmt.Errorf("清除過期的%s：%w", step.name, err)
		}
	}
	return out, nil
}

func (s *Service) batches(ctx context.Context, run func(q *store.Queries) (int64, error)) (int64, error) {
	var total int64
	for {
		var n int64
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			var err error
			n, err = run(store.New(s.d.DB.Conn(ctx)))
			return err
		})
		if err != nil {
			return total, err
		}
		total += n
		if n < batchSize {
			return total, nil
		}
	}
}

type SweepArgs struct{}

func (SweepArgs) Kind() string { return "notification.retention_sweep" }

func (SweepArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(SweepInterval)
	o.MaxAttempts = 3
	return o
}

type sweepWorker struct {
	river.WorkerDefaults[SweepArgs]
	svc *Service
}

func (w *sweepWorker) Work(ctx context.Context, _ *river.Job[SweepArgs]) error {
	swept, err := w.svc.Sweep(ctx)
	if err != nil {
		return err
	}
	w.svc.log().InfoContext(ctx, "通知保留期清除完成", "deliveries", swept.Deliveries, "intents", swept.Intents, "inbox_items", swept.InboxItems)
	return nil
}

func (w *sweepWorker) Timeout(*river.Job[SweepArgs]) time.Duration { return 5 * time.Minute }

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(SweepInterval),
			func() (river.JobArgs, *river.InsertOpts) { return SweepArgs{}, nil },
			&river.PeriodicJobOpts{ID: "notification.retention_sweep", RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(SweepInterval),
			func() (river.JobArgs, *river.InsertOpts) { return TokenSweepArgs{}, nil },
			&river.PeriodicJobOpts{ID: "notification.token_sweep", RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(SweepInterval),
			func() (river.JobArgs, *river.InsertOpts) { return DepartedSweepArgs{}, nil },
			&river.PeriodicJobOpts{ID: "notification.departed_sweep", RunOnStart: true},
		),
	}
}

func (s *Service) log() *slog.Logger {
	if s.d.Logger != nil {
		return s.d.Logger
	}
	return slog.Default()
}

func AddWorkers(workers *river.Workers, s *Service) {
	river.AddWorker(workers, &sweepWorker{svc: s})
	river.AddWorker(workers, &recipientWorker{svc: s})
	river.AddWorker(workers, &tokenSweepWorker{svc: s})
	river.AddWorker(workers, &departedSweepWorker{svc: s})
}
