//go:build integration

package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type repostScreen struct {
	*visibilityFixture
	storeID   ids.StoreID
	accountID ids.AccountID
	source    catalog.Product
	hash      pdq.Hash
}

func newRepostScreen(t *testing.T) *repostScreen {
	t.Helper()
	f := newVisibilityFixture(t)
	f.exec(`INSERT INTO bizcalendar.days (day, holiday, note)
SELECT d::date, EXTRACT(ISODOW FROM d)::int IN (6, 7), ''
FROM generate_series(date_trunc('year', $1::date)::date, (date_trunc('year', $1::date) + interval '2 years - 1 day')::date, '1 day'::interval) AS d
ON CONFLICT (day) DO NOTHING`, f.now)
	r := &repostScreen{visibilityFixture: f}
	r.storeID, r.accountID = f.store()
	for i := range r.hash {
		r.hash[i] = byte(i * 37)
	}
	r.source = f.product(r.storeID, r.accountID, catalog.StatusActive, 5)
	setFingerprint(t, f.d, r.source.Gallery[0].AssetID, r.hash, 90)
	f.takedown(r.storeID, r.source.ID)
	return r
}

func (r *repostScreen) near(bits int) pdq.Hash {
	h := r.hash
	for i := 0; i < bits; i++ {
		h[i/8] ^= 1 << (i % 8)
	}
	return h
}

func (r *repostScreen) repost(hash pdq.Hash) catalog.Product {
	r.t.Helper()
	p := r.product(r.storeID, r.accountID, catalog.StatusDraft, 5)
	setFingerprint(r.t, r.d, p.Gallery[0].AssetID, hash, 80)
	r.rename(p.ID, r.source.Title)
	p, err := r.catalog.SetProductStatus(context.Background(), r.storeID, p.ID, r.ownProduct(p.ID).Version, catalog.StatusActive, nil)
	if err != nil {
		r.t.Fatal(err)
	}
	return p
}

func (r *repostScreen) ownProduct(id ids.ProductID) catalog.Product {
	r.t.Helper()
	p, err := r.catalog.Product(context.Background(), r.storeID, id)
	if err != nil {
		r.t.Fatal(err)
	}
	return p
}

func (r *repostScreen) rename(id ids.ProductID, title string) {
	r.t.Helper()
	cur := r.ownProduct(id)
	in := catalog.ProductInput{Title: title, CategoryID: cur.CategoryID, Skus: []catalog.SkuInput{{Currency: "TWD", Price: 120, StockQty: 5}}}
	for _, g := range cur.Gallery {
		in.Gallery = append(in.Gallery, catalog.Image{AssetID: g.AssetID, Alt: g.Alt})
	}
	if _, err := r.catalog.UpdateProduct(context.Background(), r.storeID, media.Uploader{AccountID: r.accountID}, id, cur.Version, in, nil); err != nil {
		r.t.Fatal(err)
	}
}

func (r *repostScreen) args(id ids.ProductID) moderation.RepostArgs {
	return moderation.RepostArgs{ContentKind: contentkind.Product, ContentID: id.UUID()}
}

func (r *repostScreen) screen(id ids.ProductID) {
	r.t.Helper()
	if err := r.repostJob.Screen(context.Background(), r.args(id)); err != nil {
		r.t.Fatal(err)
	}
}

func (r *repostScreen) count(sql string, args ...any) int {
	r.t.Helper()
	var n int
	if err := r.d.Pool().QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		r.t.Fatal(err)
	}
	return n
}

func (r *repostScreen) openReview(productID ids.ProductID) (reviewID ids.MatchReviewID, version int64, snapshotID *uuid.UUID) {
	r.t.Helper()
	if err := r.d.Pool().QueryRow(context.Background(), `SELECT id, version, evidence_snapshot_id FROM moderation.match_reviews WHERE content_kind = 'PRODUCT' AND content_id = $1 AND status = 'OPEN'`, productID).Scan(&reviewID, &version, &snapshotID); err != nil {
		r.t.Fatalf("讀 OPEN 待審：%v", err)
	}
	return reviewID, version, snapshotID
}

