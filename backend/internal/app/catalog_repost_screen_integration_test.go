//go:build integration

package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch/pdq"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

type repostScreen struct {
	*visibilityFixture
	storeID, accountID int64
	source             catalog.Product
	hash               pdq.Hash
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
	f.media.Fingerprints[r.source.Gallery[0].AssetID] = media.ImageFingerprint{Hash: r.hash, Quality: 90}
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
	r.media.Fingerprints[p.Gallery[0].AssetID] = media.ImageFingerprint{Hash: hash, Quality: 80}
	r.rename(p.ID, r.source.Title)
	p, err := r.catalog.SetProductStatus(context.Background(), r.storeID, p.ID, r.ownProduct(p.ID).Version, catalog.StatusActive, nil)
	if err != nil {
		r.t.Fatal(err)
	}
	return p
}

func (r *repostScreen) ownProduct(id uuid.UUID) catalog.Product {
	r.t.Helper()
	p, err := r.catalog.Product(context.Background(), r.storeID, id)
	if err != nil {
		r.t.Fatal(err)
	}
	return p
}

func (r *repostScreen) rename(id uuid.UUID, title string) {
	r.t.Helper()
	cur := r.ownProduct(id)
	in := catalog.ProductInput{Title: title, CategoryID: cur.CategoryID, Skus: []catalog.SkuInput{{Currency: "TWD", Price: 120, StockQty: 5}}}
	for _, g := range cur.Gallery {
		in.Gallery = append(in.Gallery, catalog.Image{AssetID: g.AssetID, Alt: g.Alt})
	}
	if _, err := r.catalog.UpdateProduct(context.Background(), r.storeID, media.Uploader{ID: r.accountID}, id, cur.Version, in, nil); err != nil {
		r.t.Fatal(err)
	}
}

func (r *repostScreen) screen(id uuid.UUID) {
	r.t.Helper()
	if err := r.catalog.ScreenProduct(context.Background(), id); err != nil {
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

func (r *repostScreen) openReview(productID uuid.UUID) (reviewID uuid.UUID, version int64, snapshotID *uuid.UUID) {
	r.t.Helper()
	if err := r.d.Pool().QueryRow(context.Background(), `SELECT id, version, evidence_snapshot_id FROM seller.match_reviews WHERE content_kind = 'PRODUCT' AND content_id = $1 AND status = 'OPEN'`, productID).Scan(&reviewID, &version, &snapshotID); err != nil {
		r.t.Fatalf("讀 OPEN 待審：%v", err)
	}
	return reviewID, version, snapshotID
}

func (r *repostScreen) resolve(reviewID uuid.UUID, version int64, decision seller.MatchReviewDecision) {
	r.t.Helper()
	in := seller.ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: 7, Action: "test.match_review.resolve"}, ReviewID: reviewID, ExpectedVersion: version, Decision: decision,
	}
	if decision == seller.MatchReviewConfirm {
		in.Category = policy.Counterfeit
	}
	if _, err := r.seller.ResolveMatchReview(context.Background(), in); err != nil {
		r.t.Fatal(err)
	}
}

func TestScreenHighConfidenceRepostIsTakenDownAutomatically(t *testing.T) {
	t.Parallel()
	r := newRepostScreen(t)
	p := r.repost(r.near(4))
	r.expectBuyerVisibility(r.ownProduct(p.ID), true, "篩選前")
	r.screen(p.ID)
	if got := r.count(`SELECT count(*) FROM seller.measure_contents c JOIN seller.measures m ON m.id = c.measure_id WHERE c.content_kind = 'PRODUCT' AND c.content_id = $1 AND m.status = 'ENFORCED' AND m.derivation = 'CONTENT_MATCH'`, p.ID); got != 1 {
		t.Fatalf("高信心重刊的自動下架措施數 = %d，預期 1", got)
	}
	r.expectBuyerVisibility(r.ownProduct(p.ID), false, "高信心自動下架後")
	r.screen(p.ID)
	if got := r.count(`SELECT count(*) FROM seller.match_reviews WHERE content_kind = 'PRODUCT' AND content_id = $1`, p.ID); got != 1 {
		t.Fatalf("重跑篩選又開了待審：%d", got)
	}
}

