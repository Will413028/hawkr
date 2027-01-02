//go:build integration

package social_test

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
)

type repostWorld struct {
	*fixture
	td      takedowns
	tt      *testing.T
	storeID ids.StoreID
	source  social.Post
	hash    pdq.Hash
}

const repostBody = "限量手作陶杯 現貨"

func newRepostWorld(t *testing.T) *repostWorld {
	t.Helper()
	f := setup(t)
	f.exec(t, `INSERT INTO bizcalendar.days (day, holiday, note)
SELECT d::date, EXTRACT(ISODOW FROM d)::int IN (6, 7), ''
FROM generate_series(date_trunc('year', $1::date)::date, (date_trunc('year', $1::date) + interval '2 years - 1 day')::date, '1 day'::interval) AS d
ON CONFLICT (day) DO NOTHING`, f.clock())
	w := &repostWorld{fixture: f, td: f.takedowns(t), tt: t}
	w.storeID, _ = f.exposableStore(t)
	for i := range w.hash {
		w.hash[i] = byte(i * 37)
	}
	w.source = f.publishedPost(t, w.storeID, repostBody, "organic")
	w.setPDQ(w.source.ID, w.hash, 90)
	measureID := w.td.create(t, w.storeID, ref(contentkind.Post, w.source.ID))
	f.registerPostImages(t, w.storeID, measureID, w.source.ID)
	return w
}

func (w *repostWorld) setPDQ(postID uuid.UUID, hash pdq.Hash, quality int16) {
	w.t().Helper()
	w.exec(w.t(), `UPDATE media.assets SET pdq_hash = $2, pdq_quality = $3 WHERE id = $1`, w.postAsset(w.t(), postID), hash[:], quality)
}

func (w *repostWorld) t() *testing.T { return w.tt }

func (w *repostWorld) near(bits int) pdq.Hash {
	h := w.hash
	for i := 0; i < bits; i++ {
		h[i/8] ^= 1 << (i % 8)
	}
	return h
}

func (w *repostWorld) repost(hash pdq.Hash) social.Post {
	t := w.t()
	t.Helper()
	p := w.publishedPost(t, w.storeID, repostBody, "organic")
	w.setPDQ(p.ID, hash, 80)
	return p
}

func (w *repostWorld) openReview(postID uuid.UUID) (reviewID ids.MatchReviewID, snapshotID uuid.UUID) {
	t := w.t()
	t.Helper()
	ctx := context.Background()
	hit, err := w.module.MatchContent(ctx, contentkind.ContentRef{Kind: contentkind.Post, ID: postID}, ids.MeasureID{})
	must(t, err)
	if !hit.Found {
		t.Fatalf("重刊貼文 %s 沒有比中來源", postID)
	}
	reviewID = ids.New[ids.MatchReviewID](uuid.NewV7)
	must(t, w.db.InTx(ctx, func(ctx context.Context) error {
		evidence, current, err := w.module.FreezeMatched(ctx, contentkind.ContentRef{Kind: contentkind.Post, ID: postID}, hit.Identity)
		if err != nil {
			return err
		}
		if !current {
			return errors.New("比中的內容已不是目前版本")
		}
		snapshotID = evidence.SnapshotID
		content := ref(contentkind.Post, postID)
		return w.module.OpenMatchReview(ctx, contentaction.ReviewOpening{
			ReviewID: reviewID, StoreID: w.storeID, Content: content,
			EvidenceSnapshots: map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef{content: evidence},
		})
	}))
	return reviewID, snapshotID
}

func (w *repostWorld) release(reviewID ids.MatchReviewID, snapshotID, postID uuid.UUID) {
	w.t().Helper()
	must(w.t(), w.db.InTx(context.Background(), func(ctx context.Context) error {
		return w.module.CloseMatchReview(ctx, contentaction.ReviewClosing{
			ReviewID: reviewID, StoreID: w.storeID, Content: ref(contentkind.Post, postID), ContentAllowed: true,
			EvidenceRef: &contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerSocial, SnapshotID: snapshotID},
		})
	}))
}

func (w *repostWorld) changes(postID uuid.UUID) int {
	w.events.mu.Lock()
	defer w.events.mu.Unlock()
	n := 0
	for _, id := range w.events.changed {
		if id == postID {
			n++
		}
	}
	return n
}

func (w *repostWorld) mine(id uuid.UUID) social.Post {
	w.t().Helper()
	return mustV[social.Post](w.t())(w.module.MyPost(context.Background(), w.store(w.t(), w.storeID), id))
}

