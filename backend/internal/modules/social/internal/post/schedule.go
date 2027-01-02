package post

import (
	"context"
	"errors"
	"fmt"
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
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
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

var errDelegatedSchedule = errors.New("social：代行發起的排程由代行的工作處理")

func ownerAuthority(ctx context.Context, stores readcache.Stores, storeID ids.StoreID) (denied bool, err error) {
	st, err := stores.Store(ctx, storeID)
	if err == nil {
		err = seller.Authorize(uitext.LocaleFrom(ctx), st, seller.CapMarketing)
	}
	k := apperr.KindOf(err)
	return k == apperr.KindNotFound || k == apperr.KindPermissionDenied, err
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

func (s *Service) scheduledBy(st seller.Store, by model.ScheduledBy, actor *delegatedactor.Actor) (model.ScheduledBy, error) {
	switch by.Kind {
	case model.ScheduleByOwner:
		return model.ScheduledBy{Kind: by.Kind, Ref: st.AccountID.String()}, nil
	case model.ScheduleByDelegation:
		if actor == nil {
			return model.ScheduledBy{}, errors.New("social：代行排程必須帶操作者")
		}
		if by.Ref == "" || utf8.RuneCountInString(by.Ref) > model.MaxScheduledByRefRunes || trimtext.Trim(by.Ref) != by.Ref {
			return model.ScheduledBy{}, fmt.Errorf("social：排程發起者 %s 的 ref 不合法", by.Kind)
		}
		return by, nil
	}
	return model.ScheduledBy{}, fmt.Errorf("social：不認得的排程發起者種類 %q", by.Kind)
}

func (s *Service) Schedule(ctx context.Context, st seller.Store, in model.SchedulePostInput, actor *delegatedactor.Actor) (model.ScheduledPost, error) {
	if err := seller.Authorize(uitext.LocaleFrom(ctx), st, seller.CapMarketing); err != nil {
		return model.ScheduledPost{}, err
	}
	if in.Version <= 0 {
		return model.ScheduledPost{}, apperr.ForUser(apperr.KindInvalidInput, text.PostScheduleEtagRequired(uitext.LocaleFrom(ctx)))
	}
	by, err := s.scheduledBy(st, in.By, actor)
	if err != nil {
		return model.ScheduledPost{}, err
	}
	now := s.d.Now().UTC()
	publishAt, err := scheduleTime(ctx, in.PublishAt, now)
	if err != nil {
		return model.ScheduledPost{}, err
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
			return apperr.ForUser(apperr.KindFailedPrecondition, text.PostScheduleStatusInvalid(uitext.LocaleFrom(ctx)))
		}
		if row.Version != in.Version {
			return versionConflict(ctx)
		}
		if err := rejectIfTakenDown(ctx, q, row.ID, text.PostScheduleTakenDown(uitext.LocaleFrom(ctx))); err != nil {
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
		if out, err = s.insertSchedule(ctx, q, row, publishAt, by, now); err != nil {
			return err
		}
		if posted, err = s.Own(ctx, st.StoreID, row.ID); err != nil {
			return err
		}
		return delegatedactor.Publish(ctx, s.d.Events, scheduledEvent(s.postWritten(posted, actor), out), actor)
	})
	if err != nil {
		return model.ScheduledPost{}, err
	}
	return model.ScheduledPost{Schedule: schedule.Of(out), PostVersion: version, Post: posted}, nil
}

func scheduleTime(ctx context.Context, at, now time.Time) (time.Time, error) {
	publishAt := at.UTC().Truncate(time.Microsecond)
	if publishAt.Before(now.Add(model.MinScheduleLead)) || publishAt.After(now.Add(model.MaxScheduleLead)) {
		return time.Time{}, apperr.ForUser(apperr.KindInvalidInput, text.PostScheduleTimeOutOfRange(uitext.LocaleFrom(ctx), text.PostScheduleTimeOutOfRangeArgs{
			Minutes: int(model.MinScheduleLead / time.Minute), Days: int(model.MaxScheduleLead / (24 * time.Hour)),
		})).On("PublishAt")
	}
	return publishAt, nil
}

func (s *Service) insertSchedule(ctx context.Context, q *store.Queries, row store.SocialPost, publishAt time.Time, by model.ScheduledBy, now time.Time) (store.SocialPostSchedule, error) {
	out, err := q.InsertSchedule(ctx, store.InsertScheduleParams{
		ID: s.d.NewID(), PostID: row.ID, StoreID: row.StoreID, PublishAt: publishAt,
		ScheduledByKind: string(by.Kind), ScheduledByRef: by.Ref, Now: now,
	})
	if err != nil {
		return store.SocialPostSchedule{}, fmt.Errorf("social：新增排程：%w", err)
	}
	if by.Kind != model.ScheduleByOwner {
		return out, nil
	}
	opts := PublishScheduledArgs{}.InsertOpts()
	opts.ScheduledAt = publishAt
	if err := s.d.Jobs.Enqueue(ctx, PublishScheduledArgs{ScheduleID: out.ID}, &opts); err != nil {
		return store.SocialPostSchedule{}, err
	}
	return out, nil
}

func scheduledEvent(w model.PostWritten, sc store.SocialPostSchedule) model.PostScheduled {
	return model.PostScheduled{
		PostWritten: w, ScheduleID: sc.ID, PublishAt: sc.PublishAt,
		ScheduledBy: model.ScheduledBy{Kind: model.ScheduleKind(sc.ScheduledByKind), Ref: sc.ScheduledByRef},
	}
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

func (s *Service) CancelSchedule(ctx context.Context, st seller.Store, postID uuid.UUID, version int64, actor *delegatedactor.Actor) (int64, error) {
	if err := seller.Authorize(uitext.LocaleFrom(ctx), st, seller.CapMarketing); err != nil {
		return 0, err
	}
	if version <= 0 {
		return 0, apperr.ForUser(apperr.KindInvalidInput, text.PostScheduleCancelEtagRequired(uitext.LocaleFrom(ctx)))
	}
	now := s.d.Now().UTC()
	reason := model.CancelOwnerCanceled
	if actor != nil {
		reason = model.CancelDelegationCanceled
	}
	var out int64
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		row, err := s.lockOwned(ctx, q, st.StoreID, postID)
		if err != nil {
			return err
		}
		out = row.Version
		pending, err := s.hasPendingSchedule(ctx, q, row.ID)
		if err != nil {
			return err
		}
		if !pending {
			return delegatedactor.Publish(ctx, s.d.Events, model.PostUnscheduleRepeated{PostWritten: s.rowWritten(row, actor)}, actor)
		}
		if row.Version != version {
			return versionConflict(ctx)
		}
		if _, err := s.d.Cancel.FromLockedPosts(ctx, []uuid.UUID{row.ID}, reason, now, schedule.CallerBumps); err != nil {
			return err
		}
		if out, err = s.bumpVersion(ctx, q, row, now); err != nil {
			return err
		}
		w := s.rowWritten(row, actor)
		w.Version = out
		return delegatedactor.Publish(ctx, s.d.Events, model.PostUnscheduled{PostWritten: w}, actor)
	})
	return out, err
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

type LockedSchedule struct {
	tx       db.DBTX
	post     store.SocialPost
	schedule store.SocialPostSchedule
	now      time.Time
}

func (l LockedSchedule) StoreID() ids.StoreID { return l.schedule.StoreID }

func (l LockedSchedule) By() model.ScheduledBy {
	return model.ScheduledBy{Kind: model.ScheduleKind(l.schedule.ScheduledByKind), Ref: l.schedule.ScheduledByRef}
}

func requireLockingTx(ctx context.Context, l LockedSchedule) error {
	if tx, ok := db.TxFrom(ctx); !ok || l.tx != tx {
		return errors.New("social：排程必須在鎖定它的 transaction 內處理")
	}
	return nil
}

func (s *Service) LockDueSchedule(ctx context.Context, scheduleID uuid.UUID) (LockedSchedule, bool, error) {
	return s.lockDue(ctx, scheduleID, false)
}

func (s *Service) lockDue(ctx context.Context, scheduleID uuid.UUID, ownerOnly bool) (LockedSchedule, bool, error) {
	none := LockedSchedule{}
	tx, ok := db.TxFrom(ctx)
	if !ok {
		return none, false, errors.New("social：鎖定排程需要呼叫端的 transaction")
	}
	now := s.d.Now().UTC()
	q := s.q(ctx)
	peek, err := q.GetSchedule(ctx, scheduleID)
	if errors.Is(err, pgx.ErrNoRows) {
		return none, false, nil
	}
	if err != nil {
		return none, false, fmt.Errorf("social：讀取排程 %s：%w", scheduleID, err)
	}
	if model.ScheduleState(peek.State) != model.SchedulePending {
		return none, false, nil
	}
	if ownerOnly && model.ScheduleKind(peek.ScheduledByKind) != model.ScheduleByOwner {
		return none, false, fmt.Errorf("social：排程 %s 的發起者是 %s：%w", scheduleID, peek.ScheduledByKind, errDelegatedSchedule)
	}
	row, err := q.LockPost(ctx, peek.PostID)
	gone := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !gone {
		return none, false, fmt.Errorf("social：鎖定貼文 %s：%w", peek.PostID, err)
	}
	sc, err := q.LockSchedule(ctx, scheduleID)
	if err != nil {
		return none, false, fmt.Errorf("social：鎖定排程 %s：%w", scheduleID, err)
	}
	if model.ScheduleState(sc.State) != model.SchedulePending {
		return none, false, nil
	}
	if gone {
		return none, false, s.resolveCanceled(ctx, q, scheduleID, model.CancelDeleted, now, schedule.CallerBumps)
	}
	down, err := q.PostIsTakenDown(ctx, &row.ID)
	if err != nil {
		return none, false, fmt.Errorf("social：讀取貼文的下架 %s：%w", row.ID, err)
	}
	if down {
		return none, false, s.resolveCanceled(ctx, q, scheduleID, model.CancelTakenDown, now, schedule.BumpVersion)
	}
	if model.PostStatus(row.Status) == model.StatusPublished {
		return none, false, s.resolveCanceled(ctx, q, scheduleID, model.CancelReplaced, now, schedule.BumpVersion)
	}
	if now.After(sc.PublishAt.Add(model.ScheduleExpiry)) {
		return none, false, s.resolveCanceled(ctx, q, scheduleID, model.CancelExpired, now, schedule.BumpVersion)
	}
	return LockedSchedule{tx: tx, post: row, schedule: sc, now: now}, true, nil
}

func (s *Service) PublishLockedSchedule(ctx context.Context, l LockedSchedule) error {
	if err := requireLockingTx(ctx, l); err != nil {
		return err
	}
	q := s.q(ctx)
	if err := checkPublishable(ctx, l.post.Body, l.post.ImageKey != nil); err != nil {
		return s.resolveCanceled(ctx, q, l.schedule.ID, model.CancelNotPublishable, l.now, schedule.BumpVersion)
	}
	if err := s.publishLocked(ctx, q, l.post, l.now, model.OriginScheduled, l.schedule, nil); err != nil {
		return err
	}
	if _, err := q.ResolveSchedule(ctx, store.ResolveScheduleParams{ID: l.schedule.ID, State: string(model.SchedulePublished), Now: &l.now}); err != nil {
		return fmt.Errorf("social：完成排程 %s：%w", l.schedule.ID, err)
	}
	return nil
}

func (s *Service) CancelLockedScheduleForLostAuthority(ctx context.Context, l LockedSchedule) error {
	if err := requireLockingTx(ctx, l); err != nil {
		return err
	}
	return s.resolveCanceled(ctx, s.q(ctx), l.schedule.ID, model.CancelAuthorityLost, l.now, schedule.BumpVersion)
}

func (s *Service) RunScheduled(ctx context.Context, scheduleID uuid.UUID) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		locked, proceed, err := s.lockDue(ctx, scheduleID, true)
		if err != nil || !proceed {
			return err
		}
		denied, err := ownerAuthority(ctx, s.d.Stores, locked.StoreID())
		switch {
		case denied:
			return s.CancelLockedScheduleForLostAuthority(ctx, locked)
		case err != nil:
			return err
		}
		return s.PublishLockedSchedule(ctx, locked)
	})
}

func (s *Service) RunScheduledAttempt(ctx context.Context, scheduleID uuid.UUID, final bool) error {
	err := s.RunScheduled(ctx, scheduleID)
	if err == nil || !final || errors.Is(err, errDelegatedSchedule) {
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
	s.d.Logger.ErrorContext(ctx, "social.scheduled_publish_abandoned", "schedule_id", scheduleID, "error", cause, "resolve_error", err)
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
	river.AddWorker(workers, &notifyFollowersWorker{svc: s})
}