func (r *repostScreen) resolve(reviewID ids.MatchReviewID, version int64, decision moderation.MatchReviewDecision) {
	r.t.Helper()
	in := moderation.ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: reviewID, ExpectedVersion: version, Decision: decision,
	}
	if decision == moderation.MatchReviewRelease {
		in.Correction = moderation.CorrectionInput{Reason: moderation.CorrectionNoViolation}
	}
	if decision == moderation.MatchReviewConfirm {
		in.Category = policy.Counterfeit
	}
	if decision == moderation.MatchReviewConfirm {
		in = chosenConfirmation(r.t, nil, r.catalog, r.moderation, in)
	}
	if _, err := r.moderation.ResolveMatchReview(context.Background(), in); err != nil {
		r.t.Fatal(err)
	}
}

func TestScreenHighConfidenceRepostIsTakenDownAutomatically(t *testing.T) {
	t.Parallel()
	r := newRepostScreen(t)
	p := r.repost(r.near(4))
	r.expectBuyerVisibility(r.ownProduct(p.ID), false, "篩選前已扣住")
	r.screen(p.ID)
	if got := r.count(`SELECT count(*) FROM moderation.measure_contents c JOIN moderation.measures m ON m.id = c.measure_id WHERE c.content_kind = 'PRODUCT' AND c.content_id = $1 AND m.status = 'ENFORCED' AND m.derivation = 'CONTENT_MATCH'`, p.ID); got != 1 {
		t.Fatalf("高信心重刊的自動下架措施數 = %d，預期 1", got)
	}
	r.expectBuyerVisibility(r.ownProduct(p.ID), false, "高信心自動下架後")
	r.screen(p.ID)
	if got := r.count(`SELECT count(*) FROM moderation.match_reviews WHERE content_kind = 'PRODUCT' AND content_id = $1`, p.ID); got != 1 {
		t.Fatalf("重跑篩選又開了待審：%d", got)
	}
}

func TestScreenLowConfidenceRepostOpensReviewWithFrozenPDQAndKeepsProductPublic(t *testing.T) {
	t.Parallel()
	r := newRepostScreen(t)
	p := r.repost(r.near(24))
	r.screen(p.ID)
	reviewID, version, snapshotID := r.openReview(p.ID)
	if snapshotID == nil {
		t.Fatal("低信心待審沒有凍結證據快照")
	}
	if got := r.count(`SELECT count(*) FROM preservation.holds WHERE subject_id = ($1::uuid)::text AND holder_kind = 'MATCH_REVIEW' AND holder_id = $2`, *snapshotID, reviewID); got != 1 {
		t.Fatalf("待審快照的 MATCH_REVIEW 保全數 = %d，預期 1", got)
	}
	snap, err := r.catalog.GetEvidenceSnapshot(context.Background(), *snapshotID)
	if err != nil {
		t.Fatal(err)
	}
	frozen := r.near(24)
	if len(snap.Content.Gallery) != 1 || !slices.Equal(snap.Content.Gallery[0].PDQHash, frozen[:]) || snap.Content.Gallery[0].PDQQuality == nil || *snap.Content.Gallery[0].PDQQuality != 80 {
		raw, _ := json.Marshal(snap.Content.Gallery)
		t.Fatalf("快照沒有凍結當下圖片的 PDQ：%s", raw)
	}
	r.expectBuyerVisibility(r.ownProduct(p.ID), true, "低信心待審中")

	for _, status := range []catalog.ProductStatus{catalog.StatusArchived, catalog.StatusActive} {
		if _, err := r.catalog.SetProductStatus(context.Background(), r.storeID, p.ID, r.ownProduct(p.ID).Version, status, nil); err != nil {
			t.Fatalf("待審中改成 %s：%v", status, err)
		}
	}
	r.expectBuyerVisibility(r.ownProduct(p.ID), true, "待審中下架再上架")

	r.resolve(reviewID, version, moderation.MatchReviewRelease)
	if got := r.count(`SELECT count(*) FROM preservation.holds WHERE holder_kind = 'MATCH_REVIEW' AND holder_id = $1`, reviewID); got != 0 {
		t.Fatalf("放行後仍保全 %d 筆", got)
	}
	r.expectBuyerVisibility(r.ownProduct(p.ID), true, "放行後")
}

