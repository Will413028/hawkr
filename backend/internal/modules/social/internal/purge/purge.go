package purge

import (
	"context"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/readcache"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/schedule"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/stats"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
)

const batchSize = 200

const sweepBatch = 100

const SweepInterval = 15 * time.Minute

type Deps struct {
	DB    *db.DB
	Jobs  jobs.Enqueuer
	Media model.Media
	Stats *stats.Service
	Cache readcache.Cache

	Cancel   schedule.Canceler
	Evidence EvidencePurger
	Now      func() time.Time
}

type EvidencePurger interface {
	PurgeUnheldOfAuthor(ctx context.Context, kind model.ActorKind, authorID int64) (int64, error)
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

type PurgeBuyerContentArgs struct {
	BuyerID int64 `json:"buyer_id" river:"unique"`
}

func (PurgeBuyerContentArgs) Kind() string { return "social.purge_buyer_content" }

func (PurgeBuyerContentArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(10)
}

type PurgeStoreContentArgs struct {
	StoreID int64 `json:"store_id" river:"unique"`
}

func (PurgeStoreContentArgs) Kind() string { return "social.purge_store_content" }

func (PurgeStoreContentArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(10)
}

type SweepArgs struct{}

func (SweepArgs) Kind() string { return "social.purge_sweep" }

func (SweepArgs) InsertOpts() river.InsertOpts {
	o := jobs.SweepOpts(SweepInterval)
	o.MaxAttempts = 1
	return o
}

type CleanupViewsArgs struct{}

func (CleanupViewsArgs) Kind() string { return "social.cleanup_views" }

func (CleanupViewsArgs) InsertOpts() river.InsertOpts {
	return jobs.SweepOpts(12 * time.Hour)
}

func EnqueueBuyer(ctx context.Context, jc jobs.Enqueuer, buyerID int64) error {
	opts := PurgeBuyerContentArgs{}.InsertOpts()
	return jc.Enqueue(ctx, PurgeBuyerContentArgs{BuyerID: buyerID}, &opts)
}

func EnqueueStore(ctx context.Context, jc jobs.Enqueuer, storeID int64) error {
	opts := PurgeStoreContentArgs{}.InsertOpts()
	return jc.Enqueue(ctx, PurgeStoreContentArgs{StoreID: storeID}, &opts)
}

func (s *Service) Sweep(ctx context.Context) (int, error) {
	buyers, err := sweepPages(ctx, s, func(q *store.Queries, after int64) ([]int64, error) {
		return q.ListInactiveBuyersWithSocialContent(ctx, store.ListInactiveBuyersWithSocialContentParams{AfterID: after, MaxRows: sweepBatch})
	}, func(ctx context.Context, id int64) error { return EnqueueBuyer(ctx, s.d.Jobs, id) })
	if err != nil {
		return buyers, err
	}
	stores, err := sweepPages(ctx, s, func(q *store.Queries, after int64) ([]int64, error) {
		return q.ListRetiredStoresWithSocialContent(ctx, store.ListRetiredStoresWithSocialContentParams{AfterID: after, MaxRows: sweepBatch})
	}, func(ctx context.Context, id int64) error { return EnqueueStore(ctx, s.d.Jobs, id) })
	return buyers + stores, err
}

func sweepPages(ctx context.Context, s *Service, list func(*store.Queries, int64) ([]int64, error), enqueue func(context.Context, int64) error) (int, error) {
	total, after := 0, int64(0)
	for {
		var ids []int64
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			var err error
			if ids, err = list(s.q(ctx), after); err != nil {
				return err
			}
			for _, id := range ids {
				if err := enqueue(ctx, id); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return total, err
		}
		total += len(ids)
		if len(ids) < sweepBatch {
			return total, nil
		}
		after = ids[len(ids)-1]
	}
}

type batch struct {
	touch         stats.Set
	likedComments []uuid.UUID
	bust          []uuid.UUID
	bustStores    []int64
	n             int
}

func (s *Service) lock(ctx context.Context, b *batch) error {
	set := b.touch
	set.Comments = append(slices.Clone(set.Comments), b.likedComments...)
	return s.d.Stats.Lock(ctx, set)
}

func (s *Service) finish(ctx context.Context, b *batch) error {
	if err := s.d.Cache.BustPosts(ctx, stats.Sorted(append(slices.Clone(b.bust), b.touch.Posts...))); err != nil {
		return err
	}
	stores := slices.Clone(b.bustStores)
	slices.Sort(stores)
	for _, id := range slices.Compact(stores) {
		if err := s.d.Cache.BustStore(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) PurgeBuyer(ctx context.Context, buyerID int64) error {
	for {
		b := &batch{}
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			*b = batch{}
			q := s.q(ctx)
			now := s.d.Now().UTC()
			comments, err := q.LockBuyerCommentBatch(ctx, store.LockBuyerCommentBatchParams{BuyerID: buyerID, MaxRows: batchSize})
			if err != nil {
				return fmt.Errorf("social：鎖定買家的留言：%w", err)
			}
			entries, err := q.LockBuyerForumEntryBatch(ctx, store.LockBuyerForumEntryBatchParams{BuyerID: buyerID, MaxRows: batchSize})
			if err != nil {
				return fmt.Errorf("social：鎖定買家的討論區留言：%w", err)
			}
			likes, err := q.ListBuyerLikedPostBatch(ctx, store.ListBuyerLikedPostBatchParams{BuyerID: buyerID, MaxRows: batchSize})
			if err != nil {
				return fmt.Errorf("social：列出買家的貼文讚：%w", err)
			}
			shares, err := q.ListBuyerSharedPostBatch(ctx, store.ListBuyerSharedPostBatchParams{BuyerID: buyerID, MaxRows: batchSize})
			if err != nil {
				return fmt.Errorf("social：列出買家的分享：%w", err)
			}
			commentLikes, err := q.ListActorCommentLikeBatch(ctx, store.ListActorCommentLikeBatchParams{ActorKind: string(model.ActorBuyer), ActorID: buyerID, MaxRows: batchSize})
			if err != nil {
				return fmt.Errorf("social：列出買家的留言讚：%w", err)
			}
			commentIDs := make([]uuid.UUID, len(comments))
			for i, c := range comments {
				commentIDs[i] = c.ID
				b.touch.Posts = append(b.touch.Posts, c.PostID)
				if c.ParentID != nil {
					b.touch.Comments = append(b.touch.Comments, *c.ParentID)
				}
			}
			entryIDs := make([]uuid.UUID, len(entries))
			for i, e := range entries {
				entryIDs[i] = e.ID
				b.bustStores = append(b.bustStores, e.StoreID)
				if e.ParentID != nil {
					b.touch.ForumEntries = append(b.touch.ForumEntries, *e.ParentID)
				}
			}
			b.touch.Posts = append(append(b.touch.Posts, likes...), shares...)
			likedIDs := make([]uuid.UUID, len(commentLikes))
			for i, l := range commentLikes {
				likedIDs[i] = l.CommentID
				b.likedComments = append(b.likedComments, l.CommentID)
				b.bust = append(b.bust, l.PostID)
			}
			b.n = len(comments) + len(entries) + len(likes) + len(shares) + len(commentLikes)
			if b.n == 0 {
				return nil
			}
			if err := s.lock(ctx, b); err != nil {
				return err
			}
			if len(commentIDs) > 0 {
				if err := q.SoftDeleteCommentBatch(ctx, store.SoftDeleteCommentBatchParams{Ids: commentIDs, Now: &now}); err != nil {
					return fmt.Errorf("social：刪除買家的留言：%w", err)
				}
			}
			if len(entryIDs) > 0 {
				if err := q.SoftDeleteForumEntryBatch(ctx, store.SoftDeleteForumEntryBatchParams{Ids: entryIDs, Now: &now}); err != nil {
					return fmt.Errorf("social：刪除買家的討論區留言：%w", err)
				}
			}
			if err := q.DeleteBuyerPostLikes(ctx, store.DeleteBuyerPostLikesParams{BuyerID: buyerID, PostIds: likes}); err != nil {
				return fmt.Errorf("social：刪除買家的貼文讚：%w", err)
			}
			if err := q.DeleteBuyerPostShares(ctx, store.DeleteBuyerPostSharesParams{BuyerID: buyerID, PostIds: shares}); err != nil {
				return fmt.Errorf("social：刪除買家的分享：%w", err)
			}
			if err := q.DeleteActorCommentLikes(ctx, store.DeleteActorCommentLikesParams{ActorKind: string(model.ActorBuyer), ActorID: buyerID, CommentIds: likedIDs}); err != nil {
				return fmt.Errorf("social：刪除買家的留言讚：%w", err)
			}
			return s.finish(ctx, b)
		})
		if err != nil {
			return err
		}
		if b.n == 0 {
			break
		}
	}
	if _, err := s.d.Evidence.PurgeUnheldOfAuthor(ctx, model.ActorBuyer, buyerID); err != nil {
		return fmt.Errorf("social：清除買家未保全的證據快照：%w", err)
	}
	return s.scrubBodies(ctx, buyerID)
}

func (s *Service) scrubBodies(ctx context.Context, buyerID int64) error {
	for {
		var n int64
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			q := s.q(ctx)
			c, err := q.ScrubBuyerCommentBodyBatch(ctx, store.ScrubBuyerCommentBodyBatchParams{BuyerID: buyerID, MaxRows: batchSize})
			if err != nil {
				return fmt.Errorf("social：清除買家留言的內文：%w", err)
			}
			e, err := q.ScrubBuyerForumEntryBodyBatch(ctx, store.ScrubBuyerForumEntryBodyBatchParams{BuyerID: buyerID, MaxRows: batchSize})
			if err != nil {
				return fmt.Errorf("social：清除買家討論區留言的內文：%w", err)
			}
			n = c + e
			return nil
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return nil
		}
	}
}

