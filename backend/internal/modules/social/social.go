package social

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"slices"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/actor"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/comment"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/engage"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/evidence"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/forum"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/post"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/purge"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/readcache"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/schedule"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/stats"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/platform/viewerkey"
)

type EvidenceImageUnavailableError = evidence.EvidenceImageUnavailableError

func EvidenceImageUnavailableText(ctx context.Context) uitext.Message {
	return text.EvidenceImageUnavailable(uitext.LocaleFrom(ctx))
}

//go:embed db/migrations/*.sql db/migrations/atlas.sum
var migrationFiles embed.FS

func Migrations() fs.FS {
	sub, err := fs.Sub(migrationFiles, "db/migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

var (
	ErrProductNotAvailable = post.ErrProductNotAvailable
	ErrProductNotOwned     = post.ErrProductNotOwned
)

type Deps struct {
	DB     *db.DB
	Events *events.Bus

	Media        *media.Module
	ContentMatch *contentmatch.Module
	Jobs         *jobs.Client
	Buyers       *buyer.Module
	Sellers      *seller.Module
	Catalog      *catalog.Module

	NewID func() uuid.UUID

	Now          func() time.Time
	Logger       *slog.Logger
	Preservation *preservation.Module
}

type (
	Post              = model.Post
	PostStatus        = model.PostStatus
	PostStats         = model.PostStats
	Hashtag           = model.Hashtag
	HashtagCount      = model.HashtagCount
	PostCursor        = model.PostCursor
	CreatedPostCursor = model.CreatedPostCursor
	PostPage          = model.PostPage
	CreatedPostPage   = model.CreatedPostPage
	AdminPostFilter   = model.AdminPostFilter
	CreatePostInput   = model.CreatePostInput
	UpdatePostInput   = model.UpdatePostInput
	Actor             = model.Actor
	ActorKind         = model.ActorKind
	Caller            = model.Caller
	Comment           = model.Comment
	CommentState      = model.CommentState
	CommentCursor     = model.CommentCursor
	CommentPage       = model.CommentPage
	CommentInput      = model.CommentInput
	StoreSummary      = model.StoreSummary

	Schedule          = model.Schedule
	ScheduledPost     = model.ScheduledPost
	ScheduleKind      = model.ScheduleKind
	ScheduleState     = model.ScheduleState
	CancelReason      = model.CancelReason
	ScheduledBy       = model.ScheduledBy
	SchedulePostInput = model.SchedulePostInput
	PendingSchedule   = model.PendingSchedule
	ScheduleRequest   = model.ScheduleRequest
	PostOrigin        = model.PostOrigin
	ForumEntry        = model.ForumEntry
	ForumPage         = model.ForumPage
	ForumInput        = model.ForumInput
	Target            = model.Target
	TargetKind        = model.TargetKind
	ContentPreview    = model.ContentPreview
	ContentOwner      = model.ContentOwner
	ContentAuthor     = model.ContentAuthor
	ForumThread       = model.ForumThread
	ForumThreadView   = model.ForumThreadView
	LinkAvailability  = model.LinkAvailability

	TakedownContentError = stats.TakedownContentError
	Viewer               = engage.Viewer
	EvidenceSnapshot     = evidence.Snapshot
	EvidenceExcerpt      = evidence.Excerpt
	EvidenceContent      = evidence.Content
	EvidenceImage        = evidence.Image
	EvidenceRef          = evidence.Ref
	EvidenceFreezeInput  = evidence.FreezeInput
	ReportEvidenceInput  = evidence.ReportInput
	EvidenceTarget       = evidence.Target
	LockedSchedule       = post.LockedSchedule
	RecountReport        = stats.Report
	CountDrift           = stats.Drift
)

func BuyerActor(id ids.BuyerID) Actor { return model.BuyerActor(id) }

func StoreActor(id ids.StoreID) Actor { return model.StoreActor(id) }

const (
	StatusDraft       = model.StatusDraft
	StatusPublished   = model.StatusPublished
	StatusUnpublished = model.StatusUnpublished
	ActorBuyer        = model.ActorBuyer
	ActorStore        = model.ActorStore
	CommentVisible    = model.CommentVisible
	CommentDeleted    = model.CommentDeleted
	CommentHidden     = model.CommentHidden
	TargetComment     = model.TargetComment
	TargetForumEntry  = model.TargetForumEntry
	TargetPost        = model.TargetPost

	MaxTopPosts = model.MaxTopPosts

	DefaultTrendingWindow = model.DefaultTrendingWindow

	ScheduleByOwner          = model.ScheduleByOwner
	ScheduleByDelegation     = model.ScheduleByDelegation
	SchedulePending          = model.SchedulePending
	SchedulePublished        = model.SchedulePublished
	ScheduleCanceled         = model.ScheduleCanceled
	CancelAuthorityLost      = model.CancelAuthorityLost
	CancelDeleted            = model.CancelDeleted
	CancelTakenDown          = model.CancelTakenDown
	CancelNotPublishable     = model.CancelNotPublishable
	CancelRetryExhausted     = model.CancelRetryExhausted
	CancelExpired            = model.CancelExpired
	CancelReplaced           = model.CancelReplaced
	CancelOwnerCanceled      = model.CancelOwnerCanceled
	CancelDelegationCanceled = model.CancelDelegationCanceled
	OriginDirect             = model.OriginDirect
	OriginScheduled          = model.OriginScheduled

	MinScheduleLead = model.MinScheduleLead
	MaxScheduleLead = model.MaxScheduleLead

	ScheduleExpiry = model.ScheduleExpiry
)

func ScheduleKindValues() []ScheduleKind { return model.ScheduleKindValues() }

func ScheduleStateValues() []ScheduleState { return model.ScheduleStateValues() }

func CancelReasonValues() []CancelReason { return model.CancelReasonValues() }

func PostStatusValues() []PostStatus { return model.PostStatusValues() }

func ActorKindValues() []ActorKind { return model.ActorKindValues() }

type Module struct {
	post     *post.Service
	comment  *comment.Service
	forum    *forum.Service
	engage   *engage.Service
	sanction *sanction.Service
	evidence *evidence.Service
	stats    *stats.Service
	purge    *purge.Service
	cache    readcache.Cache
	jobs     jobs.Enqueuer
	cancel   schedule.Canceler
	now      func() time.Time
}

func New(d Deps) *Module {
	required.Deps("social.New", map[string]bool{"DB": d.DB == nil, "Events": d.Events == nil, "Media": d.Media == nil, "ContentMatch": d.ContentMatch == nil, "Jobs": d.Jobs == nil, "Buyers": d.Buyers == nil, "Sellers": d.Sellers == nil, "Catalog": d.Catalog == nil, "NewID": d.NewID == nil, "Now": d.Now == nil, "Preservation": d.Preservation == nil})
	return newModule(portsOf(d))
}

func newModule(d ports) *Module {
	if d.Now == nil || d.NewID == nil {
		panic("social: Now 與 NewID 是必要的")
	}
	if d.StoreBlocks == nil {
		panic("social: StoreBlocks 是必要的")
	}
	required.Deps("social.newModule", map[string]bool{"Logger": d.Logger == nil})
	actors := actor.Resolver{Buyers: d.Buyers, Blocks: d.StoreBlocks}
	cache := readcache.Cache{Jobs: d.Jobs, Stores: d.Stores}
	cancel := schedule.Canceler{DB: d.DB, Events: d.Events}
	st := stats.New(stats.Deps{DB: d.DB, Logger: d.Logger, Now: d.Now, Cache: cache, Cancel: cancel})
	sanctions := sanction.New(sanction.Deps{DB: d.DB, Events: d.Events, Cache: cache, NewID: d.NewID, Now: d.Now})
	ev := evidence.New(d.DB, d.Preservation, d.Media, d.Fingerprints, d.ContentMatch, d.StoreAccount, d.MeasureLinkedAccountIDs, sanctions, d.Parties, d.Now, d.NewID)
	return &Module{
		post: post.New(post.Deps{
			DB: d.DB, Media: d.Media, Jobs: d.Jobs, Events: d.Events, Products: d.Products, Cache: cache, Cancel: cancel, Stores: d.Stores,
			NewID: d.NewID, Now: d.Now, Logger: d.Logger,
			Matcher: d.ContentMatch, Fingerprints: d.Fingerprints, StoreAccount: d.StoreAccount, StoreIDsByAccount: d.StoreIDsByAccount,
		}),
		cache:    cache,
		comment:  comment.New(comment.Deps{DB: d.DB, Events: d.Events, Actors: actors, NewID: d.NewID, Now: d.Now}),
		forum:    forum.New(forum.Deps{DB: d.DB, Actors: actors, NewID: d.NewID, Now: d.Now}),
		engage:   engage.New(engage.Deps{DB: d.DB, Events: d.Events, Actors: actors, Viewers: viewerkey.NewStore(viewerkey.Deps{DB: d.DB, Now: d.Now}), Now: d.Now}),
		sanction: sanctions,
		evidence: ev,
		stats:    st,
		purge:    purge.New(purge.Deps{Preservation: d.Preservation, DB: d.DB, Jobs: d.Jobs, Media: d.Media, Stats: st, Cache: cache, Cancel: cancel, Evidence: ev, Parties: d.Parties, Now: d.Now}),
		jobs:     d.Jobs,
		cancel:   cancel,
		now:      d.Now,
	}
}

func (m *Module) CreatePost(ctx context.Context, store seller.Store, in CreatePostInput, actor *delegatedactor.Actor) (Post, error) {
	return m.post.Create(ctx, store, in, actor)
}

func (m *Module) UpdatePost(ctx context.Context, store seller.Store, in UpdatePostInput, actor *delegatedactor.Actor) (Post, error) {
	return m.post.Update(ctx, store, in, actor)
}

func (m *Module) PublishPost(ctx context.Context, store seller.Store, postID uuid.UUID, version int64, actor *delegatedactor.Actor) (Post, error) {
	return m.post.Publish(ctx, store, postID, version, actor)
}

func (m *Module) UnpublishPost(ctx context.Context, store seller.Store, postID uuid.UUID, version int64, actor *delegatedactor.Actor) (Post, error) {
	return m.post.Unpublish(ctx, store, postID, version, actor)
}

func (m *Module) DeleteOwnPost(ctx context.Context, store seller.Store, postID uuid.UUID, version int64, actor *delegatedactor.Actor) error {
	return m.post.DeleteOwn(ctx, store, postID, version, actor)
}

func (m *Module) SchedulePost(ctx context.Context, store seller.Store, in SchedulePostInput, actor *delegatedactor.Actor) (ScheduledPost, error) {
	return m.post.Schedule(ctx, store, in, actor)
}

func (m *Module) CancelPostSchedule(ctx context.Context, store seller.Store, postID uuid.UUID, version int64, actor *delegatedactor.Actor) (int64, error) {
	return m.post.CancelSchedule(ctx, store, postID, version, actor)
}

func (m *Module) CancelScheduledBy(ctx context.Context, kind ScheduleKind, refs []string, reason CancelReason) ([]uuid.UUID, error) {
	if err := checkCancelArgs(kind, reason); err != nil {
		return nil, err
	}
	return m.cancel.ByScheduler(ctx, kind, refs, reason, m.now().UTC())
}

func (m *Module) CancelDelegatedSchedulesOfStore(ctx context.Context, storeID ids.StoreID, reason CancelReason) ([]uuid.UUID, error) {
	if err := checkCancelArgs(ScheduleByDelegation, reason); err != nil {
		return nil, err
	}
	return m.cancel.OfStoreByKind(ctx, storeID, ScheduleByDelegation, reason, m.now().UTC())
}

func (m *Module) PendingSchedulerRefs(ctx context.Context, kind ScheduleKind) ([]string, error) {
	return m.post.PendingSchedulerRefs(ctx, kind)
}

func checkCancelArgs(kind ScheduleKind, reason CancelReason) error {
	if !slices.Contains(ScheduleKindValues(), kind) {
		return fmt.Errorf("social：不認得的排程發起者種類 %q", kind)
	}
	if !slices.Contains(CancelReasonValues(), reason) {
		return fmt.Errorf("social：不認得的排程取消原因 %q", reason)
	}
	return nil
}

func (m *Module) PublishScheduledAttempt(ctx context.Context, scheduleID uuid.UUID, final bool) error {
	return m.post.RunScheduledAttempt(ctx, scheduleID, final)
}

func (m *Module) PublishScheduled(ctx context.Context, scheduleID uuid.UUID) error {
	return m.post.RunScheduled(ctx, scheduleID)
}

func (m *Module) LockDueSchedule(ctx context.Context, scheduleID uuid.UUID) (LockedSchedule, bool, error) {
	return m.post.LockDueSchedule(ctx, scheduleID)
}

func (m *Module) PublishLockedSchedule(ctx context.Context, l LockedSchedule) error {
	return m.post.PublishLockedSchedule(ctx, l)
}

func (m *Module) CancelLockedScheduleForLostAuthority(ctx context.Context, l LockedSchedule) error {
	return m.post.CancelLockedScheduleForLostAuthority(ctx, l)
}

func (m *Module) ExhaustSchedule(ctx context.Context, scheduleID uuid.UUID, cause error) error {
	return m.post.ExhaustSchedule(ctx, scheduleID, cause)
}

func (m *Module) MyPost(ctx context.Context, store seller.Store, id uuid.UUID) (Post, error) {
	return m.post.Mine(ctx, store, id)
}

func (m *Module) ListMyPosts(ctx context.Context, store seller.Store, status PostStatus, scheduled *bool, after *CreatedPostCursor, size int32) (CreatedPostPage, error) {
	return m.post.ListMine(ctx, store, status, scheduled, after, size)
}

func (m *Module) StoreSocialSummary(ctx context.Context, store seller.Store) (StoreSummary, error) {
	return m.post.Summary(ctx, store)
}

func (m *Module) ListStoreComments(ctx context.Context, store seller.Store, postID *uuid.UUID, unreplied bool, after *CommentCursor, size int32) (CommentPage, error) {
	return m.comment.ListForStore(ctx, store, postID, unreplied, after, size)
}

func (m *Module) OwnPost(ctx context.Context, storeID ids.StoreID, id uuid.UUID) (Post, error) {
	return m.post.Own(ctx, storeID, id)
}

func (m *Module) PublicPost(ctx context.Context, c Caller, id uuid.UUID) (Post, error) {
	return m.post.Public(ctx, c, id)
}

func (m *Module) PubliclyReadablePosts(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	return m.post.PublicIDs(ctx, ids)
}

func (m *Module) ListFeed(ctx context.Context, c Caller, after *PostCursor, size int32) (PostPage, error) {
	return m.post.ListFeed(ctx, c, after, size)
}

func (m *Module) ListStorePosts(ctx context.Context, c Caller, storeID ids.StoreID, after *PostCursor, size int32) (PostPage, error) {
	return m.post.ListStore(ctx, c, storeID, after, size)
}

func (m *Module) ListHashtagPosts(ctx context.Context, c Caller, tag string, after *PostCursor, size int32) (PostPage, error) {
	return m.post.ListByHashtag(ctx, c, tag, after, size)
}

func (m *Module) ListOwnPosts(ctx context.Context, storeID ids.StoreID, status PostStatus, after *CreatedPostCursor, size int32) (CreatedPostPage, error) {
	return m.post.ListOwn(ctx, storeID, status, nil, after, size)
}

func (m *Module) ListAdminPosts(ctx context.Context, f AdminPostFilter, after *CreatedPostCursor, size int32) (CreatedPostPage, error) {
	return m.post.ListAdmin(ctx, f, after, size)
}

func (m *Module) TopPosts(ctx context.Context, c Caller, n int32) ([]Post, error) {
	return m.post.Top(ctx, c, n)
}

func (m *Module) SuggestHashtags(ctx context.Context, q string, contains bool, limit int32) ([]HashtagCount, error) {
	return m.post.SuggestHashtags(ctx, q, contains, limit)
}

func (m *Module) TrendingHashtags(ctx context.Context, from, to time.Time, limit int32) ([]HashtagCount, error) {
	return m.post.TrendingHashtags(ctx, from, to, limit)
}

func (m *Module) CreateComment(ctx context.Context, c Caller, in CommentInput) (Comment, error) {
	return m.comment.Create(ctx, c, in)
}

func (m *Module) UpdateComment(ctx context.Context, c Caller, id uuid.UUID, version int64, body string) (Comment, error) {
	return m.comment.Update(ctx, c, id, version, body)
}

func (m *Module) DeleteComment(ctx context.Context, c Caller, id uuid.UUID, version int64) error {
	return m.comment.Delete(ctx, c, id, version)
}

func (m *Module) ListComments(ctx context.Context, c Caller, postID uuid.UUID, after *CommentCursor, size int32) (CommentPage, error) {
	return m.comment.ListTopLevel(ctx, c, postID, after, size)
}

func (m *Module) ListReplies(ctx context.Context, c Caller, postID, parentID uuid.UUID, after *CommentCursor, size int32) (CommentPage, error) {
	return m.comment.ListReplies(ctx, c, postID, parentID, after, size)
}

func (m *Module) CreateForumEntry(ctx context.Context, c Caller, in ForumInput) (ForumEntry, error) {
	return m.forum.Create(ctx, c, in)
}

func (m *Module) UpdateForumEntry(ctx context.Context, c Caller, id uuid.UUID, version int64, body string) (ForumEntry, error) {
	return m.forum.Update(ctx, c, id, version, body)
}

func (m *Module) DeleteForumEntry(ctx context.Context, c Caller, id uuid.UUID, version int64) error {
	return m.forum.Delete(ctx, c, id, version)
}

func (m *Module) ListForumEntries(ctx context.Context, c Caller, storeID ids.StoreID, after *CommentCursor, size int32) (ForumPage, error) {
	return m.forum.ListTopLevel(ctx, c, storeID, after, size)
}

func (m *Module) GetForumThread(ctx context.Context, c Caller, storeID ids.StoreID, threadID uuid.UUID, size int32) (ForumThreadView, error) {
	return m.forum.GetThread(ctx, c, storeID, threadID, size)
}

func (m *Module) ListForumReplies(ctx context.Context, c Caller, storeID ids.StoreID, parentID uuid.UUID, after *CommentCursor, size int32) (ForumPage, error) {
	return m.forum.ListReplies(ctx, c, storeID, parentID, after, size)
}

func (m *Module) LikePost(ctx context.Context, buyerID ids.BuyerID, postID uuid.UUID) (bool, error) {
	return m.engage.LikePost(ctx, buyerID, postID)
}

func (m *Module) UnlikePost(ctx context.Context, buyerID ids.BuyerID, postID uuid.UUID) (bool, error) {
	return m.engage.UnlikePost(ctx, buyerID, postID)
}

func (m *Module) PostsLikedBy(ctx context.Context, buyerID ids.BuyerID, postIDs []uuid.UUID) (map[uuid.UUID]bool, error) {
	return m.engage.PostsLikedBy(ctx, buyerID, postIDs)
}

func (m *Module) LikeComment(ctx context.Context, c Caller, commentID uuid.UUID) (bool, error) {
	return m.engage.LikeComment(ctx, c, commentID)
}

func (m *Module) UnlikeComment(ctx context.Context, c Caller, commentID uuid.UUID) (bool, error) {
	return m.engage.UnlikeComment(ctx, c, commentID)
}

func (m *Module) CommentsLikedBy(ctx context.Context, a Actor, commentIDs []uuid.UUID) (map[uuid.UUID]bool, error) {
	return m.engage.CommentsLikedBy(ctx, a, commentIDs)
}

func (m *Module) RecordShare(ctx context.Context, buyerID ids.BuyerID, postID uuid.UUID) (bool, error) {
	return m.engage.RecordShare(ctx, buyerID, postID)
}

func (m *Module) RecordView(ctx context.Context, c Caller, postID uuid.UUID, v Viewer) (bool, error) {
	return m.engage.RecordView(ctx, c, postID, v)
}

func (m *Module) CommentForRelay(ctx context.Context, id uuid.UUID) (Comment, error) {
	return m.comment.ForRelay(ctx, id)
}

func (m *Module) ContentOwner(ctx context.Context, t Target) (ContentOwner, error) {
	return m.sanction.Owner(ctx, t)
}

func (m *Module) ContentAuthorFor(ctx context.Context, c Caller, t Target) (ContentAuthor, error) {
	return m.sanction.AuthorFor(ctx, c, t)
}

func (m *Module) AvailableLinks(ctx context.Context, postIDs []uuid.UUID, threads []ForumThread) (LinkAvailability, error) {
	return m.sanction.AvailableLinks(ctx, postIDs, threads)
}

func (m *Module) ContentPreviews(ctx context.Context, ids []uuid.UUID) ([]ContentPreview, error) {
	return m.sanction.ContentPreviews(ctx, ids)
}

func (m *Module) RecountAll(ctx context.Context) (RecountReport, error) {
	return m.stats.RecountAll(ctx)
}

func (m *Module) Reconcile(ctx context.Context) (RecountReport, error) { return m.stats.Reconcile(ctx) }

func (m *Module) PurgeBuyerContent(ctx context.Context, buyerID ids.BuyerID) error {
	return m.purge.PurgeBuyer(ctx, buyerID)
}

func (m *Module) PurgeStoreContent(ctx context.Context, storeID ids.StoreID) error {
	return m.purge.PurgeStore(ctx, storeID)
}

func (m *Module) SweepPurge(ctx context.Context) (int, error) { return m.purge.Sweep(ctx) }

func (m *Module) CleanupViews(ctx context.Context) error { return m.purge.CleanupViews(ctx) }

func (m *Module) OnBuyerDeletionRequested(ctx context.Context, e buyer.BuyerDeletionRequested) error {
	_, err := m.stats.MarkAuthorInactive(ctx, e.BuyerID, e.OccurredAt)
	return err
}

func (m *Module) OnBuyerDeleted(ctx context.Context, e buyer.BuyerDeleted) error {
	_, err := m.stats.MarkAuthorInactive(ctx, e.BuyerID, e.OccurredAt)
	return err
}

func (m *Module) OnBuyerErasable(ctx context.Context, e buyer.BuyerErasable) error {
	return purge.EnqueueBuyer(ctx, m.jobs, e.BuyerID)
}

func (m *Module) ApplyTakedown(ctx context.Context, takedown contentaction.Takedown) (map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef, error) {
	refs := make(map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef, len(takedown.EvidenceSnapshots))
	maps.Copy(refs, takedown.EvidenceSnapshots)
	takedown.EvidenceSnapshots = refs
	if err := m.applyTakedown(ctx, takedown); err != nil {
		return nil, err
	}
	return refs, nil
}

func (m *Module) applyTakedown(ctx context.Context, takedown contentaction.Takedown) error {
	contents := takedownContents(takedown.Contents)
	if len(contents) == 0 {
		return nil
	}
	var refs []evidence.Ref
	for _, c := range contents {
		if _, referenced := takedown.EvidenceSnapshots[contentkind.ContentRef{Kind: c.Kind, ID: c.ID}]; !referenced {
			refs = append(refs, evidence.Ref{Kind: c.Kind, ID: c.ID})
		}
	}
	party := stats.Party{StoreID: takedown.StoreID, BuyerID: takedown.BuyerID}
	err := m.stats.ApplyTakedowns(ctx, takedown.MeasureID, party, takedown.OccurredAt, contents)
	if errors.Is(err, stats.ErrBuyerContentGone) {
		return apperr.ForUser(apperr.KindNotFound, text.HideContentNotFound())
	}
	if err != nil {
		return err
	}
	if !takedown.BuyerID.IsZero() {
		return nil
	}
	for _, c := range contents {
		if seen, ok := takedown.SeenIdentities[contentkind.ContentRef{Kind: c.Kind, ID: c.ID}]; ok && c.Kind == contentkind.Post {
			if err := m.evidence.CheckSeen(ctx, c.ID, seen); err != nil {
				return err
			}
		}
	}
	for ref, evidenceRef := range takedown.EvidenceSnapshots {
		if evidenceRef.OwnerKind == contentkind.EvidenceOwnerSocial && ref.Kind.Social() {
			if err := m.evidence.HoldEvidenceSnapshot(ctx, evidenceRef.SnapshotID, "MEASURE", takedown.MeasureID.UUID()); err != nil {
				return err
			}
		}
	}
	if len(refs) == 0 {
		return nil
	}
	rows, err := m.evidence.Freeze(ctx, evidence.FreezeInput{CaptureID: takedown.MeasureID.UUID(), Holder: preservation.Holder{Kind: preservation.HolderMeasure, ID: takedown.MeasureID.UUID()}, AccountID: takedown.AccountID, CapturedAt: takedown.OccurredAt, Refs: refs})
	if err != nil {
		return err
	}
	for _, row := range rows {
		ref := contentkind.ContentRef{Kind: contentkind.Kind(row.Kind), ID: row.ContentID}
		takedown.EvidenceSnapshots[ref] = contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerSocial, SnapshotID: row.ID}
	}
	return nil
}

func (m *Module) FreezeEvidence(ctx context.Context, in EvidenceFreezeInput) error {
	_, err := m.evidence.Freeze(ctx, in)
	return evidenceFreezeError(ctx, err)
}

func (m *Module) FreezeEvidenceSnapshots(ctx context.Context, in EvidenceFreezeInput) ([]EvidenceSnapshot, error) {
	rows, err := m.evidence.Freeze(ctx, in)
	return rows, evidenceFreezeError(ctx, err)
}

func evidenceFreezeError(ctx context.Context, err error) error {
	if errors.Is(err, evidence.ErrReportTargetNotFound) {
		return apperr.ForUser(apperr.KindNotFound, text.HideContentNotFound())
	}
	return err
}

func (m *Module) LockReportEvidenceTarget(ctx context.Context, in ReportEvidenceInput) (EvidenceTarget, error) {
	target, err := m.evidence.LockReportTarget(ctx, in)
	if err != nil {
		return EvidenceTarget{}, evidenceFreezeError(ctx, err)
	}
	return target, nil
}

func (m *Module) FreezeReportEvidence(ctx context.Context, target EvidenceTarget, caseID ids.CaseID) (EvidenceSnapshot, error) {
	snapshot, err := m.evidence.FreezeReport(ctx, target, caseID)
	if err != nil {
		return EvidenceSnapshot{}, evidenceFreezeError(ctx, err)
	}
	return snapshot, nil
}

func (m *Module) EvidenceSnapshots(ctx context.Context, ids []uuid.UUID) ([]EvidenceSnapshot, error) {
	return m.evidence.Snapshots(ctx, ids)
}

func (m *Module) EvidenceSnapshotsByIDs(ctx context.Context, ids []uuid.UUID) ([]EvidenceSnapshot, error) {
	return m.evidence.SnapshotsByIDs(ctx, ids)
}

func (m *Module) HoldEvidenceSnapshot(ctx context.Context, id uuid.UUID, holderKind string, holderID uuid.UUID) error {
	return m.evidence.HoldEvidenceSnapshot(ctx, id, holderKind, holderID)
}

func (m *Module) EvidenceExcerpts(ctx context.Context, ids []uuid.UUID, excerptRunes int32) ([]EvidenceExcerpt, error) {
	return m.evidence.Excerpts(ctx, ids, excerptRunes)
}

func (m *Module) CleanupEvidence(ctx context.Context) (int64, error) { return m.evidence.Cleanup(ctx) }

func (m *Module) ReleaseTakedown(ctx context.Context, release contentaction.Release) error {
	contents := takedownContents(release.Contents)
	if len(contents) == 0 {
		return nil
	}
	if err := m.stats.ReleaseTakedowns(ctx, release.MeasureID); err != nil {
		return err
	}
	for _, ref := range release.Contents {
		if ref.Kind != contentkind.Post {
			continue
		}
		var since *contentkind.EvidenceSnapshotRef
		if snapshot, ok := release.EvidenceSnapshots[ref]; ok {
			since = &snapshot
		}
		if err := m.publishIfChanged(ctx, ref.ID, since); err != nil {
			return err
		}
	}
	return nil
}

func (m *Module) publishIfChanged(ctx context.Context, postID uuid.UUID, since *contentkind.EvidenceSnapshotRef) error {
	changed, err := m.evidence.ChangedSince(ctx, postID, since)
	if err != nil || !changed {
		return err
	}
	return m.post.ContentChanged(ctx, postID)
}

func (m *Module) OpenMatchReview(ctx context.Context, opening contentaction.ReviewOpening) error {
	if opening.Content.Kind != contentkind.Post {
		return nil
	}
	return m.evidence.OnMatchReviewOpened(ctx, opening)
}

func (m *Module) CloseMatchReview(ctx context.Context, closing contentaction.ReviewClosing) error {
	if closing.Content.Kind != contentkind.Post || !closing.ContentAllowed {
		return nil
	}
	return m.publishIfChanged(ctx, closing.Content.ID, closing.EvidenceRef)
}

func (m *Module) MatchContent(ctx context.Context, ref contentkind.ContentRef, onlyMeasureID ids.MeasureID, excluded ...ids.BankEntryID) (contentmatch.ContentHit, error) {
	postID, err := postContent(ref)
	if err != nil {
		return contentmatch.ContentHit{}, err
	}
	return m.post.MatchContent(ctx, postID, onlyMeasureID, excluded...)
}

func (m *Module) ReleaseHold(ctx context.Context, ref contentkind.ContentRef, identity string) error {
	postID, err := postContent(ref)
	if err != nil {
		return err
	}
	return m.post.ReleaseHold(ctx, postID, identity)
}

func (m *Module) CurrentImages(ctx context.Context, postID uuid.UUID) (contentaction.CurrentContent, bool, error) {
	return m.post.CurrentImages(ctx, postID)
}

func (m *Module) SnapshotPrints(ctx context.Context, snapshot contentkind.EvidenceSnapshotRef, ref contentkind.ContentRef, storeID ids.StoreID) ([]contentaction.ImagePrint, error) {
	postID, err := postContent(ref)
	if err != nil {
		return nil, err
	}
	return m.evidence.SnapshotPrints(ctx, snapshot, postID, storeID)
}

func (m *Module) RegisterViolatingImages(ctx context.Context, in contentaction.SampleRegistration) (int, error) {
	return m.evidence.RegisterViolatingImages(ctx, in)
}

func (m *Module) ListScreenable(ctx context.Context, accountIDs []ids.AccountID, after uuid.UUID, limit int32) ([]uuid.UUID, error) {
	return m.post.ListScreenable(ctx, accountIDs, after, limit)
}

func (m *Module) FreezeMatched(ctx context.Context, ref contentkind.ContentRef, identity string) (contentkind.EvidenceSnapshotRef, bool, error) {
	postID, err := postContent(ref)
	if err != nil {
		return contentkind.EvidenceSnapshotRef{}, false, err
	}
	return m.evidence.FreezeMatched(ctx, postID, identity)
}

func postContent(ref contentkind.ContentRef) (uuid.UUID, error) {
	if ref.Kind != contentkind.Post {
		return uuid.Nil(), apperr.DeveloperOnly(apperr.KindInvalidInput, "social: content is not a post")
	}
	return ref.ID, nil
}

func takedownContents(refs []contentkind.ContentRef) []stats.Content {
	var out []stats.Content
	for _, r := range refs {
		if r.Kind.Social() || !r.Kind.Valid() {
			out = append(out, stats.Content{Kind: r.Kind, ID: r.ID})
		}
	}
	return out
}

func (m *Module) OnStoreRetired(ctx context.Context, e seller.StoreRetired) error {
	if err := m.post.ClearStoreHolds(ctx, e.StoreID); err != nil {
		return err
	}
	return purge.EnqueueStore(ctx, m.jobs, e.StoreID)
}

func (m *Module) AddWorkers(workers *river.Workers) {
	purge.AddWorkers(workers, m.purge)
	evidence.AddWorkers(workers, m.evidence)
	stats.AddWorkers(workers, m.stats)
	post.AddWorkers(workers, m.post)
}

func (m *Module) PeriodicJobs() []*river.PeriodicJob {
	return slices.Concat(purge.PeriodicJobs(), stats.PeriodicJobs(), evidence.PeriodicJobs(), post.PeriodicJobs())
}