func TestConfirmingReviewRegistersFrozenPDQEvenAfterImageChangeOrDeletion(t *testing.T) {
	t.Parallel()
	for name, mutate := range map[string]func(r *repostScreen, p catalog.Product){
		"改圖": func(r *repostScreen, p catalog.Product) {
			cur := r.ownProduct(p.ID)
			in := catalog.ProductInput{Title: "完全不同的新標題", CategoryID: cur.CategoryID, Skus: []catalog.SkuInput{{Currency: "TWD", Price: 120, StockQty: 5}}, Gallery: []catalog.Image{{Token: stagedImage(r.t, r.media, r.accountID)}}}
			if _, err := r.catalog.UpdateProduct(context.Background(), r.storeID, media.Uploader{AccountID: r.accountID}, p.ID, cur.Version, in, nil); err != nil {
				r.t.Fatal(err)
			}
		},
		"刪除": func(r *repostScreen, p catalog.Product) {
			if err := r.catalog.DeleteProduct(context.Background(), r.storeID, p.ID, r.ownProduct(p.ID).Version, nil); err != nil {
				r.t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newRepostScreen(t)
			p := r.repost(r.near(24))
			r.screen(p.ID)
			reviewID, version, snapshotID := r.openReview(p.ID)
			mutate(r, p)
			r.resolve(reviewID, version, moderation.MatchReviewConfirm)
			var measureID ids.MeasureID
			var evidence *uuid.UUID
			if err := r.d.Pool().QueryRow(context.Background(), `SELECT c.measure_id, c.evidence_snapshot_id FROM moderation.measure_contents c JOIN moderation.measures m ON m.id = c.measure_id WHERE c.content_kind = 'PRODUCT' AND c.content_id = $1 AND m.status = 'ENFORCED'`, p.ID).Scan(&measureID, &evidence); err != nil {
				t.Fatalf("確認後讀措施：%v", err)
			}
			if evidence == nil || *evidence != *snapshotID {
				t.Fatalf("確認後措施證據 = %v，預期沿用待審快照 %s", evidence, *snapshotID)
			}
			frozen := r.near(24)
			var stored [][]byte
			rows, err := r.d.Pool().Query(context.Background(), `SELECT pdq_hash FROM contentmatch.bank_entries WHERE measure_id = $1 AND content_id = $2`, measureID, p.ID)
			if err != nil {
				t.Fatal(err)
			}
			for rows.Next() {
				var h []byte
				if err := rows.Scan(&h); err != nil {
					t.Fatal(err)
				}
				stored = append(stored, h)
			}
			if rows.Err() != nil {
				t.Fatal(rows.Err())
			}
			if len(stored) != 1 || !slices.Equal(stored[0], frozen[:]) {
				t.Fatalf("確認後登記的指紋 = %x，預期快照凍結的 %x", stored, frozen)
			}
			if got := r.count(`SELECT count(*) FROM preservation.holds WHERE subject_id = ($1::uuid)::text AND holder_kind = 'MEASURE' AND holder_id = $2`, *snapshotID, measureID); got != 1 {
				t.Fatalf("確認後快照的措施保全數 = %d，預期 1", got)
			}
		})
	}
}

func TestScreenSkipsDraftAndDeletedProducts(t *testing.T) {
	t.Parallel()
	r := newRepostScreen(t)
	p := r.repost(r.near(4))
	if _, err := r.catalog.SetProductStatus(context.Background(), r.storeID, p.ID, r.ownProduct(p.ID).Version, catalog.StatusDraft, nil); err != nil {
		t.Fatal(err)
	}
	r.screen(p.ID)
	deleted := r.repost(r.near(4))
	if err := r.catalog.DeleteProduct(context.Background(), r.storeID, deleted.ID, r.ownProduct(deleted.ID).Version, nil); err != nil {
		t.Fatal(err)
	}
	r.screen(deleted.ID)
	if got := r.count(`SELECT count(*) FROM moderation.match_reviews WHERE content_id = ANY($1)`, []ids.ProductID{p.ID, deleted.ID}); got != 0 {
		t.Fatalf("草稿或已刪商品被篩選出 %d 筆待審", got)
	}
}

