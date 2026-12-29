package post

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/reads"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const (
	NoticeWindow   = 7 * 24 * time.Hour
	NoticeInterval = time.Minute

	noticeBatch   = 100
	noticeTimeout = 4 * time.Minute
)

type NotifyFollowersArgs struct{}

func (NotifyFollowersArgs) Kind() string { return "social.notify_followers" }

func (NotifyFollowersArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(1) }

type notifyFollowersWorker struct {
	river.WorkerDefaults[NotifyFollowersArgs]
	svc *Service
}

func (w *notifyFollowersWorker) Work(ctx context.Context, _ *river.Job[NotifyFollowersArgs]) error {
	return w.svc.NotifyFollowers(ctx)
}

func (w *notifyFollowersWorker) Timeout(*river.Job[NotifyFollowersArgs]) time.Duration {
	return noticeTimeout
}

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(NoticeInterval),
			func() (river.JobArgs, *river.InsertOpts) { return NotifyFollowersArgs{}, nil },
			&river.PeriodicJobOpts{ID: "social.notify_followers", RunOnStart: true},
		),
	}
}

func (s *Service) NotifyFollowers(ctx context.Context) error {
	now := s.d.Now()
	since := now.Add(-NoticeWindow)
	page := reads.NoticePage{AfterPublished: time.Unix(0, 0).UTC(), Limit: noticeBatch}
	var errs []error
	for {
		rows, err := reads.Many[reads.PostNoticeRow](ctx, s.d.DB.Conn(ctx), reads.ListPostsAwaitingNotice(now, since, page))
		if err != nil {
			return errors.Join(append(errs, fmt.Errorf("social：查待通知追蹤者的貼文：%w", err))...)
		}
		for _, r := range rows {
			if err := s.notifyFollowersOf(ctx, r.ID); err != nil {
				errs = append(errs, fmt.Errorf("social：通知貼文 %s 的追蹤者：%w", r.ID, err))
			}
		}
		if len(rows) < noticeBatch {
			return errors.Join(errs...)
		}
		last := rows[len(rows)-1]
		page.AfterPublished, page.AfterID = last.PublishedAt, last.ID
	}
}

func (s *Service) notifyFollowersOf(ctx context.Context, postID uuid.UUID) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		if _, err := q.LockPost(ctx, postID); errors.Is(err, pgx.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		now := s.d.Now().UTC()
		rows, err := reads.Many[reads.PostNoticeRow](ctx, s.d.DB.Conn(ctx), reads.PostAwaitingNotice(postID, now, now.Add(-NoticeWindow)))
		if err != nil || len(rows) == 0 {
			return err
		}
		if err := q.MarkFollowersNotified(ctx, store.MarkFollowersNotifiedParams{ID: postID, Now: now}); err != nil {
			return err
		}
		return events.Publish(ctx, s.d.Events, model.PostVisible{EventID: uuid.NewV7(), OccurredAt: now, PostID: postID, StoreID: rows[0].StoreID})
	})
}