func (s *Service) PurgeStore(ctx context.Context, storeID int64) error {
	for {
		b := &batch{}
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			*b = batch{}
			q := s.q(ctx)
			now := s.d.Now().UTC()
			posts, err := q.LockStorePostBatch(ctx, store.LockStorePostBatchParams{StoreID: storeID, MaxRows: batchSize})
			if err != nil {
				return fmt.Errorf("social：鎖定店家的貼文：%w", err)
			}
			comments, err := q.LockStoreCommentBatch(ctx, store.LockStoreCommentBatchParams{StoreID: storeID, MaxRows: batchSize})
			if err != nil {
				return fmt.Errorf("social：鎖定店家身分的留言：%w", err)
			}
			entries, err := q.LockStoreForumEntryBatch(ctx, store.LockStoreForumEntryBatchParams{StoreID: storeID, MaxRows: batchSize})
			if err != nil {
				return fmt.Errorf("social：鎖定店家的討論區留言：%w", err)
			}
			commentLikes, err := q.ListActorCommentLikeBatch(ctx, store.ListActorCommentLikeBatchParams{ActorKind: string(model.ActorStore), ActorID: storeID, MaxRows: batchSize})
			if err != nil {
				return fmt.Errorf("social：列出店家身分的留言讚：%w", err)
			}
			postIDs := make([]uuid.UUID, len(posts))
			for i, p := range posts {
				postIDs[i] = p.ID
				b.touch.Posts = append(b.touch.Posts, p.ID)
			}
			commentIDs := make([]uuid.UUID, len(comments))
			for i, c := range comments {
				commentIDs[i] = c.ID
				b.touch.Posts = append(b.touch.Posts, c.PostID)
				if c.ParentID != nil {
					b.touch.Comments = append(b.touch.Comments, *c.ParentID)
				}
			}
			entryIDs := make([]uuid.UUID, len(entries))
			for i, e := range entries {
				entryIDs[i] = e.ID
				if e.ParentID != nil {
					b.touch.ForumEntries = append(b.touch.ForumEntries, *e.ParentID)
				}
			}
			likedIDs := make([]uuid.UUID, len(commentLikes))
			for i, l := range commentLikes {
				likedIDs[i] = l.CommentID
				b.likedComments = append(b.likedComments, l.CommentID)
				b.bust = append(b.bust, l.PostID)
			}
			b.n = len(posts) + len(comments) + len(entries) + len(commentLikes)
			if b.n == 0 {
				return nil
			}
			if err := s.lock(ctx, b); err != nil {
				return err
			}
			if _, err := s.d.Cancel.FromLockedPosts(ctx, postIDs, model.CancelDeleted, now, schedule.CallerBumps); err != nil {
				return err
			}
			var assets []uuid.UUID
			for _, p := range posts {
				if p.ImageAssetID != nil {
					assets = append(assets, *p.ImageAssetID)
				}
			}
			if err := s.d.Media.MarkDeleted(ctx, assets); err != nil {
				return err
			}
			if len(postIDs) > 0 {
				if err := q.PurgePostBatch(ctx, store.PurgePostBatchParams{Ids: postIDs, Now: now}); err != nil {
					return fmt.Errorf("social：清除店家的貼文：%w", err)
				}
			}
			if len(commentIDs) > 0 {
				if err := q.SoftDeleteCommentBatch(ctx, store.SoftDeleteCommentBatchParams{Ids: commentIDs, Now: &now}); err != nil {
					return fmt.Errorf("social：刪除店家身分的留言：%w", err)
				}
			}
			if len(entryIDs) > 0 {
				if err := q.SoftDeleteForumEntryBatch(ctx, store.SoftDeleteForumEntryBatchParams{Ids: entryIDs, Now: &now}); err != nil {
					return fmt.Errorf("social：刪除店家的討論區留言：%w", err)
				}
			}
			if err := q.DeleteActorCommentLikes(ctx, store.DeleteActorCommentLikesParams{ActorKind: string(model.ActorStore), ActorID: storeID, CommentIds: likedIDs}); err != nil {
				return fmt.Errorf("social：刪除店家身分的留言讚：%w", err)
			}
			return s.finish(ctx, b)
		})
		if err != nil {
			return err
		}
		if b.n == 0 {
			if _, err := s.d.Evidence.PurgeUnheldOfAuthor(ctx, model.ActorStore, storeID); err != nil {
				return fmt.Errorf("social：清除店家未保全的證據快照：%w", err)
			}
			return nil
		}
	}
}

