package measure

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/endnotice"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func suspensionAfter(ctx context.Context, q *store.Queries, accountID ids.AccountID, wasInForce []ids.MeasureID, ending []ids.MeasureID, measureID ids.MeasureID, now time.Time) (sanction.SuspensionAfter, error) {
	if !slices.Contains(wasInForce, measureID) {
		return sanction.SuspensionUnaffected, nil
	}
	active, err := ActiveMeasureIDs(ctx, q, accountID, now)
	if err != nil {
		return "", fmt.Errorf("moderation：讀取帳號 %s 其他生效中的停權：%w", accountID, err)
	}
	if slices.ContainsFunc(active, func(id ids.MeasureID) bool { return !slices.Contains(ending, id) }) {
		return sanction.SuspensionContinues, nil
	}
	return sanction.SuspensionLifted, nil
}

func (s *Service) NotifyEnd(ctx context.Context, args endnotice.Args) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		row, err := q.MeasureByID(ctx, args.MeasureID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := s.d.Stores.LockAccountStores(ctx, []ids.AccountID{row.AccountID}); err != nil {
			return err
		}
		if row, err = q.MeasureByID(ctx, args.MeasureID); err != nil {
			return err
		}
		if sanction.MeasureKind(row.Kind) != sanction.MeasureSuspension || sanction.MeasureStatus(row.Status) != sanction.MeasureStatusEnforced ||
			row.EndsAt == nil || !row.EndsAt.Equal(args.EndsAt) || row.EndNotifiedAt != nil {
			return nil
		}
		now := s.now()
		if row.EndsAt.After(now) {
			return endnotice.ErrNotDue
		}
		if err := q.MarkEndNotified(ctx, store.MarkEndNotifiedParams{ID: row.ID, Now: now}); err != nil {
			return fmt.Errorf("moderation：記下到期通知：%w", err)
		}
		closed, err := s.closeEndedRemediations(ctx, q, []store.ModerationMeasure{row}, now)
		if err != nil {
			return fmt.Errorf("moderation：結束措施 %s 待決的解除請求：%w", row.ID, err)
		}
		if len(closed) > 0 {
			if _, err := q.TouchMeasure(ctx, store.TouchMeasureParams{ID: row.ID, ExpectedVersion: row.Version, Now: now}); err != nil {
				return err
			}
		}
		suspension, err := suspensionAfter(ctx, q, row.AccountID, []ids.MeasureID{row.ID}, []ids.MeasureID{row.ID}, row.ID, now)
		if err != nil {
			return err
		}
		return events.Publish(ctx, s.d.Events, sanction.MeasureEnded{
			EventID: uuid.NewV7(), OccurredAt: now, MeasureID: row.ID, StoreID: *row.StoreID, AccountID: row.AccountID, Suspension: suspension,
		})
	})
}