func TestScreenJobIsEnqueuedOnlyWhenTheWriteCommits(t *testing.T) {
	t.Parallel()
	r := newRepostScreen(t)
	jobs := func(id ids.ProductID) int {
		return r.count(`SELECT count(*) FROM river.river_job WHERE kind = 'moderation.screen_content' AND args->>'content_id' = $1`, id.String())
	}
	p := r.repost(r.near(4))
	if got := jobs(p.ID); got != 1 {
		t.Fatalf("上架後篩選 job = %d，預期 1", got)
	}
	draft := r.product(r.storeID, r.accountID, catalog.StatusDraft, 5)
	failed := errors.New("publish subscriber failed")
	events.Subscribe(r.bus, func(_ context.Context, e catalog.ProductPublished) error {
		if e.ProductID == draft.ID {
			return failed
		}
		return nil
	})
	if _, err := r.catalog.SetProductStatus(context.Background(), r.storeID, draft.ID, draft.Version, catalog.StatusActive, nil); !errors.Is(err, failed) {
		t.Fatalf("訂閱者失敗的上架 err = %v", err)
	}
	if got := jobs(draft.ID); got != 0 {
		t.Fatalf("失敗的上架留下篩選 job %d 筆", got)
	}
}

func TestReleasedReviewRescreensOnlyContentEditedWhileHidden(t *testing.T) {
	t.Parallel()
	r := newRepostScreen(t)
	unchanged := r.repost(r.near(24))
	r.screen(unchanged.ID)
	reviewID, version, _ := r.openReview(unchanged.ID)
	_, marker := repostJobs(t, r.d, unchanged.ID, 0)
	r.resolve(reviewID, version, moderation.MatchReviewRelease)
	r.exec(`UPDATE catalog.evidence_snapshots SET created_at = created_at - interval '48 hours' WHERE product_id = $1`, unchanged.ID)
	if _, err := r.catalog.RunEvidenceCleanup(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := r.snapshots(unchanged.ID); got != 0 {
		t.Fatalf("放行後的快照沒有被清理工作刪掉：%d", got)
	}
	if queued, _ := repostJobs(t, r.d, unchanged.ID, marker); len(queued) != 0 {
		t.Fatalf("內容沒改的放行排了比對工作：%+v", queued)
	}
	if got := r.reviews(unchanged.ID); got != 1 {
		t.Fatalf("內容沒改的放行又開了待審：%d", got)
	}

	edited := r.repost(r.near(24))
	r.screen(edited.ID)
	reviewID, version, _ = r.openReview(edited.ID)
	r.rename(edited.ID, r.source.Title+"！")
	_, marker = repostJobs(t, r.d, edited.ID, 0)
	r.resolve(reviewID, version, moderation.MatchReviewRelease)
	queued, _ := repostJobs(t, r.d, edited.ID, marker)
	if len(queued) != 1 {
		t.Fatalf("放行應排一個比對工作：%+v", queued)
	}
	r.run(queued[0])
	if got := r.reviews(edited.ID); got != 2 {
		t.Fatalf("待審期間改過內容的放行沒有重新比對：待審 %d", got)
	}
}

func TestReleasedHighConfidenceReviewDoesNotRescreenUnchangedContent(t *testing.T) {
	t.Parallel()
	r := newRepostScreen(t)
	p := r.repost(r.near(4))
	r.screen(p.ID)
	reviewID, version, _ := r.openReview(p.ID)
	_, marker := repostJobs(t, r.d, p.ID, 0)
	r.resolve(reviewID, version, moderation.MatchReviewRelease)
	if queued, _ := repostJobs(t, r.d, p.ID, marker); len(queued) != 0 {
		t.Fatalf("內容沒改的高信心放行排了比對工作：%+v", queued)
	}
}

func TestRevokedTakedownRescreensOnlyContentEditedWhileHidden(t *testing.T) {
	t.Parallel()
	r := newRepostScreen(t)
	for _, edit := range []bool{false, true} {
		p := r.product(r.storeID, r.accountID, catalog.StatusActive, 5)
		r.rename(p.ID, r.source.Title)
		setFingerprint(t, r.d, p.Gallery[0].AssetID, r.near(4), 80)
		measure := r.takedown(r.storeID, p.ID)
		if edit {
			r.rename(p.ID, r.source.Title+"！")
		}
		_, marker := repostJobs(t, r.d, p.ID, 0)
		r.revoke(measure)
		queued, _ := repostJobs(t, r.d, p.ID, marker)
		if !edit {
			if len(queued) != 0 {
				t.Fatalf("內容沒改的撤銷排了比對工作：%+v", queued)
			}
			continue
		}
		if len(queued) != 1 {
			t.Fatalf("改過內容的撤銷應排一個比對工作：%+v", queued)
		}
		r.run(queued[0])
		if got := r.reviews(p.ID); got != 1 {
			t.Fatalf("撤銷後比對開了 %d 筆待審，預期 1", got)
		}
	}
}

func TestProductEditedBetweenMatchAndFreezeIsLeftToItsOwnJob(t *testing.T) {
	t.Parallel()
	r := newRepostScreen(t)
	p := r.repost(r.near(4))
	_, marker := repostJobs(t, r.d, p.ID, 0)
	screenWhileStoreIsHeld(t, r.d, r.repostJob, r.args(p.ID), r.storeID, func() { r.rename(p.ID, r.source.Title+"！") })
	if r.reviews(p.ID) != 0 || r.snapshots(p.ID) != 0 {
		t.Fatalf("改版後仍用舊版命中處置：待審 %d、快照 %d", r.reviews(p.ID), r.snapshots(p.ID))
	}
	r.expectBuyerVisibility(r.ownProduct(p.ID), false, "舊版命中放棄、新內容仍扣住")
	queued, _ := repostJobs(t, r.d, p.ID, marker)
	if len(queued) != 1 {
		t.Fatalf("新內容排了 %d 個比對工作，預期 1", len(queued))
	}
	r.run(queued[0])
	r.expectBuyerVisibility(r.ownProduct(p.ID), false, "新內容自己的工作下架後")
}

func TestPriceEditBetweenMatchAndFreezeStillOpensReview(t *testing.T) {
	t.Parallel()
	r := newRepostScreen(t)
	p := r.repost(r.near(24))
	screenWhileStoreIsHeld(t, r.d, r.repostJob, r.args(p.ID), r.storeID, func() {
		before := r.ownProduct(p.ID).Version
		r.rename(p.ID, r.source.Title)
		if got := r.ownProduct(p.ID).Version; got == before {
			t.Errorf("改價沒有改版本：%d", got)
		}
	})
	if got := r.reviews(p.ID); got != 1 {
		t.Fatalf("只改價格後舊命中被放棄：待審 %d", got)
	}
}

func TestProductDraftedBetweenMatchAndFreezeIsScreenedAgainWhenRepublished(t *testing.T) {
	t.Parallel()
	r := newRepostScreen(t)
	p := r.repost(r.near(24))
	setStatus := func(status catalog.ProductStatus) {
		if _, err := r.catalog.SetProductStatus(context.Background(), r.storeID, p.ID, r.ownProduct(p.ID).Version, status, nil); err != nil {
			t.Error(err)
		}
	}
	_, marker := repostJobs(t, r.d, p.ID, 0)
	screenWhileStoreIsHeld(t, r.d, r.repostJob, r.args(p.ID), r.storeID, func() { setStatus(catalog.StatusDraft) })
	if r.reviews(p.ID) != 0 || r.snapshots(p.ID) != 0 {
		t.Fatalf("已變草稿仍處置：待審 %d、快照 %d", r.reviews(p.ID), r.snapshots(p.ID))
	}
	setStatus(catalog.StatusActive)
	queued, _ := repostJobs(t, r.d, p.ID, marker)
	if len(queued) != 1 {
		t.Fatalf("重新上架排了 %d 個比對工作，預期 1", len(queued))
	}
	r.run(queued[0])
	if got := r.reviews(p.ID); got != 1 {
		t.Fatalf("重新上架後沒有開待審：%d", got)
	}
}

func TestRepostFromARevokedSourceLeavesNoProductSnapshotOrReview(t *testing.T) {
	t.Parallel()
	r := newRepostScreen(t)
	p := r.repost(r.near(24))
	r.exec(`UPDATE moderation.measures SET status = 'REVOKED', revoked_at = created_at, revoked_reason = 'ADMIN_CORRECTION', revoked_by_admin_id = '00000000-0000-7000-8000-000000000007' WHERE store_id = $1`, r.storeID)
	if err := r.repostJob.Screen(context.Background(), r.args(p.ID)); err == nil {
		t.Fatal("樣本還在、來源卻一直無效時要回錯讓工作重試")
	}
	if r.reviews(p.ID) != 0 || r.snapshots(p.ID) != 0 {
		t.Fatalf("來源已撤銷仍留下待審 %d、快照 %d", r.reviews(p.ID), r.snapshots(p.ID))
	}
}

func TestRepostFromARevokedSourceNeverFreezesEvidence(t *testing.T) {
	t.Parallel()
	r := newRepostScreen(t)
	p := r.repost(r.near(24))
	r.exec(`UPDATE moderation.measures SET status = 'REVOKED', revoked_at = created_at, revoked_reason = 'ADMIN_CORRECTION', revoked_by_admin_id = '00000000-0000-7000-8000-000000000007' WHERE store_id = $1`, r.storeID)
	r.exec(`CREATE FUNCTION public.refuse_snapshot() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'evidence was frozen for a revoked source'; END $$`)
	r.exec(`CREATE TRIGGER refuse_snapshot BEFORE INSERT ON catalog.evidence_snapshots FOR EACH ROW EXECUTE FUNCTION public.refuse_snapshot()`)
	if err := r.repostJob.Screen(context.Background(), r.args(p.ID)); err == nil || strings.Contains(err.Error(), "evidence was frozen") {
		t.Fatalf("來源已撤銷的比對 err = %v", err)
	}
}

func (r *repostScreen) matchReviewHolds(reviewID ids.MatchReviewID) int {
	return r.count(`SELECT count(*) FROM preservation.holds WHERE owner_module = 'catalog' AND holder_kind = 'MATCH_REVIEW' AND holder_id = $1`, reviewID)
}

func (r *repostScreen) enforcedTakedown(productID ids.ProductID) moderation.Measure {
	r.t.Helper()
	var id ids.MeasureID
	if err := r.d.Pool().QueryRow(context.Background(), `SELECT m.id FROM moderation.measures m JOIN moderation.measure_contents c ON c.measure_id = m.id WHERE c.content_kind = 'PRODUCT' AND c.content_id = $1 AND m.status = 'ENFORCED'`, productID).Scan(&id); err != nil {
		r.t.Fatal(err)
	}
	m, err := r.moderation.CurrentMeasure(context.Background(), id)
	if err != nil {
		r.t.Fatal(err)
	}
	return m
}

func TestHighConfidenceReviewHoldEndsWithTheReview(t *testing.T) {
	t.Parallel()
	for name, end := range map[string]func(r *repostScreen, reviewID ids.MatchReviewID, version int64){
		"確認": func(r *repostScreen, reviewID ids.MatchReviewID, version int64) {
			r.resolve(reviewID, version, moderation.MatchReviewConfirm)
		},
		"放行": func(r *repostScreen, reviewID ids.MatchReviewID, version int64) {
			r.resolve(reviewID, version, moderation.MatchReviewRelease)
		},
		"撤銷來源而作廢": func(r *repostScreen, _ ids.MatchReviewID, _ int64) {
			r.revoke(r.enforcedTakedown(r.source.ID))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newRepostScreen(t)
			p := r.repost(r.near(4))
			r.screen(p.ID)
			reviewID, version, _ := r.openReview(p.ID)
			if got := r.matchReviewHolds(reviewID); got != 1 {
				t.Fatalf("高信心待審進行中的 MATCH_REVIEW 保全 = %d，預期 1", got)
			}
			end(r, reviewID, version)
			if got := r.count(`SELECT count(*) FROM moderation.match_reviews WHERE id = $1 AND status = 'OPEN'`, reviewID); got != 0 {
				t.Fatalf("待審沒有結束：%d", got)
			}
			if got := r.matchReviewHolds(reviewID); got != 0 {
				t.Fatalf("待審結束後仍保全 %d 筆", got)
			}
		})
	}
}

