//go:build integration

package moderation

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

const repostBody = "限量手作陶杯 現貨"

type repostWorld struct {
	*fixture
	tt      *testing.T
	storeID ids.StoreID
	source  social.Post
	hash    pdq.Hash
}

func newRepostWorld(t *testing.T) *repostWorld {
	t.Helper()
	f := setup(t)
	f.exec(t, `INSERT INTO bizcalendar.days (day, holiday, note)
SELECT d::date, EXTRACT(ISODOW FROM d)::int IN (6, 7), ''
FROM generate_series(date_trunc('year', $1::date)::date, (date_trunc('year', $1::date) + interval '2 years - 1 day')::date, '1 day'::interval) AS d
ON CONFLICT (day) DO NOTHING`, f.clock())
	w := &repostWorld{fixture: f, tt: t}
	w.storeID, _ = f.exposableStore(t)
	for i := range w.hash {
		w.hash[i] = byte(i * 37)
	}
	w.source = f.post(t, w.storeID, repostBody)
	w.setPDQ(w.source.ID, w.hash, 90)
	w.takeDown(t, w.storeID, contentkind.ContentRef{Kind: contentkind.Post, ID: w.source.ID})
	return w
}

func (f *fixture) contentTakedownInput(storeID ids.StoreID, refs ...contentkind.ContentRef) CreateMeasureInput {
	contents := make([]TakedownContent, len(refs))
	for i, r := range refs {
		choice, identity := f.allImages(r)
		contents[i] = TakedownContent{ContentRef: r, Images: choice, SeenIdentity: identity}
	}
	return CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(9), StoreID: storeID, Kind: MeasureContentTakedown, Statement: "下架", Note: "測試處置",
		Violation: &ViolationBasis{Finding: &NewFinding{Category: policy.Spam, Severity: SeverityLow}},
		Takedown:  &ContentTakedown{Contents: contents},
	}
}

func (f *fixture) takeDown(t *testing.T, storeID ids.StoreID, refs ...contentkind.ContentRef) ids.MeasureID {
	t.Helper()
	return mustV[CreateMeasureResult](t)(f.module.CreateMeasure(context.Background(), f.contentTakedownInput(storeID, refs...))).Measure.ID
}

func (w *repostWorld) postAsset(postID uuid.UUID) uuid.UUID {
	w.tt.Helper()
	var id uuid.UUID
	must(w.tt, w.db.Conn(context.Background()).QueryRow(context.Background(), "SELECT image_asset_id FROM social.posts WHERE id = $1", postID).Scan(&id))
	return id
}

func (w *repostWorld) setPDQ(postID uuid.UUID, hash pdq.Hash, quality int16) {
	w.tt.Helper()
	w.exec(w.tt, `UPDATE media.assets SET pdq_hash = $2, pdq_quality = $3 WHERE id = $1`, w.postAsset(postID), hash[:], quality)
}

func (w *repostWorld) near(bits int) pdq.Hash {
	h := w.hash
	for i := 0; i < bits; i++ {
		h[i/8] ^= 1 << (i % 8)
	}
	return h
}

func (w *repostWorld) repost(hash pdq.Hash) social.Post {
	t := w.tt
	t.Helper()
	p := w.post(t, w.storeID, repostBody)
	w.setPDQ(p.ID, hash, 80)
	return p
}

func (w *repostWorld) screen(id uuid.UUID) {
	w.tt.Helper()
	ctx := context.Background()
	hit, err := w.social.MatchContent(ctx, contentkind.ContentRef{Kind: contentkind.Post, ID: id}, ids.MeasureID{})
	must(w.tt, err)
	if !hit.Found {
		return
	}
	must(w.tt, w.db.InTx(ctx, func(ctx context.Context) error {
		enforced, err := w.module.LockRepostParties(ctx, hit.StoreID, hit.Candidate)
		if err != nil || !enforced {
			return err
		}
		evidence, current, err := w.social.FreezeMatched(ctx, contentkind.ContentRef{Kind: contentkind.Post, ID: id}, hit.Identity)
		if err != nil || !current {
			return err
		}
		_, err = w.module.AssessRepostInTx(ctx, AssessRepostInput{Identity: hit.Identity,
			StoreID: hit.StoreID, Content: contentkind.ContentRef{Kind: contentkind.Post, ID: id}, EvidenceRef: &evidence,
			Candidate: hit.Candidate, PDQDistance: hit.PDQDistance, TitleJaccard: hit.TitleJaccard, ContentAssetID: hit.ContentAssetID,
		})
		return err
	}))
}

