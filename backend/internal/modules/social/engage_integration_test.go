//go:build integration

package social_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/viewerkey"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestSD17ConcurrentLikeCountsOnce(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	var mu sync.Mutex
	liked := map[uuidT]int{}
	events.Subscribe(f.bus, func(_ context.Context, e social.PostLiked) error {
		mu.Lock()
		defer mu.Unlock()
		liked[e.PostID]++
		return nil
	})
	var first social.Post
	var firstBuyer buyerP
	for round := range 6 {
		p := f.publishedPost(t, storeID, "貼文")
		b := f.newBuyer(t)
		if round == 0 {
			first, firstBuyer = p, b
		}
		var wg sync.WaitGroup
		added := make(chan bool, 16)
		start := make(chan struct{})
		for range 16 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				ok, err := f.module.LikePost(ctx, b.BuyerID, p.ID)
				if err != nil {
					t.Error(err)
				}
				added <- ok
			}()
		}
		close(start)
		wg.Wait()
		close(added)
		n := 0
		for ok := range added {
			if ok {
				n++
			}
		}
		mu.Lock()
		events := liked[p.ID]
		mu.Unlock()
		if n != 1 || events != 1 {
			t.Fatalf("第 %d 輪：16 個並發的讚只新增一次：新增 %d、事件 %d", round, n, events)
		}
		if rows := f.scalar(t, "SELECT count(*) FROM social.post_likes WHERE post_id = $1", p.ID); rows != 1 {
			t.Fatalf("只有一列：%d", rows)
		}
		if got := mustV[social.Post](t)(f.module.PublicPost(ctx, social.Caller{}, p.ID)); got.Stats.Likes != 1 {
			t.Fatalf("讚數 %d", got.Stats.Likes)
		}
	}
	set := mustV[map[uuidT]bool](t)(f.module.PostsLikedBy(ctx, firstBuyer.BuyerID, []uuidT{first.ID}))
	if !set[first.ID] {
		t.Fatal("PostsLikedBy")
	}
	if ok := mustV[bool](t)(f.module.UnlikePost(ctx, firstBuyer.BuyerID, first.ID)); !ok {
		t.Fatal("取消讚")
	}
	if ok := mustV[bool](t)(f.module.UnlikePost(ctx, firstBuyer.BuyerID, first.ID)); ok {
		t.Fatal("重複取消回 false")
	}
	if got := mustV[social.Post](t)(f.module.PublicPost(ctx, social.Caller{}, first.ID)); got.Stats.Likes != 0 {
		t.Fatalf("取消後 %d", got.Stats.Likes)
	}
}

func TestCommentLikesAreByActorAndOnlyOnReadableComments(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	p := f.publishedPost(t, storeID, "貼文")
	author, fan := f.newBuyer(t), f.newBuyer(t)
	c := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(author), social.CommentInput{PostID: p.ID, Body: "留言"}))
	for _, caller := range []social.Caller{f.asBuyer(fan), f.asStore(t, storeID)} {
		if ok := mustV[bool](t)(f.module.LikeComment(ctx, caller, c.ID)); !ok {
			t.Fatal("按讚")
		}
		if ok := mustV[bool](t)(f.module.LikeComment(ctx, caller, c.ID)); ok {
			t.Fatal("重複按讚回 false")
		}
	}
	page := mustV[social.CommentPage](t)(f.module.ListComments(ctx, f.asBuyer(fan), p.ID, nil, 10))
	if page.Comments[0].Likes != 2 || !page.Comments[0].LikedByMe {
		t.Fatalf("%+v", page.Comments[0])
	}
	if page := mustV[social.CommentPage](t)(f.module.ListComments(ctx, f.asBuyer(author), p.ID, nil, 10)); page.Comments[0].LikedByMe {
		t.Fatal("作者沒按過")
	}
	err := f.hide(ctx, social.Target{Kind: social.TargetComment, ID: c.ID})
	must(t, err)
	third := f.newBuyer(t)
	if _, err := f.module.LikeComment(ctx, f.asBuyer(third), c.ID); kindOf(err) != apperr.KindNotFound {
		t.Fatalf("被隱藏的留言不能按讚：%v", err)
	}
	if ok := mustV[bool](t)(f.module.UnlikeComment(ctx, f.asBuyer(fan), c.ID)); !ok {
		t.Fatal("內容被隱藏之後仍然可以收回自己的讚")
	}
}

