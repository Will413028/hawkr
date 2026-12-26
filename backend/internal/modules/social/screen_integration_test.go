//go:build integration

package social_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/screen"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch/pdq"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

type repostWorld struct {
	*fixture
	td      takedowns
	tt      *testing.T
	storeID int64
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
	events.Subscribe(f.bus, f.module.OnMatchReviewOpened)
	events.Subscribe(f.bus, f.module.OnMatchReviewClosed)
	w.storeID, _ = f.exposableStore(t)
	for i := range w.hash {
		w.hash[i] = byte(i * 37)
	}
	w.source = f.publishedPost(t, w.storeID, repostBody, "organic")
	w.setPDQ(w.source.ID, w.hash, 90)
	w.td.create(t, w.storeID, ref(seller.ContentPost, w.source.ID))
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

func (w *repostWorld) screen(id uuid.UUID) {
	w.t().Helper()
	must(w.t(), w.module.ScreenPost(context.Background(), id, nil))
}

func (w *repostWorld) openReview(postID uuid.UUID) (reviewID uuid.UUID, version int64, snapshotID *uuid.UUID) {
	w.t().Helper()
	must(w.t(), w.db.Conn(context.Background()).QueryRow(context.Background(),
		`SELECT id, version, evidence_snapshot_id FROM seller.match_reviews WHERE content_kind = 'POST' AND content_id = $1 AND status = 'OPEN'`, postID).Scan(&reviewID, &version, &snapshotID))
	return reviewID, version, snapshotID
}

func (w *repostWorld) resolve(reviewID uuid.UUID, version int64, decision seller.MatchReviewDecision) {
	w.t().Helper()
	in := seller.ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: 7, Action: "test.match_review.resolve"}, ReviewID: reviewID, ExpectedVersion: version, Decision: decision,
	}
	if decision == seller.MatchReviewConfirm {
		in.Category = policy.Spam
	}
	_, err := w.sellerMod.ResolveMatchReview(context.Background(), in)
	must(w.t(), err)
}

func (w *repostWorld) runScreenJobs(postID uuid.UUID) int {
	w.t().Helper()
	w.jobs.mu.Lock()
	var pending []screen.Args
	for _, a := range w.jobs.args {
		if j, ok := a.(screen.Args); ok && j.PostID == postID {
			pending = append(pending, j)
		}
	}
	w.jobs.mu.Unlock()
	w.jobs.reset()
	for _, j := range pending {
		must(w.t(), w.module.ScreenPost(context.Background(), j.PostID, j.Since))
	}
	return len(pending)
}

func (w *repostWorld) reviews(postID uuid.UUID) int64 {
	w.t().Helper()
	return w.scalar(w.t(), `SELECT count(*) FROM seller.match_reviews WHERE content_kind = 'POST' AND content_id = $1`, postID)
}

func (w *repostWorld) screenJobs(postID uuid.UUID) int {
	w.jobs.mu.Lock()
	defer w.jobs.mu.Unlock()
	n := 0
	for _, a := range w.jobs.args {
		if j, ok := a.(screen.Args); ok && j.PostID == postID {
			n++
		}
	}
	return n
}

func (w *repostWorld) publiclyVisible(id uuid.UUID) bool {
	w.t().Helper()
	get, feed, _, _ := w.postVisible(w.t(), id)
	return get && feed
}

func (w *repostWorld) mine(id uuid.UUID) social.Post {
	w.t().Helper()
	return mustV[social.Post](w.t())(w.module.MyPost(context.Background(), w.store(w.t(), w.storeID), id))
}

func (w *repostWorld) unpublished(id uuid.UUID) social.Post {
	w.t().Helper()
	return mustV[social.Post](w.t())(w.module.UnpublishPost(context.Background(), w.store(w.t(), w.storeID), id, w.mine(id).Version, nil))
}

