//go:build integration

package moderation

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var (
	noViolation = CorrectionInput{Reason: CorrectionNoViolation}
	everPeriod  = [2]time.Time{time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)}
)

func (w *repostWorld) flipped(spans ...[2]int) pdq.Hash {
	h := w.hash
	for _, span := range spans {
		for i := span[0]; i < span[1]; i++ {
			h[i/8] ^= 1 << (i % 8)
		}
	}
	return h
}

func (w *repostWorld) takenDown(hash pdq.Hash) (social.Post, ids.MeasureID) {
	w.tt.Helper()
	p := w.repost(hash)
	return p, w.takeDown(w.tt, w.storeID, contentkind.ContentRef{Kind: contentkind.Post, ID: p.ID})
}

func (w *repostWorld) screened(hash pdq.Hash) social.Post {
	w.tt.Helper()
	p := w.repost(hash)
	w.screen(p.ID)
	return p
}

func (w *repostWorld) release(postID uuid.UUID, correction CorrectionInput) error {
	w.tt.Helper()
	reviewID, version, _ := w.openReview(postID)
	_, err := w.module.ResolveMatchReview(context.Background(), ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: reviewID, ExpectedVersion: version,
		Decision: MatchReviewRelease, Correction: correction,
	})
	return err
}

func (w *repostWorld) sameImage(postID uuid.UUID) []ids.BankEntryID {
	w.tt.Helper()
	reviewID, _, _ := w.openReview(postID)
	samples, err := w.module.SameImageSamples(context.Background(), SameImageSubject{ReviewID: reviewID})
	must(w.tt, err)
	list := make([]ids.BankEntryID, len(samples))
	for i, sample := range samples {
		list[i] = sample.SampleID
	}
	return list
}

func (w *repostWorld) wrongSample(postID uuid.UUID) CorrectionInput {
	w.tt.Helper()
	return CorrectionInput{Reason: CorrectionWrongSample, SeenSampleIDs: w.sameImage(postID)}
}

func (w *repostWorld) revoke(measureID ids.MeasureID, correction CorrectionInput) error {
	w.tt.Helper()
	ctx := context.Background()
	current, err := w.module.CurrentMeasure(ctx, measureID)
	must(w.tt, err)
	_, err = w.module.RevokeMeasure(ctx, RevokeMeasureInput{
		Action: "test", MeasureID: measureID, ExpectedVersion: current.Version, AdminID: idfixture.Admin(7), Reason: RevokeAdminCorrection, Correction: correction,
	})
	return err
}

func (w *repostWorld) appeal(measureID ids.MeasureID) {
	w.tt.Helper()
	_, err := w.module.SubmitAppeal(context.Background(), SubmitAppealInput{
		AccountID: w.store().AccountID, MeasureID: measureID, ExpectedVersion: w.measureOf(w.tt, measureID).SellerVersion(), Reason: "內容並非重製",
	})
	must(w.tt, err)
}

func (w *repostWorld) decide(measureID ids.MeasureID, outcome RequestState, correction CorrectionInput) error {
	w.tt.Helper()
	_, err := decideMeasureAppeal(context.Background(), w.module, measureID, DecideAppealInput{
		Action: "test", AdminID: idfixture.Admin(7), ExpectedVersion: w.measureOf(w.tt, measureID).Version, Outcome: outcome, Reason: "覆核結果", Correction: correction,
	})
	return err
}

func (w *repostWorld) reviewStates(postID uuid.UUID) []string {
	w.tt.Helper()
	ctx := context.Background()
	rows, err := w.db.Conn(ctx).Query(ctx, `SELECT status, source_measure_id, measure_id IS NOT NULL FROM moderation.match_reviews WHERE content_id = $1 ORDER BY created_at, id`, postID)
	must(w.tt, err)
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (string, error) {
		var status string
		var source uuid.UUID
		var measured bool
		err := row.Scan(&status, &source, &measured)
		return fmt.Sprintf("%s %s %t", status, source, measured), err
	})
	must(w.tt, err)
	return out
}

func openOn(source ids.MeasureID, measured bool) string {
	return fmt.Sprintf("OPEN %s %t", source, measured)
}

func (w *repostWorld) expectOpen(name string, postID uuid.UUID, want ...string) {
	w.tt.Helper()
	open := slices.DeleteFunc(w.reviewStates(postID), func(s string) bool { return s[:4] != "OPEN" })
	if !slices.Equal(open, want) {
		w.tt.Errorf("%s：開著的待審 = %v，預期 %v", name, open, want)
	}
}

func (w *repostWorld) disabledSamples() int {
	w.tt.Helper()
	return w.count(w.tt, "SELECT count(*) FROM contentmatch.bank_entries WHERE disabled_at IS NOT NULL")
}

func (w *repostWorld) worker() *Repost {
	w.tt.Helper()
	log := slog.New(slog.DiscardHandler)
	return NewRepost(RepostDeps{
		DB: w.db, Jobs: mustV[*jobs.Client](w.tt)(jobs.NewInsertOnly(w.db, slog.New(slog.DiscardHandler))), Catalog: w.catalog, Social: w.social,
		ContentMatch: contentmatch.New(contentmatch.Deps{DB: w.db, Now: w.clock, NewID: uuid.NewV7}), Sanctions: w.module.Sanctions(), Logger: log,
	})
}

