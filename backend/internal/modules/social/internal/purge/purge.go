package purge

import (
	"context"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/readcache"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/schedule"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/stats"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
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

	Cancel       schedule.Canceler
	Evidence     EvidencePurger
	Parties      retention.PartyAccounts
	Now          func() time.Time
	Preservation *preservation.Module
}

type EvidencePurger interface {
	PurgeUnheldOfAuthor(ctx context.Context, kind model.ActorKind, authorID uuid.UUID) (int64, error)
}

type Service struct {
	d    Deps
	gate retention.Gate
}

func New(d Deps) *Service {
	return &Service{d: d, gate: retention.NewGate(d.Preservation, d.Parties)}
}

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

type PurgeBuyerContentArgs struct {
	BuyerID ids.BuyerID `json:"buyer_id" river:"unique"`
}

func (PurgeBuyerContentArgs) Kind() string { return "social.purge_buyer_content" }

func (PurgeBuyerContentArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(10)
}

type PurgeStoreContentArgs struct {
	StoreID ids.StoreID `json:"store_id" river:"unique"`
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

func EnqueueBuyer(ctx context.Context, jc jobs.Enqueuer, buyerID ids.BuyerID) error {
	opts := PurgeBuyerContentArgs{}.InsertOpts()
	return jc.Enqueue(ctx, PurgeBuyerContentArgs{BuyerID: buyerID}, &opts)
}

func EnqueueStore(ctx context.Context, jc jobs.Enqueuer, storeID ids.StoreID) error {
	opts := PurgeStoreContentArgs{}.InsertOpts()
	return jc.Enqueue(ctx, PurgeStoreContentArgs{StoreID: storeID}, &opts)
}

func (s *Service) Sweep(ctx context.Context) (int, error) {
	buyers, err := jobs.EnqueuePages(ctx, s.d.DB, sweepBatch, func(ctx context.Context, after ids.BuyerID) ([]ids.BuyerID, error) {
		return s.q(ctx).ListErasableBuyersWithSocialContent(ctx, store.ListErasableBuyersWithSocialContentParams{AfterID: after.UUID(), MaxRows: sweepBatch})
	}, func(ctx context.Context, id ids.BuyerID) error { return EnqueueBuyer(ctx, s.d.Jobs, id) })
	if err != nil {
		return buyers, err
	}
	stores, err := jobs.EnqueuePages(ctx, s.d.DB, sweepBatch, func(ctx context.Context, after ids.StoreID) ([]ids.StoreID, error) {
		return s.q(ctx).ListRetiredStoresWithSocialContent(ctx, store.ListRetiredStoresWithSocialContentParams{AfterID: after.UUID(), MaxRows: sweepBatch})
	}, func(ctx context.Context, id ids.StoreID) error { return EnqueueStore(ctx, s.d.Jobs, id) })
	return buyers + stores, err
}

type party struct {
	buyerID ids.BuyerID
	storeID ids.StoreID
}

func buyersOf(p party) []ids.BuyerID {
	if p.buyerID.IsZero() {
		return nil
	}
	return []ids.BuyerID{p.buyerID}
}

func storesOf(p party) []ids.StoreID {
	if p.storeID.IsZero() {
		return nil
	}
	return []ids.StoreID{p.storeID}
}

var purgeBuyerHolds = retention.Policy[party]{Job: "social.purge_buyer_content", Buyers: buyersOf, Stores: storesOf}

var purgeStoreHolds = retention.Policy[party]{Job: "social.purge_store_content", Buyers: buyersOf, Stores: storesOf}

func (s *Service) releasableStores(ctx context.Context, buyerID ids.BuyerID, storeIDs []ids.StoreID) (map[ids.StoreID]bool, error) {
	rows := make([]party, len(storeIDs))
	for i, id := range storeIDs {
		rows[i] = party{buyerID: buyerID, storeID: id}
	}
	free, _, err := purgeBuyerHolds.Split(ctx, s.gate, rows)
	if err != nil {
		return nil, fmt.Errorf("social：讀取依法保留：%w", err)
	}
	out := make(map[ids.StoreID]bool, len(free))
	for _, p := range free {
		out[p.storeID] = true
	}
	return out, nil
}

type batch struct {
	touch         stats.Set
	likedComments []uuid.UUID
	bust          []uuid.UUID
	bustStores    []ids.StoreID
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
	slices.SortFunc(stores, ids.StoreID.Compare)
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

func (s *Service) PurgeBuyer(ctx context.Context, buyerID ids.BuyerID) error {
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
		if _, err := s.d.Evidence.PurgeUnheldOfAuthor(ctx, model.ActorBuyer, buyerID.UUID()); err != nil {
			return fmt.Errorf("social：清除買家未保全的證據快照：%w", err)
		}
	}
	return s.scrubBodies(ctx, buyerID)
}

func (s *Service) purgeBuyerBatch(ctx context.Context, buyerID ids.BuyerID, b *batch, cursor *buyerCursor, skipped *bool) error {
	q := s.q(ctx)
	now := s.d.Now().UTC()
	comments, err := q.LockBuyerCommentBatch(ctx, store.LockBuyerCommentBatchParams{BuyerID: buyerID.UUID(), AfterID: cursor.comment, MaxRows: batchSize})
	if err != nil {
		return fmt.Errorf("social：鎖定買家的留言：%w", err)
	}
	entries, err := q.LockBuyerForumEntryBatch(ctx, store.LockBuyerForumEntryBatchParams{BuyerID: buyerID.UUID(), AfterID: cursor.entry, MaxRows: batchSize})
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
	commentLikes, err := q.ListActorCommentLikeBatch(ctx, store.ListActorCommentLikeBatchParams{ActorKind: string(model.ActorBuyer), ActorID: buyerID.UUID(), AfterID: cursor.commentLike, MaxRows: batchSize})
	if err != nil {
		return fmt.Errorf("social：列出買家的留言讚：%w", err)
	}
	b.n = len(comments) + len(entries) + len(likes) + len(shares) + len(commentLikes)
	if b.n == 0 {
		return nil
	}
	var storeIDs []ids.StoreID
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
	releasable, err := s.releasableStores(ctx, buyerID, storeIDs)
	if err != nil {
		return err
	}
	keep := func(storeID ids.StoreID) bool {
		if !releasable[storeID] {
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
	if err := q.DeleteActorCommentLikes(ctx, store.DeleteActorCommentLikesParams{ActorKind: string(model.ActorBuyer), ActorID: buyerID.UUID(), CommentIds: likedComments}); err != nil {
		return fmt.Errorf("social：刪除買家的留言讚：%w", err)
	}
	return s.finish(ctx, b)
}

func (s *Service) scrubBodies(ctx context.Context, buyerID ids.BuyerID) error {
	var comment, entry uuid.UUID
	for {
		var n int
		var nextComment, nextEntry uuid.UUID
		err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			n, nextComment, nextEntry = 0, comment, entry
			q := s.q(ctx)
			comments, err := q.LockBuyerDeletedCommentBatch(ctx, store.LockBuyerDeletedCommentBatchParams{BuyerID: buyerID.UUID(), AfterID: comment, MaxRows: batchSize})
			if err != nil {
				return fmt.Errorf("social：鎖定買家已刪除的留言：%w", err)
			}
			entries, err := q.LockBuyerDeletedForumEntryBatch(ctx, store.LockBuyerDeletedForumEntryBatchParams{BuyerID: buyerID.UUID(), AfterID: entry, MaxRows: batchSize})
			if err != nil {
				return fmt.Errorf("social：鎖定買家已刪除的討論區留言：%w", err)
			}
			n = len(comments) + len(entries)
			if n == 0 {
				return nil
			}
			var storeIDs []ids.StoreID
			for _, c := range comments {
				nextComment, storeIDs = c.ID, append(storeIDs, c.StoreID)
			}
			for _, e := range entries {
				nextEntry, storeIDs = e.ID, append(storeIDs, e.StoreID)
			}
			releasable, err := s.releasableStores(ctx, buyerID, storeIDs)
			if err != nil {
				return err
			}
			var commentIDs, entryIDs []uuid.UUID
			for _, c := range comments {
				if releasable[c.StoreID] {
					commentIDs = append(commentIDs, c.ID)
				}
			}
			for _, e := range entries {
				if releasable[e.StoreID] {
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

func (s *Service) PurgeStore(ctx context.Context, storeID ids.StoreID) error {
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
			comments, err := q.LockStoreCommentBatch(ctx, store.LockStoreCommentBatchParams{StoreID: storeID.UUID(), AfterID: cursor.comment, MaxRows: batchSize})
			if err != nil {
				return fmt.Errorf("social：鎖定店家身分的留言：%w", err)
			}
			entries, err := q.LockStoreForumEntryBatch(ctx, store.LockStoreForumEntryBatchParams{StoreID: storeID, AfterID: cursor.entry, MaxRows: batchSize})
			if err != nil {
				return fmt.Errorf("social：鎖定店家的討論區留言：%w", err)
			}
			commentLikes, err := q.ListActorCommentLikeBatch(ctx, store.ListActorCommentLikeBatchParams{ActorKind: string(model.ActorStore), ActorID: storeID.UUID(), AfterID: cursor.commentLike, MaxRows: batchSize})
			if err != nil {
				return fmt.Errorf("social：列出店家身分的留言讚：%w", err)
			}
			b.n = len(posts) + len(comments) + len(entries) + len(commentLikes)
			var entryParties []party
			for _, e := range entries {
				if buyerID, ok := model.ActorFrom(e.ActorKind, e.ActorID).Buyer(); ok {
					entryParties = append(entryParties, party{buyerID: buyerID, storeID: storeID})
				}
			}
			releasable, err := purgeStoreHolds.Releasable(ctx, s.gate, party{storeID: storeID})
			if err != nil {
				return fmt.Errorf("social：讀取依法保留：%w", err)
			}
			if storeHeld = !releasable; storeHeld {
				b.n = 0
				return nil
			}
			freeEntries, _, err := purgeStoreHolds.Split(ctx, s.gate, entryParties)
			if err != nil {
				return fmt.Errorf("social：讀取依法保留：%w", err)
			}
			releasableBuyers := make(map[ids.BuyerID]bool, len(freeEntries))
			for _, p := range freeEntries {
				releasableBuyers[p.buyerID] = true
			}
			postIDs := make([]uuid.UUID, len(posts))
			for i, p := range posts {
				postIDs[i] = p.ID
				b.touch.Posts = append(b.touch.Posts, p.ID)
			}
			var commentIDs, entryIDs, likedIDs []uuid.UUID
			for _, c := range comments {
				next.comment = c.ID
				commentIDs = append(commentIDs, c.ID)
				b.touch.Posts = append(b.touch.Posts, c.PostID)
				if c.ParentID != nil {
					b.touch.Comments = append(b.touch.Comments, *c.ParentID)
				}
			}
			for _, e := range entries {
				next.entry = e.ID
				if buyerID, ok := model.ActorFrom(e.ActorKind, e.ActorID).Buyer(); ok && !releasableBuyers[buyerID] {
					continue
				}
				entryIDs = append(entryIDs, e.ID)
				if e.ParentID != nil {
					b.touch.ForumEntries = append(b.touch.ForumEntries, *e.ParentID)
				}
			}
			for _, l := range commentLikes {
				next.commentLike = l.CommentID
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
			var assets []ids.AssetID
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
			if err := q.DeleteActorCommentLikes(ctx, store.DeleteActorCommentLikesParams{ActorKind: string(model.ActorStore), ActorID: storeID.UUID(), CommentIds: likedIDs}); err != nil {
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
			if _, err := s.d.Evidence.PurgeUnheldOfAuthor(ctx, model.ActorStore, storeID.UUID()); err != nil {
				return fmt.Errorf("social：清除店家未保全的證據快照：%w", err)
			}
			return nil
		}
	}
}

func (s *Service) CleanupViews(ctx context.Context) error {
	today := twtime.Day(s.d.Now().UTC())
	q := s.q(ctx)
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
