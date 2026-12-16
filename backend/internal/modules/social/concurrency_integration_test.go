//go:build integration

package social_test

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/purge"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type racer struct {
	t      *testing.T
	f      *fixture
	op     func() error
	opDone chan error

	mu       sync.Mutex
	finished bool
	opErr    error
}

func (r *racer) Start() {
	r.opDone = make(chan error, 1)
	go func() { r.opDone <- r.op() }()
}

func (r *racer) Finished() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.finished
}

func (r *racer) Settled() {
	r.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-r.opDone:
			r.mu.Lock()
			r.finished, r.opErr = true, err
			r.mu.Unlock()
			return
		default:
		}
		if r.f.scalar(r.t, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'") > 0 {
			var q string
			_ = r.f.db.Conn(context.Background()).QueryRow(context.Background(), "SELECT left(query, 60) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock' LIMIT 1").Scan(&q)
			r.t.Logf("op 卡在鎖上：%s", strings.ReplaceAll(q, "\n", " "))
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	r.t.Fatal("op 既沒有完成也沒有卡在鎖上")
}

func (f *fixture) race(t *testing.T, op func() error, hold func(ctx context.Context, r *racer) error) (holdErr, opErr error) {
	t.Helper()
	r := &racer{t: t, f: f, op: op}
	holdErr = f.db.InTx(context.Background(), func(ctx context.Context) error { return hold(ctx, r) })
	if r.opDone == nil {
		t.Fatal("hold 沒有呼叫 Start")
	}
	r.mu.Lock()
	done := r.finished
	opErr = r.opErr
	r.mu.Unlock()
	if !done {
		select {
		case opErr = <-r.opDone:
		case <-time.After(15 * time.Second):
			t.Fatal("hold 提交之後 op 還是沒有完成")
		}
	}
	return holdErr, opErr
}

func businessRejection(err error) bool {
	return slices.Contains([]apperr.Kind{apperr.KindNotFound, apperr.KindFailedPrecondition}, kindOf(err))
}

func TestHideAndRestoreSerializeWithDelete(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name           string
		forum, restore bool
	}{
		{"隱藏與刪除留言", false, false},
		{"還原與刪除留言", false, true},
		{"隱藏與刪除討論區回覆", true, false},
		{"還原與刪除討論區回覆", true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			f := setup(t)
			storeID, _ := f.exposableStore(t)
			b := f.newBuyer(t)
			var target social.Target
			var remove func(ctx context.Context) error
			if c.forum {
				top := mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, f.asStore(t, storeID), social.ForumInput{StoreID: storeID, Body: "公告"}))
				e := mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, f.asBuyer(b), social.ForumInput{StoreID: storeID, Body: "回覆", ParentID: &top.ID}))
				target = social.Target{Kind: social.TargetForumEntry, ID: e.ID}
				remove = func(ctx context.Context) error { return f.module.DeleteForumEntry(ctx, f.asBuyer(b), e.ID, 0) }
			} else {
				p := f.publishedPost(t, storeID, "貼文")
				cm := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(b), social.CommentInput{PostID: p.ID, Body: "留言"}))
				target = social.Target{Kind: social.TargetComment, ID: cm.ID}
				remove = func(ctx context.Context) error { return f.module.DeleteComment(ctx, f.asBuyer(b), cm.ID, 0) }
			}
			hide := func() error {
				_, err := f.module.Hide(context.Background(), social.HideInput{Target: target, Category: "SPAM", AdminID: 1})
				return err
			}
			restore := func() error {
				_, err := f.module.Restore(context.Background(), social.RestoreInput{Target: target, AdminID: 1, Reason: "誤判"})
				return err
			}
			op := hide
			if c.restore {
				must(t, hide())
				op = restore
			}
			holdErr, opErr := f.race(t, op, func(ctx context.Context, r *racer) error {
				if err := remove(ctx); err != nil {
					return err
				}
				r.Start()
				r.Settled()
				return nil
			})
			must(t, holdErr)
			t.Logf("隱藏或還原的結果：%v", opErr)
			if opErr != nil && !businessRejection(opErr) {
				t.Fatalf("隱藏或還原與刪除並行，只能成功或因內容已刪除被拒絕：%v", opErr)
			}
			f.assertStatsMatchTheDataset(t, c.name)
			if !c.forum {
				if n := f.scalar(t, "SELECT comment_count FROM social.post_stats WHERE post_id = (SELECT post_id FROM social.comments WHERE id = $1)", target.ID); n != 0 {
					t.Fatalf("留言已刪除，貼文的留言數 %d", n)
				}
			}
		})
	}
}