func (w *repostWorld) openReview(postID uuid.UUID) (reviewID ids.MatchReviewID, version int64, snapshotID *uuid.UUID) {
	w.tt.Helper()
	must(w.tt, w.db.Conn(context.Background()).QueryRow(context.Background(),
		`SELECT id, version, evidence_snapshot_id FROM moderation.match_reviews WHERE content_kind = 'POST' AND content_id = $1 AND status = 'OPEN'`, postID).Scan(&reviewID, &version, &snapshotID))
	return reviewID, version, snapshotID
}

func (w *repostWorld) resolve(reviewID ids.MatchReviewID, version int64, decision MatchReviewDecision) {
	w.tt.Helper()
	in := ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: reviewID, ExpectedVersion: version, Decision: decision,
	}
	if decision == MatchReviewConfirm {
		in.Category = policy.Spam
		var snapshot *uuid.UUID
		must(w.tt, w.db.Conn(context.Background()).QueryRow(context.Background(), "SELECT evidence_snapshot_id FROM moderation.match_reviews WHERE id = $1", reviewID).Scan(&snapshot))
		if snapshot != nil {
			in.SeenSnapshotID, in.Images = snapshot, postImageChoice(w.tt, w, *snapshot)
		}
	}
	if decision == MatchReviewRelease {
		in.Correction.Reason = CorrectionNoViolation
	}
	_, err := w.module.ResolveMatchReview(context.Background(), in)
	must(w.tt, err)
}

func (w *repostWorld) publiclyVisible(id uuid.UUID) bool {
	w.tt.Helper()
	ctx := context.Background()
	_, err := w.social.PublicPost(ctx, social.Caller{}, id)
	if err != nil && apperr.KindOf(err) != apperr.KindNotFound {
		w.tt.Fatal(err)
	}
	feed := mustV[social.PostPage](w.tt)(w.social.ListFeed(ctx, social.Caller{}, nil, 50))
	return err == nil && slices.ContainsFunc(feed.Posts, func(p social.Post) bool { return p.ID == id })
}

func (w *repostWorld) store() seller.Store {
	w.tt.Helper()
	return mustV[seller.Store](w.tt)(w.sellerRd.Store(context.Background(), w.storeID))
}

func (w *repostWorld) mine(id uuid.UUID) social.Post {
	w.tt.Helper()
	return mustV[social.Post](w.tt)(w.social.MyPost(context.Background(), w.store(), id))
}

func (w *repostWorld) unpublished(id uuid.UUID) social.Post {
	w.tt.Helper()
	return mustV[social.Post](w.tt)(w.social.UnpublishPost(context.Background(), w.store(), id, w.mine(id).Version, nil))
}

func TestScreenHighConfidenceRepostIsTakenDownAutomatically(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	p := w.repost(w.near(4))
	if !w.publiclyVisible(p.ID) {
		t.Fatal("篩選前重刊貼文應公開")
	}
	w.screen(p.ID)
	if got := w.count(t, `SELECT count(*) FROM moderation.measure_contents c JOIN moderation.measures m ON m.id = c.measure_id WHERE c.content_kind = 'POST' AND c.content_id = $1 AND m.status = 'ENFORCED' AND m.derivation = 'CONTENT_MATCH'`, p.ID); got != 1 {
		t.Fatalf("高信心重刊的自動下架措施數 = %d，預期 1", got)
	}
	if w.publiclyVisible(p.ID) {
		t.Fatal("高信心自動下架後貼文仍公開")
	}
}