func TestReopenedProductReviewHoldsItsEvidenceUntilItCloses(t *testing.T) {
	t.Parallel()
	r := newRepostScreen(t)
	middle := r.confirmed(24)
	middleMeasure := r.enforcedTakedown(middle.ID)
	child := r.repost(r.near(48))
	r.screen(child.ID)
	reviewID, version, _ := r.openReview(child.ID)
	r.resolve(reviewID, version, moderation.MatchReviewConfirm)
	if got := r.matchReviewHolds(reviewID); got != 0 {
		t.Fatalf("確認後仍保全 %d 筆", got)
	}

	r.revoke(middleMeasure)
	reopened, _, snapshotID := r.openReview(child.ID)
	if reopened != reviewID || snapshotID == nil {
		t.Fatalf("撤銷中間措施沒有重新打開原待審：%s %v", reopened, snapshotID)
	}
	if got := r.count(`SELECT count(*) FROM preservation.holds WHERE owner_module = 'catalog' AND subject_id = ($1::uuid)::text AND holder_kind = 'MATCH_REVIEW' AND holder_id = $2 AND until IS NULL`, *snapshotID, reviewID); got != 1 {
		t.Fatalf("重新打開的待審要保全原證據：%d", got)
	}

	r.revoke(r.enforcedTakedown(child.ID))
	if got := r.matchReviewHolds(reviewID); got != 0 {
		t.Fatalf("作廢後仍保全 %d 筆", got)
	}
}

