package intake

import (
	"context"
	"errors"
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const DefaultFanoutChunk = 200

func (s *Service) fanoutChunk() int {
	if s.d.FanoutChunk > 0 {
		return min(s.d.FanoutChunk, registry.MaxFollowerPage)
	}
	return DefaultFanoutChunk
}

type FanoutArgs struct {
	IntentID ids.NotificationIntentID `json:"intent_id"`
	AfterID  uuid.UUID                `json:"after_id"`
}

func (FanoutArgs) Kind() string { return "notification.fanout_intent" }

func fanoutOpts() *river.InsertOpts {
	o := jobs.UniqueByArgs(0)
	return &o
}

func (s *Service) startFanout(ctx context.Context, intent store.NotificationIntent) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		return s.d.Jobs.Enqueue(ctx, FanoutArgs{IntentID: intent.ID}, fanoutOpts())
	})
}

func (s *Service) Fanout(ctx context.Context, a FanoutArgs) error {
	parent, err := store.New(s.d.DB.Conn(ctx)).IntentByID(ctx, a.IntentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("讀取母意圖：%w", err)
	}
	e, ok := s.d.Registry.Lookup(parent.Type)
	if !ok || !e.Spec().Broadcast {
		err := fmt.Errorf("通知型別 %q 沒有註冊或不是 fan-out 母意圖", parent.Type)
		return river.JobCancel(fmt.Errorf("intent %s：%w", parent.ID, err))
	}
	child := e.Spec().Child
	if c, ok := s.d.Registry.Lookup(child); !ok || !c.Spec().Spawned {
		return river.JobCancel(fmt.Errorf("intent %s：通知型別 %q 的子型別 %q 沒有註冊或不是 Spawned", parent.ID, parent.Type, child))
	}
	page, err := e.Spawn(ctx, s.d.Resolver, parent.Params, registry.PageRequest{After: a.AfterID, Limit: s.fanoutChunk(), OccurredAt: parent.OccurredAt})
	if errors.Is(err, registry.ErrBadParams) {
		return river.JobCancel(fmt.Errorf("intent %s（%s）：%w", parent.ID, parent.Type, err))
	}
	if err != nil {
		return err
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		for _, t := range page.Items {
			id := ids.New[ids.NotificationIntentID](s.d.NewID)
			_, err := q.InsertIntent(ctx, store.InsertIntentParams{
				ID: id, Type: child, IdempotencyKey: registry.SpawnedKey(child, parent.IdempotencyKey, t.ID),
				Params: t.Params, OccurredAt: parent.OccurredAt, CreatedAt: s.d.Now(),
			})
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return fmt.Errorf("寫入子意圖：%w", err)
			}
			if err := s.d.Jobs.Enqueue(ctx, ProcessArgs{IntentID: id}, &river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true}}); err != nil {
				return fmt.Errorf("排入子意圖 job：%w", err)
			}
		}
		if page.Done {
			return nil
		}
		return s.d.Jobs.Enqueue(ctx, FanoutArgs{IntentID: parent.ID, AfterID: page.Next}, fanoutOpts())
	})
}

type fanoutWorker struct {
	river.WorkerDefaults[FanoutArgs]
	service *Service
}

func (w *fanoutWorker) Work(ctx context.Context, job *river.Job[FanoutArgs]) error {
	return w.service.Fanout(ctx, job.Args)
}
