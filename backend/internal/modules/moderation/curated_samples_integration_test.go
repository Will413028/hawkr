//go:build integration

package moderation

import (
	"context"
	"slices"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (w *repostWorld) samplesOf(postID uuid.UUID) int {
	w.tt.Helper()
	return w.count(w.tt, "SELECT count(*) FROM contentmatch.bank_entries WHERE content_kind = 'POST' AND content_id = $1", postID)
}

func TestAdminTakedownOfAPostWithImagesNeedsAChoiceOfTheSeenVersion(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	p := w.repost(w.near(4))
	ref := contentkind.ContentRef{Kind: contentkind.Post, ID: p.ID}
	for name, test := range map[string]struct {
		change func(*TakedownContent)
		kind   apperr.Kind
		field  string
	}{
		"沒有選擇": {func(c *TakedownContent) { c.Images = nil }, apperr.KindInvalidInput, "Takedown.Contents[0].Images"},
		"版本不符": {func(c *TakedownContent) { c.SeenIdentity = "stale" }, apperr.KindVersionConflict, "Takedown.Contents[0].SeenIdentity"},
		"別的內容的圖": {func(c *TakedownContent) {
			c.Images = &contentaction.ImageChoice{AssetIDs: []ids.AssetID{ids.New[ids.AssetID](uuid.NewV7)}}
		}, apperr.KindInvalidInput, "Takedown.Contents[0].Images"},
	} {
		in := w.contentTakedownInput(w.storeID, ref)
		test.change(&in.Takedown.Contents[0])
		_, err := w.module.CreateMeasure(context.Background(), in)
		if apperr.KindOf(err) != test.kind || !slices.Equal(errField(err), []string{test.field}) {
			t.Errorf("%s：err = %v fields = %v", name, err, errField(err))
		}
		if n := w.count(t, "SELECT count(*) FROM moderation.measure_contents WHERE content_id = $1", p.ID); n != 0 || w.samplesOf(p.ID) != 0 || !w.publiclyVisible(p.ID) {
			t.Fatalf("%s：被拒絕時不能寫入：measure_contents = %d", name, n)
		}
	}
}

func TestAnImageThatWasNotChosenIsNotMatched(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := newRepostWorld(t)
	other := w.hash
	for i := range other {
		other[i] ^= 0xff
	}
	source := w.post(t, w.storeID, repostBody)
	w.setPDQ(source.ID, other, 90)
	in := w.contentTakedownInput(w.storeID, contentkind.ContentRef{Kind: contentkind.Post, ID: source.ID})
	in.Takedown.Contents[0].Images = &contentaction.ImageChoice{}
	mustV[CreateMeasureResult](t)(w.module.CreateMeasure(ctx, in))
	for name, test := range map[string]struct {
		id    uuid.UUID
		found bool
	}{
		"選了的圖": {w.repost(w.near(4)).ID, true},
		"沒選的圖": {w.repost(other).ID, false},
	} {
		hit, err := w.social.MatchContent(ctx, contentkind.ContentRef{Kind: contentkind.Post, ID: test.id}, ids.MeasureID{})
		must(t, err)
		if hit.Found != test.found {
			t.Errorf("%s：命中 = %t，預期 %t", name, hit.Found, test.found)
		}
	}
}

func TestTakedownRequestIDCoversTheImageChoice(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	p := w.repost(w.near(4))
	in := w.contentTakedownInput(w.storeID, contentkind.ContentRef{Kind: contentkind.Post, ID: p.ID})
	requestID := uuid.New()
	in.RequestID = &requestID
	chosen := in.Takedown.Contents[0].Images
	first := mustV[CreateMeasureResult](t)(w.module.CreateMeasure(context.Background(), in))
	again := mustV[CreateMeasureResult](t)(w.module.CreateMeasure(context.Background(), in))
	if again.Measure.ID != first.Measure.ID {
		t.Fatalf("同一選擇重送 = %s，預期原措施 %s", again.Measure.ID, first.Measure.ID)
	}
	in.Takedown.Contents[0].Images = &contentaction.ImageChoice{}
	if _, err := w.module.CreateMeasure(context.Background(), in); err == nil {
		t.Fatal("同一 request_id 換了選擇要被拒絕")
	}
	if w.samplesOf(p.ID) != len(chosen.AssetIDs) {
		t.Fatalf("樣本 = %d，預期 %d", w.samplesOf(p.ID), len(chosen.AssetIDs))
	}
}

func (w *repostWorld) takedownOf(postID uuid.UUID) ids.MeasureID {
	w.tt.Helper()
	var id ids.MeasureID
	must(w.tt, w.db.Conn(context.Background()).QueryRow(context.Background(), `SELECT measure_id FROM social.content_takedowns WHERE post_id = $1`, postID).Scan(&id))
	return id
}

func (w *repostWorld) confirmed(hashBits int) social.Post {
	w.tt.Helper()
	p := w.repost(w.near(hashBits))
	w.screen(p.ID)
	reviewID, version, _ := w.openReview(p.ID)
	w.resolve(reviewID, version, MatchReviewConfirm)
	if n := w.samplesOf(p.ID); n != 1 {
		w.tt.Fatalf("確認後樣本 = %d，預期 1", n)
	}
	return p
}

func (w *repostWorld) revokeTakedownOf(postID uuid.UUID) {
	w.tt.Helper()
	ctx := context.Background()
	current, err := w.module.CurrentMeasure(ctx, w.takedownOf(postID))
	must(w.tt, err)
	_, err = w.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: current.ID, ExpectedVersion: current.Version, AdminID: idfixture.Admin(7), Reason: RevokeAdminCorrection, Correction: CorrectionInput{Reason: CorrectionNoViolation}})
	must(w.tt, err)
}

