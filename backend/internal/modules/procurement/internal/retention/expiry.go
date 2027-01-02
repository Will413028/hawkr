package retention

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
)

const (
	KindExpireConversationsSweep = "procurement.expire_conversations_sweep"
	ChatRetention                = 90 * 24 * time.Hour
	DeletedRunKeyRetention       = 24 * time.Hour
)

var errNotDue = errors.New("retention：對話還沒到期")

type ExpireConversationsSweepArgs struct{}

func (ExpireConversationsSweepArgs) Kind() string { return KindExpireConversationsSweep }

func (ExpireConversationsSweepArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(sweepInterval)
	o.MaxAttempts = sweepMaxAttempts
	return o
}

type expireConversationsSweepWorker struct {
	river.WorkerDefaults[ExpireConversationsSweepArgs]
	s *Service
}

func (w *expireConversationsSweepWorker) Work(ctx context.Context, job *river.Job[ExpireConversationsSweepArgs]) error {
	return jobs.WorkPages(ctx, w.s.logger, w.s.ExpirePage)
}

type ExpiryCursor struct {
	UpdatedAt time.Time                     `json:"updated_at"`
	ID        ids.ProcurementConversationID `json:"id"`
}

func (s *Service) ExpirePage(ctx context.Context, after ExpiryCursor) (*ExpiryCursor, error) {
	if after == (ExpiryCursor{}) {
		if _, err := store.New(s.db.Conn(ctx)).PurgeDeletedRunKeys(ctx, s.now().Add(-DeletedRunKeyRetention)); err != nil {
			return nil, fmt.Errorf("retention：清除過期的送出鍵：%w", err)
		}
	}
	rows, err := store.New(s.db.Conn(ctx)).ListExpiredConversations(ctx, store.ListExpiredConversationsParams{
		Cutoff: s.now().Add(-ChatRetention), AfterUpdatedAt: after.UpdatedAt, AfterID: after.ID.UUID(), PageSize: SweepPageSize,
	})
	if err != nil {
		return nil, fmt.Errorf("retention：列出到期的對話：%w", err)
	}
	var errs []error
	for _, r := range rows {
		if err := s.ExpireConversation(ctx, r.BuyerID, r.ID); err != nil {
			errs = append(errs, fmt.Errorf("retention：到期清除對話 %s：%w", r.ID, err))
		}
	}
	if len(rows) < SweepPageSize {
		return nil, errors.Join(errs...)
	}
	last := rows[len(rows)-1]
	return &ExpiryCursor{UpdatedAt: last.UpdatedAt, ID: last.ID}, errors.Join(errs...)
}

func (s *Service) ExpireConversation(ctx context.Context, buyerID ids.BuyerID, id ids.ProcurementConversationID) error {
	err := s.db.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.db.Conn(ctx))
		if err := q.LockBuyerSubmits(ctx, buyerID.UUID()); err != nil {
			return fmt.Errorf("retention：鎖買家的送出：%w", err)
		}
		conv, err := q.GetConversationIncludingDeleted(ctx, store.GetConversationIncludingDeletedParams{ID: id, BuyerID: buyerID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("retention：讀取對話：%w", err)
		}
		due := func(ctx context.Context) error { return s.checkDue(ctx, buyerID, id, conv.RequestID) }
		if err := due(ctx); err != nil {
			return err
		}
		return s.PurgeConversation(ctx, conv, due)
	})
	if errors.Is(err, errNotDue) {
		return nil
	}
	return err
}

func (s *Service) checkDue(ctx context.Context, buyerID ids.BuyerID, id ids.ProcurementConversationID, requestID ids.ProcurementRequestID) error {
	now := s.now()
	due, err := store.New(s.db.Conn(ctx)).ConversationExpirable(ctx, store.ConversationExpirableParams{
		ID: id, BuyerID: buyerID, Cutoff: now.Add(-ChatRetention), Today: twtime.Day(now), Now: now,
	})
	if err != nil {
		return fmt.Errorf("retention：檢查對話是否到期：%w", err)
	}
	if !due {
		return errNotDue
	}
	held, err := s.requestHeld(ctx, store.New(s.db.Conn(ctx)), expireConversationHolds, &buyerID, requestID)
	if err != nil {
		return err
	}
	if held {
		return errNotDue
	}
	return nil
}