func (w *repostWorld) unpublished(id uuid.UUID) social.Post {
	w.t().Helper()
	return mustV[social.Post](w.t())(w.module.UnpublishPost(context.Background(), w.store(w.t(), w.storeID), id, w.mine(id).Version, nil))
}

func TestPublishingWritesPublishContentChanged(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	st := w.store(t, w.storeID)
	ctx := context.Background()
	draft := mustV[social.Post](t)(w.module.CreatePost(ctx, st, social.CreatePostInput{Body: "草稿", ImageToken: uuid.NewV7().String()}, nil))
	if got := w.changes(draft.ID); got != 0 {
		t.Fatalf("草稿排了內容事件：%d", got)
	}
	body := "草稿改內文"
	draft = mustV[social.Post](t)(w.module.UpdatePost(ctx, st, social.UpdatePostInput{PostID: draft.ID, Version: draft.Version, Body: &body}, nil))
	if got := w.changes(draft.ID); got != 0 {
		t.Fatalf("草稿編輯排了內容事件：%d", got)
	}
	draft = mustV[social.Post](t)(w.module.PublishPost(ctx, st, draft.ID, draft.Version, nil))
	if got := w.changes(draft.ID); got != 1 {
		t.Fatalf("發布後內容事件 = %d，預期 1", got)
	}
	tags := []string{"organic", "new"}
	draft = mustV[social.Post](t)(w.module.UpdatePost(ctx, st, social.UpdatePostInput{PostID: draft.ID, Version: draft.Version, Hashtags: &tags}, nil))
	if got := w.changes(draft.ID); got != 1 {
		t.Fatalf("只改標籤的編輯排了內容事件：%d", got)
	}
	body = "發布後改內文"
	draft = mustV[social.Post](t)(w.module.UpdatePost(ctx, st, social.UpdatePostInput{PostID: draft.ID, Version: draft.Version, Body: &body}, nil))
	if got := w.changes(draft.ID); got != 2 {
		t.Fatalf("改內文後內容事件 = %d，預期 2", got)
	}
	draft = mustV[social.Post](t)(w.module.UpdatePost(ctx, st, social.UpdatePostInput{PostID: draft.ID, Version: draft.Version, ImageToken: uuid.NewV7().String()}, nil))
	if got := w.changes(draft.ID); got != 3 {
		t.Fatalf("換圖後內容事件 = %d，預期 3", got)
	}
	direct := w.publishedPost(t, w.storeID, "直接發布")
	if got := w.changes(direct.ID); got != 1 {
		t.Fatalf("建立即發布的內容事件 = %d，預期 1", got)
	}
}

func TestAnOpenReviewLeavesThePostPublicAndPublishable(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	p := w.repost(w.near(24))
	w.openReview(p.ID)
	if !w.publiclyReadable(p.ID) {
		t.Fatal("待審中的貼文讀不到，預期照常公開")
	}
	down := w.unpublished(p.ID)
	st := w.store(t, w.storeID)
	mustV[social.Post](t)(w.module.PublishPost(context.Background(), st, p.ID, down.Version, nil))
	if !w.publiclyReadable(p.ID) {
		t.Fatal("有待審時重新發布後讀不到")
	}
}

func (w *repostWorld) publiclyReadable(id uuid.UUID) bool {
	w.t().Helper()
	readable := mustV[map[uuid.UUID]bool](w.t())(w.module.PubliclyReadablePosts(context.Background(), []uuid.UUID{id}))
	return readable[id]
}

func (w *repostWorld) publishWith(hash pdq.Hash) social.Post {
	t := w.t()
	t.Helper()
	ctx := context.Background()
	st := w.store(t, w.storeID)
	draft := mustV[social.Post](t)(w.module.CreatePost(ctx, st, social.CreatePostInput{Body: repostBody, ImageToken: uuid.NewV7().String()}, nil))
	w.setPDQ(draft.ID, hash, 80)
	return mustV[social.Post](t)(w.module.PublishPost(ctx, st, draft.ID, draft.Version, nil))
}

