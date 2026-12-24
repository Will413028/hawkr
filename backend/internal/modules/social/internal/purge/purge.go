package purge

import (
	"context"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/readcache"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/schedule"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/stats"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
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
	Buyers   Buyers
	Stores   Stores
	Now      func() time.Time
}

type Buyers interface {
	AccountIDByBuyerID(ctx context.Context, buyerID int64) (int64, error)
}

type Stores interface {
	Store(ctx context.Context, storeID int64) (seller.Store, error)
}

type EvidencePurger interface {
	PurgeUnheldOfAuthor(ctx context.Context, kind model.ActorKind, authorID int64) (int64, error)
}

type Service struct {
	d    Deps
	pres *preservation.Registry
}

func New(d Deps) *Service {
	return &Service{d: d, pres: preservation.New(d.DB, d.Now)}
}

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
		return q.ListErasableBuyersWithSocialContent(ctx, store.ListErasableBuyersWithSocialContentParams{AfterID: after, MaxRows: sweepBatch})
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

type buyerCursor struct {
	comment, entry, like, share, commentLike uuid.UUID
}

func (s *Service) PurgeBuyer(ctx context.Context, buyerID int64) error {
	var cursor buyerCursor
	kept := false
	for {
		b := &batch{}
		var next buyerCursor
		skipped := false
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			*b, next, skipped = batch{}, cursor, false
			return s.purgeBuyerBatch(ctx, buyerID, b, &next, &skipped)
		})
		if err != nil {
			return err
		}
		cursor, kept = next, kept || skipped
		if b.n == 0 {
			break
		}
	}
	if !kept {
		if _, err := s.d.Evidence.PurgeUnheldOfAuthor(ctx, model.ActorBuyer, buyerID); err != nil {
			return fmt.Errorf("social：清除買家未保全的證據快照：%w", err)
		}
	}
	return s.scrubBodies(ctx, buyerID)
}