func (r *repostScreen) confirmed(bits int) catalog.Product {
	r.t.Helper()
	p := r.repost(r.near(bits))
	r.screen(p.ID)
	reviewID, version, _ := r.openReview(p.ID)
	r.resolve(reviewID, version, moderation.MatchReviewConfirm)
	return p
}

func (r *repostScreen) closeStore() {
	r.exec(`WITH closure AS (INSERT INTO seller.store_closures (store_id, closed_at) VALUES ($1, $2)),
		reason AS (INSERT INTO seller.store_closure_reasons (store_id, closed_at, kind, source_id, requested_at, cancel_unshipped_orders) VALUES ($1, $2, 'ACCOUNT_OWNER', '00000000-0000-0000-0000-000000000000', $2, false))
		UPDATE seller.stores SET status = 'CLOSED', current_closed_at = $2 WHERE store_id = $1`, r.storeID, r.now)
}

func TestRevokingTheSourceReopensAReviewOnlyWhileItsStoreIsNotRetired(t *testing.T) {
	t.Parallel()
	for name, retired := range map[string]bool{"店家已清除": true, "關店未清除": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newRepostScreen(t)
			middle := r.confirmed(24)
			middleMeasure := r.enforcedTakedown(middle.ID)
			child := r.repost(r.near(48))
			r.screen(child.ID)
			reviewID, version, snapshotID := r.openReview(child.ID)
			if snapshotID == nil {
				t.Fatal("待審沒有凍結證據快照")
			}
			r.resolve(reviewID, version, moderation.MatchReviewConfirm)
			childMeasure := r.enforcedTakedown(child.ID)
			r.closeStore()
			if retired {
				r.now = r.now.Add(721 * time.Hour)
				if _, err := r.seller.PurgePII(context.Background()); err != nil {
					t.Fatal(err)
				}
				if got := r.count(`SELECT count(*) FROM seller.stores WHERE store_id = $1 AND retired_at IS NOT NULL`, r.storeID); got != 1 {
					t.Fatalf("店家沒有清除：%d", got)
				}
				r.now = r.now.Add(4417 * time.Hour)
				if _, err := r.catalog.RunEvidenceCleanup(context.Background()); err != nil {
					t.Fatal(err)
				}
				if got := r.count(`SELECT count(*) FROM catalog.evidence_snapshots WHERE id = $1`, *snapshotID); got != 0 {
					t.Fatalf("保存期滿的快照沒有清掉：%d", got)
				}
			}

			r.revoke(middleMeasure)

			status, holds := "OPEN", 1
			if retired {
				status, holds = "CONFIRMED", 0
			}
			if got := r.count(`SELECT count(*) FROM moderation.match_reviews WHERE id = $1 AND status = $2`, reviewID, status); got != 1 {
				t.Fatalf("待審狀態不是 %s：%d", status, got)
			}
			if got := r.matchReviewHolds(reviewID); got != holds {
				t.Fatalf("MATCH_REVIEW 保全 = %d，預期 %d", got, holds)
			}
			if got := r.count(`SELECT count(*) FROM moderation.measures WHERE id = $1 AND status = 'ENFORCED'`, childMeasure.ID); got != 1 {
				t.Fatalf("待審自己的下架不該改變：%d", got)
			}
		})
	}
}