func TestPublishingWritesEnqueueScreenInTheWrite(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	st := w.store(t, w.storeID)
	ctx := context.Background()
	draft := mustV[social.Post](t)(w.module.CreatePost(ctx, st, social.CreatePostInput{Body: "草稿", ImageToken: uuid.NewV7().String()}, nil))
	if got := w.screenJobs(draft.ID); got != 0 {
		t.Fatalf("草稿排了篩選 job：%d", got)
	}
	body := "草稿改內文"
	draft = mustV[social.Post](t)(w.module.UpdatePost(ctx, st, social.UpdatePostInput{PostID: draft.ID, Version: draft.Version, Body: &body}, nil))
	if got := w.screenJobs(draft.ID); got != 0 {
		t.Fatalf("草稿編輯排了篩選 job：%d", got)
	}
	draft = mustV[social.Post](t)(w.module.PublishPost(ctx, st, draft.ID, draft.Version, nil))
	if got := w.screenJobs(draft.ID); got != 1 {
		t.Fatalf("發布後篩選 job = %d，預期 1", got)
	}
	tags := []string{"organic", "new"}
	draft = mustV[social.Post](t)(w.module.UpdatePost(ctx, st, social.UpdatePostInput{PostID: draft.ID, Version: draft.Version, Hashtags: &tags}, nil))
	if got := w.screenJobs(draft.ID); got != 1 {
		t.Fatalf("只改標籤的編輯排了篩選 job：%d", got)
	}
	body = "發布後改內文"
	draft = mustV[social.Post](t)(w.module.UpdatePost(ctx, st, social.UpdatePostInput{PostID: draft.ID, Version: draft.Version, Body: &body}, nil))
	if got := w.screenJobs(draft.ID); got != 2 {
		t.Fatalf("改內文後篩選 job = %d，預期 2", got)
	}
	draft = mustV[social.Post](t)(w.module.UpdatePost(ctx, st, social.UpdatePostInput{PostID: draft.ID, Version: draft.Version, ImageToken: uuid.NewV7().String()}, nil))
	if got := w.screenJobs(draft.ID); got != 3 {
		t.Fatalf("換圖後篩選 job = %d，預期 3", got)
	}
	direct := w.publishedPost(t, w.storeID, "直接發布")
	if got := w.screenJobs(direct.ID); got != 1 {
		t.Fatalf("建立即發布的篩選 job = %d，預期 1", got)
	}
}

func TestScreenHighConfidenceRepostIsTakenDownAutomatically(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	p := w.repost(w.near(4))
	if !w.publiclyVisible(p.ID) {
		t.Fatal("篩選前重刊貼文應公開")
	}
	w.screen(p.ID)
	if got := w.scalar(t, `SELECT count(*) FROM seller.measure_contents c JOIN seller.measures m ON m.id = c.measure_id WHERE c.content_kind = 'POST' AND c.content_id = $1 AND m.status = 'ENFORCED' AND m.derivation = 'CONTENT_MATCH'`, p.ID); got != 1 {
		t.Fatalf("高信心重刊的自動下架措施數 = %d，預期 1", got)
	}
	if w.publiclyVisible(p.ID) {
		t.Fatal("高信心自動下架後貼文仍公開")
	}
}

func TestScreenLowConfidenceRepostOpensReviewWithFrozenPDQAndHidesPost(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	p := w.repost(w.near(24))
	w.screen(p.ID)
	reviewID, version, snapshotID := w.openReview(p.ID)
	if snapshotID == nil {
		t.Fatal("低信心待審沒有凍結證據快照")
	}
	if got := w.scalar(t, `SELECT count(*) FROM preservation.holds WHERE owner_module = 'social' AND subject_id = ($1::uuid)::text AND holder_kind = 'MATCH_REVIEW' AND holder_id = $2`, *snapshotID, reviewID); got != 1 {
		t.Fatalf("待審快照的 MATCH_REVIEW 保全數 = %d，預期 1", got)
	}
	snaps := mustV[[]social.EvidenceSnapshot](t)(w.module.EvidenceSnapshotsByIDs(context.Background(), []uuid.UUID{*snapshotID}))
	frozen := w.near(24)
	if len(snaps) != 1 || snaps[0].Content.Body != repostBody || len(snaps[0].Content.Images) != 1 ||
		!slices.Equal(snaps[0].Content.Images[0].PDQHash, frozen[:]) || snaps[0].Content.Images[0].PDQQuality == nil || *snaps[0].Content.Images[0].PDQQuality != 80 {
		raw, _ := json.Marshal(snaps)
		t.Fatalf("快照沒有凍結當下的內文與圖片 PDQ：%s", raw)
	}
	if w.publiclyVisible(p.ID) {
		t.Fatal("低信心待審中貼文仍公開")
	}
	if got := w.mine(p.ID).Status; got != social.StatusPublished {
		t.Fatalf("待審不改賣家意圖：status = %s", got)
	}

	w.resolve(reviewID, version, seller.MatchReviewRelease)
	if got := w.scalar(t, `SELECT count(*) FROM preservation.holds WHERE holder_kind = 'MATCH_REVIEW' AND holder_id = $1`, reviewID); got != 0 {
		t.Fatalf("放行後仍保全 %d 筆", got)
	}
	if !w.publiclyVisible(p.ID) {
		t.Fatal("放行後貼文沒有恢復公開")
	}
}