func (s *Service) purgeBuyerBatch(ctx context.Context, buyerID int64, b *batch, cursor *buyerCursor, skipped *bool) error {
	q := s.q(ctx)
	now := s.d.Now().UTC()
	comments, err := q.LockBuyerCommentBatch(ctx, store.LockBuyerCommentBatchParams{BuyerID: buyerID, AfterID: cursor.comment, MaxRows: batchSize})
	if err != nil {
		return fmt.Errorf("social：鎖定買家的留言：%w", err)
	}
	entries, err := q.LockBuyerForumEntryBatch(ctx, store.LockBuyerForumEntryBatchParams{BuyerID: buyerID, AfterID: cursor.entry, MaxRows: batchSize})
	if err != nil {
		return fmt.Errorf("social：鎖定買家的討論區留言：%w", err)
	}
	likes, err := q.ListBuyerLikedPostBatch(ctx, store.ListBuyerLikedPostBatchParams{BuyerID: buyerID, AfterID: cursor.like, MaxRows: batchSize})
	if err != nil {
		return fmt.Errorf("social：列出買家的貼文讚：%w", err)
	}
	shares, err := q.ListBuyerSharedPostBatch(ctx, store.ListBuyerSharedPostBatchParams{BuyerID: buyerID, AfterID: cursor.share, MaxRows: batchSize})
	if err != nil {
		return fmt.Errorf("social：列出買家的分享：%w", err)
	}
	commentLikes, err := q.ListActorCommentLikeBatch(ctx, store.ListActorCommentLikeBatchParams{ActorKind: string(model.ActorBuyer), ActorID: buyerID, AfterID: cursor.commentLike, MaxRows: batchSize})
	if err != nil {
		return fmt.Errorf("social：列出買家的留言讚：%w", err)
	}
	b.n = len(comments) + len(entries) + len(likes) + len(shares) + len(commentLikes)
	if b.n == 0 {
		return nil
	}
	var storeIDs []int64
	for _, c := range comments {
		cursor.comment, storeIDs = c.ID, append(storeIDs, c.StoreID)
	}
	for _, e := range entries {
		cursor.entry, storeIDs = e.ID, append(storeIDs, e.StoreID)
	}
	for _, l := range likes {
		cursor.like, storeIDs = l.PostID, append(storeIDs, l.StoreID)
	}
	for _, sh := range shares {
		cursor.share, storeIDs = sh.PostID, append(storeIDs, sh.StoreID)
	}
	for _, l := range commentLikes {
		cursor.commentLike, storeIDs = l.CommentID, append(storeIDs, l.StoreID)
	}
	held, err := s.held(ctx, []int64{buyerID}, storeIDs)
	if err != nil {
		return err
	}
	keep := func(storeID int64) bool {
		if held.Buyers[buyerID] || held.Stores[storeID] {
			*skipped = true
			return true
		}
		return false
	}
	var commentIDs, entryIDs, likedPosts, sharedPosts, likedComments []uuid.UUID
	for _, c := range comments {
		if keep(c.StoreID) {
			continue
		}
		commentIDs = append(commentIDs, c.ID)
		b.touch.Posts = append(b.touch.Posts, c.PostID)
		if c.ParentID != nil {
			b.touch.Comments = append(b.touch.Comments, *c.ParentID)
		}
	}
	for _, e := range entries {
		if keep(e.StoreID) {
			continue
		}
		entryIDs = append(entryIDs, e.ID)
		b.bustStores = append(b.bustStores, e.StoreID)
		if e.ParentID != nil {
			b.touch.ForumEntries = append(b.touch.ForumEntries, *e.ParentID)
		}
	}
	for _, l := range likes {
		if !keep(l.StoreID) {
			likedPosts = append(likedPosts, l.PostID)
		}
	}
	for _, sh := range shares {
		if !keep(sh.StoreID) {
			sharedPosts = append(sharedPosts, sh.PostID)
		}
	}
	b.touch.Posts = append(append(b.touch.Posts, likedPosts...), sharedPosts...)
	for _, l := range commentLikes {
		if keep(l.StoreID) {
			continue
		}
		likedComments = append(likedComments, l.CommentID)
		b.likedComments = append(b.likedComments, l.CommentID)
		b.bust = append(b.bust, l.PostID)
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
	if err := q.DeleteBuyerPostLikes(ctx, store.DeleteBuyerPostLikesParams{BuyerID: buyerID, PostIds: likedPosts}); err != nil {
		return fmt.Errorf("social：刪除買家的貼文讚：%w", err)
	}
	if err := q.DeleteBuyerPostShares(ctx, store.DeleteBuyerPostSharesParams{BuyerID: buyerID, PostIds: sharedPosts}); err != nil {
		return fmt.Errorf("social：刪除買家的分享：%w", err)
	}
	if err := q.DeleteActorCommentLikes(ctx, store.DeleteActorCommentLikesParams{ActorKind: string(model.ActorBuyer), ActorID: buyerID, CommentIds: likedComments}); err != nil {
		return fmt.Errorf("social：刪除買家的留言讚：%w", err)
	}
	return s.finish(ctx, b)
}

func (s *Service) held(ctx context.Context, buyerIDs, storeIDs []int64) (preservation.Parties, error) {
	held, err := s.pres.HeldParties(ctx, preservation.PartyAccounts{Buyer: s.d.Buyers.AccountIDByBuyerID, Store: s.storeAccount}, buyerIDs, storeIDs, s.d.Now().UTC())
	if err != nil {
		return preservation.Parties{}, fmt.Errorf("social：讀取依法保留：%w", err)
	}
	return held, nil
}

func (s *Service) storeAccount(ctx context.Context, storeID int64) (int64, error) {
	st, err := s.d.Stores.Store(ctx, storeID)
	return st.AccountID, err
}

func (s *Service) scrubBodies(ctx context.Context, buyerID int64) error {
	var comment, entry uuid.UUID
	for {
		var n int
		var nextComment, nextEntry uuid.UUID
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			n, nextComment, nextEntry = 0, comment, entry
			q := s.q(ctx)
			comments, err := q.LockBuyerDeletedCommentBatch(ctx, store.LockBuyerDeletedCommentBatchParams{BuyerID: buyerID, AfterID: comment, MaxRows: batchSize})
			if err != nil {
				return fmt.Errorf("social：鎖定買家已刪除的留言：%w", err)
			}
			entries, err := q.LockBuyerDeletedForumEntryBatch(ctx, store.LockBuyerDeletedForumEntryBatchParams{BuyerID: buyerID, AfterID: entry, MaxRows: batchSize})
			if err != nil {
				return fmt.Errorf("social：鎖定買家已刪除的討論區留言：%w", err)
			}
			n = len(comments) + len(entries)
			if n == 0 {
				return nil
			}
			var storeIDs []int64
			for _, c := range comments {
				nextComment, storeIDs = c.ID, append(storeIDs, c.StoreID)
			}
			for _, e := range entries {
				nextEntry, storeIDs = e.ID, append(storeIDs, e.StoreID)
			}
			held, err := s.held(ctx, []int64{buyerID}, storeIDs)
			if err != nil {
				return err
			}
			if held.Buyers[buyerID] {
				return nil
			}
			var commentIDs, entryIDs []uuid.UUID
			for _, c := range comments {
				if !held.Stores[c.StoreID] {
					commentIDs = append(commentIDs, c.ID)
				}
			}
			for _, e := range entries {
				if !held.Stores[e.StoreID] {
					entryIDs = append(entryIDs, e.ID)
				}
			}
			if err := q.ScrubCommentBodies(ctx, commentIDs); err != nil {
				return fmt.Errorf("social：清除買家留言的內文：%w", err)
			}
			if err := q.ScrubForumEntryBodies(ctx, entryIDs); err != nil {
				return fmt.Errorf("social：清除買家討論區留言的內文：%w", err)
			}
			return nil
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return nil
		}
		comment, entry = nextComment, nextEntry
	}
}

