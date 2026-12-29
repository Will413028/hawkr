//go:build integration

package moderation

import (
	"context"
	"slices"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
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
		"沒有選擇":   {func(c *TakedownContent) { c.Images = nil }, apperr.KindInvalidInput, "Takedown.Contents[0].Images"},
		"版本不符":   {func(c *TakedownContent) { c.SeenIdentity = "stale" }, apperr.KindVersionConflict, "Takedown.Contents[0].SeenIdentity"},
		"別的內容的圖": {func(c *TakedownContent) { c.Images = &contentaction.ImageChoice{AssetIDs: []uuid.UUID{uuid.NewV7()}} }, apperr.KindInvalidInput, "Takedown.Contents[0].Images"},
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
		hit, err := w.social.MatchContent(ctx, test.id, uuid.Nil())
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

func TestAutomaticTakedownRegistersSamplesOnlyFromTheConfirmedChoice(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := newRepostWorld(t)
	auto := w.repost(w.near(8))
	w.screen(auto.ID)
	if n := w.samplesOf(auto.ID); n != 0 {
		t.Fatalf("自動下架登記了 %d 筆樣本", n)
	}
	var autoMeasure uuid.UUID
	must(t, w.db.Conn(ctx).QueryRow(ctx, `SELECT measure_id FROM social.content_takedowns WHERE post_id = $1`, auto.ID).Scan(&autoMeasure))
	child := w.repost(w.near(32))
	w.screen(child.ID)
	reviewID, version, _ := w.openReview(child.ID)
	stale := uuid.NewV7()
	_, err := w.module.ResolveMatchReview(ctx, ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: 9, Action: "/test/Decide"}, ReviewID: reviewID, ExpectedVersion: version, Decision: MatchReviewConfirm, Category: policy.Spam,
		SeenSnapshotID: &stale, Images: &contentaction.ImageChoice{},
	})
	if apperr.KindOf(err) != apperr.KindVersionConflict || w.samplesOf(child.ID) != 0 {
		t.Fatalf("舊版本的確認要回版本衝突且不寫入：%v", err)
	}
	w.resolve(reviewID, version, MatchReviewConfirm)
	if n := w.samplesOf(child.ID); n != 1 {
		t.Fatalf("確認後樣本 = %d，預期 1", n)
	}
	current, err := w.module.CurrentMeasure(ctx, autoMeasure)
	must(t, err)
	_, err = w.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: autoMeasure, ExpectedVersion: current.Version, AdminID: 7, Reason: RevokeAdminCorrection})
	must(t, err)
	var reopened int64
	var snapshot uuid.UUID
	must(t, w.db.Conn(ctx).QueryRow(ctx, "SELECT version, evidence_snapshot_id FROM moderation.match_reviews WHERE id = $1 AND status = 'OPEN'", reviewID).Scan(&reopened, &snapshot))
	_, err = w.module.ResolveMatchReview(ctx, ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: 9, Action: "/test/Decide"}, ReviewID: reviewID, ExpectedVersion: reopened, Decision: MatchReviewConfirm, Category: policy.Spam,
		SeenSnapshotID: &snapshot, Images: &contentaction.ImageChoice{},
	})
	must(t, err)
	if n := w.samplesOf(child.ID); n != 0 {
		t.Fatalf("改選沒有違規圖片後樣本 = %d，預期 0", n)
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
		CaseID: c.ID, Version: c.Version, Actor: adminaudit.Actor{AdminID: 9, Action: "/test/Decide"}, Decision: DecisionViolation, Category: policy.Spam, Action: ActionTakedown,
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
