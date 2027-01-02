package social

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type readability struct {
	unreadable  map[uuid.UUID]bool
	forumClosed bool
}

func (r *readability) post(p social.Post) social.Post {
	p.Readable = !r.unreadable[p.ID]
	return p
}

func (r *readability) posts(in []social.Post) []social.Post {
	out := slices.Clone(in)
	for i := range out {
		out[i] = r.post(out[i])
	}
	return out
}

func (r *readability) postPage(pg social.PostPage) social.PostPage {
	pg.Posts = r.posts(pg.Posts)
	return pg
}

func (r *readability) createdPage(pg social.CreatedPostPage) social.CreatedPostPage {
	pg.Posts = r.posts(pg.Posts)
	return pg
}

func (r *readability) comment(c social.Comment) social.Comment {
	c.PostReadable = !r.unreadable[c.PostID]
	return c
}

func (r *readability) commentPage(pg social.CommentPage) social.CommentPage {
	pg.Comments = slices.Clone(pg.Comments)
	for i := range pg.Comments {
		pg.Comments[i] = r.comment(pg.Comments[i])
	}
	return pg
}

func (r *readability) forumPage(pg social.ForumPage) social.ForumPage {
	pg.Readable = !r.forumClosed
	return pg
}

func (r *readability) entry(e social.ForumEntry) social.ForumEntry {
	e.Readable = !r.forumClosed
	return e
}

type fakeReads struct {
	readability
	post     social.Post
	postErr  error
	feed     social.PostPage
	storeID  ids.StoreID
	comments social.CommentPage
	replies  social.CommentPage
	top      []social.Post
	topN     int32
	callers  []social.Caller

	tagFeed    social.PostPage
	tag        string
	tagCounts  []social.HashtagCount
	suggestQ   string
	suggestN   int32
	suggestSub bool
	from, to   time.Time
	trendN     int32
	forum      social.ForumPage
	forumStore ids.StoreID
	forumReply social.ForumPage
	thread     social.ForumThreadView
	threadErr  error
	threadAsk  [2]any
	repliesTo  uuid.UUID

	commentParents map[uuid.UUID]uuid.UUID
	forumParents   map[uuid.UUID]ids.StoreID
	repliesPost    uuid.UUID
	repliesStore   ids.StoreID
	postReads      int
	likedIDs       map[uuid.UUID]bool
	likedAsked     [][]uuid.UUID
}

func (f *fakeReads) PostsLikedBy(_ context.Context, _ ids.BuyerID, idList []uuid.UUID) (map[uuid.UUID]bool, error) {
	f.likedAsked = append(f.likedAsked, idList)
	return f.likedIDs, nil
}

func (f *fakeReads) ListHashtagPosts(_ context.Context, _ social.Caller, tag string, _ *social.PostCursor, _ int32) (social.PostPage, error) {
	f.tag = tag
	return f.postPage(f.tagFeed), nil
}

func (f *fakeReads) SuggestHashtags(_ context.Context, q string, contains bool, limit int32) ([]social.HashtagCount, error) {
	f.suggestQ, f.suggestSub, f.suggestN = q, contains, limit
	return f.tagCounts, nil
}

func (f *fakeReads) TrendingHashtags(_ context.Context, from, to time.Time, limit int32) ([]social.HashtagCount, error) {
	f.from, f.to, f.trendN = from, to, limit
	return f.tagCounts, nil
}

func (f *fakeReads) ListForumEntries(_ context.Context, _ social.Caller, storeID ids.StoreID, _ *social.CommentCursor, _ int32) (social.ForumPage, error) {
	f.forumStore = storeID
	return f.forumPage(f.forum), nil
}

func (f *fakeReads) GetForumThread(_ context.Context, _ social.Caller, storeID ids.StoreID, threadID uuid.UUID, _ int32) (social.ForumThreadView, error) {
	f.threadAsk = [2]any{storeID, threadID}
	return f.thread, f.threadErr
}

func (f *fakeReads) ListForumReplies(_ context.Context, _ social.Caller, storeID ids.StoreID, parentID uuid.UUID, _ *social.CommentCursor, _ int32) (social.ForumPage, error) {
	f.repliesTo, f.repliesStore = parentID, storeID
	if owner, ok := f.forumParents[parentID]; f.forumParents != nil && (!ok || owner != storeID) {
		return social.ForumPage{}, apperr.DeveloperOnly(apperr.KindNotFound, "entry")
	}
	return f.forumPage(f.forumReply), nil
}

func (f *fakeReads) PublicPost(_ context.Context, c social.Caller, _ uuid.UUID) (social.Post, error) {
	f.postReads++
	f.callers = append(f.callers, c)
	return f.readability.post(f.post), f.postErr
}

func (f *fakeReads) ListFeed(_ context.Context, c social.Caller, _ *social.PostCursor, _ int32) (social.PostPage, error) {
	f.callers = append(f.callers, c)
	return f.postPage(f.feed), nil
}

func (f *fakeReads) ListStorePosts(_ context.Context, c social.Caller, storeID ids.StoreID, _ *social.PostCursor, _ int32) (social.PostPage, error) {
	f.callers = append(f.callers, c)
	f.storeID = storeID
	return f.postPage(f.feed), nil
}

func (f *fakeReads) ListComments(context.Context, social.Caller, uuid.UUID, *social.CommentCursor, int32) (social.CommentPage, error) {
	return f.commentPage(f.comments), f.postErr
}

func (f *fakeReads) ListReplies(_ context.Context, _ social.Caller, postID, parentID uuid.UUID, _ *social.CommentCursor, _ int32) (social.CommentPage, error) {
	f.repliesPost = postID
	if owner, ok := f.commentParents[parentID]; f.commentParents != nil && (!ok || owner != postID) {
		return social.CommentPage{}, apperr.DeveloperOnly(apperr.KindNotFound, "comment")
	}
	return f.commentPage(f.replies), f.postErr
}

func (f *fakeReads) TopPosts(_ context.Context, _ social.Caller, n int32) ([]social.Post, error) {
	f.topN = n
	return f.posts(f.top), nil
}

type fakeBuyers struct {
	id           uuid.UUID
	displayCalls *int
	displayIDs   *[][]ids.BuyerID
}

func (f fakeBuyers) CurrentBuyerID(context.Context, ids.AccountID) (ids.BuyerID, error) {
	return ids.From[ids.BuyerID](f.id), nil
}

func (f fakeBuyers) BatchDisplay(_ context.Context, buyerIDs []ids.BuyerID) ([]buyer.Display, error) {
	if f.displayCalls != nil {
		*f.displayCalls++
	}
	if f.displayIDs != nil {
		*f.displayIDs = append(*f.displayIDs, slices.Clone(buyerIDs))
	}
	out := make([]buyer.Display, len(buyerIDs))
	for i, id := range buyerIDs {
		name := "buyer"
		out[i] = buyer.Display{BuyerID: id, DisplayName: &name}
	}
	return out, nil
}

type fakeStores struct {
	own          *seller.Store
	blocking     map[ids.StoreID]bool
	asked        [][]ids.StoreID
	cardCalls    int
	storeLookups int
}

func (f *fakeStores) CurrentStore(context.Context, ids.AccountID) (seller.Store, error) {
	f.storeLookups++
	if f.own == nil {
		return seller.Store{}, apperr.DeveloperOnly(apperr.KindNotFound, "no store")
	}
	return *f.own, nil
}

func (*fakeStores) ActingStore(context.Context, ids.AccountID, seller.Capability) (seller.Store, error) {
	return seller.Store{}, errors.New("this package resolves the current store, not an acting one")
}

func (f *fakeStores) StoreCards(_ context.Context, idList []ids.StoreID) ([]seller.StoreCard, error) {
	f.cardCalls++
	name := "shop"
	out := make([]seller.StoreCard, len(idList))
	for i, id := range idList {
		out[i] = seller.StoreCard{StoreID: id, StoreCode: idfixture.Number(id.UUID()), Name: &name}
	}
	return out, nil
}