func (w *repostWorld) confirmReopened(postID uuid.UUID, choice func(snapshot uuid.UUID) *contentaction.ImageChoice) {
	w.tt.Helper()
	reviewID, version, snapshot := w.openReview(postID)
	_, err := w.module.ResolveMatchReview(context.Background(), ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, ReviewID: reviewID, ExpectedVersion: version, Decision: MatchReviewConfirm,
		SeenSnapshotID: snapshot, Images: choice(*snapshot),
	})
	must(w.tt, err)
}

func (w *repostWorld) matched(postID uuid.UUID) bool {
	w.tt.Helper()
	hit, err := w.social.MatchContent(context.Background(), contentkind.ContentRef{Kind: contentkind.Post, ID: postID}, ids.MeasureID{})
	must(w.tt, err)
	return hit.Found
}

func TestAutomaticTakedownRegistersSamplesOnlyFromTheConfirmedChoice(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := newRepostWorld(t)
	backfills := func() int {
		t.Helper()
		return w.count(t, `SELECT count(*) FROM river.river_job WHERE kind = 'moderation.backfill_repost'`)
	}
	before := backfills()
	auto := w.repost(w.near(4))
	w.screen(auto.ID)
	if n := w.samplesOf(auto.ID); n != 0 || backfills() != before {
		t.Fatalf("自動下架登記了 %d 筆樣本、排了 %d 個回掃", n, backfills()-before)
	}
	reviewID, version, _ := w.openReview(auto.ID)
	stale := uuid.NewV7()
	_, err := w.module.ResolveMatchReview(ctx, ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, ReviewID: reviewID, ExpectedVersion: version, Decision: MatchReviewConfirm, Category: policy.Spam,
		SeenSnapshotID: &stale, Images: &contentaction.ImageChoice{},
	})
	if apperr.KindOf(err) != apperr.KindVersionConflict || w.samplesOf(auto.ID) != 0 {
		t.Fatalf("舊版本的確認要回版本衝突且不寫入：%v", err)
	}
	w.resolve(reviewID, version, MatchReviewConfirm)
	if n := w.samplesOf(auto.ID); n != 1 || backfills() != before+1 {
		t.Fatalf("確認後樣本 = %d、回掃 = %d，預期各 1", n, backfills()-before)
	}
}

func TestReconfirmingWithNoViolatingImageRemovesTheSamples(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	entry := w.confirmed(24)
	child := w.confirmed(48)
	w.revokeTakedownOf(entry.ID)
	w.confirmReopened(child.ID, func(uuid.UUID) *contentaction.ImageChoice { return &contentaction.ImageChoice{} })
	if n := w.samplesOf(child.ID); n != 0 {
		t.Fatalf("改選沒有違規圖片後樣本 = %d，預期 0", n)
	}
}

func TestReconfirmingTheSameImageKeepsItsSampleSoReleasedContentStaysReleased(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := newRepostWorld(t)
	entry := w.confirmed(24)
	source := w.confirmed(48)
	released := w.repost(w.near(72))
	w.screen(released.ID)
	reviewID, version, _ := w.openReview(released.ID)
	w.resolve(reviewID, version, MatchReviewRelease)
	sample := func() (id uuid.UUID) {
		t.Helper()
		must(t, w.db.Conn(ctx).QueryRow(ctx, "SELECT id FROM contentmatch.bank_entries WHERE content_id = $1", source.ID).Scan(&id))
		return id
	}
	kept := sample()
	w.revokeTakedownOf(entry.ID)
	w.confirmReopened(source.ID, func(snapshot uuid.UUID) *contentaction.ImageChoice { return postImageChoice(t, w, snapshot) })
	if got := sample(); got != kept {
		t.Fatalf("同一張圖再確認換了樣本 ID：%s -> %s", kept, got)
	}
	if w.matched(released.ID) {
		t.Fatal("放行過的內容在再確認後又命中")
	}
	mustV[int64](t)(contentmatch.New(contentmatch.Deps{DB: w.db, Now: w.clock, NewID: uuid.NewV7}).CleanupExpired(ctx))
	if n := w.count(t, "SELECT count(*) FROM contentmatch.match_releases WHERE content_id = $1", released.ID); n != 1 || w.matched(released.ID) {
		t.Fatalf("清理後放行紀錄 = %d，預期 1 且仍不命中", n)
	}
}