func TestScreenLowConfidenceRepostOpensReviewWithFrozenPDQAndKeepsPostPublic(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	p := w.repost(w.near(24))
	w.screen(p.ID)
	reviewID, version, snapshotID := w.openReview(p.ID)
	if snapshotID == nil {
		t.Fatal("低信心待審沒有凍結證據快照")
	}
	if got := w.count(t, `SELECT count(*) FROM preservation.holds WHERE owner_module = 'social' AND subject_id = ($1::uuid)::text AND holder_kind = 'MATCH_REVIEW' AND holder_id = $2`, *snapshotID, reviewID); got != 1 {
		t.Fatalf("待審快照的 MATCH_REVIEW 保全數 = %d，預期 1", got)
	}
	snaps := mustV[[]social.EvidenceSnapshot](t)(w.social.EvidenceSnapshotsByIDs(context.Background(), []uuid.UUID{*snapshotID}))
	frozen := w.near(24)
	if len(snaps) != 1 || snaps[0].Content.Body != repostBody || len(snaps[0].Content.Images) != 1 ||
		!slices.Equal(snaps[0].Content.Images[0].PDQHash, frozen[:]) || snaps[0].Content.Images[0].PDQQuality == nil || *snaps[0].Content.Images[0].PDQQuality != 80 {
		raw, _ := json.Marshal(snaps)
		t.Fatalf("快照沒有凍結當下的內文與圖片 PDQ：%s", raw)
	}
	if !w.publiclyVisible(p.ID) {
		t.Fatal("低信心待審中貼文應照常公開")
	}
	if got := w.mine(p.ID).Status; got != social.StatusPublished {
		t.Fatalf("待審不改賣家意圖：status = %s", got)
	}

	w.resolve(reviewID, version, MatchReviewRelease)
	if got := w.count(t, `SELECT count(*) FROM preservation.holds WHERE holder_kind = 'MATCH_REVIEW' AND holder_id = $1`, reviewID); got != 0 {
		t.Fatalf("放行後仍保全 %d 筆", got)
	}
	if !w.publiclyVisible(p.ID) {
		t.Fatal("放行後貼文沒有恢復公開")
	}
}

func TestReviewReopenedByARevocationStaysOpenUntilItsOwnTakedownIsRevoked(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := newRepostWorld(t)
	middle := w.confirmed(24)
	middleMeasure := w.takedownOf(middle.ID)
	child := w.repost(w.near(48))
	w.screen(child.ID)
	reviewID, version, _ := w.openReview(child.ID)
	held := func() int {
		t.Helper()
		return w.count(t, `SELECT count(*) FROM preservation.holds WHERE owner_module = 'social' AND holder_kind = 'MATCH_REVIEW' AND holder_id = $1`, reviewID)
	}
	w.resolve(reviewID, version, MatchReviewConfirm)
	if got := held(); got != 0 {
		t.Fatalf("確認後仍保全 %d 筆", got)
	}
	var childMeasure ids.MeasureID
	must(t, w.db.Conn(ctx).QueryRow(ctx, `SELECT measure_id FROM social.content_takedowns WHERE post_id = $1`, child.ID).Scan(&childMeasure))
	revoke := func(measureID ids.MeasureID) {
		t.Helper()
		current, err := w.module.CurrentMeasure(ctx, measureID)
		must(t, err)
		in := RevokeMeasureInput{Action: "test", MeasureID: measureID, ExpectedVersion: current.Version, AdminID: idfixture.Admin(7), Reason: RevokeAdminCorrection}
		if current.Derivation != nil && *current.Derivation == MeasureDerivationContentMatch {
			in.Correction.Reason = CorrectionNoViolation
		}
		_, err = w.module.RevokeMeasure(ctx, in)
		must(t, err)
	}

	revoke(middleMeasure)
	if got := w.count(t, `SELECT count(*) FROM moderation.match_reviews WHERE id = $1 AND status = 'OPEN'`, reviewID); got != 1 {
		t.Fatalf("撤銷中間措施要重新打開子貼文的待審：%d", got)
	}
	if got := held(); got != 1 {
		t.Fatalf("重新打開的待審要保全原證據：%d", got)
	}
	if w.publiclyVisible(child.ID) {
		t.Fatal("子貼文仍下架，卻公開")
	}

	revoke(childMeasure)
	if got := w.count(t, `SELECT count(*) FROM moderation.match_reviews WHERE id = $1 AND status = 'VOIDED'`, reviewID); got != 1 {
		t.Fatalf("撤銷子貼文自己的措施要作廢它的待審：%d", got)
	}
	if got := held(); got != 0 {
		t.Fatalf("作廢後仍保全 %d 筆", got)
	}
	if !w.publiclyVisible(child.ID) {
		t.Fatal("下架解除後，貼文沒有恢復公開")
	}
}