func (f *fakeStores) StoresBlockingBuyer(_ context.Context, _ ids.BuyerID, idList []ids.StoreID) (map[ids.StoreID]bool, error) {
	f.asked = append(f.asked, idList)
	return f.blocking, nil
}

type fakeProducts struct {
	cards map[ids.ProductID]ProductInfo
	asked [][]ids.ProductID
	incl  []bool
	err   error
}

func (f *fakeProducts) Cards(_ context.Context, productIDs []ids.ProductID, includeInactive bool) (map[ids.ProductID]ProductInfo, error) {
	f.asked = append(f.asked, productIDs)
	f.incl = append(f.incl, includeInactive)
	out := map[ids.ProductID]ProductInfo{}
	for _, id := range productIDs {
		if c, ok := f.cards[id]; ok {
			out[id] = c
		}
	}
	return out, f.err
}

func newPublic(t *testing.T, r *fakeReads, b fakeBuyers, s *fakeStores) *Public {
	t.Helper()
	return newPublicWithViews(t, r, &fakeViews{}, b, s)
}

func newPublicWithViews(t *testing.T, r *fakeReads, v *fakeViews, b fakeBuyers, s *fakeStores) *Public {
	t.Helper()
	return newPublicWithProducts(t, r, v, b, s, &fakeProducts{})
}

func newPublicWithProducts(t *testing.T, r *fakeReads, v *fakeViews, b fakeBuyers, s *fakeStores, products Products) *Public {
	t.Helper()
	images, err := rpc.NewImages("https://media.example.test")
	if err != nil {
		t.Fatal(err)
	}
	web, err := rpc.NewWebOrigin("https://web.example.test")
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewPublic(r, v, rpc.NewCaller(b, s), b, s, products, images, web, func() time.Time { return trendNow }, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return h
}

var trendNow = time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)

func asBuyer(ctx context.Context) context.Context {
	return rpc.WithPrincipal(ctx, identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(7)})
}

func post(storeID ids.StoreID) social.Post {
	at := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	return social.Post{ID: uuid.New(), StoreID: storeID, Body: "hi", PublishedAt: &at, UpdatedAt: at, Stats: social.PostStats{Views: 3}}
}

func TestPublicPostResponsesNeverCarryThePendingSchedule(t *testing.T) {
	p := post(idfixture.Store(9))
	p.PendingSchedule = &social.PendingSchedule{PublishAt: trendNow, By: social.ScheduleByDelegation}
	h := newPublic(t, &fakeReads{post: p}, fakeBuyers{id: idfixture.Buyer(7).UUID()}, &fakeStores{own: &seller.Store{StoreID: idfixture.Store(9)}})
	for name, ctx := range map[string]context.Context{"訪客": t.Context(), "店主": asBuyer(t.Context())} {
		resp, err := h.GetPost(accessCtx("GetPost", ctx), connect.NewRequest(&pb.GetPostRequest{PostId: p.ID.String()}))
		if err != nil {
			t.Fatal(err)
		}
		if resp.Msg.GetPost().PendingSchedule != nil {
			t.Fatalf("%s：公開回應帶了 pending_schedule：%v", name, resp.Msg.GetPost().PendingSchedule)
		}
	}
}

func TestOnlyRecordPostViewIsAWriteInSocialPublicService(t *testing.T) {
	methods := pb.File_hawkr_social_v1_social_proto.Services().ByName("SocialPublicService").Methods()
	if methods.Len() == 0 {
		t.Fatal("沒有方法")
	}
	sawView := false
	for i := range methods.Len() {
		m := methods.Get(i)
		opts, ok := m.Options().(*descriptorpb.MethodOptions)
		noSideEffects := ok && opts.GetIdempotencyLevel() == descriptorpb.MethodOptions_NO_SIDE_EFFECTS
		if m.Name() == "RecordPostView" {
			sawView = true
			if noSideEffects {
				t.Errorf("%s 會寫入，不能標 NO_SIDE_EFFECTS", m.FullName())
			}
			continue
		}
		if !noSideEffects {
			t.Errorf("%s 不是 NO_SIDE_EFFECTS", m.FullName())
		}
	}
	if !sawView {
		t.Error("沒有 RecordPostView")
	}
}

func TestOnlyOwnerReadsInSocialAppServiceAreNoSideEffects(t *testing.T) {
	methods := pb.File_hawkr_social_v1_social_proto.Services().ByName("SocialAppService").Methods()
	if methods.Len() != 22 {
		t.Fatalf("SocialAppService 有 %d 支方法，預期 22", methods.Len())
	}
	reads := map[string]bool{"GetMyPost": true, "ListMyPosts": true, "ListStoreComments": true, "GetStoreSocialSummary": true}
	seen := 0
	for i := range methods.Len() {
		m := methods.Get(i)
		opts, _ := m.Options().(*descriptorpb.MethodOptions)
		noSideEffects := opts.GetIdempotencyLevel() == descriptorpb.MethodOptions_NO_SIDE_EFFECTS
		switch {
		case reads[string(m.Name())]:
			seen++
			if !noSideEffects {
				t.Errorf("%s 是讀取，要標 NO_SIDE_EFFECTS", m.FullName())
			}
		case noSideEffects:
			t.Errorf("%s 是寫入，不能標 NO_SIDE_EFFECTS", m.FullName())
		}
	}
	if seen != len(reads) {
		t.Errorf("只找到 %d 個讀取方法", seen)
	}
}

func TestNewPublicRequiresWebOrigin(t *testing.T) {
	if _, err := NewPublic(&fakeReads{}, &fakeViews{}, rpc.NewCaller(fakeBuyers{}, &fakeStores{}), fakeBuyers{}, &fakeStores{}, &fakeProducts{}, rpc.Images{}, rpc.WebOrigin{}, nil, slog.New(slog.DiscardHandler)); err == nil {
		t.Fatal("零值 WebOrigin 應該失敗")
	}
}

func TestGetPostViewerCanCommentFollowsStoreBlocks(t *testing.T) {
	own := &seller.Store{StoreID: idfixture.Store(9)}
	cases := []struct {
		name  string
		guest bool
		store *seller.Store
		block map[ids.StoreID]bool
		want  bool
	}{
		{"訪客", true, nil, nil, false},
		{"買家沒被封鎖", false, nil, nil, true},
		{"買家被這家店封鎖", false, nil, map[ids.StoreID]bool{idfixture.Store(5): true}, false},
		{"店主讀自己店的貼文，即使有封鎖紀錄", false, own, map[ids.StoreID]bool{idfixture.Store(9): true}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := post(idfixture.Store(5))
			if c.store != nil {
				p = post(idfixture.Store(9))
			}
			stores := &fakeStores{own: c.store, blocking: c.block}
			h := newPublic(t, &fakeReads{post: p}, fakeBuyers{id: idfixture.Buyer(7).UUID()}, stores)
			ctx := t.Context()
			if !c.guest {
				ctx = asBuyer(ctx)
			}
			resp, err := h.GetPost(accessCtx("GetPost", ctx), connect.NewRequest(&pb.GetPostRequest{PostId: p.ID.String()}))
			if err != nil {
				t.Fatal(err)
			}
			got := resp.Msg.GetPost()
			if got.GetViewerCanComment() != c.want {
				t.Errorf("viewer_can_comment = %v，預期 %v", got.GetViewerCanComment(), c.want)
			}
			if got.GetUrl() != "https://web.example.test/feed?post="+p.ID.String() {
				t.Errorf("url = %q", got.GetUrl())
			}
			if got.GetStore().GetName() != "shop" || got.GetViewCount() != 3 {
				t.Errorf("post = %v", got)
			}
			if c.guest && len(stores.asked) != 0 {
				t.Errorf("訪客不該查封鎖：%v", stores.asked)
			}
		})
	}
}

