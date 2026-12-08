package post

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/readcache"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/schedule"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type PublishScheduledArgs struct {
	ScheduleID uuid.UUID `json:"schedule_id" river:"unique"`
}

func (PublishScheduledArgs) Kind() string { return "social.publish_scheduled" }

func (PublishScheduledArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(10)
}

func ValidateAuthorizers(a map[model.ScheduleKind]model.ScheduleAuthorizer) error {
	for _, k := range model.ScheduleKindValues() {
		if a[k] == nil {
			return fmt.Errorf("social：排程發起者 %s 沒有授權實作", k)
		}
	}
	return nil
}

type ownerAuthorizer struct{ stores readcache.Stores }

func (a ownerAuthorizer) AuthorizeScheduledPublish(ctx context.Context, p model.ScheduledPublish) error {
	st, err := a.stores.Store(ctx, p.StoreID)
	if err == nil {
		err = seller.Authorize(st, seller.CapMarketing)
	}
	if k := apperr.KindOf(err); k == apperr.KindNotFound || k == apperr.KindPermissionDenied {
		return fmt.Errorf("%w：%w", model.ErrScheduleDenied, err)
	}
	return err
}

func OwnerAuthorizer(stores readcache.Stores) model.ScheduleAuthorizer {
	return ownerAuthorizer{stores: stores}
}

func (s *Service) hasPendingSchedule(ctx context.Context, q *store.Queries, postID uuid.UUID) (bool, error) {
	_, err := q.GetPendingScheduleOfPost(ctx, postID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("social：讀取貼文的排程 %s：%w", postID, err)
	}
	return true, nil
}

func (s *Service) scheduledBy(st seller.Store, by model.ScheduledBy) (model.ScheduledBy, error) {
	switch by.Kind {
	case model.ScheduleByOwner:
		return model.ScheduledBy{Kind: by.Kind, Ref: strconv.FormatInt(st.AccountID, 10)}, nil
	case model.ScheduleByDelegation:
		if by.Ref == "" || utf8.RuneCountInString(by.Ref) > model.MaxScheduledByRefRunes || trimtext.Trim(by.Ref) != by.Ref {
			return model.ScheduledBy{}, fmt.Errorf("social：排程發起者 %s 的 ref 不合法", by.Kind)
		}
		return by, nil
	}
	return model.ScheduledBy{}, fmt.Errorf("social：不認得的排程發起者種類 %q", by.Kind)
}