func TestPurgeLocksStatsInTheSameOrderAsTheTriggers(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	p := f.publishedPost(t, storeID, "貼文")
	b := f.newBuyer(t)
	top := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asStore(t, storeID), social.CommentInput{PostID: p.ID, Body: "店家的留言"}))
	mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(b), social.CommentInput{PostID: p.ID, Body: "買家的留言"}))
	mustV[bool](t)(f.module.LikeComment(ctx, f.asBuyer(b), top.ID))
	must(t, f.buyers.BeginDeletion(ctx, b.BuyerID))

	holdErr, opErr := f.race(t, func() error { return f.module.PurgeBuyerContent(context.Background(), b.BuyerID) },
		func(ctx context.Context, r *racer) error {
			conn := f.db.Conn(ctx)
			if _, err := conn.Exec(ctx, "SELECT 1 FROM social.post_stats WHERE post_id = $1 FOR UPDATE", p.ID); err != nil {
				return err
			}
			r.Start()
			r.Settled()
			_, err := conn.Exec(ctx, "SELECT 1 FROM social.comment_stats WHERE comment_id = $1 FOR UPDATE", top.ID)
			return err
		})
	must(t, holdErr)
	must(t, opErr)
	f.assertStatsMatchTheDataset(t, "鎖順序")
}

func TestBuyerWritesSerializeWithDeletionRequest(t *testing.T) {
	t.Parallel()
	for _, c := range []string{"讚", "分享", "留言"} {
		t.Run(c, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			f := setup(t)
			storeID, _ := f.exposableStore(t)
			p := f.publishedPost(t, storeID, "貼文")
			b := f.newBuyer(t)
			write := func(ctx context.Context) error {
				var err error
				switch c {
				case "讚":
					_, err = f.module.LikePost(ctx, b.BuyerID, p.ID)
				case "分享":
					_, err = f.module.RecordShare(ctx, b.BuyerID, p.ID)
				default:
					_, err = f.module.CreateComment(ctx, f.asBuyer(b), social.CommentInput{PostID: p.ID, Body: "留言"})
				}
				return err
			}
			purged := false
			holdErr, opErr := f.race(t, func() error { return f.buyers.BeginDeletion(context.Background(), b.BuyerID) },
				func(ctx context.Context, r *racer) error {
					if err := write(ctx); err != nil {
						return err
					}
					r.Start()
					r.Settled()
					if r.Finished() {
						purged = true
						return f.module.PurgeBuyerContent(context.Background(), b.BuyerID)
					}
					return nil
				})
			must(t, holdErr)
			must(t, opErr)
			if !purged {
				must(t, f.module.PurgeBuyerContent(ctx, b.BuyerID))
			}
			if n := f.scalar(t, `SELECT (SELECT count(*) FROM social.post_likes WHERE buyer_id = $1)
				+ (SELECT count(*) FROM social.post_shares WHERE buyer_id = $1)
				+ (SELECT count(*) FROM social.comments WHERE actor_kind = 'BUYER' AND actor_id = $1 AND deleted_at IS NULL)`, b.BuyerID); n != 0 {
				t.Fatalf("清除之後買家還留著 %d 列寫入", n)
			}
			f.assertStatsMatchTheDataset(t, c)
		})
	}
	t.Run("申請之後的寫入被拒絕", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		f := setup(t)
		storeID, _ := f.exposableStore(t)
		p := f.publishedPost(t, storeID, "貼文")
		b := f.newBuyer(t)
		must(t, f.buyers.BeginDeletion(ctx, b.BuyerID))
		if _, err := f.module.LikePost(ctx, b.BuyerID, p.ID); kindOf(err) != apperr.KindFailedPrecondition {
			t.Fatalf("按讚：%v", err)
		}
		if _, err := f.module.RecordShare(ctx, b.BuyerID, p.ID); kindOf(err) != apperr.KindFailedPrecondition {
			t.Fatalf("分享：%v", err)
		}
		if _, err := f.module.CreateComment(ctx, f.asBuyer(b), social.CommentInput{PostID: p.ID, Body: "x"}); kindOf(err) != apperr.KindFailedPrecondition {
			t.Fatalf("留言：%v", err)
		}
	})
}