func TestReviewReopenedByARevocationIsPendingUntilItsOwnTakedownIsRevoked(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := newRepostWorld(t)
	auto := w.repost(w.near(8))
	w.screen(auto.ID)
	var autoMeasure uuid.UUID
	must(t, w.db.Conn(ctx).QueryRow(ctx, `SELECT measure_id FROM social.content_takedowns WHERE post_id = $1`, auto.ID).Scan(&autoMeasure))
	child := w.repost(w.near(32))
	w.screen(child.ID)
	reviewID, version, _ := w.openReview(child.ID)
	w.resolve(reviewID, version, seller.MatchReviewConfirm)
	var childMeasure uuid.UUID
	must(t, w.db.Conn(ctx).QueryRow(ctx, `SELECT measure_id FROM social.content_takedowns WHERE post_id = $1`, child.ID).Scan(&childMeasure))
	revoke := func(measureID uuid.UUID) {
		t.Helper()
		current, err := w.sellerMod.CurrentMeasure(ctx, measureID)
		must(t, err)
		_, err = w.sellerMod.RevokeMeasure(ctx, seller.RevokeMeasureInput{MeasureID: measureID, ExpectedVersion: current.Version, AdminID: 7, Reason: seller.RevokeAdminCorrection})
		must(t, err)
	}

	revoke(autoMeasure)
	if got := w.scalar(t, `SELECT count(*) FROM seller.match_reviews WHERE id = $1 AND status = 'OPEN'`, reviewID); got != 1 {
		t.Fatalf("撤銷中間措施要重新打開子貼文的待審：%d", got)
	}
	if got := w.scalar(t, `SELECT count(*) FROM social.pending_match_reviews WHERE post_id = $1 AND review_id = $2`, child.ID, reviewID); got != 1 {
		t.Fatalf("重新打開的待審要記在貼文上：%d", got)
	}
	if w.publiclyVisible(child.ID) {
		t.Fatal("子貼文仍下架且待審中，卻公開")
	}

	revoke(childMeasure)
	if got := w.scalar(t, `SELECT count(*) FROM seller.match_reviews WHERE id = $1 AND status = 'VOIDED'`, reviewID); got != 1 {
		t.Fatalf("撤銷子貼文自己的措施要作廢它的待審：%d", got)
	}
	if got := w.scalar(t, `SELECT count(*) FROM social.pending_match_reviews WHERE post_id = $1`, child.ID); got != 0 {
		t.Fatalf("作廢後貼文仍記著待審：%d", got)
	}
	if !w.publiclyVisible(child.ID) {
		t.Fatal("下架與待審都解除後，貼文沒有恢復公開")
	}
}

func TestOpenMatchReviewBlocksPublishAndScheduleWithoutWrites(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	ctx := context.Background()
	st := w.store(t, w.storeID)
	p := w.repost(w.near(24))
	w.screen(p.ID)
	w.openReview(p.ID)

	before := w.mine(p.ID)
	_, err := w.module.PublishPost(ctx, st, p.ID, before.Version, nil)
	if apperr.KindOf(err) != apperr.KindFailedPrecondition || reasonOf(err) != apperr.ReasonContentMatchReviewPending {
		t.Fatalf("已發布且有待審時重送發布 err = %v，預期 CONTENT_MATCH_REVIEW_PENDING", err)
	}
	if again := w.mine(p.ID); again.Version != before.Version {
		t.Fatalf("被擋的重送發布改了版本 %d→%d", before.Version, again.Version)
	}

	down := w.unpublished(p.ID)
	jobs := w.screenJobs(p.ID)
	_, err = w.module.PublishPost(ctx, st, p.ID, down.Version, nil)
	if reasonOf(err) != apperr.ReasonContentMatchReviewPending {
		t.Fatalf("有待審時發布 err = %v，預期 CONTENT_MATCH_REVIEW_PENDING", err)
	}
	_, err = w.module.SchedulePost(ctx, st, social.SchedulePostInput{PostID: p.ID, Version: down.Version, PublishAt: w.clock().Add(social.MinScheduleLead * 2), By: social.ScheduledBy{Kind: social.ScheduleByOwner}}, nil)
	if reasonOf(err) != apperr.ReasonContentMatchReviewPending {
		t.Fatalf("有待審時排程 err = %v，預期 CONTENT_MATCH_REVIEW_PENDING", err)
	}
	after := w.mine(p.ID)
	if after.Status != social.StatusUnpublished || after.Version != down.Version {
		t.Fatalf("被擋的發布或排程改了貼文：status=%s version=%d→%d", after.Status, down.Version, after.Version)
	}
	if got := w.screenJobs(p.ID); got != jobs {
		t.Fatalf("被擋的發布排了篩選 job：%d→%d", jobs, got)
	}
	if got := w.scalar(t, `SELECT count(*) FROM social.post_schedules WHERE post_id = $1`, p.ID); got != 0 {
		t.Fatalf("被擋的排程寫了 %d 筆排程", got)
	}
}

