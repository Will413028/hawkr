package measure

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type TerminationEffectArgs struct {
	MeasureID ids.MeasureID `json:"measure_id" river:"unique"`
}

func (TerminationEffectArgs) Kind() string { return "moderation.termination_effect" }

func scheduleTermination(ctx context.Context, enqueuer jobs.Enqueuer, measureID ids.MeasureID, startsAt time.Time) error {
	opts := jobs.UniqueByArgs(0)
	opts.ScheduledAt = startsAt
	return enqueuer.Enqueue(ctx, TerminationEffectArgs{MeasureID: measureID}, &opts)
}

func (s *Service) EffectTermination(ctx context.Context, measureID ids.MeasureID) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		m, err := q.MeasureByID(ctx, measureID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := s.d.Stores.LockStoreAccount(ctx, *m.StoreID); err != nil {
			return err
		}
		m, err = q.MeasureByID(ctx, measureID)
		if err != nil {
			return err
		}
		if m.Kind != string(sanction.MeasureTermination) {
			return fmt.Errorf("seller：措施 %s 不是終止合作", measureID)
		}
		at := laterOf(m.StartsAt, s.now())
		active, err := s.d.Stores.RestrictionInForce(ctx, m.ID, at)
		if err != nil {
			return err
		}
		if !active {
			return nil
		}
		if err := s.d.Stores.LockAccountStores(ctx, []ids.AccountID{m.AccountID}); err != nil {
			return err
		}
		if err := s.d.Stores.RecomputeSuspension(ctx, m.AccountID, at); err != nil {
			return err
		}
		entered, err := s.d.Stores.EnterTerminationClosing(ctx, m.AccountID, m.ID, m.CancelUnshippedOrders)
		if err != nil {
			return err
		}
		if !entered || !m.StartsAt.After(m.CreatedAt) {
			return nil
		}
		deadline, err := s.openAppealDeadline(ctx, m)
		if err != nil {
			return err
		}
		return events.Publish(ctx, s.d.Events, sanction.TerminationTookEffect{
			EventID: uuid.NewV7(), OccurredAt: at, MeasureID: m.ID, StoreID: *m.StoreID, AccountID: m.AccountID,
			AppealDeadline: deadline,
		})
	})
}

func (s *Service) openAppealDeadline(ctx context.Context, m store.ModerationMeasure) (*time.Time, error) {
	requests, err := store.New(s.d.DB.Conn(ctx)).RequestsByMeasures(ctx, []uuid.UUID{m.ID.UUID()})
	if err != nil {
		return nil, fmt.Errorf("moderation：讀取措施 %s 的申覆：%w", m.ID, err)
	}
	if slices.ContainsFunc(requests, func(r store.ModerationMeasureRequest) bool {
		return r.Kind == string(sanction.RequestKindAppeal)
	}) {
		return nil, nil
	}
	deadline := sanction.AppealDeadline(sanction.MeasureTermination, m.CreatedAt, m.StartsAt)
	return &deadline, nil
}

func laterOf(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

func (s *Service) effectAll(ctx context.Context, sanctions *seller.Sanctions) error {
	var errs []error
	for _, m := range sanctions.Restrictions {
		if m.Kind != seller.RestrictionTerminated {
			continue
		}
		if err := s.EffectTermination(ctx, m.SourceID); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (s *Service) ReconcileTerminations(ctx context.Context) (int, error) {
	byAccount, err := s.d.Stores.EffectiveSanctions(ctx, s.now())
	if err != nil {
		return 0, err
	}
	scanned := 0
	var errs []error
	for accountID, sanctions := range byAccount {
		terminations := 0
		for _, m := range sanctions.Restrictions {
			if m.Kind == seller.RestrictionTerminated {
				terminations++
			}
		}
		if terminations == 0 {
			continue
		}
		open, err := s.d.Stores.HasOpenStore(ctx, accountID)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if !open {
			continue
		}
		scanned += terminations
		if err := s.effectAll(ctx, sanctions); err != nil {
			errs = append(errs, fmt.Errorf("account %s: %w", accountID, err))
		}
	}
	return scanned, errors.Join(errs...)
}

type ReconcileTerminationsArgs struct{}

func (ReconcileTerminationsArgs) Kind() string { return "moderation.reconcile_terminations" }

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