func TestHighConfidencePostIsHeldUntilTheSameContentIsReleased(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	ctx := context.Background()
	held := w.publishWith(w.near(2))
	if w.publiclyReadable(held.ID) {
		t.Fatal("高信心重刊的貼文在背景工作前就讀得到")
	}
	hit, err := w.module.MatchContent(ctx, contentkind.ContentRef{Kind: contentkind.Post, ID: held.ID}, ids.MeasureID{})
	must(t, err)
	must(t, w.module.ReleaseHold(ctx, contentkind.ContentRef{Kind: contentkind.Post, ID: held.ID}, "another identity"))
	if w.publiclyReadable(held.ID) {
		t.Fatal("識別值不同的解除放行了扣住的貼文")
	}
	must(t, w.module.ReleaseHold(ctx, contentkind.ContentRef{Kind: contentkind.Post, ID: held.ID}, hit.Identity))
	if !w.publiclyReadable(held.ID) {
		t.Fatal("識別值相同的解除沒有放行貼文")
	}
	low := w.publishWith(w.near(24))
	if !w.publiclyReadable(low.ID) {
		t.Fatal("低信心的貼文被扣住")
	}
}

func TestOpenedReviewHoldsItsSnapshotAgainstCleanup(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	p := w.repost(w.near(24))
	reviewID, snapshotID := w.openReview(p.ID)
	if got := w.scalar(t, `SELECT count(*) FROM preservation.holds WHERE owner_module = 'social' AND subject_id = ($1::uuid)::text AND holder_kind = 'MATCH_REVIEW' AND holder_id = $2 AND until IS NULL`, snapshotID, reviewID); got != 1 {
		t.Fatalf("待審快照沒有在同一個交易帶著自己的 MATCH_REVIEW 保全：%d", got)
	}
	w.exec(t, `UPDATE social.evidence_snapshots SET created_at = created_at - interval '48 hours' WHERE content_id = $1`, p.ID)
	_, err := w.module.CleanupEvidence(context.Background())
	must(t, err)
	if got := w.scalar(t, `SELECT count(*) FROM social.evidence_snapshots WHERE id = $1`, snapshotID); got != 1 {
		t.Fatalf("有 MATCH_REVIEW 保全的快照被清掉：剩 %d", got)
	}
	requestsBefore := w.scalar(t, `SELECT count(*) FROM media.asset_deletion_requests`)
	w.exec(t, `DELETE FROM preservation.holds WHERE owner_module = 'social' AND subject_id = ($1::uuid)::text`, snapshotID)
	_, err = w.module.CleanupEvidence(context.Background())
	must(t, err)
	if got := w.scalar(t, `SELECT count(*) FROM social.evidence_snapshots WHERE id = $1`, snapshotID); got != 0 {
		t.Fatalf("保全放掉後快照沒被清掉：剩 %d", got)
	}
	if got := w.scalar(t, `SELECT count(*) FROM media.asset_deletion_requests`); got <= requestsBefore {
		t.Fatalf("清掉快照時沒有對 SECURE 副本請求刪除：%d → %d", requestsBefore, got)
	}
}

func TestClosingAReviewPublishesContentChangedOnlyWhenThePostDiffers(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	unchanged := w.repost(w.near(24))
	reviewID, snapshotID := w.openReview(unchanged.ID)
	before := w.changes(unchanged.ID)
	w.release(reviewID, snapshotID, unchanged.ID)
	if got := w.changes(unchanged.ID) - before; got != 0 {
		t.Fatalf("內容沒改的放行發了 %d 個內容變更事件", got)
	}

	edited := w.repost(w.near(24))
	reviewID, snapshotID = w.openReview(edited.ID)
	w.exec(t, `UPDATE social.posts SET body = $2 WHERE id = $1`, edited.ID, repostBody+" 改")
	before = w.changes(edited.ID)
	w.release(reviewID, snapshotID, edited.ID)
	if got := w.changes(edited.ID) - before; got != 1 {
		t.Fatalf("改過內容的放行發了 %d 個內容變更事件", got)
	}
}

func TestClosingAReviewWithoutAReadableSnapshotTreatsThePostAsChanged(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	p := w.repost(w.near(24))
	for name, snapshot := range map[string]*contentkind.EvidenceSnapshotRef{
		"沒有快照參照": nil,
		"快照列不存在": {OwnerKind: contentkind.EvidenceOwnerSocial, SnapshotID: uuid.NewV7()},
	} {
		before := w.changes(p.ID)
		must(t, w.db.InTx(context.Background(), func(ctx context.Context) error {
			return w.module.CloseMatchReview(ctx, contentaction.ReviewClosing{
				ReviewID: ids.New[ids.MatchReviewID](uuid.NewV7), StoreID: w.storeID, Content: ref(contentkind.Post, p.ID), EvidenceRef: snapshot, ContentAllowed: true,
			})
		}))
		if got := w.changes(p.ID) - before; got != 1 {
			t.Fatalf("%s：發了 %d 個內容變更事件，預期 1", name, got)
		}
	}
}