func queued[T any](w *repostWorld, kind, filter string) []T {
	w.tt.Helper()
	ctx := context.Background()
	rows, err := w.db.Conn(ctx).Query(ctx, `SELECT args FROM river.river_job WHERE kind = $1 `+filter+` ORDER BY id`, kind)
	must(w.tt, err)
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (T, error) {
		var args T
		err := row.Scan(&args)
		return args, err
	})
	must(w.tt, err)
	return out
}

func (w *repostWorld) runRematch() {
	w.tt.Helper()
	jobs := queued[ContentRematchArgs](w, "moderation.rematch_content", "")
	if len(jobs) == 0 {
		w.tt.Fatal("停用樣本後沒有排重新比對")
	}
	for _, args := range jobs {
		must(w.tt, w.worker().Rematch(context.Background(), args))
	}
	for _, args := range queued[ContentReassessArgs](w, "moderation.reassess_content", "") {
		must(w.tt, w.worker().Reassess(context.Background(), args))
	}
}

func wantRefused(t *testing.T, name string, err error, field string) {
	t.Helper()
	if apperr.KindOf(err) != apperr.KindInvalidInput || !slices.Equal(errField(err), []string{field}) {
		t.Errorf("%s：err = %v fields = %v，預期拒絕 %s", name, err, errField(err), field)
	}
}

func TestLiftingAContentMatchMeasureNeedsAReasonAndOtherLiftsRefuseOne(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	p := w.screened(w.near(4))
	measure := w.takedownOf(p.ID)
	wantRefused(t, "待審放行沒有原因", w.release(p.ID, CorrectionInput{}), "Correction.Reason")
	wantRefused(t, "撤銷沒有原因", w.revoke(measure, CorrectionInput{}), "Correction.Reason")
	reviewID, version, snapshot := w.openReview(p.ID)
	_, err := w.module.ResolveMatchReview(context.Background(), ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test"}, ReviewID: reviewID, ExpectedVersion: version, Decision: MatchReviewConfirm,
		Category: policy.Spam, SeenSnapshotID: snapshot, Images: postImageChoice(t, w, *snapshot), Correction: noViolation,
	})
	wantRefused(t, "確認待審帶原因", err, "Correction")
	wantRefused(t, "撤銷人工下架帶原因", w.revoke(w.takedownOf(w.source.ID), noViolation), "Correction")
	w.appeal(measure)
	wantRefused(t, "申覆成立沒有原因", w.decide(measure, RequestAccepted, CorrectionInput{}), "Correction.Reason")
	wantRefused(t, "駁回申覆帶原因", w.decide(measure, RequestRejected, noViolation), "Correction")
	if w.publiclyVisible(p.ID) || w.count(t, "SELECT count(*) FROM moderation.match_corrections") != 0 {
		t.Fatal("被拒絕的解除寫入了資料")
	}
}

func TestNoViolationThroughEveryEntryReleasesTheContentAndKeepsTheSample(t *testing.T) {
	t.Parallel()
	for name, lift := range map[string]func(*repostWorld, social.Post){
		"待審放行": func(w *repostWorld, p social.Post) { must(w.tt, w.release(p.ID, noViolation)) },
		"撤銷":   func(w *repostWorld, p social.Post) { must(w.tt, w.revoke(w.takedownOf(p.ID), noViolation)) },
		"申覆成立": func(w *repostWorld, p social.Post) {
			measure := w.takedownOf(p.ID)
			w.appeal(measure)
			must(w.tt, w.decide(measure, RequestAccepted, noViolation))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newRepostWorld(t)
			p := w.screened(w.near(4))
			lift(w, p)
			if w.matched(p.ID) || !w.matched(w.repost(w.near(6)).ID) {
				t.Fatal("放行的內容要不再命中，樣本要仍抓得到別的內容")
			}
			if w.disabledSamples() != 0 || w.count(t, "SELECT count(*) FROM moderation.match_corrections WHERE reason = 'NO_VIOLATION'") != 1 {
				t.Fatal("沒有違規不停用樣本，並留一筆判錯紀錄")
			}
		})
	}
}

func TestWrongSampleDisablesEverySampleOfTheImageAcrossMeasures(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := newRepostWorld(t)
	w.takenDown(w.near(2))
	p := w.screened(w.near(4))
	correction := w.wrongSample(p.ID)
	if len(correction.SeenSampleIDs) != 2 {
		t.Fatalf("同一張圖的樣本 = %d，預期 2", len(correction.SeenSampleIDs))
	}
	must(t, w.release(p.ID, correction))
	if w.disabledSamples() != 2 || !w.publiclyVisible(p.ID) || w.matched(w.repost(w.near(3)).ID) {
		t.Fatalf("停用 = %d，預期兩筆停用、內容公開、不再命中", w.disabledSamples())
	}
	if n := w.count(t, "SELECT count(*) FROM contentmatch.match_releases"); n != 0 {
		t.Fatalf("樣本錯了不寫放行紀錄：%d", n)
	}
	stats := mustV[CorrectionStats](t)(w.module.CorrectionStats(ctx, everPeriod[0], everPeriod[1]))
	want := CorrectionStats{LiftedMeasures: 1, WrongSample: 1, ImageChoices: 2}
	if stats != want {
		t.Fatalf("比例 = %+v，預期 %+v", stats, want)
	}
}

