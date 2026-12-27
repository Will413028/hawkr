package buyermeasure

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type NotifyEndArgs struct {
	MeasureID uuid.UUID `json:"measure_id" river:"unique"`
	EndsAt    time.Time `json:"ends_at" river:"unique"`
}

func (NotifyEndArgs) Kind() string { return "moderation.notify_buyer_measure_end" }

func (NotifyEndArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(10) }

type NotifyEndSweepArgs struct{}

func (NotifyEndSweepArgs) Kind() string { return "moderation.notify_buyer_measure_end_sweep" }

func (NotifyEndSweepArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(endSweepInterval)
	o.MaxAttempts = 1
	return o
}

const endSweepInterval = 15 * time.Minute

const endSweepBatch int32 = 100

var errNotDue = errors.New("moderation: buyer measure has not ended yet")

func (s *Service) scheduleEndNotice(ctx context.Context, measureID uuid.UUID, endsAt *time.Time) error {
	if endsAt == nil {
		return nil
	}
	args := NotifyEndArgs{MeasureID: measureID, EndsAt: endsAt.UTC()}
	opts := args.InsertOpts()
	opts.ScheduledAt = args.EndsAt
	if err := s.d.Jobs.Enqueue(ctx, args, &opts); err != nil {
		return fmt.Errorf("moderation：排買家措施的到期通知：%w", err)
	}
	return nil
}

func (s *Service) NotifyEnd(ctx context.Context, args NotifyEndArgs) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		row, err := q.BuyerMeasureByID(ctx, args.MeasureID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		deleted, err := s.d.Accounts.LockAccount(ctx, row.AccountID)
		if err != nil {
			return err
		}
		if _, err := s.d.Buyers.LockExisting(ctx, []int64{*row.BuyerID}); err != nil {
			return err
		}
		if row, err = q.BuyerMeasureForUpdate(ctx, args.MeasureID); err != nil {
			return err
		}
		if row.Status != statusEnforced || row.EndsAt == nil || !row.EndsAt.Equal(args.EndsAt) || row.EndNotifiedAt != nil {
			return nil
		}
		now := s.now()
		if row.EndsAt.After(now) {
			return errNotDue
		}
		if err := q.MarkBuyerEndNotified(ctx, store.MarkBuyerEndNotifiedParams{ID: row.ID, Now: now}); err != nil {
			return fmt.Errorf("moderation：記下到期通知：%w", err)
		}
		if deleted {
			return nil
		}
		other, err := s.otherActive(ctx, *row.BuyerID, row.ID, now)
		if err != nil {
			return err
		}
		deadline, err := s.openAppealDeadline(ctx, row.ID, row.CreatedAt, now)
		if err != nil {
			return err
		}
		return events.Publish(ctx, s.d.Events, BuyerMeasureEnded{
			EventID: uuid.NewV7(), OccurredAt: now, MeasureID: row.ID, BuyerID: *row.BuyerID, AccountID: row.AccountID, Kind: Kind(row.Kind),
			Cause: EndExpired, OtherActive: other, AppealDeadline: deadline,
		})
	})
}

func (s *Service) SweepEndNotices(ctx context.Context) (int, error) {
	total := 0
	var after time.Time
	var afterID uuid.UUID
	var failures []error
	for {
		rows, err := s.q(ctx).DueBuyerEndNotices(ctx, store.DueBuyerEndNoticesParams{Now: s.now(), AfterEndsAt: after, AfterID: afterID, MaxRows: endSweepBatch})
		if err != nil {
			return total, errors.Join(append(failures, fmt.Errorf("moderation：列出到期未通知的買家措施：%w", err))...)
		}
		for _, row := range rows {
			after, afterID = row.EndsAt, row.ID
			if err := s.d.DB.InTx(ctx, func(ctx context.Context) error { return s.scheduleEndNotice(ctx, row.ID, &row.EndsAt) }); err != nil {
				failures = append(failures, fmt.Errorf("moderation：補排措施 %s 的到期通知：%w", row.ID, err))
				continue
			}
			total++
		}
		if len(rows) < int(endSweepBatch) {
			return total, errors.Join(failures...)
		}
	}
}

type notifyEndWorker struct {
	river.WorkerDefaults[NotifyEndArgs]
	s *Service
}

func (w *notifyEndWorker) Work(ctx context.Context, job *river.Job[NotifyEndArgs]) error {
	err := w.s.NotifyEnd(ctx, job.Args)
	if errors.Is(err, errNotDue) {
		return river.JobSnooze(max(job.Args.EndsAt.Sub(w.s.now()), time.Second))
	}
	return err
}

type notifyEndSweepWorker struct {
	river.WorkerDefaults[NotifyEndSweepArgs]
	s *Service
}

func (w *notifyEndSweepWorker) Work(ctx context.Context, _ *river.Job[NotifyEndSweepArgs]) error {
	_, err := w.s.SweepEndNotices(ctx)
	return err
}

func (w *notifyEndSweepWorker) Timeout(*river.Job[NotifyEndSweepArgs]) time.Duration {
	return 10 * time.Minute
}

func (s *Service) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &notifyEndWorker{s: s})
	river.AddWorker(workers, &notifyEndSweepWorker{s: s})
	river.AddWorker(workers, &closeDeletedWorker{s: s})
}

func (s *Service) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{river.NewPeriodicJob(
		river.PeriodicInterval(endSweepInterval),
		func() (river.JobArgs, *river.InsertOpts) { return NotifyEndSweepArgs{}, nil },
		&river.PeriodicJobOpts{ID: "moderation.notify_buyer_measure_end_sweep", RunOnStart: true},
	)}
}