func (s *Service) Schedule(ctx context.Context, st seller.Store, in model.SchedulePostInput, actor *delegatedactor.Actor) (model.ScheduledPost, error) {
	if err := seller.Authorize(st, seller.CapMarketing); err != nil {
		return model.ScheduledPost{}, err
	}
	if in.Version <= 0 {
		return model.ScheduledPost{}, apperr.InvalidInput("%s", text.PostScheduleEtagRequired(uitext.LocaleFrom(ctx)))
	}
	by, err := s.scheduledBy(st, in.By)
	if err != nil {
		return model.ScheduledPost{}, err
	}
	now := s.d.Now().UTC()
	publishAt := in.PublishAt.UTC().Truncate(time.Microsecond)
	if publishAt.Before(now.Add(model.MinScheduleLead)) || publishAt.After(now.Add(model.MaxScheduleLead)) {
		return model.ScheduledPost{}, apperr.InvalidInputOn([]string{"PublishAt"}, "%s", text.PostScheduleTimeOutOfRange(uitext.LocaleFrom(ctx), text.PostScheduleTimeOutOfRangeArgs{
			Minutes: int(model.MinScheduleLead / time.Minute), Days: int(model.MaxScheduleLead / (24 * time.Hour)),
		}))
	}
	var out store.SocialPostSchedule
	var version int64
	var posted model.Post
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		row, err := s.lockOwned(ctx, q, st.StoreID, in.PostID)
		if err != nil {
			return err
		}
		if model.PostStatus(row.Status) == model.StatusPublished {
			return apperr.FailedPrecondition("%s", text.PostScheduleStatusInvalid(uitext.LocaleFrom(ctx)))
		}
		if row.Version != in.Version {
			return versionConflict(ctx)
		}
		if err := rejectIfTakenDown(ctx, q, row.ID, text.PostScheduleTakenDown(uitext.LocaleFrom(ctx))); err != nil {
			return err
		}
		if err := s.rejectIfUnderReview(ctx, row.ID); err != nil {
			return err
		}
		if err := requirePublishable(ctx, row.Body, row.ImageKey != nil); err != nil {
			return err
		}
		if _, err := s.d.Cancel.FromLockedPosts(ctx, []uuid.UUID{row.ID}, model.CancelReplaced, now, schedule.CallerBumps); err != nil {
			return err
		}
		if version, err = s.bumpVersion(ctx, q, row, now); err != nil {
			return err
		}
		out, err = q.InsertSchedule(ctx, store.InsertScheduleParams{
			ID: s.d.NewID(), PostID: row.ID, StoreID: row.StoreID, PublishAt: publishAt,
			ScheduledByKind: string(by.Kind), ScheduledByRef: by.Ref, Now: now,
		})
		if err != nil {
			return fmt.Errorf("social：新增排程：%w", err)
		}
		opts := PublishScheduledArgs{}.InsertOpts()
		opts.ScheduledAt = publishAt
		if err := s.d.Jobs.Enqueue(ctx, PublishScheduledArgs{ScheduleID: out.ID}, &opts); err != nil {
			return err
		}
		if posted, err = s.Own(ctx, st.StoreID, row.ID); err != nil {
			return err
		}
		return delegatedactor.Publish(ctx, s.d.Events, model.PostScheduled{PostWritten: s.postWritten(posted.ID, posted.StoreID, posted.Body, posted.Version, actor)}, actor)
	})
	if err != nil {
		return model.ScheduledPost{}, err
	}
	return model.ScheduledPost{Schedule: schedule.Of(out), PostVersion: version, Post: posted}, nil
}

func (s *Service) bumpVersion(ctx context.Context, q *store.Queries, row store.SocialPost, now time.Time) (int64, error) {
	upd, err := q.BumpPostVersion(ctx, store.BumpPostVersionParams{ID: row.ID, Now: now, ExpectedVersion: row.Version})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, versionConflict(ctx)
	}
	if err != nil {
		return 0, fmt.Errorf("social：遞增貼文版本 %s：%w", row.ID, err)
	}
	return upd.Version, nil
}

func (s *Service) CancelSchedule(ctx context.Context, st seller.Store, postID uuid.UUID, version int64) (int64, error) {
	if err := seller.Authorize(st, seller.CapMarketing); err != nil {
		return 0, err
	}
	if version <= 0 {
		return 0, apperr.InvalidInput("%s", text.PostScheduleCancelEtagRequired(uitext.LocaleFrom(ctx)))
	}
	now := s.d.Now().UTC()
	var out int64
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		row, err := s.lockOwned(ctx, q, st.StoreID, postID)
		if err != nil {
			return err
		}
		out = row.Version
		pending, err := s.hasPendingSchedule(ctx, q, row.ID)
		if err != nil || !pending {
			return err
		}
		if row.Version != version {
			return versionConflict(ctx)
		}
		if _, err := s.d.Cancel.FromLockedPosts(ctx, []uuid.UUID{row.ID}, model.CancelOwnerCanceled, now, schedule.CallerBumps); err != nil {
			return err
		}
		out, err = s.bumpVersion(ctx, q, row, now)
		return err
	})
	return out, err
}

func (s *Service) PendingSchedule(ctx context.Context, storeID int64, postID uuid.UUID) (model.Schedule, error) {
	row, err := s.q(ctx).GetPendingScheduleOfPost(ctx, postID)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && row.StoreID != storeID {
		return model.Schedule{}, apperr.NotFound("%s", text.PostScheduleNotFound(uitext.LocaleFrom(ctx)))
	}
	if err != nil {
		return model.Schedule{}, fmt.Errorf("social：讀取貼文的排程 %s：%w", postID, err)
	}
	return schedule.Of(row), nil
}