func TestAChangedSampleListIsAConflictAndWritesNothing(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	p := w.screened(w.near(4))
	correction := w.wrongSample(p.ID)
	w.takenDown(w.near(2))
	err := w.release(p.ID, correction)
	if apperr.KindOf(err) != apperr.KindVersionConflict || !slices.Equal(errField(err), []string{"Correction.SeenSampleIDs"}) {
		t.Fatalf("清單變動要回可重新整理的衝突：%v", err)
	}
	written := w.count(t, "SELECT (SELECT count(*) FROM moderation.match_corrections) + (SELECT count(*) FROM contentmatch.image_clearances)")
	if written != 0 || w.disabledSamples() != 0 || w.publiclyVisible(p.ID) {
		t.Fatalf("衝突仍寫入：紀錄 %d、停用 %d", written, w.disabledSamples())
	}
}

func TestContentThatAlsoMatchesAnotherViolatingImageNeverBecomesPublic(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	_, other := w.takenDown(w.near(24))
	p := w.screened(w.near(10))
	old := w.takedownOf(p.ID)
	must(t, w.release(p.ID, w.wrongSample(p.ID)))
	if w.publiclyVisible(p.ID) || w.takedownOf(p.ID) == old {
		t.Fatal("還命中另一張違規圖要換成新來源的下架，不能公開")
	}
	w.expectOpen("換新來源", p.ID, openOn(other, true))
}

func TestASampleDisabledAfterTheMatchIsNotEnforced(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := newRepostWorld(t)
	p := w.repost(w.near(4))
	hit, err := w.social.MatchContent(ctx, contentkind.ContentRef{Kind: contentkind.Post, ID: p.ID}, ids.MeasureID{})
	must(t, err)
	if !hit.Found {
		t.Fatal("停用前要命中")
	}
	w.exec(t, "UPDATE contentmatch.bank_entries SET disabled_at = now(), disabled_by_correction_id = gen_random_uuid() WHERE id = $1", hit.Candidate.ID)
	must(t, w.db.InTx(ctx, func(ctx context.Context) error {
		enforced, err := w.module.LockRepostParties(ctx, hit.StoreID, hit.Candidate)
		if err != nil {
			return err
		}
		if enforced {
			t.Error("樣本已停用，鎖內重讀要當成來源已消失")
		}
		evidence, _, err := w.social.FreezeMatched(ctx, contentkind.ContentRef{Kind: contentkind.Post, ID: p.ID}, hit.Identity)
		if err != nil {
			return err
		}
		result, err := w.module.AssessRepostInTx(ctx, AssessRepostInput{
			Identity: hit.Identity, StoreID: hit.StoreID, Content: contentkind.ContentRef{Kind: contentkind.Post, ID: p.ID}, EvidenceRef: &evidence,
			Candidate: hit.Candidate, PDQDistance: hit.PDQDistance, TitleJaccard: hit.TitleJaccard, ContentAssetID: hit.ContentAssetID,
		})
		if err == nil && result.Action != AssessActionNone {
			t.Errorf("樣本已停用仍處置：%v", result.Action)
		}
		return err
	}))
	if n := w.count(t, "SELECT count(*) FROM moderation.match_reviews WHERE content_id = $1", p.ID); n != 0 || !w.publiclyVisible(p.ID) {
		t.Fatalf("樣本已停用仍開了待審或下架：待審 %d", n)
	}
}

func TestRematchReopensConfirmedContentThatRestsOnlyOnDisabledImages(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	only := w.confirmed(8)
	untouched := w.screened(w.near(6))
	reviewID, version, snapshot := w.openReview(untouched.ID)
	_, err := w.module.ResolveMatchReview(context.Background(), ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "test"}, ReviewID: reviewID, ExpectedVersion: version, Decision: MatchReviewConfirm,
		Category: policy.Spam, SeenSnapshotID: snapshot, Images: &contentaction.ImageChoice{},
	})
	must(t, err)
	trigger := w.screened(w.near(2))
	must(t, w.release(trigger.ID, w.wrongSample(trigger.ID)))
	before := w.reviewStates(untouched.ID)
	w.runRematch()
	source := w.takedownOf(w.source.ID)
	w.expectOpen("只靠停用圖成立", only.ID, openOn(source, true))
	if w.publiclyVisible(only.ID) {
		t.Fatal("已確認的下架不能自動撤銷")
	}
	if got := w.reviewStates(untouched.ID); !slices.Equal(got, before) || w.publiclyVisible(untouched.ID) {
		t.Fatalf("沒有違規圖片的下架不動：%v -> %v", before, got)
	}
	reopened := w.reviewStates(only.ID)
	w.runRematch()
	if got := w.reviewStates(only.ID); !slices.Equal(got, reopened) {
		t.Fatalf("重跑結果不同：%v -> %v", reopened, got)
	}
}