func (r *repostScreen) run(args moderation.RepostArgs) {
	r.t.Helper()
	if err := r.repostJob.Screen(context.Background(), args); err != nil {
		r.t.Fatal(err)
	}
}

func (r *repostScreen) reviews(id ids.ProductID) int {
	return r.count(`SELECT count(*) FROM moderation.match_reviews WHERE content_id = $1`, id)
}

func (r *repostScreen) snapshots(id ids.ProductID) int {
	return r.count(`SELECT count(*) FROM catalog.evidence_snapshots WHERE product_id = $1`, id)
}

func TestScreenThatOpensNoReviewLeavesNoSnapshot(t *testing.T) {
	t.Parallel()
	r := newRepostScreen(t)
	p := r.repost(r.near(24))
	r.exec(`INSERT INTO moderation.match_reviews (id, match_event_id, store_id, account_id, source_measure_id, content_kind, content_id, opened_at, due_at, created_at, updated_at)
		SELECT uuidv7(), uuidv7(), $1, $2, m.id, 'PRODUCT', $3, $4::timestamptz, $4::timestamptz + interval '2 days', $4::timestamptz, $4::timestamptz
		FROM moderation.measures m WHERE m.store_id = $1 ORDER BY m.created_at LIMIT 1`, r.storeID, r.accountID, p.ID, r.now)
	r.screen(p.ID)
	if got := r.count(`SELECT count(*) FROM moderation.match_reviews WHERE content_id = $1`, p.ID); got != 1 {
		t.Fatalf("已有待審時篩選又開了待審：%d", got)
	}
	if got := r.count(`SELECT count(*) FROM catalog.evidence_snapshots WHERE product_id = $1`, p.ID); got != 0 {
		t.Fatalf("不採取動作的篩選留下 %d 份快照，預期 0", got)
	}
}

