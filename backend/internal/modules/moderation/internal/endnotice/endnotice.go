package endnotice

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type Args struct {
	MeasureID ids.MeasureID `json:"measure_id" river:"unique"`
	EndsAt    time.Time     `json:"ends_at" river:"unique"`
}

func (Args) Kind() string { return "moderation.notify_measure_end" }

func (Args) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(10) }

type SweepArgs struct{}

func (SweepArgs) Kind() string { return "moderation.notify_measure_end_sweep" }

func (SweepArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(sweepInterval)
	o.MaxAttempts = 1
	return o
}

const sweepInterval = 15 * time.Minute

const sweepBatch int32 = 100

var ErrNotDue = errors.New("moderation: measure has not ended yet")

func Schedule(ctx context.Context, enqueuer jobs.Enqueuer, measureID ids.MeasureID, endsAt *time.Time) error {
	if endsAt == nil {
		return nil
	}
	args := Args{MeasureID: measureID, EndsAt: endsAt.UTC()}
	opts := args.InsertOpts()
	opts.ScheduledAt = args.EndsAt
	if err := enqueuer.Enqueue(ctx, args, &opts); err != nil {
		return fmt.Errorf("moderation：排措施的到期通知：%w", err)
	}
	return nil
}

type Deps struct {
	DB    *db.DB
	Jobs  jobs.Enqueuer
	Now   func() time.Time
	Buyer func(context.Context, Args) error
	Store func(context.Context, Args) error
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) Notify(ctx context.Context, args Args) error {
	_, err := store.New(s.d.DB.Conn(ctx)).BuyerMeasureByID(ctx, args.MeasureID)
	if errors.Is(err, pgx.ErrNoRows) {
		return s.d.Store(ctx, args)
	}
	if err != nil {
		return fmt.Errorf("moderation：讀取措施 %s：%w", args.MeasureID, err)
	}
	return s.d.Buyer(ctx, args)
}

func (s *Service) Sweep(ctx context.Context) (int, error) {
	total := 0
	var after time.Time
	var afterID ids.MeasureID
	var failures []error
	for {
		rows, err := store.New(s.d.DB.Conn(ctx)).DueEndNotices(ctx, store.DueEndNoticesParams{Now: s.d.Now().UTC(), AfterEndsAt: after, AfterID: afterID.UUID(), MaxRows: sweepBatch})
		if err != nil {
			return total, errors.Join(append(failures, fmt.Errorf("moderation：列出到期未通知的措施：%w", err))...)
		}
		for _, row := range rows {
			after, afterID = row.EndsAt, row.ID
			if err := s.d.DB.InTx(ctx, func(ctx context.Context) error { return Schedule(ctx, s.d.Jobs, row.ID, &row.EndsAt) }); err != nil {
				failures = append(failures, fmt.Errorf("moderation：補排措施 %s 的到期通知：%w", row.ID, err))
				continue
			}
			total++
		}
		if len(rows) < int(sweepBatch) {
			return total, errors.Join(failures...)
		}
	}
}

type notifyWorker struct {
	river.WorkerDefaults[Args]
	s *Service
}

func (w *notifyWorker) Work(ctx context.Context, job *river.Job[Args]) error {
	err := w.s.Notify(ctx, job.Args)
	if errors.Is(err, ErrNotDue) {
		return river.JobSnooze(max(job.Args.EndsAt.Sub(w.s.d.Now()), time.Second))
	}
	return err
}

type sweepWorker struct {
	river.WorkerDefaults[SweepArgs]
	s *Service
}

func (w *sweepWorker) Work(ctx context.Context, _ *river.Job[SweepArgs]) error {
	_, err := w.s.Sweep(ctx)
	return err
}

func (w *sweepWorker) Timeout(*river.Job[SweepArgs]) time.Duration {
	return 10 * time.Minute
}

func (s *Service) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &notifyWorker{s: s})
	river.AddWorker(workers, &sweepWorker{s: s})
}

func (s *Service) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{river.NewPeriodicJob(
		river.PeriodicInterval(sweepInterval),
		func() (river.JobArgs, *river.InsertOpts) { return SweepArgs{}, nil },
		&river.PeriodicJobOpts{ID: "moderation.notify_measure_end_sweep", RunOnStart: true},
	)}
}