func TestPurgeKeepsCountsExactForContentDeletedBetweenRequestAndPurge(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	p := f.publishedPost(t, storeID, "貼文")
	b, other := f.newBuyer(t), f.newBuyer(t)
	cm := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(b), social.CommentInput{PostID: p.ID, Body: "留言"}))
	top := mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, f.asBuyer(other), social.ForumInput{StoreID: storeID, Body: "討論"}))
	reply := mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, f.asBuyer(b), social.ForumInput{StoreID: storeID, Body: "回覆", ParentID: &top.ID}))
	must(t, f.buyers.BeginDeletion(ctx, b.BuyerID))
	if n := f.scalar(t, "SELECT comment_count FROM social.post_stats WHERE post_id = $1", p.ID); n != 0 {
		t.Fatalf("前提：申請的 transaction 已讓旗標由真轉假，留言數 %d", n)
	}
	must(t, f.module.DeleteComment(ctx, f.asBuyer(b), cm.ID, 0))
	must(t, f.module.DeleteForumEntry(ctx, f.asBuyer(b), reply.ID, 0))
	if n := f.scalar(t, "SELECT comment_count FROM social.post_stats WHERE post_id = $1", p.ID); n != 0 {
		t.Fatalf("刪除重新求值，旗標本來就是假，差額 0，留言數 %d，預期 0", n)
	}
	if n := f.scalar(t, "SELECT reply_count FROM social.forum_entry_stats WHERE forum_entry_id = $1", top.ID); n != 0 {
		t.Fatalf("討論區父留言的回覆數 %d，預期 0", n)
	}
	must(t, f.module.PurgeBuyerContent(ctx, b.BuyerID))
	if n := f.scalar(t, "SELECT comment_count FROM social.post_stats WHERE post_id = $1", p.ID); n != 0 {
		t.Fatalf("清除之後貼文的留言數 %d，預期 0", n)
	}
	if n := f.scalar(t, "SELECT reply_count FROM social.forum_entry_stats WHERE forum_entry_id = $1", top.ID); n != 0 {
		t.Fatalf("清除之後討論區父留言的回覆數 %d，預期 0", n)
	}
	f.assertStatsMatchTheDataset(t, "清除之後")
}

func TestBuyerDeletionRequestUncountsTheContentInTheSameTransaction(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	p := f.publishedPost(t, storeID, "貼文")
	b := f.newBuyer(t)
	mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(b), social.CommentInput{PostID: p.ID, Body: "留言一"}))
	mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(b), social.CommentInput{PostID: p.ID, Body: "留言二"}))
	if n := f.scalar(t, "SELECT comment_count FROM social.post_stats WHERE post_id = $1", p.ID); n != 2 {
		t.Fatalf("前提：申請之前留言數 %d", n)
	}
	must(t, f.buyers.BeginDeletion(ctx, b.BuyerID))
	if n := f.scalar(t, "SELECT count(*) FROM social.inactive_authors WHERE buyer_id = $1", b.BuyerID); n != 1 {
		t.Fatalf("申請的 transaction 內要記下複本：%d", n)
	}
	if n := f.scalar(t, "SELECT comment_count FROM social.post_stats WHERE post_id = $1", p.ID); n != 0 {
		t.Fatalf("申請之後、job 之前，留言數 %d，預期 0（訂閱者在同一個 transaction 重新求值）", n)
	}
	if n := f.scalar(t, "SELECT count(*) FROM social.comments WHERE actor_id = $1 AND counted", b.BuyerID); n != 0 {
		t.Fatalf("申請之後旗標都要是假：%d", n)
	}
	if n := f.scalar(t, "SELECT social.reevaluate_comments(ARRAY(SELECT id FROM social.comments WHERE actor_id = $1))", b.BuyerID); n != 0 {
		t.Fatalf("再求值一次沒有東西改（冪等）：%d", n)
	}
	must(t, f.module.PurgeBuyerContent(ctx, b.BuyerID))
	f.assertStatsMatchTheDataset(t, "清除之後")
}

