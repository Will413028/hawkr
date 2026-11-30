//go:build integration

package social_test

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

func (f *fixture) retainUntil(t *testing.T, measureID uuid.UUID, kind string) *time.Time {
	t.Helper()
	var got *time.Time
	must(t, f.db.Conn(context.Background()).QueryRow(context.Background(),
		"SELECT retain_until FROM social.evidence_snapshots WHERE source = 'MEASURE' AND source_id = $1 AND content_kind = $2", measureID, kind).Scan(&got))
	return got
}

func (f *fixture) snapshotBodies(t *testing.T, measureID uuid.UUID) map[string]string {
	t.Helper()
	rows := mustV[[]social.EvidenceSnapshot](t)(f.module.EvidenceSnapshots(context.Background(), social.EvidenceSourceMeasure, []uuid.UUID{measureID}))
	out := map[string]string{}
	for _, r := range rows {
		out[string(r.Kind)] = r.Content.Body
	}
	return out
}

func TestSocialTakedownSnapshotWrittenByOwnerInMeasureTransaction(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	td := f.takedowns(t)
	w := f.takedownWorld(t)
	refs := []seller.ContentRef{ref(seller.ContentPost, w.post.ID), ref(seller.ContentComment, w.comment.ID), ref(seller.ContentForumEntry, w.entry.ID)}

	errRollback := context.Canceled
	err := f.db.InTx(ctx, func(ctx context.Context) error {
		if _, err := f.sellerMod.CreateMeasureInTx(ctx, td.input(t, w.storeID, refs)); err != nil {
			return err
		}
		if n := f.scalar(t, "SELECT count(*) FROM social.evidence_snapshots"); n != 0 {
			t.Errorf("未提交的 transaction 之外不該看到快照：%d", n)
		}
		return errRollback
	})
	if !errors.Is(err, errRollback) {
		t.Fatal(err)
	}
	if n := f.scalar(t, "SELECT count(*) FROM social.evidence_snapshots"); n != 0 {
		t.Fatalf("措施回滾時快照跟著回滾：%d", n)
	}

	id := td.create(t, w.storeID, refs...)
	got := f.snapshotBodies(t, id)
	if len(got) != 3 || got["POST"] != "會被下架的貼文" || got["COMMENT"] != "會被下架的留言" || got["FORUM_ENTRY"] != "會被下架的討論" {
		t.Fatalf("措施提交後三則內容的快照都在：%v", got)
	}
	for _, kind := range []string{"POST", "COMMENT", "FORUM_ENTRY"} {
		if f.retainUntil(t, id, kind) != nil {
			t.Errorf("%s：措施生效中的快照保全中，沒有 retain_until", kind)
		}
	}
	if n := f.scalar(t, "SELECT count(*) FROM seller.measure_contents WHERE measure_id = $1 AND case_snapshot_id IS NULL", id); n != 3 {
		t.Fatalf("措施只存對象：%d", n)
	}
}

func TestSocialSnapshotSurvivesAuthorEdit(t *testing.T) {
	t.Parallel()
	f := setup(t)
	td := f.takedowns(t)
	w := f.takedownWorld(t)
	refs := []seller.ContentRef{ref(seller.ContentPost, w.post.ID), ref(seller.ContentComment, w.comment.ID)}
	id := td.create(t, w.storeID, refs...)

	f.exec(t, "UPDATE social.posts SET body = '作者改過的貼文' WHERE id = $1", w.post.ID)
	f.exec(t, "UPDATE social.comments SET body = '作者改過的留言' WHERE id = $1", w.comment.ID)
	got := f.snapshotBodies(t, id)
	if got["POST"] != "會被下架的貼文" || got["COMMENT"] != "會被下架的留言" {
		t.Fatalf("快照是措施當下的版本，不隨作者編輯改變：%v", got)
	}
}

func TestOwnerPurgeSkipsHeldSnapshot(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	td := f.takedowns(t)
	w := f.takedownWorld(t)
	held := td.create(t, w.storeID, ref(seller.ContentPost, w.post.ID))

	must(t, f.module.PurgeStoreContent(ctx, w.storeID))
	if n := f.scalar(t, "SELECT count(*) FROM social.evidence_snapshots WHERE source_id = $1", held); n != 1 {
		t.Fatalf("保全中的快照不被店家清除刪掉：%d", n)
	}

	td.revoke(t, w.storeID, held, ref(seller.ContentPost, w.post.ID))
	must(t, f.module.PurgeStoreContent(ctx, w.storeID))
	if n := f.scalar(t, "SELECT count(*) FROM social.evidence_snapshots WHERE source_id = $1", held); n != 1 {
		t.Fatalf("撤銷後仍在申覆期內，快照不被清除刪掉：%d", n)
	}

	f.advance(retention.Period(retention.Appeal) + time.Hour)
	must(t, f.module.PurgeStoreContent(ctx, w.storeID))
	if n := f.scalar(t, "SELECT count(*) FROM social.evidence_snapshots WHERE source_id = $1", held); n != 0 {
		t.Fatalf("保存期限過了、不再保全的快照由清除刪掉：%d", n)
	}
}