func TestPostViewerLikedFollowsTheBuyersLikes(t *testing.T) {
	liked, other := post(idfixture.Store(5)), post(idfixture.Store(5))
	reads := &fakeReads{feed: social.PostPage{Posts: []social.Post{liked, other}}, post: liked, likedIDs: map[uuid.UUID]bool{liked.ID: true}}
	h := newPublic(t, reads, fakeBuyers{id: idfixture.Buyer(7).UUID()}, &fakeStores{})
	resp, err := h.GetPost(accessCtx("GetPost", asBuyer(t.Context())), connect.NewRequest(&pb.GetPostRequest{PostId: liked.ID.String()}))
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Msg.GetPost().GetViewerLiked() {
		t.Errorf("買家讚過的貼文 viewer_liked = false")
	}
	list, err := h.ListPosts(accessCtx("ListPosts", asBuyer(t.Context())), connect.NewRequest(&pb.ListPostsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if got := list.Msg.GetPosts(); !got[0].GetViewerLiked() || got[1].GetViewerLiked() {
		t.Errorf("viewer_liked = %v %v，預期 true false", got[0].GetViewerLiked(), got[1].GetViewerLiked())
	}
	if len(reads.likedAsked) != 2 || len(reads.likedAsked[1]) != 2 {
		t.Errorf("讚的查詢 = %v，預期每次請求一次、列表一次帶兩篇", reads.likedAsked)
	}
	before := len(reads.likedAsked)
	guest, err := h.GetPost(accessCtx("GetPost", t.Context()), connect.NewRequest(&pb.GetPostRequest{PostId: liked.ID.String()}))
	if err != nil {
		t.Fatal(err)
	}
	if guest.Msg.GetPost().GetViewerLiked() || len(reads.likedAsked) != before {
		t.Errorf("訪客 viewer_liked = true 或查了讚")
	}
}

func TestGetPostRejectsMalformedIDAndPropagatesNotFound(t *testing.T) {
	h := newPublic(t, &fakeReads{postErr: apperr.DeveloperOnly(apperr.KindNotFound, "x")}, fakeBuyers{}, &fakeStores{})
	if _, err := h.GetPost(accessCtx("GetPost", t.Context()), connect.NewRequest(&pb.GetPostRequest{PostId: "nope"})); codeOf(t, err) != connect.CodeInvalidArgument {
		t.Errorf("err = %v，預期 invalid_argument", err)
	}
	if _, err := h.GetPost(accessCtx("GetPost", t.Context()), connect.NewRequest(&pb.GetPostRequest{PostId: uuid.New().String()})); codeOf(t, err) != connect.CodeNotFound {
		t.Errorf("err = %v，預期 not found", err)
	}
}

func TestListPostsBatchesBlocksOncePerPageAndScopesTokens(t *testing.T) {
	at := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	posts := []social.Post{post(idfixture.Store(5)), post(idfixture.Store(5)), post(idfixture.Store(6))}
	reads := &fakeReads{feed: social.PostPage{Posts: posts, Next: &social.PostCursor{PublishedAt: at, ID: posts[2].ID}}}
	stores := &fakeStores{blocking: map[ids.StoreID]bool{idfixture.Store(6): true}}
	h := newPublic(t, reads, fakeBuyers{id: idfixture.Buyer(7).UUID()}, stores)
	resp, err := h.ListPosts(accessCtx("ListPosts", asBuyer(t.Context())), connect.NewRequest(&pb.ListPostsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if len(stores.asked) != 1 || len(stores.asked[0]) != 2 {
		t.Fatalf("封鎖查詢 = %v，預期一次、兩家店", stores.asked)
	}
	if got := resp.Msg.GetPosts(); !got[0].GetViewerCanComment() || got[2].GetViewerCanComment() {
		t.Errorf("viewer_can_comment = %v %v %v", got[0].GetViewerCanComment(), got[1].GetViewerCanComment(), got[2].GetViewerCanComment())
	}
	token := resp.Msg.GetNextPageToken()
	if token == "" {
		t.Fatal("沒有 next_page_token")
	}
	storeID := idfixture.Store(5).String()
	if _, err := h.ListPosts(accessCtx("ListPosts", t.Context()), connect.NewRequest(&pb.ListPostsRequest{PageToken: token, StoreId: &storeID})); codeOf(t, err) != connect.CodeInvalidArgument {
		t.Errorf("換了 store_id 沿用 token：%v，預期 invalid_argument", err)
	}
	if _, err := h.ListPosts(accessCtx("ListPosts", t.Context()), connect.NewRequest(&pb.ListPostsRequest{PageToken: token})); err != nil {
		t.Errorf("同一組篩選的 token：%v", err)
	}
	if _, err := h.ListPosts(accessCtx("ListPosts", t.Context()), connect.NewRequest(&pb.ListPostsRequest{StoreId: &storeID})); err != nil || reads.storeID != idfixture.Store(5) {
		t.Errorf("store_id 篩選：err=%v store=%s", err, reads.storeID)
	}
}

func TestListCommentsFlagsAndPlaceholders(t *testing.T) {
	p := post(idfixture.Store(5))
	now := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	mine := social.Comment{ID: uuid.New(), PostID: p.ID, State: social.CommentVisible, Actor: social.Actor{Kind: social.ActorBuyer, ID: idfixture.Buyer(7).UUID()}, Body: "a", CreatedAt: now, UpdatedAt: now}
	other := social.Comment{ID: uuid.New(), PostID: p.ID, State: social.CommentVisible, Actor: social.Actor{Kind: social.ActorBuyer, ID: idfixture.Buyer(8).UUID()}, Body: "b", CreatedAt: now, UpdatedAt: now, LikedByMe: true}
	holder := social.Comment{ID: uuid.New(), PostID: p.ID, State: social.CommentHidden, CreatedAt: now, UpdatedAt: now, ReplyCount: 2, Likes: 9, Body: "leak", LikedByMe: true, Actor: social.Actor{Kind: social.ActorBuyer, ID: idfixture.Buyer(8).UUID()}}
	reads := &fakeReads{post: p, comments: social.CommentPage{Comments: []social.Comment{mine, other, holder}, StoreID: idfixture.Store(5)}}

	t.Run("買家", func(t *testing.T) {
		h := newPublic(t, reads, fakeBuyers{id: idfixture.Buyer(7).UUID()}, &fakeStores{})
		resp, err := h.ListComments(accessCtx("ListComments", asBuyer(t.Context())), connect.NewRequest(&pb.ListCommentsRequest{PostId: p.ID.String()}))
		if err != nil {
			t.Fatal(err)
		}
		c := resp.Msg.GetComments()
		if !c[0].GetIsMine() || !c[0].GetViewerCanEdit() || !c[0].GetViewerCanDelete() || c[0].GetViewerCanReply() {
			t.Errorf("自己的留言旗標 = %v", c[0])
		}
		if c[1].GetIsMine() || c[1].GetViewerCanEdit() || c[1].GetViewerCanDelete() || c[1].GetViewerCanReply() || !c[1].GetViewerLiked() {
			t.Errorf("別人的留言旗標 = %v", c[1])
		}
		if c[1].GetAuthor().GetName() != "buyer" || c[1].GetAuthor().GetKind() != pb.ActorKind_ACTOR_KIND_BUYER {
			t.Errorf("作者 = %v", c[1].GetAuthor())
		}
		want := &pb.Comment{Id: holder.ID.String(), PostId: p.ID.String(), State: pb.CommentState_COMMENT_STATE_HIDDEN, CreateTime: timestamppb.New(now), ReplyCount: 2}
		if g := c[2]; !proto.Equal(g, want) {
			t.Errorf("佔位項目只有 id、post_id、create_time、reply_count、state：%v", g)
		}
	})
	t.Run("訪客全部是 false", func(t *testing.T) {
		h := newPublic(t, reads, fakeBuyers{}, &fakeStores{})
		resp, err := h.ListComments(accessCtx("ListComments", t.Context()), connect.NewRequest(&pb.ListCommentsRequest{PostId: p.ID.String()}))
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range resp.Msg.GetComments() {
			if c.GetIsMine() || c.GetViewerCanEdit() || c.GetViewerCanDelete() || c.GetViewerCanReply() {
				t.Errorf("訪客看到的旗標 = %v", c)
			}
		}
	})
	t.Run("店主可以刪除別人的留言", func(t *testing.T) {
		h := newPublic(t, reads, fakeBuyers{id: idfixture.Buyer(7).UUID()}, &fakeStores{own: &seller.Store{StoreID: idfixture.Store(5)}})
		resp, err := h.ListComments(accessCtx("ListComments", asBuyer(t.Context())), connect.NewRequest(&pb.ListCommentsRequest{PostId: p.ID.String()}))
		if err != nil {
			t.Fatal(err)
		}
		if c := resp.Msg.GetComments()[1]; !c.GetViewerCanDelete() || c.GetViewerCanEdit() || !c.GetViewerCanReply() {
			t.Errorf("店主對別人的留言：%v", c)
		}
	})
	t.Run("只有貼文所屬的店能回覆，買家不能", func(t *testing.T) {
		for name, stores := range map[string]*fakeStores{
			"沒有被封鎖的買家": {},
			"被店家封鎖的買家": {blocking: map[ids.StoreID]bool{idfixture.Store(5): true}},
			"別家店的店主":   {own: &seller.Store{StoreID: idfixture.Store(6)}},
		} {
			h := newPublic(t, reads, fakeBuyers{id: idfixture.Buyer(7).UUID()}, stores)
			resp, err := h.ListComments(accessCtx("ListComments", asBuyer(t.Context())), connect.NewRequest(&pb.ListCommentsRequest{PostId: p.ID.String()}))
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range resp.Msg.GetComments() {
				if c.GetViewerCanReply() {
					t.Errorf("%s：viewer_can_reply 應為 false：%v", name, c)
				}
			}
		}
	})
	t.Run("回覆：父留言不存在或屬於別篇貼文是 not_found，即使頁面是空的", func(t *testing.T) {
		known := uuid.New()
		reads := &fakeReads{commentParents: map[uuid.UUID]uuid.UUID{known: uuid.New()}, postErr: nil}
		h := newPublic(t, reads, fakeBuyers{}, &fakeStores{})
		for name, parent := range map[string]string{"不存在": uuid.New().String(), "別篇貼文的": known.String()} {
			_, err := h.ListComments(accessCtx("ListComments", t.Context()), connect.NewRequest(&pb.ListCommentsRequest{PostId: p.ID.String(), ParentId: &parent}))
			if codeOf(t, err) != connect.CodeNotFound {
				t.Errorf("%s父留言：err = %v，預期 not found", name, err)
			}
		}
		reads.commentParents[known] = p.ID
		parent := known.String()
		if _, err := h.ListComments(accessCtx("ListComments", t.Context()), connect.NewRequest(&pb.ListCommentsRequest{PostId: p.ID.String(), ParentId: &parent})); err != nil || reads.repliesPost != p.ID {
			t.Errorf("正確的父留言：err=%v post=%v", err, reads.repliesPost)
		}
	})
	t.Run("不另外讀貼文，店 id 取自模組回傳的頁", func(t *testing.T) {
		reads := &fakeReads{comments: social.CommentPage{Comments: []social.Comment{other}, StoreID: idfixture.Store(5)}}
		stores := &fakeStores{}
		h := newPublic(t, reads, fakeBuyers{id: idfixture.Buyer(7).UUID()}, stores)
		if _, err := h.ListComments(accessCtx("ListComments", asBuyer(t.Context())), connect.NewRequest(&pb.ListCommentsRequest{PostId: p.ID.String()})); err != nil || reads.postReads != 0 {
			t.Fatalf("err=%v PublicPost 讀了 %d 次", err, reads.postReads)
		}
		if len(stores.asked) != 0 {
			t.Errorf("留言列表不查封鎖：%v", stores.asked)
		}
	})
	t.Run("空頁與只有佔位項目不查店家與買家", func(t *testing.T) {
		stores := &fakeStores{}
		reads := &fakeReads{comments: social.CommentPage{StoreID: idfixture.Store(5)}}
		h := newPublic(t, reads, fakeBuyers{id: idfixture.Buyer(7).UUID()}, stores)
		if _, err := h.ListComments(accessCtx("ListComments", asBuyer(t.Context())), connect.NewRequest(&pb.ListCommentsRequest{PostId: p.ID.String()})); err != nil || len(stores.asked) != 0 {
			t.Fatalf("空頁：err=%v asked=%v", err, stores.asked)
		}
		reads.comments = social.CommentPage{StoreID: idfixture.Store(5), Comments: []social.Comment{holder}}
		if _, err := h.ListComments(accessCtx("ListComments", asBuyer(t.Context())), connect.NewRequest(&pb.ListCommentsRequest{PostId: p.ID.String()})); err != nil || len(stores.asked) != 0 {
			t.Fatalf("只有佔位項目：err=%v asked=%v", err, stores.asked)
		}
	})
}

func TestSuggestTrendingPostsMaxResults(t *testing.T) {
	cases := []struct {
		in      int32
		want    int32
		invalid bool
	}{{0, DefaultTrending, false}, {5, 5, false}, {99, social.MaxTopPosts, false}, {-1, 0, true}}
	for _, c := range cases {
		reads := &fakeReads{top: []social.Post{post(idfixture.Store(5))}}
		h := newPublic(t, reads, fakeBuyers{}, &fakeStores{})
		resp, err := h.SuggestTrendingPosts(accessCtx("SuggestTrendingPosts", t.Context()), connect.NewRequest(&pb.SuggestTrendingPostsRequest{MaxResults: c.in}))
		if c.invalid {
			if codeOf(t, err) != connect.CodeInvalidArgument {
				t.Errorf("max_results=%d：err=%v", c.in, err)
			}
			continue
		}
		if err != nil || reads.topN != c.want || len(resp.Msg.GetPosts()) != 1 {
			t.Errorf("max_results=%d：err=%v n=%d", c.in, err, reads.topN)
		}
	}
}

func TestListPostsHashtagFilter(t *testing.T) {
	p := post(idfixture.Store(5))
	reads := &fakeReads{tagFeed: social.PostPage{Posts: []social.Post{p}}, feed: social.PostPage{Posts: []social.Post{post(idfixture.Store(6)), post(idfixture.Store(6))}}}
	h := newPublic(t, reads, fakeBuyers{}, &fakeStores{})
	tag := "#Cake"
	resp, err := h.ListPosts(accessCtx("ListPosts", t.Context()), connect.NewRequest(&pb.ListPostsRequest{Hashtag: &tag}))
	if err != nil || reads.tag != "#Cake" || len(resp.Msg.GetPosts()) != 1 || resp.Msg.GetPosts()[0].GetId() != p.ID.String() {
		t.Fatalf("hashtag 篩選：err=%v tag=%q posts=%v", err, reads.tag, resp.Msg.GetPosts())
	}
	store := "5"
	if _, err := h.ListPosts(accessCtx("ListPosts", t.Context()), connect.NewRequest(&pb.ListPostsRequest{Hashtag: &tag, StoreId: &store})); codeOf(t, err) != connect.CodeInvalidArgument {
		t.Errorf("hashtag 與 store_id 同時設：%v，預期 invalid_argument", err)
	}
	reads.tagFeed.Next = &social.PostCursor{PublishedAt: trendNow, ID: p.ID}
	resp, err = h.ListPosts(accessCtx("ListPosts", t.Context()), connect.NewRequest(&pb.ListPostsRequest{Hashtag: &tag}))
	if err != nil || resp.Msg.GetNextPageToken() == "" {
		t.Fatalf("沒有 token：%v", err)
	}
	lower := "cake"
	if _, err := h.ListPosts(accessCtx("ListPosts", t.Context()), connect.NewRequest(&pb.ListPostsRequest{Hashtag: &lower, PageToken: resp.Msg.GetNextPageToken()})); err != nil {
		t.Errorf("第一頁 %q、第二頁 %q 正規化後相同，token 應該通用：%v", tag, lower, err)
	}
	other := "Pie"
	if _, err := h.ListPosts(accessCtx("ListPosts", t.Context()), connect.NewRequest(&pb.ListPostsRequest{Hashtag: &other, PageToken: resp.Msg.GetNextPageToken()})); codeOf(t, err) != connect.CodeInvalidArgument {
		t.Errorf("換了 hashtag 沿用 token：%v", err)
	}
	if _, err := h.ListPosts(accessCtx("ListPosts", t.Context()), connect.NewRequest(&pb.ListPostsRequest{PageToken: resp.Msg.GetNextPageToken()})); codeOf(t, err) != connect.CodeInvalidArgument {
		t.Errorf("拿標籤的 token 讀動態牆：%v", err)
	}
}

func TestSuggestTags(t *testing.T) {
	reads := &fakeReads{tagCounts: []social.HashtagCount{{Name: "cake", Posts: 4}}}
	h := newPublic(t, reads, fakeBuyers{}, &fakeStores{})
	resp, err := h.SuggestTags(accessCtx("SuggestTags", t.Context()), connect.NewRequest(&pb.SuggestTagsRequest{Query: "#ca", Contains: true, MaxResults: 7}))
	if err != nil || reads.suggestQ != "#ca" || !reads.suggestSub || reads.suggestN != 7 {
		t.Fatalf("err=%v q=%q contains=%v n=%d", err, reads.suggestQ, reads.suggestSub, reads.suggestN)
	}
	if got := resp.Msg.GetTags(); len(got) != 1 || got[0].GetName() != "cake" || got[0].GetPostCount() != 4 {
		t.Errorf("tags = %v", got)
	}
	if _, err := h.SuggestTags(accessCtx("SuggestTags", t.Context()), connect.NewRequest(&pb.SuggestTagsRequest{Query: "c", MaxResults: -1})); codeOf(t, err) != connect.CodeInvalidArgument {
		t.Errorf("max_results=-1：%v", err)
	}
}

func TestSuggestTrendingTagsWindow(t *testing.T) {
	reads := &fakeReads{tagCounts: []social.HashtagCount{{Name: "cake", Posts: 4}}}
	h := newPublic(t, reads, fakeBuyers{}, &fakeStores{})
	if _, err := h.SuggestTrendingTags(accessCtx("SuggestTrendingTags", t.Context()), connect.NewRequest(&pb.SuggestTrendingTagsRequest{})); err != nil ||
		!reads.to.Equal(trendNow) || !reads.from.Equal(trendNow.Add(-social.DefaultTrendingWindow)) {
		t.Fatalf("預設時間窗：err=%v %v ~ %v", err, reads.from, reads.to)
	}
	start, end := trendNow.Add(-48*time.Hour), trendNow.Add(-24*time.Hour)
	resp, err := h.SuggestTrendingTags(accessCtx("SuggestTrendingTags", t.Context()), connect.NewRequest(&pb.SuggestTrendingTagsRequest{StartTime: timestamppb.New(start), EndTime: timestamppb.New(end), MaxResults: 3}))
	if err != nil || !reads.from.Equal(start) || !reads.to.Equal(end) || reads.trendN != 3 || resp.Msg.GetTags()[0].GetPostCount() != 4 {
		t.Fatalf("指定時間窗：err=%v %v ~ %v n=%d", err, reads.from, reads.to, reads.trendN)
	}
	if _, err := h.SuggestTrendingTags(accessCtx("SuggestTrendingTags", t.Context()), connect.NewRequest(&pb.SuggestTrendingTagsRequest{MaxResults: -1})); codeOf(t, err) != connect.CodeInvalidArgument {
		t.Errorf("max_results=-1：%v", err)
	}
}

func TestListForumEntriesFlagsAndScoping(t *testing.T) {
	now := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	entry := func(store ids.StoreID, state social.CommentState, buyerID ids.BuyerID) social.ForumEntry {
		return social.ForumEntry{ID: uuid.New(), StoreID: store, State: state, Actor: social.Actor{Kind: social.ActorBuyer, ID: buyerID.UUID()}, Body: "x", CreatedAt: now, UpdatedAt: now}
	}
	mine, other, holder := entry(idfixture.Store(5), social.CommentVisible, idfixture.Buyer(7)), entry(idfixture.Store(5), social.CommentVisible, idfixture.Buyer(8)), entry(idfixture.Store(5), social.CommentDeleted, idfixture.Buyer(8))
	holder.Body, holder.UpdatedAt = "leak", now.Add(time.Hour)
	reads := &fakeReads{forum: social.ForumPage{Entries: []social.ForumEntry{mine, other, holder}, Next: &social.CommentCursor{CreatedAt: now, ID: holder.ID}}}
	id := idfixture.Store(5).String()

	t.Run("買家", func(t *testing.T) {
		h := newPublic(t, reads, fakeBuyers{id: idfixture.Buyer(7).UUID()}, &fakeStores{})
		resp, err := h.ListForumEntries(accessCtx("ListForumEntries", asBuyer(t.Context())), connect.NewRequest(&pb.ListForumEntriesRequest{StoreId: id}))
		if err != nil || reads.forumStore != idfixture.Store(5) {
			t.Fatalf("err=%v store=%s", err, reads.forumStore)
		}
		e := resp.Msg.GetEntries()
		if !e[0].GetIsMine() || !e[0].GetViewerCanEdit() || !e[0].GetViewerCanDelete() || !e[0].GetViewerCanReply() {
			t.Errorf("自己的 = %v", e[0])
		}
		if e[1].GetIsMine() || e[1].GetViewerCanEdit() || e[1].GetViewerCanDelete() || !e[1].GetViewerCanReply() {
			t.Errorf("別人的 = %v", e[1])
		}
		want := &pb.ForumEntry{Id: holder.ID.String(), StoreId: idfixture.Store(5).String(), State: pb.CommentState_COMMENT_STATE_DELETED, CreateTime: timestamppb.New(now)}
		if g := e[2]; !proto.Equal(g, want) {
			t.Errorf("佔位只有 id、store_id、create_time、reply_count、state：%v", g)
		}
		if resp.Msg.GetNextPageToken() == "" {
			t.Error("沒有 next_page_token")
		}
	})
	t.Run("被店家封鎖的買家不能回覆", func(t *testing.T) {
		blocked := *reads
		blocked.forumClosed = true
		h := newPublic(t, &blocked, fakeBuyers{id: idfixture.Buyer(7).UUID()}, &fakeStores{blocking: map[ids.StoreID]bool{idfixture.Store(5): true}})
		resp, err := h.ListForumEntries(accessCtx("ListForumEntries", asBuyer(t.Context())), connect.NewRequest(&pb.ListForumEntriesRequest{StoreId: id}))
		if err != nil || resp.Msg.GetEntries()[1].GetViewerCanReply() {
			t.Errorf("err=%v", err)
		}
	})
	t.Run("訪客", func(t *testing.T) {
		h := newPublic(t, reads, fakeBuyers{}, &fakeStores{})
		resp, err := h.ListForumEntries(accessCtx("ListForumEntries", t.Context()), connect.NewRequest(&pb.ListForumEntriesRequest{StoreId: id}))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range resp.Msg.GetEntries() {
			if e.GetIsMine() || e.GetViewerCanEdit() || e.GetViewerCanDelete() || e.GetViewerCanReply() {
				t.Errorf("訪客旗標 = %v", e)
			}
		}
	})
	t.Run("回覆", func(t *testing.T) {
		known := uuid.New()
		reads := &fakeReads{forumParents: map[uuid.UUID]ids.StoreID{known: idfixture.Store(5)}, forumReply: social.ForumPage{Entries: []social.ForumEntry{entry(idfixture.Store(5), social.CommentVisible, idfixture.Buyer(8))}}}
		h := newPublic(t, reads, fakeBuyers{}, &fakeStores{})
		parent := known.String()
		if _, err := h.ListForumEntries(accessCtx("ListForumEntries", t.Context()), connect.NewRequest(&pb.ListForumEntriesRequest{StoreId: id, ParentId: &parent})); err != nil || reads.repliesTo != known || reads.repliesStore != idfixture.Store(5) {
			t.Errorf("err=%v parent=%v store=%s", err, reads.repliesTo, reads.repliesStore)
		}
	})
	t.Run("回覆：父留言不存在或屬於別家店是 not_found，即使頁面是空的", func(t *testing.T) {
		known := uuid.New()
		reads := &fakeReads{forumParents: map[uuid.UUID]ids.StoreID{known: idfixture.Store(6)}}
		h := newPublic(t, reads, fakeBuyers{}, &fakeStores{})
		for name, parent := range map[string]string{"不存在": uuid.New().String(), "別家店的": known.String()} {
			if _, err := h.ListForumEntries(accessCtx("ListForumEntries", t.Context()), connect.NewRequest(&pb.ListForumEntriesRequest{StoreId: id, ParentId: &parent})); codeOf(t, err) != connect.CodeNotFound {
				t.Errorf("%s父留言：%v，預期 not_found", name, err)
			}
		}
	})
	t.Run("空頁不另查封鎖（討論區可讀寫由模組隨資料回傳）", func(t *testing.T) {
		stores := &fakeStores{}
		h := newPublic(t, &fakeReads{}, fakeBuyers{id: idfixture.Buyer(7).UUID()}, stores)
		if _, err := h.ListForumEntries(accessCtx("ListForumEntries", asBuyer(t.Context())), connect.NewRequest(&pb.ListForumEntriesRequest{StoreId: id})); err != nil || len(stores.asked) != 0 {
			t.Errorf("err=%v asked=%v，預期不查封鎖", err, stores.asked)
		}
	})
	t.Run("非空頁不查封鎖，觀看者與作者的名稱併成一次 BatchDisplay，店家作者查卡片，viewer_can_comment 與 viewer_can_reply 同源", func(t *testing.T) {
		storeAuthored := social.ForumEntry{ID: uuid.New(), StoreID: idfixture.Store(5), State: social.CommentVisible, Actor: social.Actor{Kind: social.ActorStore, ID: idfixture.Store(5).UUID()}, Body: "s", CreatedAt: now, UpdatedAt: now}
		mixed := &fakeReads{forum: social.ForumPage{Entries: []social.ForumEntry{entry(idfixture.Store(5), social.CommentVisible, idfixture.Buyer(8)), entry(idfixture.Store(5), social.CommentVisible, idfixture.Buyer(9)), storeAuthored}}}
		mixed.forumClosed = true
		stores := &fakeStores{blocking: map[ids.StoreID]bool{idfixture.Store(5): true}}
		var displayCalls int
		var displayIDs [][]ids.BuyerID
		h := newPublic(t, mixed, fakeBuyers{id: idfixture.Buyer(7).UUID(), displayCalls: &displayCalls, displayIDs: &displayIDs}, stores)
		resp, err := h.ListForumEntries(accessCtx("ListForumEntries", asBuyer(t.Context())), connect.NewRequest(&pb.ListForumEntriesRequest{StoreId: id}))
		if err != nil {
			t.Fatal(err)
		}
		if len(stores.asked) != 0 || stores.cardCalls != 1 || displayCalls != 1 {
			t.Errorf("asked=%v cardCalls=%d displayCalls=%d，預期封鎖 0 次、卡片 1 次、名稱 1 次", stores.asked, stores.cardCalls, displayCalls)
		}
		if len(displayIDs) != 1 || !slices.Equal(uniqSorted(displayIDs[0]), []ids.BuyerID{idfixture.Buyer(7), idfixture.Buyer(8), idfixture.Buyer(9)}) {
			t.Errorf("BatchDisplay 收到 %v，預期一次且同時含觀看者 7 與作者 8、9", displayIDs)
		}
		if resp.Msg.GetViewerCanComment() || resp.Msg.GetEntries()[0].GetViewerCanReply() {
			t.Errorf("封鎖時兩者都應是 false：%v %v", resp.Msg.GetViewerCanComment(), resp.Msg.GetEntries()[0].GetViewerCanReply())
		}
		if resp.Msg.GetViewerActor().GetKind() != pb.ActorKind_ACTOR_KIND_BUYER {
			t.Errorf("被封鎖的買家仍有身分：%v", resp.Msg.GetViewerActor())
		}
	})
	t.Run("空頁與全隱藏頁的 viewer_can_comment 取自觀看者而不是頁面內容", func(t *testing.T) {
		hidden := social.ForumPage{Entries: []social.ForumEntry{entry(idfixture.Store(5), social.CommentHidden, idfixture.Buyer(8)), entry(idfixture.Store(5), social.CommentDeleted, idfixture.Buyer(8))}}
		own := &seller.Store{StoreID: idfixture.Store(5)}
		cases := []struct {
			name  string
			store *seller.Store
			block map[ids.StoreID]bool
			want  bool
			asks  int
		}{
			{"未被封鎖的買家", nil, nil, true, 0},
			{"被封鎖的買家", nil, map[ids.StoreID]bool{idfixture.Store(5): true}, false, 0},
			{"店主", own, nil, true, 0},
		}
		for pageName, page := range map[string]social.ForumPage{"空頁": {}, "全隱藏頁": hidden} {
			for _, c := range cases {
				stores := &fakeStores{own: c.store, blocking: c.block}
				reads := &fakeReads{forum: page}
				reads.forumClosed = c.block[idfixture.Store(5)]
				h := newPublic(t, reads, fakeBuyers{id: idfixture.Buyer(7).UUID()}, stores)
				resp, err := h.ListForumEntries(accessCtx("ListForumEntries", asBuyer(t.Context())), connect.NewRequest(&pb.ListForumEntriesRequest{StoreId: id}))
				if err != nil {
					t.Fatal(err)
				}
				if resp.Msg.GetViewerCanComment() != c.want || len(stores.asked) != c.asks {
					t.Errorf("%s/%s：viewer_can_comment=%v asked=%v，預期 %v 與 %d 次封鎖查詢", pageName, c.name, resp.Msg.GetViewerCanComment(), stores.asked, c.want, c.asks)
				}
			}
		}
	})
	t.Run("格式與 token", func(t *testing.T) {
		h := newPublic(t, reads, fakeBuyers{}, &fakeStores{})
		if _, err := h.ListForumEntries(accessCtx("ListForumEntries", t.Context()), connect.NewRequest(&pb.ListForumEntriesRequest{StoreId: "abc"})); codeOf(t, err) != connect.CodeInvalidArgument {
			t.Errorf("store_id 格式：%v", err)
		}
		resp, _ := h.ListForumEntries(accessCtx("ListForumEntries", t.Context()), connect.NewRequest(&pb.ListForumEntriesRequest{StoreId: id}))
		if _, err := h.ListForumEntries(accessCtx("ListForumEntries", t.Context()), connect.NewRequest(&pb.ListForumEntriesRequest{StoreId: idfixture.Store(6).String(), PageToken: resp.Msg.GetNextPageToken()})); codeOf(t, err) != connect.CodeInvalidArgument {
			t.Errorf("換店沿用 token：%v", err)
		}
	})
}

func codeOf(t *testing.T, err error) connect.Code {
	t.Helper()
	if err == nil {
		t.Fatal("預期有錯誤")
	}
	return rpc.ConnectError(t.Context(), err).Code()
}

type viewCall struct {
	caller social.Caller
	post   uuid.UUID
	v      social.Viewer
}

type fakeViews struct {
	calls []viewCall
	err   error
}

func (f *fakeViews) RecordView(_ context.Context, c social.Caller, postID uuid.UUID, v social.Viewer) (bool, error) {
	f.calls = append(f.calls, viewCall{c, postID, v})
	return true, f.err
}

func TestGetPostDoesNotRecordAViewButRecordPostViewDoes(t *testing.T) {
	p := post(idfixture.Store(5))
	views := &fakeViews{}
	h := newPublicWithViews(t, &fakeReads{post: p}, views, fakeBuyers{id: idfixture.Buyer(7).UUID()}, &fakeStores{})
	if _, err := h.GetPost(accessCtx("GetPost", asBuyer(t.Context())), connect.NewRequest(&pb.GetPostRequest{PostId: p.ID.String()})); err != nil {
		t.Fatal(err)
	}
	if len(views.calls) != 0 {
		t.Fatalf("GetPost 不該計瀏覽：%v", views.calls)
	}
	if _, err := h.RecordPostView(accessCtx("RecordPostView", asBuyer(t.Context())), connect.NewRequest(&pb.RecordPostViewRequest{PostId: p.ID.String()})); err != nil {
		t.Fatal(err)
	}
	if len(views.calls) != 1 || views.calls[0].post != p.ID {
		t.Fatalf("RecordPostView 應計一次：%v", views.calls)
	}
}

func TestRecordPostViewBuildsTheViewer(t *testing.T) {
	p := post(idfixture.Store(5))
	t.Run("訪客以來源與 User-Agent 計為匿名", func(t *testing.T) {
		views := &fakeViews{}
		h := newPublicWithViews(t, &fakeReads{post: p}, views, fakeBuyers{id: idfixture.Buyer(7).UUID()}, &fakeStores{})
		req := connect.NewRequest(&pb.RecordPostViewRequest{PostId: p.ID.String()})
		req.Header().Set("User-Agent", "ua-1")
		if _, err := h.RecordPostView(accessCtx("RecordPostView", rpc.WithClientIP(t.Context(), "203.0.113.9")), req); err != nil {
			t.Fatal(err)
		}
		want := social.Viewer{IP: "203.0.113.9", UserAgent: "ua-1"}
		if len(views.calls) != 1 || views.calls[0].v != want {
			t.Fatalf("viewer = %+v，預期 %+v", views.calls, want)
		}
	})
	t.Run("登入的買家帶帳號與買家身分", func(t *testing.T) {
		views := &fakeViews{}
		h := newPublicWithViews(t, &fakeReads{post: p}, views, fakeBuyers{id: idfixture.Buyer(11).UUID()}, &fakeStores{})
		if _, err := h.RecordPostView(accessCtx("RecordPostView", asBuyer(t.Context())), connect.NewRequest(&pb.RecordPostViewRequest{PostId: p.ID.String()})); err != nil {
			t.Fatal(err)
		}
		if len(views.calls) != 1 || views.calls[0].v.AccountID != idfixture.Account(7) || views.calls[0].caller.BuyerID != idfixture.Buyer(11) {
			t.Fatalf("viewer = %+v", views.calls)
		}
	})
	t.Run("店主的店交給模組排除，handler 不預讀貼文", func(t *testing.T) {
		views := &fakeViews{}
		reads := &fakeReads{post: post(idfixture.Store(9))}
		h := newPublicWithViews(t, reads, views, fakeBuyers{id: idfixture.Buyer(7).UUID()}, &fakeStores{own: &seller.Store{StoreID: idfixture.Store(9)}})
		id := uuid.New()
		if _, err := h.RecordPostView(accessCtx("RecordPostView", asBuyer(t.Context())), connect.NewRequest(&pb.RecordPostViewRequest{PostId: id.String()})); err != nil {
			t.Fatal(err)
		}
		if len(views.calls) != 1 || views.calls[0].post != id || !views.calls[0].caller.OwnsStore(idfixture.Store(9)) {
			t.Fatalf("模組應收到店主的 Caller：%+v", views.calls)
		}
		if reads.postReads != 0 {
			t.Fatalf("handler 不該為了排除店主預讀貼文：%d 次", reads.postReads)
		}
	})
	t.Run("管理員代行的讀取不記錄", func(t *testing.T) {
		views := &fakeViews{}
		h := newPublicWithViews(t, &fakeReads{post: p}, views, fakeBuyers{}, &fakeStores{})
		ctx := rpc.WithPrincipal(rpc.WithClientIP(t.Context(), "203.0.113.9"), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(3)})
		if _, err := h.RecordPostView(accessCtx("RecordPostView", ctx), connect.NewRequest(&pb.RecordPostViewRequest{PostId: p.ID.String()})); err != nil {
			t.Fatal(err)
		}
		if len(views.calls) != 0 {
			t.Fatalf("管理員的瀏覽不該計：%v", views.calls)
		}
	})
	t.Run("格式錯誤的 ID", func(t *testing.T) {
		h := newPublic(t, &fakeReads{}, fakeBuyers{}, &fakeStores{})
		if _, err := h.RecordPostView(accessCtx("RecordPostView", t.Context()), connect.NewRequest(&pb.RecordPostViewRequest{PostId: "x"})); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestPostViewerActorFollowsViewerIdentity(t *testing.T) {
	own := &seller.Store{StoreID: idfixture.Store(9)}
	cases := []struct {
		name     string
		guest    bool
		store    *seller.Store
		postShop ids.StoreID
		block    map[ids.StoreID]bool
		wantKind pb.ActorKind
		wantID   string
		wantName string
	}{
		{"訪客不設", true, nil, idfixture.Store(5), nil, pb.ActorKind_ACTOR_KIND_UNSPECIFIED, "", ""},
		{"買家是買家身分", false, nil, idfixture.Store(5), nil, pb.ActorKind_ACTOR_KIND_BUYER, idfixture.Buyer(7).String(), "buyer"},
		{"被封鎖的買家身分不變", false, nil, idfixture.Store(5), map[ids.StoreID]bool{idfixture.Store(5): true}, pb.ActorKind_ACTOR_KIND_BUYER, idfixture.Buyer(7).String(), "buyer"},
		{"店主讀自己店的貼文是店家身分", false, own, idfixture.Store(9), nil, pb.ActorKind_ACTOR_KIND_STORE, idfixture.Store(9).String(), "shop"},
		{"店主讀別家店的貼文是買家身分", false, own, idfixture.Store(5), nil, pb.ActorKind_ACTOR_KIND_BUYER, idfixture.Buyer(7).String(), "buyer"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			check := func(t *testing.T, got *pb.Post) {
				t.Helper()
				a := got.GetViewerActor()
				if c.wantKind == pb.ActorKind_ACTOR_KIND_UNSPECIFIED {
					if a != nil {
						t.Errorf("viewer_actor = %v，預期不設", a)
					}
					return
				}
				if a.GetKind() != c.wantKind || a.GetId() != c.wantID || a.GetName() != c.wantName {
					t.Errorf("viewer_actor = %v，預期 kind=%v id=%s name=%s", a, c.wantKind, c.wantID, c.wantName)
				}
			}
			p := post(c.postShop)
			ctx := t.Context()
			if !c.guest {
				ctx = asBuyer(ctx)
			}
			h := newPublic(t, &fakeReads{post: p, feed: social.PostPage{Posts: []social.Post{p}}}, fakeBuyers{id: idfixture.Buyer(7).UUID()}, &fakeStores{own: c.store, blocking: c.block})
			single, err := h.GetPost(accessCtx("GetPost", ctx), connect.NewRequest(&pb.GetPostRequest{PostId: p.ID.String()}))
			if err != nil {
				t.Fatal(err)
			}
			check(t, single.Msg.GetPost())
			list, err := h.ListPosts(accessCtx("ListPosts", ctx), connect.NewRequest(&pb.ListPostsRequest{}))
			if err != nil {
				t.Fatal(err)
			}
			if len(list.Msg.GetPosts()) != 1 {
				t.Fatalf("posts = %d", len(list.Msg.GetPosts()))
			}
			check(t, list.Msg.GetPosts()[0])
		})
	}
}

func TestForumListingViewerActorFollowsViewerIdentity(t *testing.T) {
	own := &seller.Store{StoreID: idfixture.Store(9)}
	cases := []struct {
		name       string
		guest      bool
		store      *seller.Store
		forumShop  ids.StoreID
		block      map[ids.StoreID]bool
		wantKind   pb.ActorKind
		wantID     string
		wantName   string
		wantCanCmt bool
	}{
		{"訪客不設", true, nil, idfixture.Store(5), nil, pb.ActorKind_ACTOR_KIND_UNSPECIFIED, "", "", false},
		{"買家是買家身分", false, nil, idfixture.Store(5), nil, pb.ActorKind_ACTOR_KIND_BUYER, idfixture.Buyer(7).String(), "buyer", true},
		{"被封鎖的買家身分不變但不能留言", false, nil, idfixture.Store(5), map[ids.StoreID]bool{idfixture.Store(5): true}, pb.ActorKind_ACTOR_KIND_BUYER, idfixture.Buyer(7).String(), "buyer", false},
		{"店主讀自己店的討論區是店家身分", false, own, idfixture.Store(9), nil, pb.ActorKind_ACTOR_KIND_STORE, idfixture.Store(9).String(), "shop", true},
		{"店主讀別家店的討論區是買家身分", false, own, idfixture.Store(5), nil, pb.ActorKind_ACTOR_KIND_BUYER, idfixture.Buyer(7).String(), "buyer", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx := t.Context()
			if !c.guest {
				ctx = asBuyer(ctx)
			}
			reads := &fakeReads{forum: social.ForumPage{}}
			reads.forumClosed = c.block[c.forumShop]
			h := newPublic(t, reads, fakeBuyers{id: idfixture.Buyer(7).UUID()}, &fakeStores{own: c.store, blocking: c.block})
			resp, err := h.ListForumEntries(accessCtx("ListForumEntries", ctx), connect.NewRequest(&pb.ListForumEntriesRequest{StoreId: c.forumShop.String()}))
			if err != nil {
				t.Fatal(err)
			}
			a := resp.Msg.GetViewerActor()
			if c.wantKind == pb.ActorKind_ACTOR_KIND_UNSPECIFIED {
				if a != nil {
					t.Errorf("viewer_actor = %v，預期不設", a)
				}
			} else if a.GetKind() != c.wantKind || a.GetId() != c.wantID || a.GetName() != c.wantName {
				t.Errorf("viewer_actor = %v，預期 kind=%v id=%s name=%s", a, c.wantKind, c.wantID, c.wantName)
			}
			if resp.Msg.GetViewerCanComment() != c.wantCanCmt {
				t.Errorf("viewer_can_comment = %v，預期 %v", resp.Msg.GetViewerCanComment(), c.wantCanCmt)
			}
		})
	}
}

func uniqSorted(in []ids.BuyerID) []ids.BuyerID {
	out := slices.Clone(in)
	slices.SortFunc(out, ids.BuyerID.Compare)
	return slices.Compact(out)
}

func TestListCommentsDoesNotLookUpBlocking(t *testing.T) {
	p := post(idfixture.Store(5))
	now := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	c := social.Comment{ID: uuid.New(), PostID: p.ID, State: social.CommentVisible, Actor: social.Actor{Kind: social.ActorBuyer, ID: idfixture.Buyer(8).UUID()}, Body: "b", CreatedAt: now, UpdatedAt: now}
	stores := &fakeStores{}
	h := newPublic(t, &fakeReads{post: p, comments: social.CommentPage{Comments: []social.Comment{c}, StoreID: idfixture.Store(5)}}, fakeBuyers{id: idfixture.Buyer(7).UUID()}, stores)
	if _, err := h.ListComments(accessCtx("ListComments", asBuyer(t.Context())), connect.NewRequest(&pb.ListCommentsRequest{PostId: p.ID.String()})); err != nil {
		t.Fatal(err)
	}
	if len(stores.asked) != 0 {
		t.Errorf("留言列表查了封鎖 %v，viewer_can_reply 只看是不是店主，不需要", stores.asked)
	}
}

func TestGetForumThreadMapsTopRepliesAndScopesTheNextToken(t *testing.T) {
	now := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	top := social.ForumEntry{ID: uuid.New(), StoreID: idfixture.Store(5), State: social.CommentDeleted, CreatedAt: now, UpdatedAt: now, Body: "leak", ReplyCount: 2}
	reply := social.ForumEntry{ID: uuid.New(), StoreID: idfixture.Store(5), ParentID: &top.ID, State: social.CommentVisible, Actor: social.Actor{Kind: social.ActorBuyer, ID: idfixture.Buyer(7).UUID()}, Body: "r", CreatedAt: now, UpdatedAt: now}
	reads := &fakeReads{thread: social.ForumThreadView{Top: top, Replies: social.ForumPage{Entries: []social.ForumEntry{reply}, Next: &social.CommentCursor{CreatedAt: now, ID: reply.ID}}}}
	h := newPublic(t, reads, fakeBuyers{id: idfixture.Buyer(7).UUID()}, &fakeStores{})
	tid := top.ID.String()

	resp, err := h.GetForumThread(accessCtx("GetForumThread", asBuyer(t.Context())), connect.NewRequest(&pb.GetForumThreadRequest{StoreId: idfixture.Store(5).String(), ThreadId: tid}))
	if err != nil || reads.threadAsk != [2]any{idfixture.Store(5), top.ID} {
		t.Fatalf("err=%v ask=%v", err, reads.threadAsk)
	}
	want := &pb.ForumEntry{Id: tid, StoreId: idfixture.Store(5).String(), State: pb.CommentState_COMMENT_STATE_DELETED, CreateTime: timestamppb.New(now), ReplyCount: 2}
	if !proto.Equal(resp.Msg.GetEntry(), want) {
		t.Errorf("頂層是佔位：%v", resp.Msg.GetEntry())
	}
	if r := resp.Msg.GetReplies(); len(r) != 1 || !r[0].GetIsMine() || !r[0].GetViewerCanReply() || !resp.Msg.GetViewerCanComment() {
		t.Errorf("回覆 = %v", r)
	}
	reads.forumParents = map[uuid.UUID]ids.StoreID{top.ID: idfixture.Store(5)}
	reads.forumReply = social.ForumPage{Entries: []social.ForumEntry{reply}}
	if _, err := h.ListForumEntries(accessCtx("ListForumEntries", asBuyer(t.Context())), connect.NewRequest(&pb.ListForumEntriesRequest{StoreId: idfixture.Store(5).String(), ParentId: &tid, PageToken: resp.Msg.GetNextPageToken()})); err != nil {
		t.Errorf("token 不能用在 ListForumEntries：%v", err)
	}
	if _, err := h.ListForumEntries(accessCtx("ListForumEntries", asBuyer(t.Context())), connect.NewRequest(&pb.ListForumEntriesRequest{StoreId: idfixture.Store(5).String(), PageToken: resp.Msg.GetNextPageToken()})); err == nil {
		t.Error("token 不該能用在頂層列表")
	}

	reads.threadErr = apperr.DeveloperOnly(apperr.KindNotFound, "thread")
	if _, err := h.GetForumThread(accessCtx("GetForumThread", t.Context()), connect.NewRequest(&pb.GetForumThreadRequest{StoreId: idfixture.Store(5).String(), ThreadId: tid})); codeOf(t, err) != connect.CodeNotFound {
		t.Errorf("not_found 要透傳：%v", err)
	}
	if _, err := h.GetForumThread(accessCtx("GetForumThread", t.Context()), connect.NewRequest(&pb.GetForumThreadRequest{StoreId: idfixture.Store(5).String(), ThreadId: "x"})); codeOf(t, err) != connect.CodeInvalidArgument {
		t.Errorf("壞的 thread_id：%v", err)
	}
}