func TestRematchOfUnconfirmedContentFollowsTheRemainingHit(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	source := w.takedownOf(w.source.ID)
	revoked := record[MeasureRevoked](w.fixture)
	lifted := w.screened(w.flipped([2]int{180, 184}))
	swapped := w.screened(w.flipped([2]int{0, 15}))
	voided := w.screened(w.flipped([2]int{140, 164}))
	pending := w.screened(w.flipped([2]int{60, 84}))
	demoted := w.screened(w.flipped([2]int{100, 110}))
	appealed := w.screened(w.flipped([2]int{170, 174}))
	appealedMeasure := w.takedownOf(appealed.ID)
	w.appeal(appealedMeasure)
	_, swappedSource := w.takenDown(w.flipped([2]int{0, 30}))
	_, pendingSource := w.takenDown(w.flipped([2]int{60, 96}))
	_, demotedSource := w.takenDown(w.flipped([2]int{100, 135}))
	trigger := w.screened(w.flipped([2]int{200, 204}))
	replacedMeasure, releasedMeasure := w.takedownOf(swapped.ID), w.takedownOf(demoted.ID)
	must(t, w.release(trigger.ID, w.wrongSample(trigger.ID)))
	all := []social.Post{lifted, swapped, voided, pending, demoted, appealed}
	for _, p := range []social.Post{lifted, swapped, demoted, appealed} {
		if w.publiclyVisible(p.ID) {
			t.Fatal("重新比對前要維持原狀")
		}
	}
	w.runRematch()
	check := func() {
		t.Helper()
		for name, p := range map[string]social.Post{"下架改公開": lifted, "只有待審作廢": voided} {
			w.expectOpen(name, p.ID)
			if !w.publiclyVisible(p.ID) {
				t.Errorf("%s：要公開", name)
			}
		}
		w.expectOpen("換新來源的下架", swapped.ID, openOn(swappedSource, true))
		w.expectOpen("待審不升級成下架", pending.ID, openOn(pendingSource, false))
		w.expectOpen("低信心改人工", demoted.ID, openOn(demotedSource, false))
		w.expectOpen("申覆中不撤銷", appealed.ID, openOn(source, true))
		for name, test := range map[string]struct {
			id      uuid.UUID
			visible bool
		}{"換新來源": {swapped.ID, false}, "待審": {pending.ID, true}, "低信心": {demoted.ID, true}, "申覆中": {appealed.ID, false}} {
			if w.publiclyVisible(test.id) != test.visible {
				t.Errorf("%s：公開 = %t，預期 %t", name, !test.visible, test.visible)
			}
		}
	}
	check()
	replacedBy := map[ids.MeasureID]ids.MeasureID{}
	for _, event := range revoked.all() {
		replacedBy[event.MeasureID] = event.ReplacedByMeasureID
	}
	if got := replacedBy[replacedMeasure]; got != w.takedownOf(swapped.ID) || got == replacedMeasure {
		t.Errorf("換新來源的撤銷事件要帶新處分：%s", got)
	}
	if got, ok := replacedBy[releasedMeasure]; !ok || !got.IsZero() {
		t.Errorf("改成待審是解除，不帶取代者：%t %s", ok, got)
	}
	var before []string
	for _, p := range all {
		before = append(before, w.reviewStates(p.ID)...)
	}
	w.runRematch()
	check()
	var after []string
	for _, p := range all {
		after = append(after, w.reviewStates(p.ID)...)
	}
	if !slices.Equal(before, after) {
		t.Fatalf("重跑結果不同：%v -> %v", before, after)
	}
}

func TestReconfirmingADisabledImageEnablesItsSample(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	entry := w.confirmed(24)
	source := w.confirmed(48)
	w.exec(t, "UPDATE contentmatch.bank_entries SET disabled_at = now(), disabled_by_correction_id = gen_random_uuid() WHERE content_id = $1", source.ID)
	w.revokeTakedownOf(entry.ID)
	w.confirmReopened(source.ID, func(snapshot uuid.UUID) *contentaction.ImageChoice { return postImageChoice(t, w, snapshot) })
	if n := w.count(t, "SELECT count(*) FROM contentmatch.bank_entries WHERE content_id = $1 AND disabled_at IS NULL", source.ID); n != 1 {
		t.Fatalf("重新選取後啟用的樣本 = %d，預期 1", n)
	}
}

func (w *repostWorld) cleared(hash pdq.Hash) bool {
	w.tt.Helper()
	asset := ids.New[ids.AssetID](uuid.NewV7)
	times, err := w.module.PriorClearanceTimes(context.Background(), w.storeID, []contentaction.ImagePrint{{AssetID: asset, Fingerprint: hash, Detectable: true}})
	must(w.tt, err)
	_, ok := times[asset]
	return ok
}