func TestConfirmingReviewRegistersFrozenPDQEvenAfterImageChangeOrDeletion(t *testing.T) {
	t.Parallel()
	for name, mutate := range map[string]func(w *repostWorld, p social.Post){
		"換圖改內文": func(w *repostWorld, p social.Post) {
			body := "完全不同的新內文"
			cur := w.mine(p.ID)
			_, err := w.social.UpdatePost(context.Background(), w.store(), social.UpdatePostInput{PostID: p.ID, Version: cur.Version, Body: &body, ImageToken: w.stageAs(w.tt, w.store().AccountID)}, nil)
			must(w.tt, err)
		},
		"刪除": func(w *repostWorld, p social.Post) {
			must(w.tt, w.social.DeleteOwnPost(context.Background(), w.store(), p.ID, w.mine(p.ID).Version, nil))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newRepostWorld(t)
			p := w.repost(w.near(24))
			w.screen(p.ID)
			reviewID, version, snapshotID := w.openReview(p.ID)
			mutate(w, p)
			w.resolve(reviewID, version, MatchReviewConfirm)
			var measureID ids.MeasureID
			var evidence *uuid.UUID
			must(t, w.db.Conn(context.Background()).QueryRow(context.Background(),
				`SELECT c.measure_id, c.evidence_snapshot_id FROM moderation.measure_contents c JOIN moderation.measures m ON m.id = c.measure_id WHERE c.content_kind = 'POST' AND c.content_id = $1 AND m.status = 'ENFORCED'`, p.ID).Scan(&measureID, &evidence))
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
			if got := w.count(t, `SELECT count(*) FROM preservation.holds WHERE subject_id = ($1::uuid)::text AND holder_kind = 'MEASURE' AND holder_id = $2`, *snapshotID, measureID); got != 1 {
				t.Fatalf("確認後快照的措施保全數 = %d，預期 1", got)
			}
		})
	}
}

func TestScreenCoversUnpublishedPostsAndSkipsDeletedOnes(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	down := w.repost(w.near(4))
	w.unpublished(down.ID)
	w.screen(down.ID)
	gone := w.repost(w.near(4))
	must(t, w.social.DeleteOwnPost(context.Background(), w.store(), gone.ID, w.mine(gone.ID).Version, nil))
	w.screen(gone.ID)
	if got := w.count(t, `SELECT count(*) FROM moderation.measure_contents WHERE content_id = $1`, down.ID); got != 1 {
		t.Fatalf("取消發布的貼文仍是可比對內容，自動下架 = %d，預期 1", got)
	}
	if got := w.count(t, `SELECT count(*) FROM moderation.match_reviews WHERE content_id = $1`, gone.ID); got != 0 {
		t.Fatalf("已刪貼文被篩選出 %d 筆待審", got)
	}
	if got := w.count(t, `SELECT count(*) FROM moderation.measure_contents WHERE content_id = $1`, gone.ID); got != 0 {
		t.Fatalf("已刪貼文被自動下架 %d 筆", got)
	}
}

func TestContentTakedownRollsBackWithTheCallersTransaction(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	p := f.post(t, storeID, "會被下架的貼文")
	other := f.post(t, storeID, "另一篇貼文")
	comment := mustV[social.Comment](t)(f.social.CreateComment(ctx, f.storeCaller(t, storeID), social.CommentInput{PostID: other.ID, Body: "會被下架的留言"}))
	errRollback := context.Canceled
	err := f.db.InTx(ctx, func(ctx context.Context) error {
		if _, err := f.module.CreateMeasureInTx(ctx, f.contentTakedownInput(storeID, contentkind.ContentRef{Kind: contentkind.Post, ID: p.ID}, contentkind.ContentRef{Kind: contentkind.Comment, ID: comment.ID})); err != nil {
			return err
		}
		return errRollback
	})
	if !errors.Is(err, errRollback) {
		t.Fatal(err)
	}
	for _, table := range []string{"social.content_takedowns", "social.evidence_snapshots", "moderation.measures", "moderation.measure_contents"} {
		if n := f.count(t, "SELECT count(*) FROM "+table); n != 0 {
			t.Errorf("回滾後 %s 還有 %d 列", table, n)
		}
	}
	if _, err := f.social.PublicPost(ctx, social.Caller{}, p.ID); err != nil {
		t.Fatalf("回滾後貼文照常可讀：%v", err)
	}
}