func TestSD18ViewsAreDeduplicatedPerTaipeiDay(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	p := f.publishedPost(t, storeID, "貼文")
	views := func() int64 {
		return mustV[social.Post](t)(f.module.PublicPost(ctx, social.Caller{}, p.ID)).Stats.Views
	}
	count := func(v social.Viewer) bool { return mustV[bool](t)(f.module.RecordView(ctx, social.Caller{}, p.ID, v)) }

	anon := social.Viewer{IP: "203.0.113.7", UserAgent: "Mozilla/5.0"}
	if !count(anon) || count(anon) || views() != 1 {
		t.Fatalf("同日同 IP 與 UA 只計一次：%d", views())
	}
	if !count(social.Viewer{IP: "203.0.113.7", UserAgent: "curl/8"}) || !count(social.Viewer{IP: "203.0.113.8", UserAgent: "Mozilla/5.0"}) || views() != 3 {
		t.Fatalf("換 IP 或 UA 是不同的觀看者：%d", views())
	}
	if count(social.Viewer{UserAgent: "Mozilla/5.0"}) || views() != 3 {
		t.Fatal("沒有 IP 不計數")
	}
	acct := social.Viewer{AccountID: idfixture.Account(4242), IP: "198.51.100.1"}
	if !count(acct) || count(acct) || count(social.Viewer{AccountID: idfixture.Account(4242), IP: "198.51.100.99"}) || views() != 4 {
		t.Fatalf("登入者用帳號，與 IP 無關：%d", views())
	}
	f.mu.Lock()
	f.now = time.Date(2026, 10, 23, 15, 59, 0, 0, time.UTC)
	f.mu.Unlock()
	if count(anon) {
		t.Fatal("同一個台北日（10/23 23:59）已計過")
	}
	f.advance(2 * time.Minute)
	if !count(anon) || count(anon) || !count(acct) || views() != 6 {
		t.Fatalf("換日再計一次：%d", views())
	}
	if n := f.scalar(t, "SELECT count(DISTINCT salt) FROM viewerkey.daily_salts"); n != 2 {
		t.Fatalf("每個台北日一把 salt：%d", n)
	}
	if n := f.scalar(t, "SELECT count(DISTINCT viewer_key) FROM social.post_views WHERE viewer_key IS NOT NULL"); n != 6 {
		t.Fatalf("換日後同一個觀看者的鍵不同（salt 輪替）：%d", n)
	}
	var cols []string
	rows, err := f.db.Conn(ctx).Query(ctx, "SELECT column_name FROM information_schema.columns WHERE (table_schema, table_name) IN (('social', 'post_views'), ('viewerkey', 'daily_salts'))")
	must(t, err)
	for rows.Next() {
		var c string
		must(t, rows.Scan(&c))
		cols = append(cols, c)
	}
	must(t, rows.Err())
	for _, c := range cols {
		switch c {
		case "post_id", "view_day", "viewer_key", "salt_day", "salt":
		default:
			t.Fatalf("瀏覽的表不該有欄位 %q", c)
		}
	}
	draft := mustV[social.Post](t)(f.module.CreatePost(ctx, f.store(t, storeID), social.CreatePostInput{Body: "草稿"}, nil))
	if mustV[bool](t)(f.module.RecordView(ctx, social.Caller{}, draft.ID, anon)) {
		t.Fatal("草稿不計瀏覽")
	}
	other := f.publishedPost(t, storeID, "另一篇")
	for _, v := range []social.Viewer{anon, acct} {
		if !mustV[bool](t)(f.module.RecordView(ctx, social.Caller{}, other.ID, v)) {
			t.Fatalf("另一篇貼文各自計數：%+v", v)
		}
	}
	if n := f.scalar(t, "SELECT count(*) FROM social.post_views a JOIN social.post_views b USING (view_day, viewer_key) WHERE a.post_id < b.post_id"); n != 0 {
		t.Fatalf("同一人當天看兩篇貼文的雜湊不能相同：%d", n)
	}
	f.advance(48 * time.Hour)
	must(t, f.module.CleanupViews(ctx))
	if _, err := viewerkey.NewStore(viewerkey.Deps{DB: f.db, Now: f.clock}).Purge(ctx); err != nil {
		t.Fatal(err)
	}
	if n := f.scalar(t, "SELECT count(*) FROM social.post_views"); n != 0 {
		t.Fatalf("兩天前的去重列已刪：%d", n)
	}
	if n := f.scalar(t, "SELECT count(*) FROM viewerkey.daily_salts"); n != 0 {
		t.Fatalf("前一日以前的 salt 已刪：%d", n)
	}
	if views() != 6 {
		t.Fatalf("清理不扣瀏覽數：%d", views())
	}
}