func TestTheVerdictOutlivesTheSourceMeasure(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	p := w.screened(w.near(4))
	must(t, w.release(p.ID, w.wrongSample(p.ID)))
	must(t, w.revoke(w.takedownOf(w.source.ID), CorrectionInput{}))
	if !w.cleared(w.near(5)) || w.cleared(w.near(40)) {
		t.Fatal("來源處分撤銷後，相近的圖仍要提示，不相近的不提示")
	}
}

func TestReactivatingSamplesWithdrawsTheVerdictAndTheBackfillOnlyOpensReviews(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := newRepostWorld(t)
	p := w.screened(w.near(4))
	measure := w.takedownOf(p.ID)
	must(t, w.revoke(measure, w.wrongSampleOfMeasure(measure)))
	later := w.repost(w.near(3))
	corrections := mustV[[]SampleCorrection](t)(w.module.SampleCorrections(ctx, measure))
	if len(corrections) != 1 || !corrections[0].CanReactivate() {
		t.Fatalf("判錯紀錄 = %+v", corrections)
	}
	backfills := len(queued[RepostBackfillArgs](w, "moderation.backfill_repost", ""))
	in := ReactivateSamplesInput{Action: "test", CorrectionID: corrections[0].ID, AdminID: idfixture.Admin(9)}
	mustV[SampleCorrection](t)(w.module.ReactivateSamples(ctx, in))
	if _, err := w.module.ReactivateSamples(ctx, in); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("重複啟用要被拒絕：%v", err)
	}
	reread := mustV[[]SampleCorrection](t)(w.module.SampleCorrections(ctx, measure))
	if len(reread) != 1 || reread[0].ReactivatedByAdminID == nil || *reread[0].ReactivatedByAdminID != idfixture.Admin(9) || reread[0].ReactivatedAt == nil {
		t.Fatalf("重讀的判錯紀錄要帶啟用者與時間：%+v", reread)
	}
	if w.disabledSamples() != 0 || w.cleared(w.near(5)) {
		t.Fatal("重新啟用要啟用樣本並撤回判定")
	}
	queuedBackfills := queued[RepostBackfillArgs](w, "moderation.backfill_repost", "")
	if len(queuedBackfills) <= backfills {
		t.Fatal("重新啟用沒有排回掃")
	}
	worker := w.worker()
	for _, args := range queuedBackfills[backfills:] {
		must(t, worker.Backfill(ctx, args))
	}
	for _, args := range queued[RepostArgs](w, "moderation.screen_content", "AND args ? 'measure_id'") {
		must(t, worker.Screen(ctx, args))
	}
	w.expectOpen("回掃", later.ID, openOn(w.takedownOf(w.source.ID), false))
	if !w.publiclyVisible(later.ID) {
		t.Fatal("回掃只開待審，不能自動下架")
	}
}

func (w *repostWorld) wrongSampleOfMeasure(measureID ids.MeasureID) CorrectionInput {
	w.tt.Helper()
	samples, err := w.module.SameImageSamples(context.Background(), SameImageSubject{MeasureID: measureID})
	must(w.tt, err)
	if len(samples) == 0 {
		w.tt.Fatal(errors.New("沒有可停用的樣本"))
	}
	out := CorrectionInput{Reason: CorrectionWrongSample}
	for _, sample := range samples {
		out.SeenSampleIDs = append(out.SeenSampleIDs, sample.SampleID)
	}
	return out
}

func (w *repostWorld) closeStore() {
	w.tt.Helper()
	w.exec(w.tt, `WITH closure AS (INSERT INTO seller.store_closures (store_id, closed_at) VALUES ($1, $2)),
reason AS (INSERT INTO seller.store_closure_reasons (store_id, closed_at, kind, source_id, requested_at, cancel_unshipped_orders) VALUES ($1, $2, 'ACCOUNT_OWNER', '00000000-0000-0000-0000-000000000000', $2, false))
UPDATE seller.stores SET status = 'CLOSED', current_closed_at = $2 WHERE store_id = $1`, w.storeID, w.clock())
}

func (w *repostWorld) reopenStore() {
	w.tt.Helper()
	w.exec(w.tt, `WITH closure AS (UPDATE seller.store_closures SET reopened_at = $2 WHERE store_id = $1 AND reopened_at IS NULL)
UPDATE seller.stores SET status = 'ACTIVE', current_closed_at = NULL WHERE store_id = $1`, w.storeID, w.clock())
}

func (w *repostWorld) retireStore() {
	w.tt.Helper()
	w.closeStore()
	w.exec(w.tt, `UPDATE seller.stores SET retired_at = $2, description = NULL, prize = NULL, website_url = NULL,
logo_key = NULL, logo_asset_id = NULL, cover_key = NULL, cover_asset_id = NULL WHERE store_id = $1`, w.storeID, w.clock())
}