func TestOpenedReviewHoldsItsSnapshotAgainstCleanup(t *testing.T) {
	t.Parallel()
	r := newRepostScreen(t)
	p := r.repost(r.near(24))
	r.screen(p.ID)
	reviewID, _, snapshotID := r.openReview(p.ID)
	if snapshotID == nil {
		t.Fatal("待審沒有帶快照")
	}
	if got := r.count(`SELECT count(*) FROM preservation.holds WHERE owner_module = 'catalog' AND subject_id = ($1::uuid)::text AND holder_kind = 'MATCH_REVIEW' AND holder_id = $2 AND until IS NULL`, *snapshotID, reviewID); got != 1 {
		t.Fatalf("待審快照沒有在同一個交易帶著自己的 MATCH_REVIEW 保全：%d", got)
	}
	r.exec(`UPDATE catalog.evidence_snapshots SET created_at = created_at - interval '48 hours' WHERE product_id = $1`, p.ID)
	if _, err := r.catalog.RunEvidenceCleanup(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := r.count(`SELECT count(*) FROM catalog.evidence_snapshots WHERE id = $1`, *snapshotID); got != 1 {
		t.Fatalf("有 MATCH_REVIEW 保全的快照被清掉：剩 %d", got)
	}
	frozen, err := r.catalog.GetEvidenceSnapshot(context.Background(), *snapshotID)
	if err != nil {
		t.Fatal(err)
	}
	if len(frozen.Content.Gallery) == 0 {
		t.Fatal("快照沒有圖片")
	}
	secureID := frozen.Content.Gallery[0].SecureAssetID
	r.exec(`DELETE FROM preservation.holds WHERE owner_module = 'catalog' AND subject_id = ($1::uuid)::text`, *snapshotID)
	if _, err := r.catalog.RunEvidenceCleanup(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := r.count(`SELECT count(*) FROM catalog.evidence_snapshots WHERE id = $1`, *snapshotID); got != 0 {
		t.Fatalf("保全放掉後快照沒被清掉：剩 %d", got)
	}
	if !r.deleted(secureID) {
		t.Fatalf("清掉快照時沒有對 SECURE 副本呼叫 MarkDeleted：state=%s", r.assetState(secureID))
	}
}