func TestConfirmingReviewRegistersFrozenPDQEvenAfterImageChangeOrDeletion(t *testing.T) {
	t.Parallel()
	for name, mutate := range map[string]func(w *repostWorld, p social.Post){
		"換圖改內文": func(w *repostWorld, p social.Post) {
			body := "完全不同的新內文"
			cur := w.mine(p.ID)
			_, err := w.module.UpdatePost(context.Background(), w.store(w.t(), w.storeID), social.UpdatePostInput{PostID: p.ID, Version: cur.Version, Body: &body, ImageToken: uuid.NewV7().String()}, nil)
			must(w.t(), err)
		},
		"刪除": func(w *repostWorld, p social.Post) {
			must(w.t(), w.module.DeleteOwnPost(context.Background(), w.store(w.t(), w.storeID), p.ID, w.mine(p.ID).Version, nil))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newRepostWorld(t)
			p := w.repost(w.near(24))
			w.screen(p.ID)
			reviewID, version, snapshotID := w.openReview(p.ID)
			mutate(w, p)
			w.resolve(reviewID, version, seller.MatchReviewConfirm)
			var measureID uuid.UUID
			var evidence *uuid.UUID
			must(t, w.db.Conn(context.Background()).QueryRow(context.Background(),
				`SELECT c.measure_id, c.evidence_snapshot_id FROM seller.measure_contents c JOIN seller.measures m ON m.id = c.measure_id WHERE c.content_kind = 'POST' AND c.content_id = $1 AND m.status = 'ENFORCED'`, p.ID).Scan(&measureID, &evidence))
			if evidence == nil || *evidence != *snapshotID {
				t.Fatalf("確認後措施證據 = %v，預期沿用待審快照 %s", evidence, *snapshotID)
			}
			var hash []byte
			var title string
			must(t, w.db.Conn(context.Background()).QueryRow(context.Background(),
				`SELECT pdq_hash, title FROM contentmatch.bank_entries WHERE measure_id = $1 AND content_id = $2`, measureID, p.ID).Scan(&hash, &title))
			frozen := w.near(24)
			if !slices.Equal(hash, frozen[:]) || title != repostBody {
				t.Fatalf("確認後登記的指紋 = %x %q，預期快照凍結的 %x %q", hash, title, frozen, repostBody)
			}
			if got := w.scalar(t, `SELECT count(*) FROM preservation.holds WHERE subject_id = ($1::uuid)::text AND holder_kind = 'MEASURE' AND holder_id = $2`, *snapshotID, measureID); got != 1 {
				t.Fatalf("確認後快照的措施保全數 = %d，預期 1", got)
			}
		})
	}
}

func TestScreenSkipsUnpublishedAndDeletedPosts(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	down := w.repost(w.near(4))
	w.unpublished(down.ID)
	w.screen(down.ID)
	gone := w.repost(w.near(4))
	must(t, w.module.DeleteOwnPost(context.Background(), w.store(t, w.storeID), gone.ID, w.mine(gone.ID).Version, nil))
	w.screen(gone.ID)
	if got := w.scalar(t, `SELECT count(*) FROM seller.match_reviews WHERE content_id = ANY($1)`, []uuid.UUID{down.ID, gone.ID}); got != 0 {
		t.Fatalf("未發布或已刪貼文被篩選出 %d 筆待審", got)
	}
	if got := w.scalar(t, `SELECT count(*) FROM seller.measure_contents WHERE content_id = ANY($1)`, []uuid.UUID{down.ID, gone.ID}); got != 0 {
		t.Fatalf("未發布或已刪貼文被自動下架 %d 筆", got)
	}
}