func TestContentTakedownWithAnUnavailableImagePersistsNoMeasure(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	p := f.post(t, storeID, "含圖片的貼文")
	var assetID ids.AssetID
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT image_asset_id FROM social.posts WHERE id = $1", p.ID).Scan(&assetID))
	must(t, f.db.InTx(ctx, func(ctx context.Context) error { return f.media.MarkDeleted(ctx, []ids.AssetID{assetID}) }))
	mustV[int](t)(f.media.ApplyDeletions(ctx))
	mustV[int](t)(f.media.DeleteAssets(ctx))
	_, err := f.module.CreateMeasure(ctx, f.contentTakedownInput(storeID, contentkind.ContentRef{Kind: contentkind.Post, ID: p.ID}))
	var unavailable *social.EvidenceImageUnavailableError
	if !errors.As(err, &unavailable) || unavailable.ContentID != p.ID {
		t.Fatalf("create measure error = %v, want EvidenceImageUnavailableError for %s", err, p.ID)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.measures"); n != 0 {
		t.Fatalf("failed takedown persisted %d measures", n)
	}
}

func TestContentTakedownStoresTheOwnersSnapshotReferences(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	p := f.post(t, storeID, "會被下架的貼文")
	other := f.post(t, storeID, "另一篇貼文")
	comment := mustV[social.Comment](t)(f.social.CreateComment(ctx, f.storeCaller(t, storeID), social.CommentInput{PostID: other.ID, Body: "會被下架的留言"}))
	entry := mustV[social.ForumEntry](t)(f.social.CreateForumEntry(ctx, f.storeCaller(t, storeID), social.ForumInput{StoreID: storeID, Body: "會被下架的討論"}))
	id := f.takeDown(t, storeID, contentkind.ContentRef{Kind: contentkind.Post, ID: p.ID}, contentkind.ContentRef{Kind: contentkind.Comment, ID: comment.ID}, contentkind.ContentRef{Kind: contentkind.ForumEntry, ID: entry.ID})
	if n := f.count(t, `SELECT count(*) FROM moderation.measure_contents c JOIN social.evidence_snapshots s ON s.id = c.evidence_snapshot_id AND s.content_id = c.content_id
WHERE c.measure_id = $1 AND c.evidence_owner_kind = 'SOCIAL'`, id); n != 3 {
		t.Fatalf("措施要存目標與 owner 快照參照：%d", n)
	}
}

func TestRevokedTakedownKeepsItsSnapshotThroughTheAppealPeriod(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	p := f.post(t, storeID, "會被下架的貼文")
	id := f.takeDown(t, storeID, contentkind.ContentRef{Kind: contentkind.Post, ID: p.ID})
	var snapshotID uuid.UUID
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT evidence_snapshot_id FROM moderation.measure_contents WHERE measure_id = $1", id).Scan(&snapshotID))
	remaining := func() int {
		t.Helper()
		return f.count(t, "SELECT count(*) FROM social.evidence_snapshots WHERE id = $1", snapshotID)
	}
	must(t, f.social.PurgeStoreContent(ctx, storeID))
	if n := remaining(); n != 1 {
		t.Fatalf("保全中的快照不被店家清除刪掉：%d", n)
	}
	f.revokeMeasure(t, id)
	must(t, f.social.PurgeStoreContent(ctx, storeID))
	if n := remaining(); n != 1 {
		t.Fatalf("撤銷後仍在申覆期內，快照不被清除刪掉：%d", n)
	}
	f.advance(retention.Period(retention.Appeal) + time.Hour)
	must(t, f.social.PurgeStoreContent(ctx, storeID))
	if n := remaining(); n != 0 {
		t.Fatalf("保存期限過了、不再保全的快照由清除刪掉：%d", n)
	}
}

func (f *fixture) storeCaller(t *testing.T, storeID ids.StoreID) social.Caller {
	t.Helper()
	st := mustV[seller.Store](t)(f.sellerRd.Store(context.Background(), storeID))
	return social.Caller{Store: &st}
}
