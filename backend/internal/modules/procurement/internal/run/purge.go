package run

import (
	"context"
	"fmt"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

const RetentionPeriod = 7 * 24 * time.Hour

const PurgeInterval = time.Hour

type Purger struct {
	DB           *db.DB
	Ledger       Ledger
	Parties      retention.PartyAccounts
	Preservation *preservation.Module
}

const purgeBatch = 100

var eventHolds = retention.Policy[store.LockExpirableRunsRow]{
	Job:    "procurement.run_event_purge",
	Buyers: func(r store.LockExpirableRunsRow) []ids.BuyerID { return retention.Self(r.BuyerID) },
}

func (p Purger) Purge(ctx context.Context) (int64, error) {
	cutoff := p.Ledger.Now().Add(-RetentionPeriod)
	var after expiredRun
	return drainExpired(ctx, func(ctx context.Context) (int64, int64, error) {
		var runs, events int64
		var last expiredRun
		err := p.DB.InTx(ctx, func(ctx context.Context) error {
			runs, events, last = 0, 0, after
			q := store.New(p.DB.Conn(ctx))
			rows, err := q.LockExpirableRuns(ctx, store.LockExpirableRunsParams{Cutoff: cutoff, AfterCompletedAt: after.completedAt, AfterID: after.id.UUID(), Batch: purgeBatch})
			if err != nil || len(rows) == 0 {
				return err
			}
			free, _, err := eventHolds.Split(ctx, retention.NewGate(p.Preservation, p.Parties), rows)
			if err != nil {
				return err
			}
			var due []ids.AgentRunID
			for _, r := range free {
				due = append(due, r.ID)
			}
			if len(due) > 0 {
				if events, err = q.ExpireEventsOfRuns(ctx, ids.UUIDs(due)); err != nil {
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
	id          ids.AgentRunID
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