func TestPurgeCorrectsTheReplyCountOfTheParentComment(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	p := f.publishedPost(t, storeID, "貼文")
	b := f.newBuyer(t)
	top := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asStore(t, storeID), social.CommentInput{PostID: p.ID, Body: "店家的留言"}))
	f.exec(t, `INSERT INTO social.comments (id, post_id, parent_id, reply_to_id, actor_kind, actor_id, body, created_at, updated_at)
		VALUES ($1, $2, $3, $3, 'BUYER', $4, '買家的回覆', now(), now())`, uuidNew(), p.ID, top.ID, b.BuyerID)
	if n := f.scalar(t, "SELECT reply_count FROM social.comment_stats WHERE comment_id = $1", top.ID); n != 1 {
		t.Fatalf("前提：回覆數 %d", n)
	}
	must(t, f.buyers.BeginDeletion(ctx, b.BuyerID))
	must(t, f.module.PurgeBuyerContent(ctx, b.BuyerID))
	if n := f.scalar(t, "SELECT reply_count FROM social.comment_stats WHERE comment_id = $1", top.ID); n != 0 {
		t.Fatalf("清除之後父留言的回覆數 %d，預期 0", n)
	}
	f.assertStatsMatchTheDataset(t, "清除之後")
}

func TestPurgeJobsAreUniquePerSubject(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	client, err := jobs.NewInsertOnly(f.db)
	must(t, err)
	count := func(kind string) int64 {
		return f.scalar(t, "SELECT count(*) FROM river.river_job WHERE kind = $1", kind)
	}
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		for _, id := range []int64{7, 7, 8} {
			if err := purge.EnqueueBuyer(ctx, client, id); err != nil {
				return err
			}
		}
		for _, id := range []int64{3, 3, 3, 4} {
			if err := purge.EnqueueStore(ctx, client, id); err != nil {
				return err
			}
		}
		return nil
	}))
	if n := count("social.purge_buyer_content"); n != 2 {
		t.Fatalf("買家 7 排兩次、買家 8 一次，要 2 個 job：%d", n)
	}
	if n := count("social.purge_store_content"); n != 2 {
		t.Fatalf("店家 3 排三次、店家 4 一次，要 2 個 job：%d", n)
	}
	f.exec(t, "UPDATE river.river_job SET state = 'running', attempted_at = now(), attempt = 1, attempted_by = ARRAY['w'] WHERE kind = 'social.purge_buyer_content' AND args->>'buyer_id' = '7'")
	must(t, f.db.InTx(ctx, func(ctx context.Context) error { return purge.EnqueueBuyer(ctx, client, 7) }))
	if n := count("social.purge_buyer_content"); n != 2 {
		t.Fatalf("執行中的 job 也算重複：%d", n)
	}
	f.exec(t, "UPDATE river.river_job SET state = 'completed', finalized_at = now() WHERE kind = 'social.purge_buyer_content' AND args->>'buyer_id' = '7'")
	must(t, f.db.InTx(ctx, func(ctx context.Context) error { return purge.EnqueueBuyer(ctx, client, 7) }))
	if n := count("social.purge_buyer_content"); n != 3 {
		t.Fatalf("已完成的不算重複，之後的申請要再排一個：%d", n)
	}
}