func TestRematchIgnoresAConfirmedReviewWhoseMeasureWasRevoked(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	p := w.screened(w.near(4))
	reviewID, version, _ := w.openReview(p.ID)
	w.resolve(reviewID, version, MatchReviewConfirm)
	must(t, w.revoke(w.takedownOf(p.ID), noViolation))
	w.exec(t, "UPDATE social.posts SET body = body || ' 改' WHERE id = $1", p.ID)
	w.screen(p.ID)
	if w.publiclyVisible(p.ID) {
		t.Fatal("改過的內容要再被自動下架")
	}
	trigger := w.screened(w.near(2))
	must(t, w.release(trigger.ID, w.wrongSample(trigger.ID)))
	w.runRematch()
	if !w.publiclyVisible(p.ID) {
		t.Fatalf("停用樣本後新的自動下架要解除：%v", w.reviewStates(p.ID))
	}
}

func TestReplacementDispositionsAreCreatedForAClosedStore(t *testing.T) {
	t.Parallel()
	t.Run("同一交易", func(t *testing.T) {
		t.Parallel()
		w := newRepostWorld(t)
		_, other := w.takenDown(w.near(24))
		p := w.screened(w.near(10))
		correction := w.wrongSample(p.ID)
		w.closeStore()
		must(t, w.release(p.ID, correction))
		w.reopenStore()
		w.expectOpen("換新來源", p.ID, openOn(other, true))
		if w.publiclyVisible(p.ID) {
			t.Fatal("重開後仍命中違規圖的內容不能公開")
		}
	})
	t.Run("背景", func(t *testing.T) {
		t.Parallel()
		w := newRepostWorld(t)
		swapped := w.screened(w.flipped([2]int{0, 15}))
		_, other := w.takenDown(w.flipped([2]int{0, 30}))
		trigger := w.screened(w.flipped([2]int{200, 204}))
		must(t, w.release(trigger.ID, w.wrongSample(trigger.ID)))
		w.closeStore()
		w.runRematch()
		w.reopenStore()
		w.expectOpen("換新來源", swapped.ID, openOn(other, true))
		if w.publiclyVisible(swapped.ID) {
			t.Fatal("重開後仍命中違規圖的內容不能公開")
		}
	})
}

func TestRematchLeavesARetiredStoreAlone(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	p := w.screened(w.near(4))
	measure := w.takedownOf(p.ID)
	before := w.reviewStates(p.ID)
	trigger := w.screened(w.near(2))
	must(t, w.release(trigger.ID, w.wrongSample(trigger.ID)))
	w.retireStore()
	w.runRematch()
	if got := w.reviewStates(p.ID); !slices.Equal(got, before) || w.takedownOf(p.ID) != measure {
		t.Fatalf("已清除的店家不動：%v -> %v", before, got)
	}
}

func TestASampleReactivatedWhileTheJobWaitsForTheLockIsNotActedOn(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := newRepostWorld(t)
	p := w.screened(w.near(4))
	measure := w.takedownOf(p.ID)
	before := w.reviewStates(p.ID)
	trigger := w.screened(w.near(2))
	must(t, w.release(trigger.ID, w.wrongSample(trigger.ID)))
	for _, args := range queued[ContentRematchArgs](w, "moderation.rematch_content", "") {
		must(t, w.worker().Rematch(ctx, args))
	}
	var job *ContentReassessArgs
	for _, args := range queued[ContentReassessArgs](w, "moderation.reassess_content", "") {
		if args.ContentID == p.ID {
			job = &args
		}
	}
	if job == nil {
		t.Fatal("沒有排這件內容的重新比對")
	}
	done := make(chan error, 1)
	worker := w.worker()
	must(t, w.db.InTx(ctx, func(txCtx context.Context) error {
		if _, err := w.module.ReactivateSamples(txCtx, ReactivateSamplesInput{Action: "test", CorrectionID: job.CorrectionID, AdminID: idfixture.Admin(9)}); err != nil {
			return err
		}
		go func() { done <- worker.Reassess(ctx, *job) }()
		for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			var waiting int
			if err := w.db.Conn(ctx).QueryRow(ctx, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'").Scan(&waiting); err != nil {
				return err
			}
			if waiting > 0 {
				return nil
			}
			if time.Now().After(deadline) {
				return errors.New("重新比對沒有在帳號鎖上等待")
			}
		}
	}))
	must(t, <-done)
	if got := w.reviewStates(p.ID); !slices.Equal(got, before) || w.publiclyVisible(p.ID) || w.takedownOf(p.ID) != measure {
		t.Fatalf("樣本已重新啟用仍處理了內容：%v -> %v", before, got)
	}
}

