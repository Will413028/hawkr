package run

import (
	"context"
	"fmt"
	"time"

	"github.com/riverqueue/river"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

const RetentionPeriod = 7 * 24 * time.Hour

const PurgeInterval = time.Hour

type Purger struct {
	DB      *db.DB
	Ledger  Ledger
	Parties preservation.PartyAccounts
}

const purgeBatch = 100

func (p Purger) Purge(ctx context.Context) (int64, error) {
	cutoff := p.Ledger.Now().Add(-RetentionPeriod)
	var after expiredRun
	return drainExpired(ctx, func(ctx context.Context) (int64, int64, error) {
		var runs, events int64
		var last expiredRun
		err := p.DB.InTx(ctx, func(ctx context.Context) error {
			runs, events, last = 0, 0, after
			q := store.New(p.DB.Conn(ctx))
			rows, err := q.LockExpirableRuns(ctx, store.LockExpirableRunsParams{Cutoff: cutoff, AfterCompletedAt: after.completedAt, AfterID: after.id, Batch: purgeBatch})
			if err != nil || len(rows) == 0 {
				return err
			}
			buyers := make([]int64, len(rows))
			for i, r := range rows {
				buyers[i] = r.BuyerID
			}
			held, err := preservation.New(p.DB, p.Ledger.Now).HeldParties(ctx, p.Parties, buyers, nil, p.Ledger.Now().UTC())
			if err != nil {
				return err
			}
			var due []uuid.UUID
			for _, r := range rows {
				if !held.Buyers[r.BuyerID] {
					due = append(due, r.ID)
				}
			}
			if len(due) > 0 {
				if events, err = q.ExpireEventsOfRuns(ctx, due); err != nil {
					return err
				}
			}
			runs, last = int64(len(rows)), expiredRun{completedAt: rows[len(rows)-1].CompletedAt, id: rows[len(rows)-1].ID}
			return nil
		})
		if err != nil {
			return 0, 0, fmt.Errorf("run：清除過期事件：%w", err)
		}
		after = last
		return runs, events, nil
	})
}

type expiredRun struct {
	completedAt time.Time
	id          uuid.UUID
}

func drainExpired(ctx context.Context, step func(context.Context) (runs, events int64, err error)) (int64, error) {
	var total int64
	for {
		runs, events, err := step(ctx)
		if err != nil {
			return total, err
		}
		total += events
		if runs == 0 {
			return total, nil
		}
		if err := ctx.Err(); err != nil {
			return total, err
		}
	}
}

type PurgeArgs struct{}

func (PurgeArgs) Kind() string { return "procurement.run_event_purge" }

type purgeWorker struct {
	river.WorkerDefaults[PurgeArgs]
	purger Purger
}

func (w *purgeWorker) Work(ctx context.Context, _ *river.Job[PurgeArgs]) error {
	_, err := w.purger.Purge(ctx)
	return err
}

func (w *purgeWorker) Timeout(*river.Job[PurgeArgs]) time.Duration { return 5 * time.Minute }
