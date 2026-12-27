package buyermeasure

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/ledger"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type CloseDeletedArgs struct {
	AccountID int64 `json:"account_id" river:"unique"`
}

func (CloseDeletedArgs) Kind() string { return "moderation.close_deleted_account" }

func (CloseDeletedArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(25) }

func (s *Service) EnqueueCloseDeletedAccount(ctx context.Context, accountID int64) error {
	args := CloseDeletedArgs{AccountID: accountID}
	opts := args.InsertOpts()
	return s.d.Jobs.Enqueue(ctx, args, &opts)
}

func (s *Service) CloseDeletedAccount(ctx context.Context, accountID int64) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		deleted, err := s.d.Accounts.LockAccount(ctx, accountID)
		if err != nil {
			return err
		}
		if !deleted {
			return errors.New("moderation：帳號沒有刪除，不能收掉它的買家措施")
		}
		q := s.q(ctx)
		measures, err := q.BuyerMeasuresOfAccount(ctx, accountID)
		if err != nil {
			return err
		}
		pending, err := q.PendingBuyerAppealsOfAccount(ctx, accountID)
		if err != nil {
			return err
		}
		var buyerIDs []int64
		for _, m := range measures {
			buyerIDs = append(buyerIDs, *m.BuyerID)
		}
		var appealIDs, appealedMeasures, appealedHides []uuid.UUID
		for _, p := range pending {
			appealIDs = append(appealIDs, p.ID)
			buyerIDs = append(buyerIDs, *p.BuyerID)
			if p.MeasureID != nil {
				appealedMeasures = append(appealedMeasures, *p.MeasureID)
			} else {
				appealedHides = append(appealedHides, *p.HideViolationID)
			}
		}
		slices.Sort(buyerIDs)
		if _, err := s.d.Buyers.LockExisting(ctx, slices.Compact(buyerIDs)); err != nil {
			return err
		}
		cases, err := s.lockAppealCases(ctx, appealedMeasures, appealedHides)
		if err != nil {
			return err
		}
		for _, id := range appealedHides {
			if _, err := q.ViolationForUpdate(ctx, id); err != nil {
				return err
			}
		}
		now := s.now()
		for _, m := range measures {
			row, err := q.BuyerMeasureForUpdate(ctx, m.ID)
			if err != nil {
				return err
			}
			if row.Status != statusEnforced || !Kind(row.Kind).HasPeriod() {
				continue
			}
			active := row.EndsAt == nil || row.EndsAt.After(now)
			if active {
				cause := string(sanction.MeasureSystemCauseAccountDeleted)
				if _, err := ledger.Revise(ctx, q, store.AdvanceMeasureRevisionParams{
					ID: row.ID, ExpectedVersion: row.Version, Statement: row.Statement, EndsAt: &now, SystemCause: &cause, Now: now,
				}); err != nil {
					return fmt.Errorf("moderation：刪帳號結束買家措施：%w", err)
				}
			}
			if err := q.MarkBuyerEndNotified(ctx, store.MarkBuyerEndNotifiedParams{ID: row.ID, Now: now}); err != nil {
				return fmt.Errorf("moderation：記下到期通知：%w", err)
			}
			if active {
				if err := events.Publish(ctx, s.d.Events, BuyerMeasureEnded{
					EventID: uuid.NewV7(), OccurredAt: now, MeasureID: row.ID, BuyerID: *row.BuyerID, AccountID: accountID, Kind: Kind(row.Kind),
					Cause: EndAccountDeleted,
				}); err != nil {
					return err
				}
			}
		}
		if len(appealIDs) == 0 {
			return nil
		}
		if _, err := q.CloseRequestsAsEnded(ctx, store.CloseRequestsAsEndedParams{Ids: appealIDs, Now: now}); err != nil {
			return fmt.Errorf("moderation：刪帳號關閉申覆：%w", err)
		}
		return s.d.Retain.CasesSettled(ctx, cases, now)
	})
}

type closeDeletedWorker struct {
	river.WorkerDefaults[CloseDeletedArgs]
	s *Service
}

func (w *closeDeletedWorker) Work(ctx context.Context, job *river.Job[CloseDeletedArgs]) error {
	return w.s.CloseDeletedAccount(ctx, job.Args.AccountID)
}