type storeCursor struct {
	comment, entry, commentLike uuid.UUID
}

func (s *Service) PurgeStore(ctx context.Context, storeID int64) error {
	var cursor storeCursor
	storeHeld := false
	for {
		b := &batch{}
		var next storeCursor
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			*b, next = batch{}, cursor
			q := s.q(ctx)
			now := s.d.Now().UTC()
			posts, err := q.LockStorePostBatch(ctx, store.LockStorePostBatchParams{StoreID: storeID, MaxRows: batchSize})
			if err != nil {
				return fmt.Errorf("social：鎖定店家的貼文：%w", err)
			}
			comments, err := q.LockStoreCommentBatch(ctx, store.LockStoreCommentBatchParams{StoreID: storeID, AfterID: cursor.comment, MaxRows: batchSize})
			if err != nil {
				return fmt.Errorf("social：鎖定店家身分的留言：%w", err)
			}
			entries, err := q.LockStoreForumEntryBatch(ctx, store.LockStoreForumEntryBatchParams{StoreID: storeID, AfterID: cursor.entry, MaxRows: batchSize})
			if err != nil {
				return fmt.Errorf("social：鎖定店家的討論區留言：%w", err)
			}
			commentLikes, err := q.ListActorCommentLikeBatch(ctx, store.ListActorCommentLikeBatchParams{ActorKind: string(model.ActorStore), ActorID: storeID, AfterID: cursor.commentLike, MaxRows: batchSize})
			if err != nil {
				return fmt.Errorf("social：列出店家身分的留言讚：%w", err)
			}
			b.n = len(posts) + len(comments) + len(entries) + len(commentLikes)
			var buyerIDs []int64
			for _, e := range entries {
				if e.ActorKind == string(model.ActorBuyer) {
					buyerIDs = append(buyerIDs, e.ActorID)
				}
			}
			held, err := s.held(ctx, buyerIDs, []int64{storeID})
			if err != nil {
				return err
			}
			storeHeld = held.Stores[storeID]
			postIDs := make([]uuid.UUID, len(posts))
			for i, p := range posts {
				postIDs[i] = p.ID
				b.touch.Posts = append(b.touch.Posts, p.ID)
			}
			var commentIDs, entryIDs, likedIDs []uuid.UUID
			for _, c := range comments {
				next.comment = c.ID
				if storeHeld {
					continue
				}
				commentIDs = append(commentIDs, c.ID)
				b.touch.Posts = append(b.touch.Posts, c.PostID)
				if c.ParentID != nil {
					b.touch.Comments = append(b.touch.Comments, *c.ParentID)
				}
			}
			for _, e := range entries {
				next.entry = e.ID
				if storeHeld || e.ActorKind == string(model.ActorBuyer) && held.Buyers[e.ActorID] {
					continue
				}
				entryIDs = append(entryIDs, e.ID)
				if e.ParentID != nil {
					b.touch.ForumEntries = append(b.touch.ForumEntries, *e.ParentID)
				}
			}
			for _, l := range commentLikes {
				next.commentLike = l.CommentID
				if storeHeld {
					continue
				}
				likedIDs = append(likedIDs, l.CommentID)
				b.likedComments = append(b.likedComments, l.CommentID)
				b.bust = append(b.bust, l.PostID)
			}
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
		cursor = next
		if b.n == 0 {
			if storeHeld {
				return nil
			}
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
