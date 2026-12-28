//go:build integration

package app

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

type repostPosts struct {
	*dispositionFixture
	job                *moderation.Repost
	accountID, storeID int64
	source             contentkind.ContentRef
	measure            moderation.Measure
	hash               pdq.Hash
}

func newRepostPosts(t *testing.T) *repostPosts {
	t.Helper()
	f := newDispositionFixture(t)
	r := &repostPosts{dispositionFixture: f, job: moderation.NewRepost(moderation.RepostDeps{DB: f.d, Catalog: f.m.Catalog, Social: f.m.Social, Sanctions: moderationOf(f.m).Sanctions()})}
	r.accountID, r.storeID = f.store()
	for i := range r.hash {
		r.hash[i] = byte(i * 37)
	}
	r.source = f.post(r.accountID, r.storeID)
	r.fingerprint(r.source.ID, 0)
	r.measure = f.takedown(r.storeID, r.source)
	return r
}

func (r *repostPosts) fingerprint(postID uuid.UUID, bits int) {
	r.t.Helper()
	h := r.hash
	for i := 0; i < bits; i++ {
		h[i/8] ^= 1 << (i % 8)
	}
	var asset uuid.UUID
	if err := r.d.Pool().QueryRow(context.Background(), `SELECT image_asset_id FROM social.posts WHERE id = $1`, postID).Scan(&asset); err != nil {
		r.t.Fatal(err)
	}
	setFingerprint(r.t, r.d, asset, h, 80)
}

func (r *repostPosts) repost(bits int) uuid.UUID {
	r.t.Helper()
	id := r.dispositionFixture.post(r.accountID, r.storeID).ID
	r.fingerprint(id, bits)
	return id
}

func (r *repostPosts) args(id uuid.UUID) moderation.RepostArgs {
	return moderation.RepostArgs{ContentKind: contentkind.Post, ContentID: id}
}

func (r *repostPosts) screen(args moderation.RepostArgs) {
	r.t.Helper()
	if err := r.job.Screen(context.Background(), args); err != nil {
		r.t.Fatal(err)
	}
}

func (r *repostPosts) reviews(id uuid.UUID) int {
	return r.count(`SELECT count(*) FROM moderation.match_reviews WHERE content_id = $1`, id)
}

func (r *repostPosts) takedowns(id uuid.UUID) int {
	return r.count(`SELECT count(*) FROM moderation.measure_contents WHERE content_id = $1 AND measure_status = 'ENFORCED'`, id)
}

func (r *repostPosts) snapshots(id uuid.UUID) int {
	return r.count(`SELECT count(*) FROM social.evidence_snapshots WHERE content_id = $1`, id)
}

func (r *repostPosts) edit(id uuid.UUID, change func(*social.UpdatePostInput)) {
	r.t.Helper()
	ctx := context.Background()
	st, err := r.m.Seller.Store(ctx, r.storeID)
	if err != nil {
		r.t.Fatal(err)
	}
	cur, err := r.m.Social.MyPost(ctx, st, id)
	if err != nil {
		r.t.Fatal(err)
	}
	in := social.UpdatePostInput{PostID: id, Version: cur.Version}
	change(&in)
	if _, err := r.m.Social.UpdatePost(ctx, st, in, nil); err != nil {
		r.t.Fatal(err)
	}
}

func (r *repostPosts) publication(id uuid.UUID, publish bool) {
	r.t.Helper()
	ctx := context.Background()
	st, err := r.m.Seller.Store(ctx, r.storeID)
	if err != nil {
		r.t.Fatal(err)
	}
	cur, err := r.m.Social.MyPost(ctx, st, id)
	if err != nil {
		r.t.Fatal(err)
	}
	if publish {
		_, err = r.m.Social.PublishPost(ctx, st, id, cur.Version, nil)
	} else {
		_, err = r.m.Social.UnpublishPost(ctx, st, id, cur.Version, nil)
	}
	if err != nil {
		r.t.Fatal(err)
	}
}