func TestReactivatingOnlyCoversSamplesThatCorrectionStillDisables(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := newRepostWorld(t)
	p := w.screened(w.near(4))
	first := w.takedownOf(p.ID)
	must(t, w.revoke(first, w.wrongSampleOfMeasure(first)))
	w.exec(t, "UPDATE contentmatch.bank_entries SET disabled_at = NULL, disabled_by_correction_id = NULL")
	q := w.screened(w.near(3))
	second := w.takedownOf(q.ID)
	must(t, w.revoke(second, w.wrongSampleOfMeasure(second)))
	disabled := w.disabledSamples()
	old := mustV[[]SampleCorrection](t)(w.module.SampleCorrections(ctx, first))
	if len(old) != 1 || !old[0].CanReactivate() || old[0].ReactivatableSamples != 0 {
		t.Fatalf("樣本已改由另一筆停用，舊紀錄只能撤回判定：%+v", old)
	}
	in := ReactivateSamplesInput{Action: "test", CorrectionID: old[0].ID, AdminID: idfixture.Admin(9)}
	mustV[SampleCorrection](t)(w.module.ReactivateSamples(ctx, in))
	if _, err := w.module.ReactivateSamples(ctx, in); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("判定撤回後要被拒絕：%v", err)
	}
	if got := w.disabledSamples(); got != disabled || disabled == 0 {
		t.Fatalf("停用樣本 %d -> %d", disabled, got)
	}
	current := mustV[[]SampleCorrection](t)(w.module.SampleCorrections(ctx, second))
	if len(current) != 1 || !current[0].CanReactivate() {
		t.Fatalf("停用它的紀錄要能重新啟用：%+v", current)
	}
}

func TestAPendingReviewJudgedAsAWrongSampleKeepsAReactivatableRecord(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := newRepostWorld(t)
	p := w.screened(w.near(24))
	reviewID, _, _ := w.openReview(p.ID)
	must(t, w.release(p.ID, w.wrongSample(p.ID)))
	records := mustV[[]SampleCorrection](t)(w.module.ReviewSampleCorrections(ctx, reviewID))
	if len(records) != 1 || records[0].Reason != CorrectionWrongSample || !records[0].CanReactivate() {
		t.Fatalf("待審的判錯紀錄 = %+v", records)
	}
	mustV[SampleCorrection](t)(w.module.ReactivateSamples(ctx, ReactivateSamplesInput{Action: "test", CorrectionID: records[0].ID, AdminID: idfixture.Admin(9)}))
	if w.disabledSamples() != 0 {
		t.Fatal("重新啟用後仍有停用樣本")
	}
}

func TestAClearedSnapshotNeitherHidesASampleNorLiftsConfirmedContent(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := newRepostWorld(t)
	only := w.confirmed(8)
	before := w.reviewStates(only.ID)
	trigger := w.screened(w.near(2))
	w.exec(t, "DELETE FROM social.evidence_snapshots WHERE content_id IN ($1, $2)", w.source.ID, only.ID)
	reviewID, _, _ := w.openReview(trigger.ID)
	samples := mustV[[]SameImageSample](t)(w.module.SameImageSamples(ctx, SameImageSubject{ReviewID: reviewID}))
	if len(samples) != 2 || !samples[0].SecureAssetID.IsZero() || !samples[1].SecureAssetID.IsZero() {
		t.Fatalf("快照清掉的樣本仍要列出、沒有圖片：%+v", samples)
	}
	must(t, w.release(trigger.ID, w.wrongSample(trigger.ID)))
	w.runRematch()
	if got := w.reviewStates(only.ID); !slices.Equal(got, before) || w.publiclyVisible(only.ID) {
		t.Fatalf("判斷不了時不動：%v -> %v", before, got)
	}
}

func TestRematchReopensContentThroughItsOwnDisabledSampleWhenTheHitPointsElsewhere(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	only := w.confirmed(24)
	trigger := w.screened(w.near(36))
	must(t, w.release(trigger.ID, w.wrongSample(trigger.ID)))
	if w.disabledSamples() != 1 {
		t.Fatalf("停用樣本 = %d，預期只停用那篇自己登記的樣本", w.disabledSamples())
	}
	w.runRematch()
	w.expectOpen("自己的樣本停用", only.ID, openOn(w.takedownOf(w.source.ID), true))
	if w.publiclyVisible(only.ID) {
		t.Fatal("已確認的下架不能自動撤銷")
	}
}

func (w *repostWorld) product(hashes ...pdq.Hash) ids.ProductID {
	t := w.tt
	t.Helper()
	account := mustV[seller.Store](t)(w.sellerRd.Store(context.Background(), w.storeID)).AccountID
	id := w.listedProduct(t, w.storeID, repostBody)
	for i, hash := range hashes {
		asset := w.confirmedPublicImage(t, account)
		w.exec(t, `INSERT INTO catalog.product_images (product_id, kind, position, asset_id, object_key, alt) VALUES ($1, 'GALLERY', $2, $3, $4, '')`, id, i, asset, fmt.Sprintf("products/%s.png", asset))
		w.exec(t, `UPDATE media.assets SET pdq_hash = $2, pdq_quality = 90 WHERE id = $1`, asset, hash[:])
	}
	return id
}