func (s *Service) CleanupViews(ctx context.Context) error {
	today := twtime.Day(s.d.Now().UTC())
	q := s.q(ctx)
	if _, err := q.DeleteOldViewSalts(ctx, today); err != nil {
		return fmt.Errorf("social：清除舊的瀏覽 salt：%w", err)
	}
	if _, err := q.DeleteOldPostViews(ctx, today.AddDate(0, 0, -1)); err != nil {
		return fmt.Errorf("social：清除舊的瀏覽去重列：%w", err)
	}
	return nil
}

type purgeBuyerWorker struct {
	river.WorkerDefaults[PurgeBuyerContentArgs]
	svc *Service
}

func (w *purgeBuyerWorker) Work(ctx context.Context, job *river.Job[PurgeBuyerContentArgs]) error {
	return w.svc.PurgeBuyer(ctx, job.Args.BuyerID)
}
func (w *purgeBuyerWorker) Timeout(*river.Job[PurgeBuyerContentArgs]) time.Duration { return time.Hour }

type purgeStoreWorker struct {
	river.WorkerDefaults[PurgeStoreContentArgs]
	svc *Service
}

func (w *purgeStoreWorker) Work(ctx context.Context, job *river.Job[PurgeStoreContentArgs]) error {
	return w.svc.PurgeStore(ctx, job.Args.StoreID)
}
func (w *purgeStoreWorker) Timeout(*river.Job[PurgeStoreContentArgs]) time.Duration { return time.Hour }

