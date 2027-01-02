package schedule

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type VersionBump bool

const (
	BumpVersion VersionBump = true

	CallerBumps VersionBump = false
)

type Canceler struct {
	DB     *db.DB
	Events *events.Bus
}

func Of(r store.SocialPostSchedule) model.Schedule {
	s := model.Schedule{
		ID: r.ID, PostID: r.PostID, StoreID: r.StoreID, PublishAt: r.PublishAt,
		By:    model.ScheduledBy{Kind: model.ScheduleKind(r.ScheduledByKind), Ref: r.ScheduledByRef},
		State: model.ScheduleState(r.State), CreatedAt: r.CreatedAt, ResolvedAt: r.ResolvedAt,
	}
	if r.CancelReason != nil {
		s.CancelReason = model.CancelReason(*r.CancelReason)
	}
	return s
}

func (c Canceler) After(ctx context.Context, rows []store.SocialPostSchedule, now time.Time, bump VersionBump) error {
	if bump == BumpVersion && len(rows) > 0 {
		postIDs := make([]uuid.UUID, len(rows))
		for i, r := range rows {
			postIDs[i] = r.PostID
		}
		if err := store.New(c.DB.Conn(ctx)).BumpPostVersions(ctx, store.BumpPostVersionsParams{Now: now, Ids: postIDs}); err != nil {
			return fmt.Errorf("social：遞增被取消排程的貼文版本：%w", err)
		}
	}
	for _, r := range rows {
		reason := model.CancelReason(*r.CancelReason)
		if err := events.Publish(ctx, c.Events, model.PostScheduleCanceled{
			EventID: uuid.NewV7(), OccurredAt: now, ScheduleID: r.ID, PostID: r.PostID, Reason: reason,
		}); err != nil {
			return err
		}
	}
	return nil
}

func reasonArg(r model.CancelReason) *string {
	s := string(r)
	return &s
}

func scheduleIDs(rows []store.SocialPostSchedule) []uuid.UUID {
	out := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		out[i] = r.ID
	}
	return out
}

func (c Canceler) FromLockedPosts(ctx context.Context, postIDs []uuid.UUID, reason model.CancelReason, now time.Time, bump VersionBump) ([]uuid.UUID, error) {
	if len(postIDs) == 0 {
		return nil, nil
	}
	q := store.New(c.DB.Conn(ctx))
	rows, err := q.CancelPendingSchedulesOfPosts(ctx, store.CancelPendingSchedulesOfPostsParams{Reason: reasonArg(reason), Now: &now, PostIds: postIDs})
	if err != nil {
		return nil, fmt.Errorf("social：取消貼文的排程：%w", err)
	}
	if err := c.After(ctx, rows, now, bump); err != nil {
		return nil, err
	}
	return scheduleIDs(rows), nil
}

func (c Canceler) ByScheduler(ctx context.Context, kind model.ScheduleKind, refs []string, reason model.CancelReason, now time.Time) ([]uuid.UUID, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	var out []uuid.UUID
	err := c.DB.InTx(ctx, func(ctx context.Context) error {
		out = nil
		q := store.New(c.DB.Conn(ctx))
		postIDs, err := q.PendingPostIDsOfScheduler(ctx, store.PendingPostIDsOfSchedulerParams{Kind: string(kind), Refs: refs})
		if err != nil {
			return fmt.Errorf("social：找發起者的待發布排程：%w", err)
		}
		if len(postIDs) == 0 {
			return nil
		}
		if _, err := q.LockPostsByID(ctx, postIDs); err != nil {
			return fmt.Errorf("social：鎖定排程的貼文：%w", err)
		}
		rows, err := q.CancelPendingSchedulesOfScheduler(ctx, store.CancelPendingSchedulesOfSchedulerParams{
			Reason: reasonArg(reason), Now: &now, PostIds: postIDs, Kind: string(kind), Refs: refs,
		})
		if err != nil {
			return fmt.Errorf("social：取消發起者的排程：%w", err)
		}
		if err := c.After(ctx, rows, now, BumpVersion); err != nil {
			return err
		}
		out = scheduleIDs(rows)
		return nil
	})
	return out, err
}

func (c Canceler) OfStoreByKind(ctx context.Context, storeID ids.StoreID, kind model.ScheduleKind, reason model.CancelReason, now time.Time) ([]uuid.UUID, error) {
	var out []uuid.UUID
	err := c.DB.InTx(ctx, func(ctx context.Context) error {
		out = nil
		q := store.New(c.DB.Conn(ctx))
		postIDs, err := q.PendingPostIDsOfStoreByKind(ctx, store.PendingPostIDsOfStoreByKindParams{StoreID: storeID, Kind: string(kind)})
		if err != nil {
			return fmt.Errorf("social：找店家的待發布排程：%w", err)
		}
		if len(postIDs) == 0 {
			return nil
		}
		if _, err := q.LockPostsByID(ctx, postIDs); err != nil {
			return fmt.Errorf("social：鎖定排程的貼文：%w", err)
		}
		rows, err := q.CancelPendingSchedulesOfStoreByKind(ctx, store.CancelPendingSchedulesOfStoreByKindParams{
			Reason: reasonArg(reason), Now: &now, PostIds: postIDs, StoreID: storeID, Kind: string(kind),
		})
		if err != nil {
			return fmt.Errorf("social：取消店家的排程：%w", err)
		}
		if err := c.After(ctx, rows, now, BumpVersion); err != nil {
			return err
		}
		out = scheduleIDs(rows)
		return nil
	})
	return out, err
}
