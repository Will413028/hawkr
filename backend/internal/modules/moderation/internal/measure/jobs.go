package measure

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type CloseEndedArgs struct{}

func (CloseEndedArgs) Kind() string { return "seller.measure_close_ended_requests" }

func (CloseEndedArgs) InsertOpts() river.InsertOpts {
	return jobs.SweepOpts(closeEndedInterval)
}

const closeEndedInterval = 5 * time.Minute

func (s *Service) CloseEndedRequests(ctx context.Context) (int, error) {
	accounts, err := s.accountsWithEndedRemediation(ctx)
	if err != nil {
		return 0, err
	}
	total := 0
	var errs []error
	for _, accountID := range accounts {
		closedHere := 0
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			q := store.New(s.d.DB.Conn(ctx))
			if err := s.d.Stores.LockAccountStores(ctx, []int64{accountID}); err != nil {
				return err
			}
			n, err := s.closeEndedOf(ctx, q, accountID, s.now())
			if err == nil {
				closedHere = n
			}
			return err
		})
		total += closedHere
		if err != nil {
			errs = append(errs, fmt.Errorf("account %d: %w", accountID, err))
		}
	}
	return total, errors.Join(errs...)
}

func (s *Service) accountsWithEndedRemediation(ctx context.Context) ([]int64, error) {
	var accounts []int64
	err := s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		active, err := ActiveMeasureIDs(ctx, q, 0, s.now())
		if err != nil {
			return err
		}
		ended, err := q.MeasuresWithEndedRemediation(ctx, store.MeasuresWithEndedRemediationParams{ActiveIds: active})
		if err != nil {
			return err
		}
		for _, m := range ended {
			accounts = append(accounts, m.AccountID)
		}
		return nil
	})
	slices.Sort(accounts)
	return slices.Compact(accounts), err
}

func (s *Service) closeEndedOf(ctx context.Context, q *store.Queries, accountID int64, now time.Time) (int, error) {
	active, err := ActiveMeasureIDs(ctx, q, accountID, now)
	if err != nil {
		return 0, err
	}
	ended, err := q.MeasuresWithEndedRemediation(ctx, store.MeasuresWithEndedRemediationParams{AccountID: &accountID, ActiveIds: active})
	if err != nil || len(ended) == 0 {
		return 0, err
	}
	closed, err := s.closeEndedRemediations(ctx, q, ended, now)
	if err != nil {
		return 0, err
	}
	for _, m := range ended {
		if !slices.ContainsFunc(closed, func(r store.ModerationMeasureRequest) bool { return r.MeasureID == m.ID }) {
			continue
		}
		if _, err := q.TouchMeasure(ctx, store.TouchMeasureParams{ID: m.ID, ExpectedVersion: m.Version, Now: now}); err != nil {
			return 0, err
		}
	}
	return len(closed), nil
}

type closeEndedWorker struct {
	river.WorkerDefaults[CloseEndedArgs]
	service *Service
}

func (w *closeEndedWorker) Work(ctx context.Context, _ *river.Job[CloseEndedArgs]) error {
	_, err := w.service.CloseEndedRequests(ctx)
	return err
}

func (w *closeEndedWorker) Timeout(*river.Job[CloseEndedArgs]) time.Duration { return 5 * time.Minute }

func (s *Service) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &closeEndedWorker{service: s})
	river.AddWorker(workers, &effectWorker{service: s})
	river.AddWorker(workers, &reconcileWorker{service: s})
}

func (s *Service) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(closeEndedInterval),
			func() (river.JobArgs, *river.InsertOpts) { return CloseEndedArgs{}, nil },
			&river.PeriodicJobOpts{ID: "seller.measure_close_ended_requests", RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(time.Hour),
			func() (river.JobArgs, *river.InsertOpts) { return ReconcileTerminationsArgs{}, nil },
			&river.PeriodicJobOpts{ID: "seller.reconcile_terminations", RunOnStart: true},
		),
	}
}