func TestRetentionUsesLatestApplicableReason(t *testing.T) {
	t.Parallel()
	f := setup(t)
	td := f.takedowns(t)
	w := f.takedownWorld(t)
	first := td.create(t, w.storeID, ref(seller.ContentPost, w.post.ID))
	second := td.create(t, w.storeID, ref(seller.ContentComment, w.comment.ID))

	later := f.clock().Add(2 * retention.Period(retention.Appeal))
	f.exec(t, "UPDATE social.evidence_snapshots SET retain_until = $2 WHERE source_id = $1", second, later)

	f.advance(time.Hour)
	revokedAt := f.clock()
	td.revoke(t, w.storeID, first, ref(seller.ContentPost, w.post.ID))
	td.revoke(t, w.storeID, second, ref(seller.ContentComment, w.comment.ID))

	appeal, _ := retention.Until(retention.Applicable{Reason: retention.Appeal, From: revokedAt})
	if got := f.retainUntil(t, first, "POST"); got == nil || !got.Equal(appeal.Truncate(time.Microsecond)) {
		t.Fatalf("只有申覆期：撤銷時間加申覆期 %s，實際 %v", appeal, got)
	}
	if got := f.retainUntil(t, second, "COMMENT"); got == nil || !got.Equal(later.Truncate(time.Microsecond)) {
		t.Fatalf("另一個理由的日期更晚時取更晚的 %s，實際 %v", later, got)
	}
}

func TestRetiredStoreHeldSnapshotGetsClosureRetention(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	td := f.takedowns(t)
	w := f.takedownWorld(t)
	held := td.create(t, w.storeID, ref(seller.ContentPost, w.post.ID))
	unchanged := td.create(t, w.storeID, ref(seller.ContentComment, w.comment.ID))
	later := f.clock().Add(2 * retention.Period(retention.StoreClosure))
	f.exec(t, "UPDATE social.evidence_snapshots SET retain_until = $2 WHERE source_id = $1", unchanged, later)
	at := f.clock()
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		return f.module.OnStoreRetired(ctx, seller.StoreRetired{StoreID: w.storeID, OccurredAt: at})
	}))
	want := at.Add(retention.Period(retention.StoreClosure))
	if got := f.retainUntil(t, held, "POST"); got == nil || !got.Equal(want.Truncate(time.Microsecond)) {
		t.Fatalf("保全中的 owner 快照應於退場保留至 %s，實際 %v", want, got)
	}
	if got := f.retainUntil(t, unchanged, "COMMENT"); got == nil || !got.Equal(later.Truncate(time.Microsecond)) {
		t.Fatalf("已有期限的快照應維持 %s，實際 %v", later, got)
	}
}

func TestFreezeEvidenceForReportRunsInTheCallersTransaction(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	w := f.takedownWorld(t)
	reportID := uuid.NewV7()
	freeze := func(ctx context.Context) error {
		return f.module.FreezeEvidence(ctx, social.EvidenceFreezeInput{
			Source: social.EvidenceSourceReport, SourceID: reportID, AccountID: 1, CapturedAt: f.clock(),
			Refs: []social.EvidenceRef{{Kind: "POST", ID: w.post.ID}},
		})
	}
	errRollback := context.Canceled
	if err := f.db.InTx(ctx, func(ctx context.Context) error {
		if err := freeze(ctx); err != nil {
			return err
		}
		return errRollback
	}); !errors.Is(err, errRollback) {
		t.Fatal(err)
	}
	if n := f.scalar(t, "SELECT count(*) FROM social.evidence_snapshots WHERE source = 'REPORT'"); n != 0 {
		t.Fatalf("呼叫方回滾時快照跟著回滾：%d", n)
	}
	must(t, f.db.InTx(ctx, freeze))
	must(t, f.db.InTx(ctx, freeze))
	if n := f.scalar(t, "SELECT count(*) FROM social.evidence_snapshots WHERE source = 'REPORT' AND source_id = $1", reportID); n != 1 {
		t.Fatalf("同一個來源重複凍結只有一份：%d", n)
	}
	if err := freeze(ctx); err == nil {
		t.Fatal("沒有呼叫方的 transaction 必須失敗")
	}
}

func TestEvidenceExcerptsReturnsPrefixAndImageCount(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	td := f.takedowns(t)
	w := f.takedownWorld(t)
	id := td.create(t, w.storeID, ref(seller.ContentPost, w.post.ID))
	if _, err := f.db.Conn(ctx).Exec(ctx, "UPDATE social.evidence_snapshots SET content = jsonb_set(jsonb_set(content, '{body}', to_jsonb($1::text)), '{images}', '[{}]'::jsonb) WHERE source_id=$2::uuid", "abcdef", id.String()); err != nil {
		t.Fatal(err)
	}
	rows := mustV[[]social.EvidenceExcerpt](t)(f.module.EvidenceExcerpts(ctx, social.EvidenceSourceMeasure, []uuid.UUID{id}, 3))
	if len(rows) != 1 || rows[0].Excerpt != "abc" || len([]rune(rows[0].Excerpt)) != 3 || rows[0].ImageCount != 1 || rows[0].PostID != w.post.ID {
		t.Fatalf("excerpts=%+v", rows)
	}
}