func (s *Service) ListPendingSchedules(ctx context.Context, storeID int64, after *model.ScheduleCursor, size int32) (model.SchedulePage, error) {
	size, err := pagination.PageSize(size, model.DefaultPageSize, model.MaxPageSize)
	if err != nil {
		return model.SchedulePage{}, err
	}
	at, id := after.Key()
	rows, err := s.q(ctx).ListPendingSchedulesOfStore(ctx, store.ListPendingSchedulesOfStoreParams{StoreID: storeID, AfterPublishAt: at, AfterID: id, MaxRows: size + 1})
	if err != nil {
		return model.SchedulePage{}, fmt.Errorf("social：列出店家的排程：%w", err)
	}
	rows, more := page(rows, size)
	out := model.SchedulePage{Schedules: make([]model.Schedule, len(rows))}
	for i, r := range rows {
		out.Schedules[i] = schedule.Of(r)
	}
	if more {
		last := rows[len(rows)-1]
		out.Next = &model.ScheduleCursor{PublishAt: last.PublishAt, ID: last.ID}
	}
	return out, nil
}

func (s *Service) PendingSchedulerRefs(ctx context.Context, kind model.ScheduleKind) ([]string, error) {
	refs, err := s.q(ctx).PendingSchedulerRefs(ctx, string(kind))
	if err != nil {
		return nil, fmt.Errorf("social：列出發起者 %s 的待發布排程：%w", kind, err)
	}
	return refs, nil
}

func (s *Service) resolveCanceled(ctx context.Context, q *store.Queries, id uuid.UUID, reason model.CancelReason, now time.Time, bump schedule.VersionBump) error {
	r := string(reason)
	row, err := q.ResolveSchedule(ctx, store.ResolveScheduleParams{ID: id, State: string(model.ScheduleCanceled), CancelReason: &r, Now: &now})
	if err != nil {
		return fmt.Errorf("social：取消排程 %s：%w", id, err)
	}
	return s.d.Cancel.After(ctx, []store.SocialPostSchedule{row}, now, bump)
}

func (s *Service) RunScheduled(ctx context.Context, scheduleID uuid.UUID) error {
	now := s.d.Now().UTC()
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		peek, err := q.GetSchedule(ctx, scheduleID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("social：讀取排程 %s：%w", scheduleID, err)
		}
		if model.ScheduleState(peek.State) != model.SchedulePending {
			return nil
		}
		row, err := q.LockPost(ctx, peek.PostID)
		gone := errors.Is(err, pgx.ErrNoRows)
		if err != nil && !gone {
			return fmt.Errorf("social：鎖定貼文 %s：%w", peek.PostID, err)
		}
		sc, err := q.LockSchedule(ctx, scheduleID)
		if err != nil {
			return fmt.Errorf("social：鎖定排程 %s：%w", scheduleID, err)
		}
		if model.ScheduleState(sc.State) != model.SchedulePending {
			return nil
		}
		if gone {
			return s.resolveCanceled(ctx, q, scheduleID, model.CancelDeleted, now, schedule.CallerBumps)
		}
		down, err := q.PostIsTakenDown(ctx, &row.ID)
		if err != nil {
			return fmt.Errorf("social：讀取貼文的下架 %s：%w", row.ID, err)
		}
		if down {
			return s.resolveCanceled(ctx, q, scheduleID, model.CancelTakenDown, now, schedule.BumpVersion)
		}
		if model.PostStatus(row.Status) == model.StatusPublished {
			return s.resolveCanceled(ctx, q, scheduleID, model.CancelReplaced, now, schedule.BumpVersion)
		}
		if now.After(sc.PublishAt.Add(model.ScheduleExpiry)) {
			return s.resolveCanceled(ctx, q, scheduleID, model.CancelExpired, now, schedule.BumpVersion)
		}
		auth := s.d.Authorizers[model.ScheduleKind(sc.ScheduledByKind)]
		if auth == nil {
			return fmt.Errorf("social：排程 %s 的發起者 %s 沒有授權實作", scheduleID, sc.ScheduledByKind)
		}
		err = auth.AuthorizeScheduledPublish(ctx, model.ScheduledPublish{
			ScheduleID: sc.ID, PostID: sc.PostID, StoreID: sc.StoreID, PublishAt: sc.PublishAt,
			By: model.ScheduledBy{Kind: model.ScheduleKind(sc.ScheduledByKind), Ref: sc.ScheduledByRef},
		})
		switch {
		case errors.Is(err, model.ErrScheduleDenied):
			return s.resolveCanceled(ctx, q, scheduleID, model.CancelAuthorityLost, now, schedule.BumpVersion)
		case err != nil:
			return err
		}
		if err := checkPublishable(ctx, row.Body, row.ImageKey != nil); err != nil {
			return s.resolveCanceled(ctx, q, scheduleID, model.CancelNotPublishable, now, schedule.BumpVersion)
		}
		if err := s.publishLocked(ctx, q, row, now, model.OriginScheduled, sc, nil); err != nil {
			return err
		}
		if _, err := q.ResolveSchedule(ctx, store.ResolveScheduleParams{ID: scheduleID, State: string(model.SchedulePublished), Now: &now}); err != nil {
			return fmt.Errorf("social：完成排程 %s：%w", scheduleID, err)
		}
		return nil
	})
}

