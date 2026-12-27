package buyermeasure

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/endnotice"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func (s *Service) NotifyEnd(ctx context.Context, args endnotice.Args) error {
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
			return endnotice.ErrNotDue
		}
		if err := q.MarkEndNotified(ctx, store.MarkEndNotifiedParams{ID: row.ID, Now: now}); err != nil {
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

func (s *Service) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &closeDeletedWorker{s: s})
}