func TestReplyToStaysInTheThread(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	st := f.asStore(t, storeID)
	p := f.publishedPost(t, storeID, "貼文")
	a := mustV[social.Comment](t)(f.module.CreateComment(ctx, st, social.CommentInput{PostID: p.ID, Body: "串 A"}))
	bTop := mustV[social.Comment](t)(f.module.CreateComment(ctx, st, social.CommentInput{PostID: p.ID, Body: "串 B"}))
	a1 := mustV[social.Comment](t)(f.module.CreateComment(ctx, st, social.CommentInput{PostID: p.ID, Body: "A 的回覆", ParentID: &a.ID}))
	b1 := mustV[social.Comment](t)(f.module.CreateComment(ctx, st, social.CommentInput{PostID: p.ID, Body: "B 的回覆", ParentID: &bTop.ID}))
	if _, err := f.module.CreateComment(ctx, st, social.CommentInput{PostID: p.ID, Body: "x", ParentID: &a.ID, ReplyToID: &b1.ID}); kindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("reply_to 在另一串（回覆）：%v", err)
	}
	if _, err := f.module.CreateComment(ctx, st, social.CommentInput{PostID: p.ID, Body: "x", ParentID: &a.ID, ReplyToID: &bTop.ID}); kindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("reply_to 是另一串的頂層：%v", err)
	}
	for _, rt := range []*uuidT{&a.ID, &a1.ID} {
		got, err := f.module.CreateComment(ctx, st, social.CommentInput{PostID: p.ID, Body: "同一串", ParentID: &a.ID, ReplyToID: rt})
		if err != nil || got.ReplyToID == nil || *got.ReplyToID != *rt {
			t.Fatalf("同一串可以：%+v %v", got, err)
		}
	}
	if _, err := f.module.CreateComment(ctx, st, social.CommentInput{PostID: p.ID, Body: "x", ParentID: &a1.ID, ReplyToID: &b1.ID}); kindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("parent 壓平之後 reply_to 仍在另一串：%v", err)
	}
	ins := func(table, container string, containerID, parent, replyTo any) error {
		_, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO social.`+table+` (id, `+container+`, parent_id, reply_to_id, actor_kind, actor_id, body, created_at, updated_at)
			VALUES ($1, $2, $3, $4, 'STORE', 1, 'x', now(), now())`, uuidNew(), containerID, parent, replyTo)
		return err
	}
	if err := ins("comments", "post_id", p.ID, a.ID, b1.ID); err == nil || !strings.Contains(err.Error(), "comments_reply_to_fk") {
		t.Fatalf("DB 要拒絕另一串的 reply_to：%v", err)
	}
	if err := ins("comments", "post_id", p.ID, a.ID, a1.ID); err != nil {
		t.Fatalf("DB：同一串可以：%v", err)
	}

	f1 := mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, st, social.ForumInput{StoreID: storeID, Body: "討論 A"}))
	f2 := mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, st, social.ForumInput{StoreID: storeID, Body: "討論 B"}))
	f1r := mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, st, social.ForumInput{StoreID: storeID, Body: "A 的回覆", ParentID: &f1.ID}))
	f2r := mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, st, social.ForumInput{StoreID: storeID, Body: "B 的回覆", ParentID: &f2.ID}))
	if _, err := f.module.CreateForumEntry(ctx, st, social.ForumInput{StoreID: storeID, Body: "x", ParentID: &f1.ID, ReplyToID: &f2r.ID}); kindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("討論區 reply_to 在另一串：%v", err)
	}
	if _, err := f.module.CreateForumEntry(ctx, st, social.ForumInput{StoreID: storeID, Body: "同一串", ParentID: &f1.ID, ReplyToID: &f1r.ID}); err != nil {
		t.Fatalf("討論區同一串可以：%v", err)
	}
	if err := ins("forum_entries", "store_id", storeID, f1.ID, f2r.ID); err == nil || !strings.Contains(err.Error(), "forum_entries_reply_to_fk") {
		t.Fatalf("DB 要拒絕另一串的 reply_to（討論區）：%v", err)
	}
}

func TestModerationReasonsAreTrimmed(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	p := f.publishedPost(t, storeID, "貼文")
	b := f.newBuyer(t)
	cm := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(b), social.CommentInput{PostID: p.ID, Body: "留言"}))
	target := social.Target{Kind: social.TargetComment, ID: cm.ID}
	h := mustV[social.Hide](t)(f.module.Hide(ctx, social.HideInput{Target: target, Category: "SPAM", AdminID: 1, Text: "  廣告  ", SourceRef: " case-1\t"}))
	if h.Text != "廣告" || h.SourceRef != "case-1" {
		t.Fatalf("隱藏的理由與來源要去頭尾空白：%+v", h)
	}
	if _, err := f.module.Restore(ctx, social.RestoreInput{Target: target, AdminID: 1, Reason: " \t　"}); kindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("只有空白的還原原因：%v", err)
	}
	r := mustV[social.Hide](t)(f.module.Restore(ctx, social.RestoreInput{Target: target, AdminID: 1, Reason: " 誤判 "}))
	if f.scalar(t, "SELECT count(*) FROM social.hides WHERE id = $1 AND restore_reason = '誤判'", r.ID) != 1 {
		t.Fatal("還原的原因要去頭尾空白")
	}
	s := mustV[social.Sanction](t)(f.module.Warn(ctx, social.WarnInput{BuyerID: b.BuyerID, Category: "SPAM", AdminID: 1, Text: " 警告 ", SourceRef: "  "}))
	if s.Text != "警告" || s.SourceRef != "" {
		t.Fatalf("警告：%+v", s)
	}
}

func TestBatchRecountDoesNotOverwriteAConcurrentWrite(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		write func(f *fixture, ctx context.Context, postID uuid.UUID, buyerID int64) error
	}{
		{"讚", func(f *fixture, ctx context.Context, postID uuid.UUID, buyerID int64) error {
			_, err := f.module.LikePost(ctx, buyerID, postID)
			return err
		}},
		{"留言", func(f *fixture, ctx context.Context, postID uuid.UUID, buyerID int64) error {
			_, err := f.module.CreateComment(ctx, social.Caller{BuyerID: buyerID}, social.CommentInput{PostID: postID, Body: "並行的留言"})
			return err
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			f := setup(t)
			storeID, _ := f.exposableStore(t)
			p := f.publishedPost(t, storeID, "貼文")
			b := f.newBuyer(t)
			f.exec(t, "UPDATE social.post_stats SET like_count = 5, comment_count = 5 WHERE post_id = $1", p.ID)
			holdErr, opErr := f.race(t, func() error { _, err := f.module.RecountAll(context.Background()); return err },
				func(ctx context.Context, r *racer) error {
					if err := c.write(f, ctx, p.ID, b.BuyerID); err != nil {
						return err
					}
					r.Start()
					r.Settled()
					return nil
				})
			must(t, holdErr)
			must(t, opErr)
			got := mustV[social.Post](t)(f.module.PublicPost(ctx, social.Caller{}, p.ID))
			if got.Stats.Likes+got.Stats.Comments != 1 {
				t.Fatalf("並行的寫入被重算蓋掉了：%+v", got.Stats)
			}
			f.assertStatsMatchTheDataset(t, "批次重算與並行的"+c.name)
		})
	}
}

func TestEditLocksTheBuyerBeforeTheContentRow(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"留言", "討論區留言"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			f := setup(t)
			storeID, _ := f.exposableStore(t)
			p := f.publishedPost(t, storeID, "貼文")
			b := f.newBuyer(t)
			var op func() error
			var contentTable string
			var id uuid.UUID
			if kind == "留言" {
				cm := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(b), social.CommentInput{PostID: p.ID, Body: "原文"}))
				id, contentTable = cm.ID, "social.comments"
				op = func() error {
					_, err := f.module.UpdateComment(context.Background(), f.asBuyer(b), cm.ID, 1, "改過")
					return err
				}
			} else {
				e := mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, f.asBuyer(b), social.ForumInput{StoreID: storeID, Body: "原文"}))
				id, contentTable = e.ID, "social.forum_entries"
				op = func() error {
					_, err := f.module.UpdateForumEntry(context.Background(), f.asBuyer(b), e.ID, 1, "改過")
					return err
				}
			}
			holdErr, opErr := f.race(t, op, func(ctx context.Context, r *racer) error {
				if _, err := f.db.Conn(ctx).Exec(ctx, "SELECT 1 FROM buyer.buyers WHERE buyer_id = $1 FOR UPDATE", b.BuyerID); err != nil {
					return err
				}
				r.Start()
				r.Settled()
				if r.Finished() {
					t.Error("編輯沒有被買家列的排他鎖擋住")
					return nil
				}
				if err := f.db.InTx(context.Background(), func(ctx context.Context) error {
					_, err := f.db.Conn(ctx).Exec(ctx, "SELECT 1 FROM "+contentTable+" WHERE id = $1 FOR UPDATE NOWAIT", id)
					return err
				}); err != nil {
					t.Errorf("編輯卡在買家列時已握住內容列（鎖順序反了）：%v", err)
				}
				return nil
			})
			must(t, holdErr)
			must(t, opErr)
		})
	}
}

func TestRecountSumsTheStoredFlagsWhenABuyerLeavesBetweenTheTwoSteps(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	empty := f.publishedPost(t, storeID, "沒有留言的貼文")
	p := f.publishedPost(t, storeID, "貼文")
	if empty.ID.Compare(p.ID) >= 0 {
		t.Fatalf("前提：沒有留言的貼文的 ID 要排在前面（%s %s）", empty.ID, p.ID)
	}
	b := f.newBuyer(t)
	mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(b), social.CommentInput{PostID: p.ID, Body: "留言一"}))
	mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(b), social.CommentInput{PostID: p.ID, Body: "留言二"}))
	var rep social.RecountReport
	holdErr, opErr := f.race(t, func() error {
		var err error
		rep, err = f.module.RecountAll(context.Background())
		return err
	}, func(ctx context.Context, r *racer) error {
		if _, err := f.db.Conn(ctx).Exec(ctx, "SELECT 1 FROM social.post_stats WHERE post_id = $1 FOR UPDATE", empty.ID); err != nil {
			return err
		}
		r.Start()
		r.Settled()
		if r.Finished() {
			t.Error("重算的第二步沒有卡在 stats 鎖上")
			return nil
		}
		return f.buyers.BeginDeletion(ctx, b.BuyerID)
	})
	must(t, holdErr)
	must(t, opErr)
	if rep.Drifted != 0 {
		t.Fatalf("申請在同一個 transaction 改好旗標與計數，重算（旗標的加總）不該發現漂移：%+v", rep.Drifts)
	}
	if n := f.scalar(t, "SELECT comment_count FROM social.post_stats WHERE post_id = $1", p.ID); n != 0 {
		t.Fatalf("重算之後留言數 %d，預期 0", n)
	}
	must(t, f.module.PurgeBuyerContent(ctx, b.BuyerID))
	f.assertStatsMatchTheDataset(t, "重算與刪帳交錯之後")
}

func TestMarkAuthorInactiveLocksStatsInTheSameOrderAsTheTriggers(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	p := f.publishedPost(t, storeID, "貼文")
	b := f.newBuyer(t)
	top := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asStore(t, storeID), social.CommentInput{PostID: p.ID, Body: "店家的留言"}))
	f.exec(t, `INSERT INTO social.comments (id, post_id, parent_id, reply_to_id, actor_kind, actor_id, body, created_at, updated_at)
		VALUES ($1, $2, $3, $3, 'BUYER', $4, '買家的回覆', now(), now())`, uuidNew(), p.ID, top.ID, b.BuyerID)
	holdErr, opErr := f.race(t, func() error { return f.buyers.BeginDeletion(context.Background(), b.BuyerID) },
		func(ctx context.Context, r *racer) error {
			conn := f.db.Conn(ctx)
			if _, err := conn.Exec(ctx, "SELECT 1 FROM social.post_stats WHERE post_id = $1 FOR UPDATE", p.ID); err != nil {
				return err
			}
			r.Start()
			r.Settled()
			_, err := conn.Exec(ctx, "SELECT 1 FROM social.comment_stats WHERE comment_id = $1 FOR UPDATE", top.ID)
			return err
		})
	must(t, holdErr)
	must(t, opErr)
	f.assertStatsMatchTheDataset(t, "鎖順序")
}