func (w *repostWorld) confirmedProduct(hashes ...pdq.Hash) ids.ProductID {
	t := w.tt
	t.Helper()
	ctx := context.Background()
	id := w.product(hashes...)
	hit, err := w.catalog.MatchContent(ctx, contentkind.ContentRef{Kind: contentkind.Product, ID: id.UUID()}, ids.MeasureID{})
	must(t, err)
	if !hit.Found {
		t.Fatal("商品沒有命中樣本")
	}
	must(t, w.db.InTx(ctx, func(ctx context.Context) error {
		if _, err := w.module.LockRepostParties(ctx, hit.StoreID, hit.Candidate); err != nil {
			return err
		}
		evidence, current, err := w.catalog.FreezeMatched(ctx, contentkind.ContentRef{Kind: contentkind.Product, ID: id.UUID()}, hit.Identity)
		if err != nil || !current {
			return fmt.Errorf("freeze product: %t %w", current, err)
		}
		_, err = w.module.AssessRepostInTx(ctx, AssessRepostInput{Identity: hit.Identity,
			StoreID: hit.StoreID, Content: contentkind.ContentRef{Kind: contentkind.Product, ID: id.UUID()}, EvidenceRef: &evidence,
			Candidate: hit.Candidate, PDQDistance: hit.PDQDistance, TitleJaccard: hit.TitleJaccard, ContentAssetID: hit.ContentAssetID,
		})
		return err
	}))
	var reviewID ids.MatchReviewID
	var version int64
	var snapshot *uuid.UUID
	must(t, w.db.Conn(ctx).QueryRow(ctx, `SELECT id, version, evidence_snapshot_id FROM moderation.match_reviews WHERE content_id = $1 AND status = 'OPEN'`, id).Scan(&reviewID, &version, &snapshot))
	choice, _ := w.allImages(contentkind.ContentRef{Kind: contentkind.Product, ID: id.UUID()})
	_, err = w.module.ResolveMatchReview(ctx, ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "test"}, ReviewID: reviewID, ExpectedVersion: version, Decision: MatchReviewConfirm,
		SeenSnapshotID: snapshot, Images: choice,
	})
	must(t, err)
	return id
}

func TestAConfirmedTakedownIsReopenedOnceEveryChosenImageIsDisabledAcrossCorrections(t *testing.T) {
	t.Parallel()
	w := newRepostWorld(t)
	w.infringingSample(w.flipped([2]int{100, 160}))
	w.infringingSample(w.flipped([2]int{180, 240}))
	product := w.confirmedProduct(w.flipped([2]int{100, 160}, [2]int{0, 4}), w.flipped([2]int{180, 240}, [2]int{0, 4}))
	open := func() int {
		return w.count(t, "SELECT count(*) FROM moderation.match_reviews WHERE content_id = $1 AND status = 'OPEN' AND measure_id IS NOT NULL", product)
	}

	first := w.screened(w.flipped([2]int{100, 160}, [2]int{4, 6}))
	must(t, w.release(first.ID, w.wrongSample(first.ID)))
	w.runRematch()
	if n := open(); n != 0 {
		t.Fatalf("只判錯一張時不動：開著的待審 = %d", n)
	}

	last := w.screened(w.flipped([2]int{180, 240}, [2]int{4, 6}))
	must(t, w.release(last.ID, w.wrongSample(last.ID)))
	w.runRematch()
	if n := open(); n != 1 {
		t.Fatalf("兩張分兩次判錯後要重開：開著的待審 = %d", n)
	}
}

func (w *repostWorld) infringingSample(hash pdq.Hash) {
	t := w.tt
	t.Helper()
	p := w.post(t, w.storeID, repostBody)
	w.setPDQ(p.ID, hash, 90)
	in := w.contentTakedownInput(w.storeID, contentkind.ContentRef{Kind: contentkind.Post, ID: p.ID})
	in.Violation.Finding.Category = policy.IPInfringement
	mustV[CreateMeasureResult](t)(w.module.CreateMeasure(context.Background(), in))
}

func TestDirectTakedownsThatRestOnlyOnDisabledImagesAreReportedForManualReview(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := newRepostWorld(t)
	_, direct := w.takenDown(w.near(4))
	confirmed := w.confirmed(8)
	reopenable := w.takedownOf(confirmed.ID)
	trigger := w.screened(w.near(2))
	reviewID, _, _ := w.openReview(trigger.ID)
	samples := mustV[[]SameImageSample](t)(w.module.SameImageSamples(ctx, SameImageSubject{ReviewID: reviewID}))
	manual := map[ids.MeasureID]bool{}
	for _, sample := range samples {
		manual[sample.SourceMeasureID] = sample.SourceNeedsManualReview
	}
	source := w.takedownOf(w.source.ID)
	if !manual[direct] || !manual[source] || manual[reopenable] {
		t.Fatalf("需要人工檢查 = %v，預期只有直接下架的 %s、%s", manual, source, direct)
	}
	cleared := func() bool { return mustV[bool](t)(w.module.ViolatingImagesCleared(ctx, direct)) }
	if cleared() {
		t.Fatal("停用前不提示")
	}
	must(t, w.release(trigger.ID, w.wrongSample(trigger.ID)))
	if !cleared() || mustV[bool](t)(w.module.ViolatingImagesCleared(ctx, reopenable)) {
		t.Fatal("停用後直接下架要提示，走待審的處分不提示")
	}
}