func TestASampleRemovedAfterTheMatchIsNotEnforced(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := newRepostWorld(t)
	p := w.repost(w.near(4))
	hit, err := w.social.MatchContent(ctx, contentkind.ContentRef{Kind: contentkind.Post, ID: p.ID}, ids.MeasureID{})
	must(t, err)
	if !hit.Found {
		t.Fatal("移除樣本前要命中")
	}
	w.exec(t, "DELETE FROM contentmatch.bank_entries WHERE id = $1", hit.Candidate.ID)
	must(t, w.db.InTx(ctx, func(ctx context.Context) error {
		enforced, err := w.module.LockRepostParties(ctx, hit.StoreID, hit.Candidate)
		if err != nil {
			return err
		}
		if enforced {
			t.Error("樣本已移除，鎖內重讀要當成來源已消失")
		}
		evidence, _, err := w.social.FreezeMatched(ctx, contentkind.ContentRef{Kind: contentkind.Post, ID: p.ID}, hit.Identity)
		if err != nil {
			return err
		}
		result, err := w.module.AssessRepostInTx(ctx, AssessRepostInput{
			Identity: hit.Identity, StoreID: hit.StoreID, Content: contentkind.ContentRef{Kind: contentkind.Post, ID: p.ID}, EvidenceRef: &evidence,
			Candidate: hit.Candidate, PDQDistance: hit.PDQDistance, TitleJaccard: hit.TitleJaccard, ContentAssetID: hit.ContentAssetID,
		})
		if err != nil {
			return err
		}
		if result.Action != AssessActionNone {
			t.Errorf("樣本已移除仍處置：%v", result.Action)
		}
		return nil
	}))
	if n := w.count(t, "SELECT count(*) FROM moderation.match_reviews WHERE content_id = $1", p.ID); n != 0 || !w.publiclyVisible(p.ID) {
		t.Fatalf("樣本已移除仍開了待審或下架：待審 %d", n)
	}
}

func TestCaseTakedownRegistersTheImagesOfTheSubmittedSnapshot(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := newRepostWorld(t)
	p := w.repost(w.near(20))
	c := w.openCase(t, Target{Kind: TargetPost, ContentID: p.ID})
	detail := mustV[CaseDetail](t)(w.module.Case(ctx, c.ID))
	submitted := detail.Snapshots[0]
	_, err := w.social.UpdatePost(ctx, w.store(), social.UpdatePostInput{PostID: p.ID, Version: w.mine(p.ID).Version, ImageToken: w.stageAs(t, w.store().AccountID)}, nil)
	must(t, err)
	snapshot := submitted.SnapshotID
	decide := DecideInput{
		CaseID: c.ID, Version: c.Version, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: DecisionViolation, Category: policy.Spam, Action: ActionTakedown,
		Text: "垃圾訊息", Severity: string(SeverityValues()[0]),
		Submission: &SubmissionRef{ReportID: submitted.ReportID, Seq: submitted.Seq}, SeenSnapshotID: &snapshot, Images: postImageChoice(t, w, snapshot),
	}
	mismatched, stale := decide, uuid.NewV7()
	mismatched.SeenSnapshotID = &stale
	if _, err := w.module.DecideCase(ctx, mismatched); apperr.KindOf(err) != apperr.KindVersionConflict || w.samplesOf(p.ID) != 0 {
		t.Fatalf("快照版本不符要回版本衝突且不寫入：%v", err)
	}
	mustV[CaseDetail](t)(w.module.DecideCase(ctx, decide))
	var hash []byte
	must(t, w.db.Conn(ctx).QueryRow(ctx, "SELECT pdq_hash FROM contentmatch.bank_entries WHERE content_id = $1", p.ID).Scan(&hash))
	if frozen := w.near(20); !slices.Equal(hash, frozen[:]) {
		t.Fatalf("登記的指紋 = %x，預期送出當下凍結的 %x", hash, frozen)
	}
}

func TestAChangedSecondContentIsNamedInTheError(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	first, second := w.repost(w.near(4)), w.repost(w.near(5))
	in := w.contentTakedownInput(w.storeID,
		contentkind.ContentRef{Kind: contentkind.Post, ID: first.ID}, contentkind.ContentRef{Kind: contentkind.Post, ID: second.ID})
	in.Takedown.Contents[1].SeenIdentity = "stale"
	_, err := w.module.CreateMeasure(context.Background(), in)
	if apperr.KindOf(err) != apperr.KindVersionConflict || !slices.Equal(errField(err), []string{"Takedown.Contents[1].SeenIdentity"}) {
		t.Fatalf("err = %v fields = %v", err, errField(err))
	}
}
