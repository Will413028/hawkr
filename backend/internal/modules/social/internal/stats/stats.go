package stats

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/readcache"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/reads"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/schedule"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type Deps struct {
	DB     *db.DB
	Logger *slog.Logger
	Now    func() time.Time

	Cache readcache.Cache

	Cancel schedule.Canceler
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

type Drift struct {
	Kind          string
	ID            uuid.UUID
	Before, After []int64
}

type Report struct {
	Posts, Comments, ForumEntries int
	FlagsFixed                    int

	AuthorsAdded int

	TakedownsAdded, TakedownsRemoved int
	Drifted                          int
	Drifts                           []Drift
}

const (
	pageSize        = 200
	batchSize       = 500
	maxDriftDetails = 100
)

type Set struct {
	Posts, Comments, ForumEntries []uuid.UUID
}

func Sorted(ids []uuid.UUID) []uuid.UUID {
	out := slices.Clone(ids)
	slices.SortFunc(out, uuid.UUID.Compare)
	return slices.Compact(out)
}

func (s *Service) Lock(ctx context.Context, set Set) error {
	q := store.New(s.d.DB.Conn(ctx))
	for _, id := range Sorted(set.Posts) {
		if _, err := q.LockPostStats(ctx, id); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("social：鎖定貼文計數 %s：%w", id, err)
		}
	}
	for _, id := range Sorted(set.Comments) {
		if _, err := q.LockCommentStats(ctx, id); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("social：鎖定留言計數 %s：%w", id, err)
		}
	}
	for _, id := range Sorted(set.ForumEntries) {
		if _, err := q.LockForumEntryStats(ctx, id); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("social：鎖定討論區留言計數 %s：%w", id, err)
		}
	}
	return nil
}

func (s *Service) Reevaluate(ctx context.Context, comments, entries []uuid.UUID) (int, error) {
	changed := 0
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		changed = 0
		q := store.New(s.d.DB.Conn(ctx))
		if len(comments) > 0 {
			n, err := q.ReevaluateComments(ctx, comments)
			if err != nil {
				return fmt.Errorf("social：讓留言重新求值：%w", err)
			}
			changed += int(n)
		}
		if len(entries) > 0 {
			n, err := q.ReevaluateForumEntries(ctx, entries)
			if err != nil {
				return fmt.Errorf("social：讓討論區留言重新求值：%w", err)
			}
			changed += int(n)
		}
		return nil
	})
	return changed, err
}

func (s *Service) MarkAuthorInactive(ctx context.Context, buyerID int64, since time.Time) (bool, error) {
	inserted := false
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		inserted = false
		q := store.New(s.d.DB.Conn(ctx))
		n, err := q.InsertInactiveAuthor(ctx, store.InsertInactiveAuthorParams{BuyerID: buyerID, Since: since})
		if err != nil {
			return fmt.Errorf("social：記下不營運中的買家 %d：%w", buyerID, err)
		}
		if n == 0 {
			return nil
		}
		inserted = true
		comments, err := q.LockAuthorComments(ctx, buyerID)
		if err != nil {
			return fmt.Errorf("social：鎖定買家的留言：%w", err)
		}
		entries, err := q.LockAuthorForumEntries(ctx, buyerID)
		if err != nil {
			return fmt.Errorf("social：鎖定買家的討論區留言：%w", err)
		}
		if _, err := q.LockAuthorPostLikes(ctx, buyerID); err != nil {
			return fmt.Errorf("social：鎖定買家的貼文讚：%w", err)
		}
		if _, err := q.LockAuthorPostShares(ctx, buyerID); err != nil {
			return fmt.Errorf("social：鎖定買家的分享：%w", err)
		}
		if _, err := q.LockAuthorCommentLikes(ctx, buyerID); err != nil {
			return fmt.Errorf("social：鎖定買家的留言讚：%w", err)
		}
		engaged, err := q.AuthorEngagement(ctx, buyerID)
		if err != nil {
			return fmt.Errorf("social：列出買家的按讚與分享：%w", err)
		}
		var touched Set
		var bust []uuid.UUID
		commentIDs := make([]uuid.UUID, len(comments))
		for i, c := range comments {
			commentIDs[i] = c.ID
			touched.Posts = append(touched.Posts, c.PostID)
			if c.ParentID != nil {
				touched.Comments = append(touched.Comments, *c.ParentID)
			}
		}
		entryIDs := make([]uuid.UUID, len(entries))
		for i, e := range entries {
			entryIDs[i] = e.ID
			if e.ParentID != nil {
				touched.ForumEntries = append(touched.ForumEntries, *e.ParentID)
			}
		}
		for _, row := range engaged {
			if row.PostID != nil {
				touched.Comments = append(touched.Comments, row.ID)
				bust = append(bust, *row.PostID)
				continue
			}
			touched.Posts = append(touched.Posts, row.ID)
		}
		if err := s.Lock(ctx, touched); err != nil {
			return err
		}
		if err := q.UncountAuthorPostLikes(ctx, buyerID); err != nil {
			return fmt.Errorf("social：扣除買家的貼文讚：%w", err)
		}
		if err := q.UncountAuthorPostShares(ctx, buyerID); err != nil {
			return fmt.Errorf("social：扣除買家的分享：%w", err)
		}
		if err := q.UncountAuthorCommentLikes(ctx, buyerID); err != nil {
			return fmt.Errorf("social：扣除買家的留言讚：%w", err)
		}
		if _, err := s.Reevaluate(ctx, commentIDs, entryIDs); err != nil {
			return err
		}
		return s.bustAuthor(ctx, q, buyerID, append(bust, touched.Posts...))
	})
	return inserted, err
}