func (r *repostPosts) release(id uuid.UUID) {
	r.t.Helper()
	var reviewID uuid.UUID
	var version int64
	if err := r.d.Pool().QueryRow(context.Background(), `SELECT id, version FROM moderation.match_reviews WHERE content_id = $1 AND status = 'OPEN'`, id).Scan(&reviewID, &version); err != nil {
		r.t.Fatal(err)
	}
	if _, err := moderationOf(r.m).ResolveMatchReview(context.Background(), moderation.ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: 7, Action: "test.match_review.resolve"}, ReviewID: reviewID, ExpectedVersion: version, Decision: moderation.MatchReviewRelease,
	}); err != nil {
		r.t.Fatal(err)
	}
}

func (r *repostPosts) freeze(id uuid.UUID) contentkind.EvidenceSnapshotRef {
	r.t.Helper()
	var frozen []social.EvidenceSnapshot
	if err := r.d.InTx(context.Background(), func(ctx context.Context) error {
		var err error
		frozen, err = r.m.Social.FreezeEvidenceSnapshots(ctx, social.EvidenceFreezeInput{
			CaptureID: uuid.NewV7(), Holder: preservation.Holder{Kind: preservation.HolderMeasure, ID: r.measure.ID},
			AccountID: r.accountID, CapturedAt: r.now, Refs: []social.EvidenceRef{{Kind: contentkind.Post, ID: id}},
		})
		return err
	}); err != nil {
		r.t.Fatal(err)
	}
	if len(frozen) != 1 {
		r.t.Fatalf("貼文要有一份證據：%d", len(frozen))
	}
	return contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerSocial, SnapshotID: frozen[0].ID}
}

func (r *repostPosts) takedownWithEvidence(id uuid.UUID, evidence contentkind.EvidenceSnapshotRef) moderation.Measure {
	r.t.Helper()
	out, err := moderationOf(r.m).CreateMeasure(context.Background(), moderation.CreateMeasureInput{Action: "test",
		AdminID: 7, StoreID: r.storeID, Kind: moderation.MeasureContentTakedown, Statement: "詐騙訊息", Note: "內部紀錄",
		Violation: &moderation.ViolationBasis{Finding: &moderation.NewFinding{Category: policy.Fraud, Severity: moderation.SeverityLow}},
		Takedown:  &moderation.ContentTakedown{Contents: []moderation.TakedownContent{{ContentRef: contentkind.ContentRef{Kind: contentkind.Post, ID: id}, EvidenceRef: &evidence}}},
	})
	if err != nil {
		r.t.Fatal(err)
	}
	return out.Measure
}

func TestRepostedPostIsReviewedOrTakenDownByTheDecider(t *testing.T) {
	t.Parallel()
	r := newRepostPosts(t)
	low := r.repost(24)
	queued, _ := repostJobs(t, r.d, low, 0)
	if len(queued) != 1 {
		t.Fatalf("發布貼文排了 %d 個比對工作，預期 1", len(queued))
	}
	r.screen(queued[0])
	if r.reviews(low) != 1 || r.takedowns(low) != 0 {
		t.Fatalf("低信心重刊：待審 %d、下架 %d", r.reviews(low), r.takedowns(low))
	}
	high := r.repost(4)
	r.screen(r.args(high))
	if r.takedowns(high) != 1 {
		t.Fatalf("高信心重刊沒有自動下架：%d", r.takedowns(high))
	}
}

func TestRepostFromARevokedSourceLeavesNoSnapshotAndNoReview(t *testing.T) {
	t.Parallel()
	r := newRepostPosts(t)
	p := r.repost(24)
	if _, err := r.d.Pool().Exec(context.Background(), `UPDATE moderation.measures SET status = 'REVOKED', revoked_at = created_at, revoked_reason = 'ADMIN_CORRECTION', revoked_by_admin_id = 7 WHERE id = $1`, r.measure.ID); err != nil {
		t.Fatal(err)
	}
	secure := r.count(`SELECT count(*) FROM media.assets WHERE visibility = 'SECURE'`)
	requests := r.count(`SELECT count(*) FROM media.asset_copy_requests`)
	r.screen(r.args(p))
	if r.reviews(p) != 0 || r.snapshots(p) != 0 {
		t.Fatalf("來源已撤銷仍留下待審 %d、快照 %d", r.reviews(p), r.snapshots(p))
	}
	if got, gotRequests := r.count(`SELECT count(*) FROM media.assets WHERE visibility = 'SECURE'`), r.count(`SELECT count(*) FROM media.asset_copy_requests`); got != secure || gotRequests != requests {
		t.Fatalf("回滾後仍多了 SECURE 副本 %d、副本請求 %d", got-secure, gotRequests-requests)
	}
}

