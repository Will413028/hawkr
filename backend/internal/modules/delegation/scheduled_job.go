package delegation

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const scheduleExhaustTimeout = 30 * time.Second

type PublishScheduledArgs struct {
	ScheduleID uuid.UUID `json:"schedule_id" river:"unique"`
}

func (PublishScheduledArgs) Kind() string { return "delegation.publish_scheduled" }

func (PublishScheduledArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(10)
}

func (m *Module) enqueueScheduledPublish(ctx context.Context, scheduleID uuid.UUID, publishAt time.Time) error {
	if m.jobs == nil {
		return errors.New("delegation：沒有設定背景工作，不能建立代行排程")
	}
	opts := PublishScheduledArgs{}.InsertOpts()
	opts.ScheduledAt = publishAt
	return m.jobs.Enqueue(ctx, PublishScheduledArgs{ScheduleID: scheduleID}, &opts)
}

func (m *Module) PublishScheduled(ctx context.Context, scheduleID uuid.UUID) error {
	return m.db.InTx(ctx, func(ctx context.Context) error {
		locked, proceed, err := m.social.LockDueSchedule(ctx, scheduleID)
		if err != nil || !proceed {
			return err
		}
		by := locked.By()
		if by.Kind != social.ScheduleByDelegation {
			return fmt.Errorf("delegation：排程 %s 的發起者 %s 不是代行", scheduleID, by.Kind)
		}
		allowed, err := m.mayPublish(ctx, by.Ref, locked.StoreID())
		if err != nil {
			return err
		}
		if !allowed {
			return m.social.CancelLockedScheduleForLostAuthority(ctx, locked)
		}
		return m.social.PublishLockedSchedule(ctx, locked)
	})
}

func (m *Module) mayPublish(ctx context.Context, ref string, storeID ids.StoreID) (bool, error) {
	sessionID, parsed := parseSessionRef(ref)
	if !parsed {
		return false, nil
	}
	ok, _, err := m.session.SessionAuthority(ctx, sessionID, storeID)
	return ok, err
}

func (m *Module) PublishScheduledAttempt(ctx context.Context, scheduleID uuid.UUID, final bool) error {
	err := m.PublishScheduled(ctx, scheduleID)
	if err == nil || !final {
		return err
	}
	exhaust, cancel := context.WithTimeout(context.WithoutCancel(ctx), scheduleExhaustTimeout)
	defer cancel()
	return errors.Join(err, m.social.ExhaustSchedule(exhaust, scheduleID, err))
}

type publishScheduledWorker struct {
	river.WorkerDefaults[PublishScheduledArgs]
	m *Module
}

func (w *publishScheduledWorker) Work(ctx context.Context, job *river.Job[PublishScheduledArgs]) error {
	return w.m.PublishScheduledAttempt(ctx, job.Args.ScheduleID, job.Attempt >= job.MaxAttempts)
}

func (w *publishScheduledWorker) Timeout(*river.Job[PublishScheduledArgs]) time.Duration {
	return time.Minute
}