func TestReleasedReviewRescreensOnlyPostsEditedWhileHidden(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	unchanged := w.repost(w.near(24))
	w.screen(unchanged.ID)
	reviewID, version, _ := w.openReview(unchanged.ID)
	w.jobs.reset()
	w.resolve(reviewID, version, seller.MatchReviewRelease)
	if got := w.runScreenJobs(unchanged.ID); got != 1 {
		t.Fatalf("放行應排一個帶快照的篩選 job：%d", got)
	}
	if got := w.reviews(unchanged.ID); got != 1 {
		t.Fatalf("內容沒改的放行又開了待審：%d", got)
	}

	edited := w.repost(w.near(24))
	w.screen(edited.ID)
	reviewID, version, _ = w.openReview(edited.ID)
	cur := w.mine(edited.ID)
	_, err := w.module.UpdatePost(context.Background(), w.store(t, w.storeID), social.UpdatePostInput{PostID: edited.ID, Version: cur.Version, ImageToken: uuid.NewV7().String()}, nil)
	must(t, err)
	w.setPDQ(edited.ID, w.near(24), 80)
	w.jobs.reset()
	w.resolve(reviewID, version, seller.MatchReviewRelease)
	if got := w.runScreenJobs(edited.ID); got != 1 {
		t.Fatalf("放行應排一個帶快照的篩選 job：%d", got)
	}
	if got := w.reviews(edited.ID); got != 2 {
		t.Fatalf("待審期間換過圖的放行沒有重新篩選：待審 %d 筆，預期 2", got)
	}
}

func TestRevokedTakedownEnqueuesScreenSinceItsSnapshot(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	p := w.repost(w.near(4))
	w.screen(p.ID)
	measure := w.automaticTakedown(p.ID)
	w.td.revoke(t, w.storeID, measure)
	w.jobs.mu.Lock()
	defer w.jobs.mu.Unlock()
	n := 0
	for _, a := range w.jobs.args {
		if j, ok := a.(screen.Args); ok && j.PostID == p.ID {
			n++
			if j.Since == nil || j.Since.OwnerKind != seller.EvidenceOwnerSocial {
				t.Fatalf("撤銷排的篩選 job 沒帶下架時的快照：%+v", j)
			}
		}
	}
	if n == 0 {
		t.Fatal("撤銷沒有排篩選 job")
	}
}

func TestScreenThatOpensNoReviewLeavesNoSnapshotAndNoSecureCopy(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	p := w.repost(w.near(24))
	w.exec(t, `UPDATE contentmatch.bank_entries SET measure_id = uuidv7(), root_measure_id = uuidv7() WHERE measure_id IN (SELECT id FROM seller.measures WHERE store_id = $1)`, w.storeID)
	secureBefore := w.scalar(t, `SELECT count(*) FROM media.assets WHERE visibility = 'SECURE'`)
	requestsBefore := w.scalar(t, `SELECT count(*) FROM media.asset_copy_requests`)
	w.screen(p.ID)
	if got := w.reviews(p.ID); got != 0 {
		t.Fatalf("條目的措施已不存在時篩選開了待審：%d", got)
	}
	if got := w.scalar(t, `SELECT count(*) FROM social.evidence_snapshots WHERE content_id = $1`, p.ID); got != 0 {
		t.Fatalf("不採取動作的篩選留下 %d 份快照，預期 0", got)
	}
	if got := w.scalar(t, `SELECT count(*) FROM media.assets WHERE visibility = 'SECURE'`); got != secureBefore {
		t.Fatalf("不採取動作的篩選留下 %d 份 SECURE 副本", got-secureBefore)
	}
	if got := w.scalar(t, `SELECT count(*) FROM media.asset_copy_requests`); got != requestsBefore {
		t.Fatalf("不採取動作的篩選留下 %d 筆副本請求", got-requestsBefore)
	}
}