func TestPostAlreadyUnderReviewOrTakenDownKeepsNoNewSnapshot(t *testing.T) {
	t.Parallel()
	r := newRepostPosts(t)
	for name, bits := range map[string]int{"待審中": 24, "已下架": 4} {
		p := r.repost(bits)
		r.screen(r.args(p))
		before := r.snapshots(p)
		secure := r.count(`SELECT count(*) FROM media.assets WHERE visibility = 'SECURE'`)
		requests := r.count(`SELECT count(*) FROM media.asset_copy_requests`)
		r.screen(r.args(p))
		if got := r.snapshots(p); got != before {
			t.Fatalf("%s的貼文再比對凍結了快照：%d→%d", name, before, got)
		}
		if got, gotRequests := r.count(`SELECT count(*) FROM media.assets WHERE visibility = 'SECURE'`), r.count(`SELECT count(*) FROM media.asset_copy_requests`); got != secure || gotRequests != requests {
			t.Fatalf("%s的貼文再比對多了 SECURE 副本 %d、副本請求 %d", name, got-secure, gotRequests-requests)
		}
	}
}

func TestPostEditedBetweenMatchAndFreezeIsLeftToItsOwnJob(t *testing.T) {
	t.Parallel()
	r := newRepostPosts(t)
	p := r.repost(4)
	_, marker := repostJobs(t, r.d, p, 0)
	screenWhileStoreIsHeld(t, r.d, r.job, r.args(p), r.storeID, func() {
		r.edit(p, func(in *social.UpdatePostInput) {
			body := "相同貼文！"
			in.Body = &body
		})
	})
	if r.takedowns(p) != 0 || r.reviews(p) != 0 || r.snapshots(p) != 0 {
		t.Fatalf("改版後仍用舊版命中處置：下架 %d、待審 %d、快照 %d", r.takedowns(p), r.reviews(p), r.snapshots(p))
	}
	queued, _ := repostJobs(t, r.d, p, marker)
	if len(queued) != 1 {
		t.Fatalf("新內容排了 %d 個比對工作，預期 1", len(queued))
	}
	r.screen(queued[0])
	if r.takedowns(p) != 1 {
		t.Fatalf("新內容自己的工作沒有下架：%d", r.takedowns(p))
	}
}

func TestPostUnpublishedBetweenMatchAndFreezeIsScreenedAgainWhenRepublished(t *testing.T) {
	t.Parallel()
	r := newRepostPosts(t)
	p := r.repost(4)
	_, marker := repostJobs(t, r.d, p, 0)
	screenWhileStoreIsHeld(t, r.d, r.job, r.args(p), r.storeID, func() { r.publication(p, false) })
	if r.takedowns(p) != 0 || r.snapshots(p) != 0 {
		t.Fatalf("已取消發布仍處置：下架 %d、快照 %d", r.takedowns(p), r.snapshots(p))
	}
	r.publication(p, true)
	queued, _ := repostJobs(t, r.d, p, marker)
	if len(queued) != 1 {
		t.Fatalf("重新發布排了 %d 個比對工作，預期 1", len(queued))
	}
	r.screen(queued[0])
	if r.takedowns(p) != 1 {
		t.Fatalf("重新發布後沒有下架：%d", r.takedowns(p))
	}
}