func TestSharesAreDeduplicatedPerBuyer(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	p := f.publishedPost(t, storeID, "貼文")
	a, b := f.newBuyer(t), f.newBuyer(t)
	if !mustV[bool](t)(f.module.RecordShare(ctx, a.BuyerID, p.ID)) || mustV[bool](t)(f.module.RecordShare(ctx, a.BuyerID, p.ID)) {
		t.Fatal("同一位買家只算一次")
	}
	mustV[bool](t)(f.module.RecordShare(ctx, b.BuyerID, p.ID))
	if got := mustV[social.Post](t)(f.module.PublicPost(ctx, social.Caller{}, p.ID)); got.Stats.Shares != 2 {
		t.Fatalf("分享數 %d", got.Stats.Shares)
	}
	must(t, f.module.DeleteOwnPost(ctx, f.store(t, storeID), p.ID, 0, nil))
	if _, err := f.module.RecordShare(ctx, a.BuyerID, p.ID); kindOf(err) != apperr.KindNotFound {
		t.Fatalf("刪除的貼文不能分享：%v", err)
	}
}

func TestTopPostsRanksTheLatestThirtyByViews(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	var posts []social.Post
	for range 4 {
		f.advance(time.Minute)
		posts = append(posts, f.publishedPost(t, storeID, "貼文"))
	}
	view := func(p social.Post, n int) {
		for i := range n {
			mustV[bool](t)(f.module.RecordView(ctx, social.Caller{}, p.ID, social.Viewer{AccountID: idfixture.Account(int64(1000 + i))}))
		}
	}
	view(posts[0], 3)
	view(posts[2], 3)
	view(posts[1], 1)
	got := mustV[[]social.Post](t)(f.module.TopPosts(ctx, social.Caller{}, 3))
	if len(got) != 3 || got[0].ID != posts[2].ID || got[1].ID != posts[0].ID || got[2].ID != posts[1].ID {
		t.Fatalf("依瀏覽數、同分較新的在前：%v", postIDStrings(got))
	}
	must(t, f.module.DeleteOwnPost(ctx, f.store(t, storeID), posts[2].ID, 0, nil))
	if got := mustV[[]social.Post](t)(f.module.TopPosts(ctx, social.Caller{}, 1)); got[0].ID != posts[0].ID {
		t.Fatalf("刪除的不算：%v", postIDStrings(got))
	}
	if got := mustV[[]social.Post](t)(f.module.TopPosts(ctx, social.Caller{}, 99)); len(got) != 3 {
		t.Fatalf("n 最多 30，只有 3 篇公開：%d", len(got))
	}
}

func postIDStrings(ps []social.Post) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.ID.String()[:8]
	}
	return out
}

func TestCommentLikedIsPublishedOnlyWhenARowIsInserted(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	p := f.publishedPost(t, storeID, "貼文")
	author, fan := f.newBuyer(t), f.newBuyer(t)
	c := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(author), social.CommentInput{PostID: p.ID, Body: "留言"}))
	var mu sync.Mutex
	var got []social.CommentLiked
	events.Subscribe(f.bus, func(_ context.Context, e social.CommentLiked) error {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, e)
		return nil
	})
	count := func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(got)
	}
	caller := f.asBuyer(fan)
	if ok := mustV[bool](t)(f.module.LikeComment(ctx, caller, c.ID)); !ok || count() != 1 {
		t.Fatalf("第一次按讚發一次：added=%v events=%d", ok, count())
	}
	mu.Lock()
	e := got[0]
	mu.Unlock()
	if e.CommentID != c.ID || e.PostID != p.ID || e.StoreID != storeID ||
		e.Actor != (social.Actor{Kind: social.ActorBuyer, ID: fan.BuyerID.UUID()}) || e.Author != (social.Actor{Kind: social.ActorBuyer, ID: author.BuyerID.UUID()}) {
		t.Fatalf("事件內容：%+v", e)
	}
	if ok := mustV[bool](t)(f.module.LikeComment(ctx, caller, c.ID)); ok || count() != 1 {
		t.Fatalf("重複按讚不發：added=%v events=%d", ok, count())
	}
	if ok := mustV[bool](t)(f.module.UnlikeComment(ctx, caller, c.ID)); !ok || count() != 1 {
		t.Fatalf("取消讚不發：removed=%v events=%d", ok, count())
	}
	if ok := mustV[bool](t)(f.module.LikeComment(ctx, caller, c.ID)); !ok || count() != 2 {
		t.Fatalf("取消後再讚是新的一列，發第二次：added=%v events=%d", ok, count())
	}
	if rel := mustV[social.Comment](t)(f.module.CommentForRelay(ctx, c.ID)); rel.Likes != 1 || rel.ID != c.ID || rel.Body != "留言" || rel.Actor.ID != author.BuyerID.UUID() {
		t.Fatalf("CommentForRelay 讀到此刻的內容與計數：%+v", rel)
	}
}