func TestScreenLowConfidenceRepostOpensReviewWithFrozenPDQAndHidesProduct(t *testing.T) {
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
	r.expectBuyerVisibility(r.ownProduct(p.ID), false, "低信心待審中")

	_, err = r.catalog.SetProductStatus(context.Background(), r.storeID, p.ID, r.ownProduct(p.ID).Version, catalog.StatusActive, nil)
	if !errors.Is(err, catalog.ErrMatchReviewPending) {
		t.Fatalf("待審中再上架 err = %v，預期 ErrMatchReviewPending", err)
	}

	r.resolve(reviewID, version, seller.MatchReviewRelease)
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
			in := catalog.ProductInput{Title: "完全不同的新標題", CategoryID: cur.CategoryID, Skus: []catalog.SkuInput{{Currency: "TWD", Price: 120, StockQty: 5}}, Gallery: []catalog.Image{{Token: "replacement-image"}}}
			if _, err := r.catalog.UpdateProduct(context.Background(), r.storeID, media.Uploader{ID: r.accountID}, p.ID, cur.Version, in, nil); err != nil {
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
			r.resolve(reviewID, version, seller.MatchReviewConfirm)
			var measureID uuid.UUID
			var evidence *uuid.UUID
			if err := r.d.Pool().QueryRow(context.Background(), `SELECT c.measure_id, c.evidence_snapshot_id FROM seller.measure_contents c JOIN seller.measures m ON m.id = c.measure_id WHERE c.content_kind = 'PRODUCT' AND c.content_id = $1 AND m.status = 'ENFORCED'`, p.ID).Scan(&measureID, &evidence); err != nil {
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
	if got := r.count(`SELECT count(*) FROM seller.match_reviews WHERE content_id = ANY($1)`, []uuid.UUID{p.ID, deleted.ID}); got != 0 {
		t.Fatalf("草稿或已刪商品被篩選出 %d 筆待審", got)
	}
}

func TestScreenJobIsEnqueuedOnlyWhenTheWriteCommits(t *testing.T) {
	t.Parallel()
	r := newRepostScreen(t)
	jobs := func(id uuid.UUID) int {
		return r.count(`SELECT count(*) FROM river.river_job WHERE kind = 'catalog.screen_product' AND args->>'product_id' = $1`, id.String())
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

func (r *repostScreen) screenJobs(id uuid.UUID) int {
	return r.count(`SELECT count(*) FROM river.river_job WHERE kind = 'catalog.screen_product' AND args->>'product_id' = $1`, id.String())
}

func TestReleasedReviewRescreensOnlyContentEditedWhileHidden(t *testing.T) {
	t.Parallel()
	r := newRepostScreen(t)
	unchanged := r.repost(r.near(24))
	r.screen(unchanged.ID)
	reviewID, version, _ := r.openReview(unchanged.ID)
	before := r.screenJobs(unchanged.ID)
	r.resolve(reviewID, version, seller.MatchReviewRelease)
	if got := r.screenJobs(unchanged.ID); got != before {
		t.Fatalf("內容沒改的放行重排了篩選：%d→%d", before, got)
	}

	edited := r.repost(r.near(24))
	r.screen(edited.ID)
	reviewID, version, _ = r.openReview(edited.ID)
	r.rename(edited.ID, "待審期間改的標題")
	before = r.screenJobs(edited.ID)
	r.resolve(reviewID, version, seller.MatchReviewRelease)
	if got := r.screenJobs(edited.ID); got != before+1 {
		t.Fatalf("待審期間改過內容的放行沒有重排篩選：%d→%d", before, got)
	}
}

func TestRevokedTakedownRescreensContentEditedWhileHidden(t *testing.T) {
	t.Parallel()
	r := newRepostScreen(t)
	p := r.product(r.storeID, r.accountID, catalog.StatusActive, 5)
	measure := r.takedown(r.storeID, p.ID)
	r.rename(p.ID, "下架期間改的標題")
	before := r.screenJobs(p.ID)
	r.revoke(measure)
	if got := r.screenJobs(p.ID); got != before+1 {
		t.Fatalf("下架期間改過內容的撤銷沒有重排篩選：%d→%d", before, got)
	}
}

type editingSeller struct {
	*sellerMeasureLookup
	edit func(context.Context) error
}

func (s editingSeller) assessRepost(ctx context.Context, in seller.AssessRepostInput) (seller.AssessRepostResult, error) {
	if err := s.edit(ctx); err != nil {
		return seller.AssessRepostResult{}, err
	}
	return s.sellerMeasureLookup.assessRepost(ctx, in)
}

func (r *repostScreen) racingCatalog(edit func(context.Context) error) *catalog.Module {
	r.t.Helper()
	jc, err := jobs.NewInsertOnly(r.d)
	if err != nil {
		r.t.Fatal(err)
	}
	lookup := editingSeller{sellerMeasureLookup: &sellerMeasureLookup{module: r.seller}, edit: edit}
	now := func() time.Time { return r.now }
	return newCatalogWithContentMatch(r.d, r.bus, r.media, buyer.New(buyer.Deps{DB: r.d, Events: events.NewBus(), Now: now}), jc, lookup, contentmatch.New(r.d, now, uuid.NewV7), now, func(ctx context.Context, storeID int64) (int64, error) {
		store, err := r.seller.Store(ctx, storeID)
		return store.AccountID, err
	}, noLockStore)
}

func TestScreenFreezesTheScoredContentEvenWhenEditedBeforeAssessment(t *testing.T) {
	t.Parallel()
	r := newRepostScreen(t)
	p := r.repost(r.near(24))
	racing := r.racingCatalog(func(context.Context) error {
		_, err := r.d.Pool().Exec(context.Background(), `UPDATE catalog.products SET title = '篩選後才改的標題', content_version = content_version + 1 WHERE id = $1`, p.ID)
		return err
	})
	if err := racing.ScreenProduct(context.Background(), p.ID); err != nil {
		t.Fatal(err)
	}
	reviewID, version, snapshotID := r.openReview(p.ID)
	if snapshotID == nil {
		t.Fatal("待審沒有帶篩選時凍結的快照")
	}
	snap, err := r.catalog.GetEvidenceSnapshot(context.Background(), *snapshotID)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Content.Title != r.source.Title || snap.ContentVersion != p.Version {
		t.Fatalf("快照不是被計分的內容：title=%q version=%d，預期 %q version=%d", snap.Content.Title, snap.ContentVersion, r.source.Title, p.Version)
	}
	before := r.screenJobs(p.ID)
	r.resolve(reviewID, version, seller.MatchReviewRelease)
	if got := r.screenJobs(p.ID); got != before+1 {
		t.Fatalf("計分後才改的內容在放行時沒有重排篩選：%d→%d", before, got)
	}
}

func TestReleasedHighConfidenceReviewDoesNotRescreenUnchangedContent(t *testing.T) {
	t.Parallel()
	r := newRepostScreen(t)
	p := r.repost(r.near(4))
	r.screen(p.ID)
	reviewID, version, _ := r.openReview(p.ID)
	before := r.screenJobs(p.ID)
	r.resolve(reviewID, version, seller.MatchReviewRelease)
	if got := r.screenJobs(p.ID); got != before {
		t.Fatalf("內容沒改的高信心放行重排了篩選：%d→%d", before, got)
	}
}

func TestScreenThatOpensNoReviewLeavesNoSnapshot(t *testing.T) {
	t.Parallel()
	r := newRepostScreen(t)
	p := r.repost(r.near(24))
	r.exec(`INSERT INTO seller.match_reviews (id, match_event_id, store_id, account_id, source_measure_id, content_kind, content_id, opened_at, due_at, created_at, updated_at)
		SELECT uuidv7(), uuidv7(), $1, $2, m.id, 'PRODUCT', $3, $4::timestamptz, $4::timestamptz + interval '2 days', $4::timestamptz, $4::timestamptz
		FROM seller.measures m WHERE m.store_id = $1 ORDER BY m.created_at LIMIT 1`, r.storeID, r.accountID, p.ID, r.now)
	r.screen(p.ID)
	if got := r.count(`SELECT count(*) FROM seller.match_reviews WHERE content_id = $1`, p.ID); got != 1 {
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
	if status, err := r.media.CopyStatus(context.Background(), secureID); err != nil || status != media.CopyFailed {
		t.Fatalf("清掉快照時沒有對 SECURE 副本呼叫 MarkDeleted：status=%v err=%v", status, err)
	}
}