func TestReleasedPostReviewIsRescreenedOnlyWhenTheContentChanged(t *testing.T) {
	t.Parallel()
	r := newRepostPosts(t)
	unchanged := r.repost(24)
	r.screen(r.args(unchanged))
	_, marker := repostJobs(t, r.d, unchanged, 0)
	r.release(unchanged)
	if _, err := r.d.Pool().Exec(context.Background(), `UPDATE social.evidence_snapshots SET created_at = created_at - interval '48 hours' WHERE content_id = $1`, unchanged); err != nil {
		t.Fatal(err)
	}
	if _, err := r.m.Social.CleanupEvidence(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := r.snapshots(unchanged); got != 0 {
		t.Fatalf("放行後的快照沒有被清理工作刪掉：%d", got)
	}
	if queued, _ := repostJobs(t, r.d, unchanged, marker); len(queued) != 0 {
		t.Fatalf("內容沒改的放行排了比對工作：%+v", queued)
	}
	if got := r.reviews(unchanged); got != 1 {
		t.Fatalf("內容沒改的放行又開了待審：%d", got)
	}

	edited := r.repost(24)
	r.screen(r.args(edited))
	r.edit(edited, func(in *social.UpdatePostInput) {
		body := "相同貼文！"
		in.Body = &body
	})
	_, marker = repostJobs(t, r.d, edited, 0)
	r.release(edited)
	queued, _ := repostJobs(t, r.d, edited, marker)
	if len(queued) != 1 {
		t.Fatalf("放行應排一個比對工作：%+v", queued)
	}
	r.screen(queued[0])
	if got := r.reviews(edited); got != 2 {
		t.Fatalf("待審期間改過內容的放行沒有重新比對：待審 %d", got)
	}
}

func TestRevokedPostTakedownIsRescreenedOnlyWhenItDiffersFromItsEvidence(t *testing.T) {
	t.Parallel()
	r := newRepostPosts(t)
	for _, edit := range []bool{false, true} {
		p := r.repost(4)
		evidence := r.freeze(p)
		if edit {
			r.edit(p, func(in *social.UpdatePostInput) {
				body := "相同貼文！"
				in.Body = &body
			})
		}
		own := r.takedownWithEvidence(p, evidence)
		_, marker := repostJobs(t, r.d, p, 0)
		if err := r.revoke(own); err != nil {
			t.Fatal(err)
		}
		queued, _ := repostJobs(t, r.d, p, marker)
		if !edit {
			if len(queued) != 0 {
				t.Fatalf("內容沒改的撤銷排了比對工作：%+v", queued)
			}
			continue
		}
		if len(queued) != 1 {
			t.Fatalf("改過內容的撤銷應排一個比對工作：%+v", queued)
		}
		r.screen(queued[0])
		if got := r.takedowns(p); got != 1 {
			t.Fatalf("撤銷後改過的貼文沒有重新比對：下架 %d", got)
		}
	}
}

func TestPostWritesFailWithoutTheNamedSubscriber(t *testing.T) {
	t.Parallel()
	f := newDispositionFixture(t)
	accountID, storeID := f.store()
	ctx := context.Background()
	lone := social.New(social.Deps{Preservation: preservation.New(preservation.Deps{DB: f.d, Now: f.m.Now}), DB: f.d, Events: events.NewBus(), Media: f.m.Media, ContentMatch: f.m.ContentMatch, Jobs: f.m.Jobs, Buyers: f.m.Buyer, Sellers: f.m.Seller, Catalog: f.m.Catalog, NewID: uuid.NewV7, Now: f.m.Now, Logger: f.m.Logger})
	st, err := f.m.Seller.Store(ctx, storeID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = lone.CreatePost(ctx, st, social.CreatePostInput{Body: "沒有訂閱", ImageToken: stagedImage(t, f.m.Media, accountID), Publish: true}, nil)
	if !errors.Is(err, events.ErrNoSubscriber) {
		t.Fatalf("沒有訂閱時發布 err = %v，預期 ErrNoSubscriber", err)
	}
	if got := f.count(`SELECT count(*) FROM social.posts WHERE store_id = $1`, storeID); got != 0 {
		t.Fatalf("失敗的發布留下 %d 篇貼文", got)
	}
}