func (s *Service) RunScheduledAttempt(ctx context.Context, scheduleID uuid.UUID, final bool) error {
	err := s.RunScheduled(ctx, scheduleID)
	if err == nil || !final {
		return err
	}
	exhaust, cancel := context.WithTimeout(context.WithoutCancel(ctx), exhaustTimeout)
	defer cancel()
	return errors.Join(err, s.ExhaustSchedule(exhaust, scheduleID, err))
}

func (s *Service) ExhaustSchedule(ctx context.Context, scheduleID uuid.UUID, cause error) error {
	now := s.d.Now().UTC()
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		peek, err := q.GetSchedule(ctx, scheduleID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("social：讀取排程 %s：%w", scheduleID, err)
		}
		if model.ScheduleState(peek.State) != model.SchedulePending {
			return nil
		}
		_, err = q.LockPost(ctx, peek.PostID)
		gone := errors.Is(err, pgx.ErrNoRows)
		if err != nil && !gone {
			return fmt.Errorf("social：鎖定貼文 %s：%w", peek.PostID, err)
		}
		sc, err := q.LockSchedule(ctx, scheduleID)
		if err != nil {
			return fmt.Errorf("social：鎖定排程 %s：%w", scheduleID, err)
		}
		if model.ScheduleState(sc.State) != model.SchedulePending {
			return nil
		}
		bump := schedule.BumpVersion
		if gone {
			bump = schedule.CallerBumps
		}
		return s.resolveCanceled(ctx, q, scheduleID, model.CancelRetryExhausted, now, bump)
	})
	s.d.Logger.ErrorContext(ctx, "social：排程發布重試用盡，排程已取消", "schedule_id", scheduleID, "cause", cause, "resolve_error", err)
	return err
}

type publishScheduledWorker struct {
	river.WorkerDefaults[PublishScheduledArgs]
	svc *Service
}

func (w *publishScheduledWorker) Work(ctx context.Context, job *river.Job[PublishScheduledArgs]) error {
	return w.svc.RunScheduledAttempt(ctx, job.Args.ScheduleID, job.Attempt >= job.MaxAttempts)
}
func (w *publishScheduledWorker) Timeout(*river.Job[PublishScheduledArgs]) time.Duration {
	return time.Minute
}

const exhaustTimeout = 30 * time.Second

func AddWorkers(workers *river.Workers, s *Service) {
	river.AddWorker(workers, &publishScheduledWorker{svc: s})
}