type sweepWorker struct {
	river.WorkerDefaults[SweepArgs]
	svc *Service
}

func (w *sweepWorker) Work(ctx context.Context, _ *river.Job[SweepArgs]) error {
	_, err := w.svc.Sweep(ctx)
	return err
}

func (w *sweepWorker) Timeout(*river.Job[SweepArgs]) time.Duration { return time.Minute }

type cleanupWorker struct {
	river.WorkerDefaults[CleanupViewsArgs]
	svc *Service
}

func (w *cleanupWorker) Work(ctx context.Context, _ *river.Job[CleanupViewsArgs]) error {
	return w.svc.CleanupViews(ctx)
}
func (w *cleanupWorker) Timeout(*river.Job[CleanupViewsArgs]) time.Duration { return 5 * time.Minute }

func AddWorkers(workers *river.Workers, s *Service) {
	river.AddWorker(workers, &purgeBuyerWorker{svc: s})
	river.AddWorker(workers, &purgeStoreWorker{svc: s})
	river.AddWorker(workers, &cleanupWorker{svc: s})
	river.AddWorker(workers, &sweepWorker{svc: s})
}

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(24*time.Hour),
			func() (river.JobArgs, *river.InsertOpts) { return CleanupViewsArgs{}, nil },
			&river.PeriodicJobOpts{ID: "social.cleanup_views", RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(SweepInterval),
			func() (river.JobArgs, *river.InsertOpts) { return SweepArgs{}, nil },
			&river.PeriodicJobOpts{ID: "social.purge_sweep", RunOnStart: true},
		),
	}
}