func TestOpenedReviewHoldsItsSnapshotAgainstCleanup(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	p := w.repost(w.near(24))
	w.screen(p.ID)
	reviewID, _, snapshotID := w.openReview(p.ID)
	if snapshotID == nil {
		t.Fatal("待審沒有帶快照")
	}
	if got := w.scalar(t, `SELECT count(*) FROM preservation.holds WHERE owner_module = 'social' AND subject_id = ($1::uuid)::text AND holder_kind = 'MATCH_REVIEW' AND holder_id = $2 AND until IS NULL`, *snapshotID, reviewID); got != 1 {
		t.Fatalf("待審快照沒有在同一個交易帶著自己的 MATCH_REVIEW 保全：%d", got)
	}
	w.exec(t, `UPDATE social.evidence_snapshots SET created_at = created_at - interval '48 hours' WHERE content_id = $1`, p.ID)
	_, err := w.module.CleanupEvidence(context.Background())
	must(t, err)
	if got := w.scalar(t, `SELECT count(*) FROM social.evidence_snapshots WHERE id = $1`, *snapshotID); got != 1 {
		t.Fatalf("有 MATCH_REVIEW 保全的快照被清掉：剩 %d", got)
	}
	requestsBefore := w.scalar(t, `SELECT count(*) FROM media.asset_deletion_requests`)
	w.exec(t, `DELETE FROM preservation.holds WHERE owner_module = 'social' AND subject_id = ($1::uuid)::text`, *snapshotID)
	_, err = w.module.CleanupEvidence(context.Background())
	must(t, err)
	if got := w.scalar(t, `SELECT count(*) FROM social.evidence_snapshots WHERE id = $1`, *snapshotID); got != 0 {
		t.Fatalf("保全放掉後快照沒被清掉：剩 %d", got)
	}
	if got := w.scalar(t, `SELECT count(*) FROM media.asset_deletion_requests`); got <= requestsBefore {
		t.Fatalf("清掉快照時沒有對 SECURE 副本請求刪除：%d → %d", requestsBefore, got)
	}
}

func reasonOf(err error) apperr.Reason {
	var e *apperr.Error
	if errors.As(err, &e) {
		return e.Reason
	}
	return apperr.Reason{}
}

func (w *repostWorld) automaticTakedown(postID uuid.UUID) uuid.UUID {
	w.t().Helper()
	id := mustV[*uuid.UUID](w.t())(w.sellerMod.ActiveTakedownOfContent(context.Background(), ref(seller.ContentPost, postID)))
	if id == nil {
		w.t().Fatal("沒有自動下架措施")
	}
	return *id
}

func TestScreenJobSinceSnapshotSkipsUnchangedPost(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	p := w.repost(w.near(24))
	w.screen(p.ID)
	reviewID, version, snapshotID := w.openReview(p.ID)
	since := &seller.EvidenceSnapshotRef{OwnerKind: seller.EvidenceOwnerSocial, SnapshotID: *snapshotID}
	w.resolve(reviewID, version, seller.MatchReviewRelease)
	before := w.scalar(t, `SELECT count(*) FROM social.evidence_snapshots WHERE content_id = $1`, p.ID)
	must(t, w.module.ScreenPost(context.Background(), p.ID, since))
	if got := w.scalar(t, `SELECT count(*) FROM social.evidence_snapshots WHERE content_id = $1`, p.ID); got != before || w.reviews(p.ID) != 1 {
		t.Fatalf("內容和快照相同仍重新篩選：快照 %d→%d、待審 %d", before, got, w.reviews(p.ID))
	}
	body := repostBody + " 改"
	w.exec(t, `UPDATE social.posts SET body = $2 WHERE id = $1`, p.ID, body)
	must(t, w.module.ScreenPost(context.Background(), p.ID, since))
	if got := w.reviews(p.ID); got != 2 {
		t.Fatalf("內文和快照不同卻沒有重新篩選：待審 %d", got)
	}
}

func TestScreenDoesNotFreezeWhenReviewIsAlreadyOpen(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	p := w.repost(w.near(24))
	w.screen(p.ID)
	w.openReview(p.ID)
	before := w.scalar(t, `SELECT count(*) FROM social.evidence_snapshots WHERE content_id = $1`, p.ID)
	w.screen(p.ID)
	if after := w.scalar(t, `SELECT count(*) FROM social.evidence_snapshots WHERE content_id = $1`, p.ID); after != before {
		t.Fatalf("已有待審時再篩選凍結了快照：%d → %d", before, after)
	}
}

func TestScreenDoesNotFreezeWhenPostIsTakenDown(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	p := w.repost(w.near(4))
	w.td.create(t, w.storeID, ref(seller.ContentPost, p.ID))
	before := w.scalar(t, `SELECT count(*) FROM social.evidence_snapshots WHERE content_id = $1`, p.ID)
	w.screen(p.ID)
	if after := w.scalar(t, `SELECT count(*) FROM social.evidence_snapshots WHERE content_id = $1`, p.ID); after != before {
		t.Fatalf("已下架時再篩選凍結了快照：%d → %d", before, after)
	}
}
