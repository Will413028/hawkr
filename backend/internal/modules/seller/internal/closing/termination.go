package closing

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/suspension"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type TerminationEffectArgs struct {
	MeasureID uuid.UUID `json:"measure_id" river:"unique"`
}

func (TerminationEffectArgs) Kind() string { return "seller.termination_effect" }

func ScheduleTermination(ctx context.Context, enqueuer jobs.Enqueuer, measureID uuid.UUID, startsAt time.Time) error {
	opts := jobs.UniqueByArgs(0)
	opts.ScheduledAt = startsAt
	return enqueuer.Enqueue(ctx, TerminationEffectArgs{MeasureID: measureID}, &opts)
}

func (s *Service) EffectTermination(ctx context.Context, measureID uuid.UUID) error {
	storeID, err := s.effect(ctx, measureID)
	if err != nil || storeID == 0 {
		return err
	}
	open, err := s.d.Orders.HasOpenStoreOrders(ctx, storeID)
	if err != nil {
		return fmt.Errorf("seller：確認店家 %d 的未結訂單：%w", storeID, err)
	}
	if open {
		return nil
	}
	return s.closeTerminated(ctx, measureID, storeID)
}

func (s *Service) effect(ctx context.Context, measureID uuid.UUID) (int64, error) {
	var storeID int64
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		m, err := q.MeasureByID(ctx, measureID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := stint.LockAccountOf(ctx, q, m.StoreID); err != nil {
			return err
		}
		m, err = q.LockMeasure(ctx, measureID)
		if err != nil {
			return err
		}
		if m.Kind != string(model.MeasureTermination) {
			return fmt.Errorf("seller：措施 %s 不是終止合作", measureID)
		}
		at := laterOf(m.StartsAt, s.now())
		if stateOf(m, at) != model.StateActive {
			return nil
		}
		stores, err := q.LockAccountStores(ctx, m.AccountID)
		if err != nil {
			return err
		}
		if current, ok := currentOf(stores); ok && current.Status == string(model.PendingDeletion) {
			return nil
		}
		if err := suspension.Recompute(ctx, q, s.d.Events, s.d.Jobs, s.d.Exposure, m.AccountID, at); err != nil {
			return err
		}
		if current, ok := currentOf(stores); ok && current.Status == string(model.Active) {
			storeID = current.StoreID
		}
		return nil
	})
	return storeID, err
}

func (s *Service) closeTerminated(ctx context.Context, measureID uuid.UUID, checked int64) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		m, err := q.MeasureByID(ctx, measureID)
		if err != nil {
			return err
		}
		if err := s.d.Identity.LockAccount(ctx, m.AccountID); err != nil {
			return err
		}
		stores, err := q.LockAccountStores(ctx, m.AccountID)
		if err != nil {
			return err
		}
		if m, err = q.LockMeasure(ctx, measureID); err != nil {
			return err
		}
		if stateOf(m, laterOf(m.StartsAt, s.now())) != model.StateActive {
			return nil
		}
		current, ok := currentOf(stores)
		if !ok || current.StoreID != checked || current.Status != string(model.Active) {
			return nil
		}
		return s.close(ctx, q, current, closer{by: model.ClosedByTermination, measureID: &m.ID})
	})
}

func laterOf(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

func stateOf(m store.SellerMeasure, now time.Time) model.MeasureState {
	return model.StateOf(model.MeasureStatus(m.Status), model.MeasureKind(m.Kind), m.StartsAt, m.EndsAt, now)
}

func (s *Service) AdvanceStore(ctx context.Context, storeID int64) error {
	owner, err := store.New(s.d.DB.Conn(ctx)).StoreByID(ctx, storeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	sanctions, err := stint.Effective(ctx, store.New(s.d.DB.Conn(ctx)), owner.AccountID, s.now())
	if err != nil {
		return err
	}
	return s.effectAll(ctx, sanctions)
}

func (s *Service) effectAll(ctx context.Context, sanctions *model.Sanctions) error {
	var errs []error
	for _, m := range sanctions.Measures {
		if m.Kind != model.MeasureTermination {
			continue
		}
		if err := s.EffectTermination(ctx, m.MeasureID); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (s *Service) ReconcileTerminations(ctx context.Context) (int, error) {
	q := store.New(s.d.DB.Conn(ctx))
	byAccount, err := stint.EffectiveAll(ctx, q, s.now())
	if err != nil {
		return 0, err
	}
	scanned := 0
	var errs []error
	for accountID, sanctions := range byAccount {
		terminations := 0
		for _, m := range sanctions.Measures {
			if m.Kind == model.MeasureTermination {
				terminations++
			}
		}
		if terminations == 0 {
			continue
		}
		if _, err := q.CurrentStore(ctx, accountID); errors.Is(err, pgx.ErrNoRows) {
			continue
		} else if err != nil {
			errs = append(errs, err)
			continue
		}
		scanned += terminations
		if err := s.effectAll(ctx, sanctions); err != nil {
			errs = append(errs, fmt.Errorf("account %d: %w", accountID, err))
		}
	}
	return scanned, errors.Join(errs...)
}

type ReconcileTerminationsArgs struct{}

func (ReconcileTerminationsArgs) Kind() string { return "seller.reconcile_terminations" }

func (ReconcileTerminationsArgs) InsertOpts() river.InsertOpts {
	return jobs.SweepOpts(time.Hour)
}

type effectWorker struct {
	river.WorkerDefaults[TerminationEffectArgs]
	service *Service
}

func (w *effectWorker) Work(ctx context.Context, job *river.Job[TerminationEffectArgs]) error {
	return w.service.EffectTermination(ctx, job.Args.MeasureID)
}

func (w *effectWorker) Timeout(*river.Job[TerminationEffectArgs]) time.Duration {
	return 2 * time.Minute
}

type reconcileWorker struct {
	river.WorkerDefaults[ReconcileTerminationsArgs]
	service *Service
}

func (w *reconcileWorker) Work(ctx context.Context, _ *river.Job[ReconcileTerminationsArgs]) error {
	_, err := w.service.ReconcileTerminations(ctx)
	return err
}

func (w *reconcileWorker) Timeout(*river.Job[ReconcileTerminationsArgs]) time.Duration {
	return 10 * time.Minute
}

func (s *Service) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &effectWorker{service: s})
	river.AddWorker(workers, &reconcileWorker{service: s})
}

func (s *Service) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{river.NewPeriodicJob(
		river.PeriodicInterval(time.Hour),
		func() (river.JobArgs, *river.InsertOpts) { return ReconcileTerminationsArgs{}, nil },
		&river.PeriodicJobOpts{ID: "seller.reconcile_terminations", RunOnStart: true},
	)}
}