func (s *Service) bustAuthor(ctx context.Context, q *store.Queries, buyerID int64, postIDs []uuid.UUID) error {
	if err := s.d.Cache.BustPosts(ctx, Sorted(postIDs)); err != nil {
		return err
	}
	storeIDs, err := q.AuthorForumStores(ctx, buyerID)
	if err != nil {
		return fmt.Errorf("social：列出買家留言的討論區：%w", err)
	}
	for _, id := range storeIDs {
		if err := s.d.Cache.BustStore(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) syncInactiveAuthors(ctx context.Context, rep *Report) error {
	missing, err := store.New(s.d.DB.Conn(ctx)).MissingInactiveAuthors(ctx)
	if err != nil {
		return fmt.Errorf("social：核對不營運中的買家：%w", err)
	}
	for _, id := range missing {
		inserted, err := s.MarkAuthorInactive(ctx, id, s.d.Now().UTC())
		if err != nil {
			return err
		}
		if inserted {
			rep.AuthorsAdded++
			rep.Drifted++
		}
	}
	return nil
}

func (r *Report) add(d Drift) {
	r.Drifted++
	if len(r.Drifts) < maxDriftDetails {
		r.Drifts = append(r.Drifts, d)
	}
}

func (s *Service) reevaluateAll(ctx context.Context, rep *Report) error {
	q := store.New(s.d.DB.Conn(ctx))
	var after uuid.UUID
	for {
		ids, err := q.CommentStatsPage(ctx, store.CommentStatsPageParams{AfterID: after, MaxRows: pageSize})
		if err != nil {
			return fmt.Errorf("social：列出留言計數：%w", err)
		}
		n, err := s.Reevaluate(ctx, ids, nil)
		if err != nil {
			return err
		}
		rep.FlagsFixed += n
		if len(ids) < pageSize {
			break
		}
		after = ids[len(ids)-1]
	}
	after = uuid.UUID{}
	for {
		ids, err := q.ForumEntryStatsPage(ctx, store.ForumEntryStatsPageParams{AfterID: after, MaxRows: pageSize})
		if err != nil {
			return fmt.Errorf("social：列出討論區留言計數：%w", err)
		}
		n, err := s.Reevaluate(ctx, nil, ids)
		if err != nil {
			return err
		}
		rep.FlagsFixed += n
		if len(ids) < pageSize {
			break
		}
		after = ids[len(ids)-1]
	}
	rep.Drifted += rep.FlagsFixed
	return nil
}

func (s *Service) RecountAll(ctx context.Context) (Report, error) {
	var rep Report
	if err := s.syncInactiveAuthors(ctx, &rep); err != nil {
		return rep, err
	}
	if err := s.syncTakedowns(ctx, &rep); err != nil {
		return rep, err
	}
	if err := s.reevaluateAll(ctx, &rep); err != nil {
		return rep, err
	}
	q := store.New(s.d.DB.Conn(ctx))
	kinds := []struct {
		count *int
		next  func(after uuid.UUID) ([]uuid.UUID, error)
		batch func(ctx context.Context, after, upper uuid.UUID, rep *Report) error
	}{
		{
			count: &rep.Posts,
			next: func(after uuid.UUID) ([]uuid.UUID, error) {
				return q.PostStatsPage(ctx, store.PostStatsPageParams{AfterID: after, MaxRows: batchSize})
			},
			batch: s.recountPosts,
		},
		{
			count: &rep.Comments,
			next: func(after uuid.UUID) ([]uuid.UUID, error) {
				return q.CommentStatsPage(ctx, store.CommentStatsPageParams{AfterID: after, MaxRows: batchSize})
			},
			batch: s.recountComments,
		},
		{
			count: &rep.ForumEntries,
			next: func(after uuid.UUID) ([]uuid.UUID, error) {
				return q.ForumEntryStatsPage(ctx, store.ForumEntryStatsPageParams{AfterID: after, MaxRows: batchSize})
			},
			batch: s.recountForumEntries,
		},
	}
	for _, k := range kinds {
		var after uuid.UUID
		for {
			ids, err := k.next(after)
			if err != nil {
				return rep, fmt.Errorf("social：列出計數的批次：%w", err)
			}
			if len(ids) == 0 {
				break
			}
			upper := ids[len(ids)-1]
			*k.count += len(ids)
			if err := k.batch(ctx, after, upper, &rep); err != nil {
				return rep, err
			}
			if len(ids) < batchSize {
				break
			}
			after = upper
		}
	}
	return rep, nil
}

func (s *Service) recountPosts(ctx context.Context, after, upper uuid.UUID, rep *Report) error {
	var drifts []Drift
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		drifts = nil
		c := s.d.DB.Conn(ctx)
		if err := store.New(c).LockPostStatsRange(ctx, store.LockPostStatsRangeParams{AfterID: after, UpperID: upper}); err != nil {
			return fmt.Errorf("social：鎖定貼文計數：%w", err)
		}
		rows, err := reads.Many[reads.PostDriftRow](ctx, c, reads.RecountPostStatsBatch(after, upper))
		if err != nil {
			return fmt.Errorf("social：重算貼文計數：%w", err)
		}
		for _, r := range rows {
			drifts = append(drifts, Drift{Kind: "POST", ID: r.ID, Before: []int64{r.OldLike, r.OldComment, r.OldShare}, After: []int64{r.NewLike, r.NewComment, r.NewShare}})
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, d := range drifts {
		rep.add(d)
	}
	return nil
}

func (s *Service) recountComments(ctx context.Context, after, upper uuid.UUID, rep *Report) error {
	var drifts []Drift
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		drifts = nil
		c := s.d.DB.Conn(ctx)
		if err := store.New(c).LockCommentStatsRange(ctx, store.LockCommentStatsRangeParams{AfterID: after, UpperID: upper}); err != nil {
			return fmt.Errorf("social：鎖定留言計數：%w", err)
		}
		rows, err := reads.Many[reads.CommentDriftRow](ctx, c, reads.RecountCommentStatsBatch(after, upper))
		if err != nil {
			return fmt.Errorf("social：重算留言計數：%w", err)
		}
		for _, r := range rows {
			drifts = append(drifts, Drift{Kind: "COMMENT", ID: r.ID, Before: []int64{r.OldLike, r.OldReply}, After: []int64{r.NewLike, r.NewReply}})
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, d := range drifts {
		rep.add(d)
	}
	return nil
}

func (s *Service) recountForumEntries(ctx context.Context, after, upper uuid.UUID, rep *Report) error {
	var drifts []Drift
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		drifts = nil
		c := s.d.DB.Conn(ctx)
		if err := store.New(c).LockForumEntryStatsRange(ctx, store.LockForumEntryStatsRangeParams{AfterID: after, UpperID: upper}); err != nil {
			return fmt.Errorf("social：鎖定討論區留言計數：%w", err)
		}
		rows, err := reads.Many[reads.EntryDriftRow](ctx, c, reads.RecountForumEntryStatsBatch(after, upper))
		if err != nil {
			return fmt.Errorf("social：重算討論區留言計數：%w", err)
		}
		for _, r := range rows {
			drifts = append(drifts, Drift{Kind: "FORUM_ENTRY", ID: r.ID, Before: []int64{r.OldReply}, After: []int64{r.NewReply}})
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, d := range drifts {
		rep.add(d)
	}
	return nil
}

func (s *Service) Reconcile(ctx context.Context) (Report, error) {
	rep, err := s.RecountAll(ctx)
	if err != nil {
		return rep, err
	}
	if rep.Drifted > 0 {
		s.d.Logger.WarnContext(ctx, "social 計數對帳發現漂移並已覆寫", "drifted", rep.Drifted, "flags_fixed", rep.FlagsFixed, "authors_added", rep.AuthorsAdded, "takedowns_added", rep.TakedownsAdded, "takedowns_removed", rep.TakedownsRemoved, "examples", rep.Drifts)
	}
	return rep, nil
}

type ReconcileArgs struct{}

func (ReconcileArgs) Kind() string { return "social.reconcile_counts" }

func (ReconcileArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(12 * time.Hour)
	o.MaxAttempts = 3
	return o
}

type reconcileWorker struct {
	river.WorkerDefaults[ReconcileArgs]
	svc *Service
}

func (w *reconcileWorker) Work(ctx context.Context, _ *river.Job[ReconcileArgs]) error {
	_, err := w.svc.Reconcile(ctx)
	return err
}

func (w *reconcileWorker) Timeout(*river.Job[ReconcileArgs]) time.Duration { return time.Hour }

func AddWorkers(workers *river.Workers, s *Service) {
	river.AddWorker(workers, &reconcileWorker{svc: s})
}

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{river.NewPeriodicJob(
		river.PeriodicInterval(24*time.Hour),
		func() (river.JobArgs, *river.InsertOpts) { return ReconcileArgs{}, nil },
		&river.PeriodicJobOpts{ID: "social.reconcile_counts"},
	)}
}
