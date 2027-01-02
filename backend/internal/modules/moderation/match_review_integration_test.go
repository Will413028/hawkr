//go:build integration

package moderation

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func (f *fixture) contentMatchRoot(t *testing.T, storeID ids.StoreID, ref contentkind.ContentRef, category policy.Category, severity Severity) Measure {
	t.Helper()
	in := f.takedownFrom(storeID, []contentkind.ContentRef{ref})
	in.Violation.Finding.Category = category
	in.Violation.Finding.Severity = severity
	created, err := f.module.CreateMeasure(context.Background(), in)
	must(t, err)
	return created.Measure
}

func (f *fixture) registerMatchCandidate(t *testing.T, root, entry Measure, appliesTo contentkind.Kind) contentmatch.Candidate {
	t.Helper()
	id := ids.New[ids.BankEntryID](uuid.NewV7)
	var hash pdq.Hash
	hash[0] = 0x52
	registration := contentmatch.Registration{
		SnapshotID: uuid.NewV7(),
		AssetID:    ids.New[ids.AssetID](uuid.NewV7),
		ID:         id, MeasureID: entry.ID, RootMeasureID: root.ID, ApplicableKinds: []contentkind.Kind{appliesTo},
		ContentKind: contentkind.Product, ContentID: uuid.NewV7(), OwnerAccountID: root.AccountID,
		Fingerprint: hash, Quality: 91, Title: "相同商品標題", CreatedAt: f.now,
	}
	must(t, f.db.InTx(context.Background(), func(ctx context.Context) error {
		return f.matcher.Register(ctx, registration)
	}))
	return contentmatch.Candidate{
		ID: id, MeasureID: entry.ID, RootMeasureID: root.ID, ContentKind: registration.ContentKind,
		ContentID: registration.ContentID, OwnerAccountID: root.AccountID, Fingerprint: hash,
		Quality: registration.Quality, Title: registration.Title,
	}
}

func (f *fixture) assessMatch(t *testing.T, input AssessRepostInput) (AssessRepostResult, error) {
	t.Helper()
	if input.ContentAssetID.IsZero() {
		input.ContentAssetID = ids.New[ids.AssetID](uuid.NewV7)
	}
	var result AssessRepostResult
	err := f.db.InTx(context.Background(), func(ctx context.Context) error {
		var err error
		result, err = f.module.AssessRepostInTx(ctx, input)
		return err
	})
	return result, err
}

func (f *fixture) resolveMatch(t *testing.T, in ResolveMatchReviewInput) (ResolveMatchReviewResult, error) {
	t.Helper()
	if in.Actor.Action == "" {
		in.Actor.Action = "test.match_review.resolve"
	}
	return f.module.ResolveMatchReview(context.Background(), in)
}

type closedReview struct {
	ReviewID  ids.MatchReviewID
	Status    MatchReviewStatus
	MeasureID *ids.MeasureID
}

type closedReviewLog struct {
	f    *fixture
	t    *testing.T
	from int
}

func recordClosedReviews(t *testing.T, f *fixture) closedReviewLog {
	return closedReviewLog{f: f, t: t, from: len(f.content.closedReviews())}
}

func (l closedReviewLog) all() []closedReview {
	l.t.Helper()
	var out []closedReview
	for _, c := range l.f.content.closedReviews()[l.from:] {
		got := closedReview{ReviewID: c.ReviewID}
		must(l.t, l.f.db.Conn(context.Background()).QueryRow(context.Background(), "SELECT status, measure_id FROM moderation.match_reviews WHERE id = $1", c.ReviewID).Scan(&got.Status, &got.MeasureID))
		if allowed := got.Status == MatchReviewReleased || got.Status == MatchReviewVoided; c.ContentAllowed != allowed {
			l.t.Fatalf("內容擁有者收到的 ContentAllowed=%v，待審狀態是 %s", c.ContentAllowed, got.Status)
		}
		out = append(out, got)
	}
	return out
}

func TestAssessRepostHighAndLowConfidenceAndResolve(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, storeA := f.open(t)
	rootHigh := f.contentMatchRoot(t, storeA.StoreID, contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, policy.Spam, SeverityLow)
	candidateHigh := f.registerMatchCandidate(t, rootHigh, rootHigh, contentkind.Post)
	highContent := contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}
	high, err := f.assessMatch(t, AssessRepostInput{Identity: "identity", StoreID: storeA.StoreID, Content: highContent, Candidate: candidateHigh, PDQDistance: 17})
	must(t, err)
	if high.Action != AssessActionAutoTakedown || high.Measure == nil || high.Review == nil || high.Review.MeasureID == nil || *high.Review.MeasureID != high.Measure.ID ||
		high.Measure.Basis != BasisContract || len(high.Measure.Findings) != 0 || high.Measure.DerivedFromMeasureID == nil || *high.Measure.DerivedFromMeasureID != rootHigh.ID {
		t.Fatalf("high confidence result = %+v", high)
	}
	open, err := f.module.GetMatchReview(ctx, high.Review.ID)
	must(t, err)
	if !open.CanResolve || open.MatchEventID != high.Review.MatchEventID || open.EntryMeasureID != rootHigh.ID || open.PDQDistance != 17 {
		t.Fatalf("high confidence review = %+v", open)
	}
	var revised []MeasureRevised
	events.Subscribe(f.bus, func(_ context.Context, event MeasureRevised) error {
		revised = append(revised, event)
		return nil
	})
	confirmed, err := f.resolveMatch(t, ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: open.ID, ExpectedVersion: open.Version,
		Decision: MatchReviewConfirm, Category: policy.Spam,
	})
	must(t, err)
	if confirmed.Review.Status != MatchReviewConfirmed || confirmed.Measure == nil || confirmed.Measure.Basis != BasisViolation || len(confirmed.Measure.Findings) != 1 {
		t.Fatalf("confirmed high review = %+v", confirmed)
	}
	if confirmed.Measure.AutomatedDecision != AutomatedDecisionPartially || confirmed.Measure.CurrentRevision != 2 || len(confirmed.Measure.Revisions) != 2 ||
		confirmed.Measure.Revisions[1].Author.AdminID == nil || *confirmed.Measure.Revisions[1].Author.AdminID != idfixture.Admin(7) {
		t.Fatalf("confirmed high measure revisions = %+v", confirmed.Measure)
	}
	if len(revised) != 1 || revised[0].MeasureID != confirmed.Measure.ID || revised[0].Revision != 2 {
		t.Fatalf("high-confidence confirmation MeasureRevised events = %+v", revised)
	}
	if n := f.countRows(t, "SELECT count(*) FROM adminaudit.records WHERE target_type = 'match_review' AND target_id = $1", open.ID.String()); n != 1 {
		t.Fatalf("successful resolution audit rows=%d", n)
	}

	_, storeB := f.open(t)
	f.violate(t, storeA.StoreID, SeverityMedium, MeasureWarning, nil)
	f.violate(t, storeA.StoreID, SeverityMedium, MeasureWarning, nil)
	rootLow := f.contentMatchRoot(t, storeA.StoreID, contentkind.ContentRef{Kind: contentkind.Product, ID: uuid.NewV7()}, policy.FoodSafety, SeverityMedium)
	if v := rootLow.Findings[0]; v.Severity != SeverityHigh || v.EscalatedFrom == nil || *v.EscalatedFrom != SeverityMedium {
		t.Fatalf("source should carry the pre-escalation severity: %+v", v)
	}
	candidateLow := f.registerMatchCandidate(t, rootLow, rootLow, contentkind.Post)
	low, err := f.assessMatch(t, AssessRepostInput{Identity: "identity",
		StoreID: storeB.StoreID, Content: contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, Candidate: candidateLow,
		PDQDistance: 18, TitleJaccard: 0.50,
	})
	must(t, err)
	if low.Action != AssessActionPendingReview || low.Measure != nil || low.Review == nil || low.Review.MeasureID != nil {
		t.Fatalf("low confidence result = %+v", low)
	}
	openLow, err := f.module.GetMatchReview(ctx, low.Review.ID)
	must(t, err)
	invalid, err := f.resolveMatch(t, ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: openLow.ID, ExpectedVersion: openLow.Version,
		Decision: MatchReviewConfirm,
	})
	if apperr.KindOf(err) != apperr.KindInvalidInput || !slices.Equal(errField(err), []string{"Category"}) {
		t.Fatalf("inapplicable default category: result=%+v err=%v", invalid, err)
	}
	beforeAudit := f.countRows(t, "SELECT count(*) FROM adminaudit.records WHERE target_type = 'match_review' AND target_id = $1", openLow.ID.String())
	_, err = f.resolveMatch(t, ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: openLow.ID, ExpectedVersion: openLow.Version + 3,
		Decision: MatchReviewConfirm, Category: policy.Spam,
	})
	if apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("stale version error=%v", err)
	}
	if got := f.countRows(t, "SELECT count(*) FROM adminaudit.records WHERE target_type = 'match_review' AND target_id = $1", openLow.ID.String()); got != beforeAudit {
		t.Fatalf("version conflict wrote audit: before=%d after=%d", beforeAudit, got)
	}
	lowConfirmed, err := f.resolveMatch(t, ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: openLow.ID, ExpectedVersion: openLow.Version,
		Decision: MatchReviewConfirm, Category: policy.Spam,
	})
	must(t, err)
	if lowConfirmed.Review.Status != MatchReviewConfirmed || lowConfirmed.Measure == nil || lowConfirmed.Measure.StoreID != storeB.StoreID ||
		lowConfirmed.Measure.AccountID != storeB.AccountID || lowConfirmed.Measure.DerivedFromMeasureID == nil || *lowConfirmed.Measure.DerivedFromMeasureID != rootLow.ID ||
		len(lowConfirmed.Measure.Findings) != 1 || lowConfirmed.Measure.Findings[0].Severity != SeverityMedium ||
		lowConfirmed.Measure.Statement == "" || lowConfirmed.Measure.AutomatedDecision != AutomatedDecisionNot || !lowConfirmed.Measure.AutomatedDetection {
		t.Fatalf("confirmed cross-account low review = %+v", lowConfirmed)
	}
}

func TestMatchReviewAppealRootRevokeAndOverdueOpenState(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, store := f.open(t)
	root := f.contentMatchRoot(t, store.StoreID, contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, policy.Spam, SeverityLow)
	candidate := f.registerMatchCandidate(t, root, root, contentkind.Post)
	content := contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}
	snapshotID := uuid.NewV7()
	registry := preservation.New(preservation.Deps{DB: f.db, Now: func() time.Time { return f.now }})
	closedEvents := recordClosedReviews(t, f)
	f.content.onOpen = append(f.content.onOpen, func(eventCtx context.Context, event contentaction.ReviewOpening) error {
		event.EvidenceSnapshots[content] = contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerSocial, SnapshotID: snapshotID}
		return registry.Place(eventCtx, preservation.OwnerSocial, snapshotID,
			preservation.Holder{Kind: preservation.HolderMatchReview, ID: event.ReviewID.UUID()})
	})
	result, err := f.assessMatch(t, AssessRepostInput{Identity: "identity", StoreID: store.StoreID, Content: content, Candidate: candidate, PDQDistance: 31, TitleJaccard: 0.5})
	must(t, err)
	if result.Action != AssessActionPendingReview {
		t.Fatalf("low confidence action=%s", result.Action)
	}
	if result.Review.EvidenceRef == nil || result.Review.EvidenceRef.SnapshotID != snapshotID {
		t.Fatalf("opened review evidence = %+v, want snapshot %s", result.Review.EvidenceRef, snapshotID)
	}
	var held []uuid.UUID
	if err := f.db.InTx(ctx, func(ctx context.Context) error {
		var err error
		held, err = registry.PeekHeldSet(ctx, preservation.OwnerSocial, []uuid.UUID{snapshotID}, f.now)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(held) != 1 || held[0] != snapshotID {
		t.Fatalf("opened review preservation holds = %v, want [%s]", held, snapshotID)
	}
	f.now = result.Review.DueAt.Add(time.Microsecond)
	openReviews := "SELECT count(*) FROM moderation.match_reviews WHERE content_kind = 'POST' AND content_id = $1 AND status = 'OPEN'"
	if f.countRows(t, openReviews, result.Review.ContentID) != 1 {
		t.Fatal("overdue open review must continue to block the content")
	}
	_, err = f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: root.ID, ExpectedVersion: root.Version, AdminID: idfixture.Admin(7), Reason: RevokeAdminCorrection, RevokeFindings: true})
	must(t, err)
	closed, err := f.module.GetMatchReview(ctx, result.Review.ID)
	must(t, err)
	if closed.Status != MatchReviewVoided || closed.ClosedBy.AdminID == nil || *closed.ClosedBy.AdminID != idfixture.Admin(7) {
		t.Fatalf("root revoke should void its open review: %+v", closed)
	}
	if got := closedEvents.all(); len(got) != 1 || got[0].ReviewID != result.Review.ID || got[0].Status != MatchReviewVoided {
		t.Fatalf("root revoke MatchReviewClosed event = %+v", got)
	}
	if err := f.db.InTx(ctx, func(ctx context.Context) error {
		var err error
		held, err = registry.PeekHeldSet(ctx, preservation.OwnerSocial, []uuid.UUID{snapshotID}, f.now)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(held) != 0 {
		t.Fatalf("root revoke retained MatchReview preservation hold: %v", held)
	}
	if f.countRows(t, openReviews, result.Review.ContentID) != 0 {
		t.Fatal("voided review must stop blocking the content")
	}

	_, store2 := f.open(t)
	root2 := f.contentMatchRoot(t, store2.StoreID, contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, policy.Spam, SeverityLow)
	candidate2 := f.registerMatchCandidate(t, root2, root2, contentkind.Post)
	high, err := f.assessMatch(t, AssessRepostInput{Identity: "identity", StoreID: store2.StoreID, Content: contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, Candidate: candidate2, PDQDistance: 17})
	must(t, err)
	if high.Measure == nil {
		t.Fatal("expected automatic content takedown")
	}
	if _, err := f.module.SubmitAppeal(ctx, SubmitAppealInput{AccountID: store2.AccountID, MeasureID: high.Measure.ID, ExpectedVersion: high.Measure.SellerVersion(), Reason: "內容並非重製"}); err != nil {
		t.Fatalf("submit pending appeal: %v", err)
	}
	blocked, err := f.module.GetMatchReview(ctx, high.Review.ID)
	must(t, err)
	if blocked.CanResolve {
		t.Fatal("pending appeal disables match review resolution")
	}
	_, err = f.resolveMatch(t, ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: blocked.ID, ExpectedVersion: blocked.Version,
		Decision: MatchReviewRelease, Correction: CorrectionInput{Reason: CorrectionNoViolation},
	})
	if apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("pending appeal resolution error=%v", err)
	}
	if _, err := decideMeasureAppeal(ctx, f.module, high.Measure.ID, DecideAppealInput{Action: "test", Correction: CorrectionInput{Reason: CorrectionNoViolation}, AdminID: idfixture.Admin(7), ExpectedVersion: f.measureOf(t, high.Measure.ID).Version, Outcome: RequestAccepted, Reason: "申覆成立"}); err != nil {
		t.Fatalf("accept appeal: %v", err)
	}
	voided, err := f.module.GetMatchReview(ctx, high.Review.ID)
	must(t, err)
	if voided.Status != MatchReviewVoided {
		t.Fatalf("accepted appeal should void the automatic review: %+v", voided)
	}
	_, store3 := f.open(t)
	root3 := f.contentMatchRoot(t, store3.StoreID, contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, policy.Spam, SeverityLow)
	candidate3 := f.registerMatchCandidate(t, root3, root3, contentkind.Post)
	high3, err := f.assessMatch(t, AssessRepostInput{Identity: "identity", StoreID: store3.StoreID, Content: contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, Candidate: candidate3, PDQDistance: 17})
	must(t, err)
	current3 := f.measureOf(t, high3.Measure.ID)
	_, err = f.module.SubmitAppeal(ctx, SubmitAppealInput{AccountID: store3.AccountID, MeasureID: current3.ID, ExpectedVersion: current3.SellerVersion(), Reason: "內容不是重製"})
	must(t, err)
	_, err = decideMeasureAppeal(ctx, f.module, current3.ID, DecideAppealInput{Action: "test", AdminID: idfixture.Admin(7), ExpectedVersion: f.measureOf(t, current3.ID).Version, Outcome: RequestRejected, Reason: "維持下架"})
	must(t, err)
	available, err := f.module.GetMatchReview(ctx, high3.Review.ID)
	must(t, err)
	if !available.CanResolve {
		t.Fatal("a rejected appeal should restore match-review resolution")
	}
	_, err = f.resolveMatch(t, ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: available.ID, ExpectedVersion: available.Version,
		Decision: MatchReviewConfirm, Category: policy.Spam, Statement: "變更既有申覆措施說明",
	})
	if apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("rejected appeal should freeze changed statement: %v", err)
	}
	confirmed, err := f.resolveMatch(t, ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: available.ID, ExpectedVersion: available.Version,
		Decision: MatchReviewConfirm, Category: policy.Spam,
	})
	must(t, err)
	if confirmed.Review.Status != MatchReviewConfirmed || confirmed.Measure == nil || len(confirmed.Measure.Findings) != 1 {
		t.Fatalf("confirm after rejected appeal = %+v", confirmed)
	}
}

func TestRevokeAndReleaseIntermediateMeasuresReopenConfirmedReviewsWithoutDuplicateFinding(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	_, store := f.open(t)
	root := f.contentMatchRoot(t, store.StoreID, contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, policy.Spam, SeverityLow)
	for _, release := range []bool{false, true} {
		rootCandidate := f.registerMatchCandidate(t, root, root, contentkind.Post)
		auto, err := f.assessMatch(t, AssessRepostInput{Identity: "identity", StoreID: store.StoreID, Content: contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, Candidate: rootCandidate, PDQDistance: 17})
		must(t, err)
		if auto.Measure == nil {
			t.Fatal("expected automatic intermediate measure")
		}
		childCandidate := f.registerMatchCandidate(t, root, *auto.Measure, contentkind.Post)
		child, err := f.assessMatch(t, AssessRepostInput{Identity: "identity", StoreID: store.StoreID, Content: contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, Candidate: childCandidate, PDQDistance: 18, TitleJaccard: 0.5})
		must(t, err)
		confirmed, err := f.resolveMatch(t, ResolveMatchReviewInput{
			Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: child.Review.ID, ExpectedVersion: child.Review.Version,
			Decision: MatchReviewConfirm, Category: policy.Spam,
		})
		must(t, err)
		if confirmed.Measure == nil || len(confirmed.Measure.Findings) != 1 {
			t.Fatalf("initial child confirmation = %+v", confirmed)
		}
		if release {
			_, err = f.resolveMatch(t, ResolveMatchReviewInput{
				Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: auto.Review.ID, ExpectedVersion: auto.Review.Version,
				Decision: MatchReviewRelease, Correction: CorrectionInput{Reason: CorrectionNoViolation},
			})
		} else {
			current := f.measureOf(t, auto.Measure.ID)
			_, err = f.module.RevokeMeasure(context.Background(), RevokeMeasureInput{Action: "test",
				MeasureID: current.ID, ExpectedVersion: current.Version, AdminID: idfixture.Admin(7), Reason: RevokeAdminCorrection,
				Correction: CorrectionInput{Reason: CorrectionNoViolation},
			})
		}
		must(t, err)
		reopened, err := f.module.GetMatchReview(context.Background(), child.Review.ID)
		must(t, err)
		if reopened.Status != MatchReviewOpen || reopened.Version != child.Review.Version+2 || reopened.MeasureID == nil || *reopened.MeasureID != confirmed.Measure.ID {
			t.Fatalf("intermediate termination did not reopen the child review: %+v", reopened)
		}
		if release {
			_, err := f.resolveMatch(t, ResolveMatchReviewInput{
				Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: reopened.ID, ExpectedVersion: reopened.Version,
				Decision: MatchReviewRelease, Correction: CorrectionInput{Reason: CorrectionNoViolation},
			})
			must(t, err)
			released, err := f.module.GetMatchReview(context.Background(), reopened.ID)
			must(t, err)
			if released.Status != MatchReviewReleased {
				t.Fatalf("released reopened review status=%s", released.Status)
			}
			if n := f.countRows(t, "SELECT count(*) FROM moderation.violations WHERE origin_measure_id = $1 AND status = 'REVOKED'", confirmed.Measure.ID); n != 1 {
				t.Fatalf("released reopened finding revoked rows=%d", n)
			}
			continue
		}
		_, err = f.resolveMatch(t, ResolveMatchReviewInput{
			Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: reopened.ID, ExpectedVersion: reopened.Version,
			Decision: MatchReviewConfirm, Category: policy.Spam,
		})
		if apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Fatalf("reconfirmed review must reject a duplicate category: %v", err)
		}
		_, err = f.resolveMatch(t, ResolveMatchReviewInput{
			Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: reopened.ID, ExpectedVersion: reopened.Version,
			Decision: MatchReviewConfirm, Severity: SeverityHigh,
		})
		if apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Fatalf("reconfirmed review must reject a duplicate severity: %v", err)
		}
		reconfirmed, err := f.resolveMatch(t, ResolveMatchReviewInput{
			Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: reopened.ID, ExpectedVersion: reopened.Version,
			Decision: MatchReviewConfirm,
		})
		must(t, err)
		if reconfirmed.Measure == nil || len(reconfirmed.Measure.Findings) != 1 ||
			f.countRows(t, "SELECT count(*) FROM moderation.violations WHERE origin_measure_id = $1", confirmed.Measure.ID) != 1 {
			t.Fatalf("reconfirmation duplicated the finding: %+v", reconfirmed)
		}
	}
}

func TestMatchReviewLocaleCalendarAndReleaseAuditNote(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := uitext.WithLocale(context.Background(), uitext.EN)
	_, store := f.open(t)
	root := f.contentMatchRoot(t, store.StoreID, contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, policy.Spam, SeverityLow)
	candidate := f.registerMatchCandidate(t, root, root, contentkind.Post)
	highContent := contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}
	var high AssessRepostResult
	must(t, f.db.InTx(ctx, func(tx context.Context) error {
		var err error
		high, err = f.module.AssessRepostInTx(tx, AssessRepostInput{Identity: "identity", StoreID: store.StoreID, Content: highContent, Candidate: candidate, PDQDistance: 17, ContentAssetID: ids.New[ids.AssetID](uuid.NewV7)})
		return err
	}))
	if high.Measure == nil || high.Measure.Statement != "系統偵測到此內容與先前遭下架的內容高度相似，已自動下架。如有異議可提出申覆。" {
		t.Fatalf("English context changed automatic statement: %+v", high.Measure)
	}

	lowContent := contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}
	low, err := f.assessMatch(t, AssessRepostInput{Identity: "identity", StoreID: store.StoreID, Content: lowContent, Candidate: candidate, PDQDistance: 18, TitleJaccard: 0.5})
	must(t, err)
	lowCtx := uitext.WithLocale(context.Background(), uitext.EN)
	_, err = f.module.ResolveMatchReview(lowCtx, ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: low.Review.ID, ExpectedVersion: low.Review.Version,
		Decision: MatchReviewConfirm, Category: policy.Spam,
	})
	must(t, err)
	if got := f.countRows(t, "SELECT count(*) FROM moderation.measures WHERE request_id IS NULL AND statement = $1", "經人工審核確認，此內容與先前遭下架的內容高度相似，已予以下架。如有異議可提出申覆。"); got != 1 {
		t.Fatalf("English context should retain fixed Chinese low-confidence statement: %d", got)
	}

	_, store2 := f.open(t)
	root2 := f.contentMatchRoot(t, store2.StoreID, contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, policy.Spam, SeverityLow)
	candidate2 := f.registerMatchCandidate(t, root2, root2, contentkind.Post)
	result, err := f.assessMatch(t, AssessRepostInput{Identity: "identity", StoreID: store2.StoreID, Content: contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, Candidate: candidate2, PDQDistance: 18, TitleJaccard: 0.5})
	must(t, err)
	_, err = f.module.ResolveMatchReview(context.Background(), ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: result.Review.ID, ExpectedVersion: result.Review.Version,
		Decision: MatchReviewRelease, Correction: CorrectionInput{Reason: CorrectionNoViolation}, Note: "人工確認後解除",
	})
	must(t, err)
	if got := f.countRows(t, "SELECT count(*) FROM adminaudit.records WHERE target_type = 'match_review' AND target_id = $1 AND detail->>'note' = $2", result.Review.ID.String(), "人工確認後解除"); got != 1 {
		t.Fatalf("release audit note rows=%d", got)
	}
	closedReview, err := f.module.GetMatchReview(context.Background(), result.Review.ID)
	must(t, err)
	_, err = f.resolveMatch(t, ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: result.Review.ID, ExpectedVersion: closedReview.Version,
		Decision: MatchReviewRelease, Correction: CorrectionInput{Reason: CorrectionNoViolation},
	})
	if apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("resolving a closed review error=%v", err)
	}

	f.now = time.Date(2026, 10, 1, 4, 0, 0, 0, time.UTC)
	_, err = f.db.Conn(ctx).Exec(ctx, `INSERT INTO bizcalendar.days (day, holiday, note) VALUES ('2026-10-02', true, '測試假日') ON CONFLICT (day) DO UPDATE SET holiday = true`)
	must(t, err)
	_, store3 := f.open(t)
	root3 := f.contentMatchRoot(t, store3.StoreID, contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, policy.Spam, SeverityLow)
	candidate3 := f.registerMatchCandidate(t, root3, root3, contentkind.Post)
	calendarReview, err := f.assessMatch(t, AssessRepostInput{Identity: "identity", StoreID: store3.StoreID, Content: contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, Candidate: candidate3, PDQDistance: 18, TitleJaccard: 0.5})
	must(t, err)
	if got, want := calendarReview.Review.DueAt.Format("2006-01-02"), "2026-10-06"; got != want {
		t.Fatalf("two business days across weekend and holiday: due=%s want=%s", got, want)
	}
	f.now = time.Date(2027, 1, 1, 4, 0, 0, 0, time.UTC)
	_, store4 := f.open(t)
	root4 := f.contentMatchRoot(t, store4.StoreID, contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, policy.Spam, SeverityLow)
	candidate4 := f.registerMatchCandidate(t, root4, root4, contentkind.Post)
	_, err = f.assessMatch(t, AssessRepostInput{Identity: "identity", StoreID: store4.StoreID, Content: contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, Candidate: candidate4, PDQDistance: 18, TitleJaccard: 0.5})
	if !errors.Is(err, ErrCalendarCoverage) {
		t.Fatalf("calendar coverage error=%v", err)
	}
}

func TestLowConfidenceConfirmationChecksStoreAndExistingTakedown(t *testing.T) {
	t.Parallel()
	for _, closed := range []bool{false, true} {
		t.Run(map[bool]string{false: "active_takedown", true: "closed_store"}[closed], func(t *testing.T) {
			t.Parallel()
			f := setupSanctions(t)
			_, store := f.open(t)
			root := f.contentMatchRoot(t, store.StoreID, contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, policy.Spam, SeverityLow)
			candidate := f.registerMatchCandidate(t, root, root, contentkind.Post)
			content := contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}
			result, err := f.assessMatch(t, AssessRepostInput{Identity: "identity", StoreID: store.StoreID, Content: content, Candidate: candidate, PDQDistance: 18, TitleJaccard: 0.5})
			must(t, err)
			if closed {
				_, err = sellerfixture.Close(context.Background(), f.db, f.seller, store.AccountID)
				must(t, err)
			} else {
				input := f.takedownFrom(store.StoreID, []contentkind.ContentRef{content})
				input.Violation.Finding.Category = policy.Spam
				_, err = f.module.CreateMeasure(context.Background(), input)
				must(t, err)
			}
			_, err = f.resolveMatch(t, ResolveMatchReviewInput{
				Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: result.Review.ID, ExpectedVersion: result.Review.Version,
				Decision: MatchReviewConfirm, Category: policy.Spam,
			})
			if apperr.KindOf(err) != apperr.KindFailedPrecondition {
				t.Fatalf("confirm after target changed error=%v", err)
			}
		})
	}
}

func TestConcurrentIntermediateRevokeNeverLeavesOpenReviewOnRevokedMeasures(t *testing.T) {
	for _, revokeSource := range []bool{false, true} {
		t.Run(map[bool]string{false: "target_measure", true: "root_measure"}[revokeSource], func(t *testing.T) {
			t.Parallel()
			f := setupSanctions(t)
			_, storeA := f.open(t)
			_, storeB := f.open(t)
			_, storeC := f.open(t)
			root := f.contentMatchRoot(t, storeA.StoreID, contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, policy.Spam, SeverityLow)
			rootCandidate := f.registerMatchCandidate(t, root, root, contentkind.Post)
			auto, err := f.assessMatch(t, AssessRepostInput{Identity: "identity", StoreID: storeB.StoreID, Content: contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, Candidate: rootCandidate, PDQDistance: 17})
			must(t, err)
			if auto.Measure == nil {
				t.Fatal("expected intermediate automatic takedown")
			}
			childCandidate := f.registerMatchCandidate(t, root, *auto.Measure, contentkind.Post)
			child, err := f.assessMatch(t, AssessRepostInput{Identity: "identity", StoreID: storeC.StoreID, Content: contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, Candidate: childCandidate, PDQDistance: 18, TitleJaccard: 0.5})
			must(t, err)
			confirmed, err := f.resolveMatch(t, ResolveMatchReviewInput{
				Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: child.Review.ID, ExpectedVersion: child.Review.Version,
				Decision: MatchReviewConfirm, Category: policy.Spam,
			})
			must(t, err)
			if confirmed.Measure == nil {
				t.Fatal("expected confirmed child measure")
			}
			otherID := confirmed.Measure.ID
			if revokeSource {
				otherID = root.ID
			}
			revokeInputs := []RevokeMeasureInput{}
			for _, id := range []ids.MeasureID{auto.Measure.ID, otherID} {
				current := f.measureOf(t, id)
				var correction CorrectionInput
				if id != root.ID {
					correction.Reason = CorrectionNoViolation
				}
				revokeInputs = append(revokeInputs, RevokeMeasureInput{Action: "test", Correction: correction,
					MeasureID: id, ExpectedVersion: current.Version, AdminID: idfixture.Admin(7), Reason: RevokeAdminCorrection, RevokeFindings: id == root.ID,
				})
			}
			start := make(chan struct{})
			results := make(chan error, 2)
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			for _, input := range revokeInputs {
				input := input
				go func() {
					<-start
					_, err := f.module.RevokeMeasure(ctx, input)
					results <- err
				}()
			}
			close(start)
			succeeded := 0
			for range 2 {
				select {
				case err := <-results:
					if err == nil {
						succeeded++
						continue
					}
					if !revokeSource || (apperr.KindOf(err) != apperr.KindFailedPrecondition && apperr.KindOf(err) != apperr.KindVersionConflict) {
						t.Fatalf("concurrent revoke unexpected error: %v", err)
					}
				case <-ctx.Done():
					t.Fatalf("concurrent revokes deadlocked: %v", ctx.Err())
				}
			}
			if succeeded < 1 {
				t.Fatal("expected at least one concurrent revoke to succeed")
			}
			if n := f.countRows(t, `SELECT count(*) FROM moderation.match_reviews r
JOIN moderation.measures m ON m.id = r.measure_id
JOIN moderation.measures src ON src.id = r.source_measure_id
WHERE r.status = 'OPEN' AND (m.status <> 'ENFORCED' OR src.status <> 'ENFORCED')`); n != 0 {
				t.Fatalf("OPEN reviews referencing revoked measures=%d", n)
			}
		})
	}
}

func TestAcceptedAppealOnIntermediateMeasureReopensConfirmedReview(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	_, sourceStore := f.open(t)
	_, intermediateStore := f.open(t)
	_, targetStore := f.open(t)
	root := f.contentMatchRoot(t, sourceStore.StoreID, contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, policy.Spam, SeverityLow)
	rootCandidate := f.registerMatchCandidate(t, root, root, contentkind.Post)
	intermediate, err := f.assessMatch(t, AssessRepostInput{Identity: "identity", StoreID: intermediateStore.StoreID, Content: contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, Candidate: rootCandidate, PDQDistance: 17})
	must(t, err)
	childCandidate := f.registerMatchCandidate(t, root, *intermediate.Measure, contentkind.Post)
	child, err := f.assessMatch(t, AssessRepostInput{Identity: "identity", StoreID: targetStore.StoreID, Content: contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, Candidate: childCandidate, PDQDistance: 18, TitleJaccard: 0.5})
	must(t, err)
	confirmed, err := f.resolveMatch(t, ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: child.Review.ID, ExpectedVersion: child.Review.Version,
		Decision: MatchReviewConfirm, Category: policy.Spam,
	})
	must(t, err)
	_, err = f.module.SubmitAppeal(context.Background(), SubmitAppealInput{
		AccountID: intermediateStore.AccountID, MeasureID: intermediate.Measure.ID, ExpectedVersion: f.measureOf(t, intermediate.Measure.ID).SellerVersion(), Reason: "比對內容並非相同",
	})
	must(t, err)
	_, err = decideMeasureAppeal(context.Background(), f.module, intermediate.Measure.ID, DecideAppealInput{Action: "test", Correction: CorrectionInput{Reason: CorrectionNoViolation},
		AdminID: idfixture.Admin(7), ExpectedVersion: f.measureOf(t, intermediate.Measure.ID).Version,
		Outcome: RequestAccepted, Reason: "申覆成立",
	})
	must(t, err)
	reopened, err := f.module.GetMatchReview(context.Background(), child.Review.ID)
	must(t, err)
	if reopened.Status != MatchReviewOpen || reopened.MeasureID == nil || *reopened.MeasureID != confirmed.Measure.ID {
		t.Fatalf("accepted intermediate appeal did not reopen child review: %+v", reopened)
	}
}

func TestAssessRepostStopsAfterConcurrentSourceRevoke(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, store := f.open(t)
	root := f.contentMatchRoot(t, store.StoreID, contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, policy.Spam, SeverityLow)
	candidate := f.registerMatchCandidate(t, root, root, contentkind.Post)
	holder, err := f.db.Pool().Begin(ctx)
	must(t, err)
	defer func() { _ = holder.Rollback(ctx) }()
	_, err = holder.Exec(ctx, "SELECT 1 FROM moderation.measures WHERE id = $1 FOR UPDATE", root.ID)
	must(t, err)
	revoked := make(chan error, 1)
	go func() {
		_, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: root.ID, ExpectedVersion: root.Version, AdminID: idfixture.Admin(7), Reason: RevokeAdminCorrection, RevokeFindings: true})
		revoked <- err
	}()
	f.waitForLockWaiters(t, 1)
	assessed := make(chan struct {
		result AssessRepostResult
		err    error
	}, 1)
	go func() {
		result, err := f.assessMatch(t, AssessRepostInput{Identity: "identity", StoreID: store.StoreID, Content: contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, Candidate: candidate, PDQDistance: 17})
		assessed <- struct {
			result AssessRepostResult
			err    error
		}{result, err}
	}()
	f.waitForLockWaiters(t, 2)
	must(t, holder.Commit(ctx))
	must(t, <-revoked)
	result := <-assessed
	if result.err != nil || result.result.Action != AssessActionNone {
		t.Fatalf("assessment after revoke = %+v, %v", result.result, result.err)
	}
	if n := f.countRows(t, "SELECT count(*) FROM contentmatch.match_events"); n != 0 {
		t.Fatalf("racing assessment wrote match events after source revoke: %d", n)
	}
}

func TestResolveMatchReviewReleaseRejectsAssessmentFields(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	_, store := f.open(t)
	root := f.contentMatchRoot(t, store.StoreID, contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, policy.Spam, SeverityLow)
	candidate := f.registerMatchCandidate(t, root, root, contentkind.Post)
	result, err := f.assessMatch(t, AssessRepostInput{Identity: "identity", StoreID: store.StoreID, Content: contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, Candidate: candidate, PDQDistance: 18, TitleJaccard: 0.5})
	must(t, err)
	_, err = f.resolveMatch(t, ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: result.Review.ID, ExpectedVersion: result.Review.Version,
		Decision: MatchReviewRelease, Correction: CorrectionInput{Reason: CorrectionNoViolation}, Category: policy.Spam,
	})
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("release with assessment fields error=%v", err)
	}
}

func TestLowConfidenceMatchReviewFreezesEvidenceAndConfirmReusesIt(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	_, target := f.open(t)
	root := f.contentMatchRoot(t, target.StoreID, contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, policy.Spam, SeverityLow)
	candidate := f.registerMatchCandidate(t, root, root, contentkind.Post)
	content := contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}
	snapshotID := uuid.NewV7()
	registry := preservation.New(preservation.Deps{DB: f.db, Now: func() time.Time { return f.now }})
	closed := recordClosedReviews(t, f)
	var placeErr error
	f.content.onOpen = append(f.content.onOpen, func(ctx context.Context, event contentaction.ReviewOpening) error {
		event.EvidenceSnapshots[content] = contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerSocial, SnapshotID: snapshotID}
		placeErr = registry.Place(ctx, preservation.OwnerSocial, snapshotID,
			preservation.Holder{Kind: preservation.HolderMatchReview, ID: event.ReviewID.UUID()})
		return placeErr
	})
	assessed, err := f.assessMatch(t, AssessRepostInput{Identity: "identity", StoreID: target.StoreID, Content: content, Candidate: candidate, PDQDistance: 30, TitleJaccard: 0.5})
	must(t, err)
	if placeErr != nil || assessed.Review == nil || assessed.Review.EvidenceRef == nil || assessed.Review.EvidenceRef.SnapshotID != snapshotID {
		t.Fatalf("opened review evidence was not captured: review=%+v placeErr=%v", assessed.Review, placeErr)
	}
	if got := f.content.openedReviews(); len(got) != 1 || got[0].ReviewID != assessed.Review.ID || got[0].EvidenceSnapshots[content].SnapshotID != snapshotID {
		t.Fatalf("MatchReviewOpened event = %+v", got)
	}
	var created []MeasureCreated
	events.Subscribe(f.bus, func(_ context.Context, event MeasureCreated) error {
		created = append(created, event)
		return nil
	})
	confirmed, err := f.resolveMatch(t, ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: assessed.Review.ID,
		ExpectedVersion: assessed.Review.Version, Decision: MatchReviewConfirm, Category: policy.Spam, SeenSnapshotID: &snapshotID,
	})
	must(t, err)
	if confirmed.Measure == nil || len(confirmed.Measure.Contents) != 1 || confirmed.Measure.Contents[0].EvidenceRef == nil || confirmed.Measure.Contents[0].EvidenceRef.SnapshotID != snapshotID {
		t.Fatalf("confirmed measure did not reuse the review evidence: %+v", confirmed.Measure)
	}
	if len(created) != 1 || created[0].EvidenceSnapshots[content].SnapshotID != snapshotID {
		t.Fatalf("MeasureCreated evidence snapshots = %+v", created)
	}
	if got := closed.all(); len(got) != 1 || got[0].ReviewID != assessed.Review.ID || got[0].Status != MatchReviewConfirmed || got[0].MeasureID == nil || *got[0].MeasureID != confirmed.Measure.ID {
		t.Fatalf("MatchReviewClosed confirm event = %+v", got)
	}
	var held []uuid.UUID
	if err := f.db.InTx(context.Background(), func(ctx context.Context) error {
		var err error
		held, err = registry.PeekHeldSet(ctx, preservation.OwnerSocial, []uuid.UUID{snapshotID}, f.now)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(held) != 0 {
		t.Fatalf("confirmation retained MatchReview preservation hold: %v", held)
	}
}

func TestAssessRepostSkipsDuplicateReviewAndActiveTakedownBeforeRecordingEvent(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	_, target := f.open(t)
	root := f.contentMatchRoot(t, target.StoreID, contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, policy.Spam, SeverityLow)
	candidate := f.registerMatchCandidate(t, root, root, contentkind.Post)
	content := contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}
	in := AssessRepostInput{Identity: "identity", StoreID: target.StoreID, Content: content, Candidate: candidate, PDQDistance: 30, TitleJaccard: 0.5}
	first, err := f.assessMatch(t, in)
	must(t, err)
	if first.Review == nil {
		t.Fatal("first assessment did not create a review")
	}
	beforeEvents := f.countRows(t, "SELECT count(*) FROM contentmatch.match_events WHERE content_id = $1", content.ID)
	beforeReviews := f.countRows(t, "SELECT count(*) FROM moderation.match_reviews WHERE content_kind = $1 AND content_id = $2", string(content.Kind), content.ID)
	duplicate, err := f.assessMatch(t, in)
	must(t, err)
	if duplicate.Action != AssessActionNone || duplicate.Review != nil ||
		f.countRows(t, "SELECT count(*) FROM contentmatch.match_events WHERE content_id = $1", content.ID) != beforeEvents ||
		f.countRows(t, "SELECT count(*) FROM moderation.match_reviews WHERE content_kind = $1 AND content_id = $2", string(content.Kind), content.ID) != beforeReviews {
		t.Fatalf("duplicate assessment wrote rows: result=%+v", duplicate)
	}
	_, err = f.db.Conn(context.Background()).Exec(context.Background(),
		"UPDATE moderation.match_reviews SET evidence_owner_kind = 'CATALOG', evidence_snapshot_id = $2 WHERE id = $1", first.Review.ID, uuid.NewV7())
	if err == nil || !strings.Contains(err.Error(), "match_reviews_evidence_ref_check") {
		t.Fatalf("database accepted a POST review with CATALOG evidence: %v", err)
	}
	_, err = f.db.Conn(context.Background()).Exec(context.Background(), `
INSERT INTO moderation.match_reviews (id, match_event_id, store_id, account_id, source_measure_id, content_kind, content_id, measure_id, status, opened_at, due_at, created_at, updated_at)
SELECT $1, $2, store_id, account_id, source_measure_id, content_kind, content_id, NULL, 'OPEN', opened_at, due_at, created_at, updated_at
FROM moderation.match_reviews WHERE id = $3`, uuid.NewV7(), uuid.NewV7(), first.Review.ID)
	if err == nil {
		t.Fatal("unique open-content index accepted a second OPEN review")
	}
	activeContent := contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}
	activeRoot := f.contentMatchRoot(t, target.StoreID, activeContent, policy.Spam, SeverityLow)
	activeCandidate := f.registerMatchCandidate(t, activeRoot, activeRoot, contentkind.Post)
	activeInput := AssessRepostInput{Identity: "identity", StoreID: target.StoreID, Content: activeContent, Candidate: activeCandidate, PDQDistance: 30, TitleJaccard: 0.5}
	activeBeforeEvents := f.countRows(t, "SELECT count(*) FROM contentmatch.match_events WHERE content_id = $1", activeContent.ID)
	activeBeforeReviews := f.countRows(t, "SELECT count(*) FROM moderation.match_reviews WHERE content_kind = $1 AND content_id = $2", string(activeContent.Kind), activeContent.ID)
	active, err := f.assessMatch(t, activeInput)
	must(t, err)
	if active.Action != AssessActionNone || f.countRows(t, "SELECT count(*) FROM contentmatch.match_events WHERE content_id = $1", activeContent.ID) != activeBeforeEvents ||
		f.countRows(t, "SELECT count(*) FROM moderation.match_reviews WHERE content_kind = $1 AND content_id = $2", string(activeContent.Kind), activeContent.ID) != activeBeforeReviews {
		t.Fatalf("active takedown assessment wrote rows: result=%+v", active)
	}
}

func TestClosedMatchReviewsLeaveTheOpenStatusAndReleaseEmitsEvent(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	_, target := f.open(t)
	closed := recordClosedReviews(t, f)
	assess := func() (Measure, AssessRepostResult) {
		root := f.contentMatchRoot(t, target.StoreID, contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, policy.Spam, SeverityLow)
		candidate := f.registerMatchCandidate(t, root, root, contentkind.Post)
		result, err := f.assessMatch(t, AssessRepostInput{Identity: "identity",
			StoreID: target.StoreID, Content: contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, Candidate: candidate,
			PDQDistance: 30, TitleJaccard: 0.5,
		})
		must(t, err)
		return root, result
	}
	_, released := assess()
	releasedResult, err := f.resolveMatch(t, ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: released.Review.ID,
		ExpectedVersion: released.Review.Version, Decision: MatchReviewRelease, Correction: CorrectionInput{Reason: CorrectionNoViolation},
	})
	must(t, err)
	if releasedResult.Review.Status != MatchReviewReleased {
		t.Fatalf("released review status = %s", releasedResult.Review.Status)
	}
	_, confirmed := assess()
	if _, err := f.resolveMatch(t, ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: confirmed.Review.ID,
		ExpectedVersion: confirmed.Review.Version, Decision: MatchReviewConfirm, Category: policy.Spam,
	}); err != nil {
		t.Fatal(err)
	}
	root, voided := assess()
	_, err = f.module.RevokeMeasure(context.Background(), RevokeMeasureInput{Action: "test",
		MeasureID: root.ID, ExpectedVersion: root.Version, AdminID: idfixture.Admin(7), Reason: RevokeAdminCorrection, RevokeFindings: true,
	})
	must(t, err)
	_, open := assess()
	if got := closed.all(); len(got) != 3 || got[0].Status != MatchReviewReleased || got[1].Status != MatchReviewConfirmed || got[2].Status != MatchReviewVoided {
		t.Fatalf("MatchReviewClosed statuses = %+v", got)
	}
	rows, err := f.db.Conn(context.Background()).Query(context.Background(), "SELECT id FROM moderation.match_reviews WHERE status = 'OPEN'")
	must(t, err)
	defer rows.Close()
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		must(t, rows.Scan(&id))
		ids = append(ids, id)
	}
	must(t, rows.Err())
	if len(ids) != 1 || ids[0] != open.Review.ID.UUID() || open.Review.ID == voided.Review.ID {
		t.Fatalf("open reviews = %v, want only %s", ids, open.Review.ID)
	}
}

func TestLowConfidenceMatchReviewReleaseReleasesHold(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	_, target := f.open(t)
	root := f.contentMatchRoot(t, target.StoreID, contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, policy.Spam, SeverityLow)
	candidate := f.registerMatchCandidate(t, root, root, contentkind.Post)
	content := contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}
	snapshotID := uuid.NewV7()
	registry := preservation.New(preservation.Deps{DB: f.db, Now: func() time.Time { return f.now }})
	closed := recordClosedReviews(t, f)
	f.content.onOpen = append(f.content.onOpen, func(ctx context.Context, event contentaction.ReviewOpening) error {
		event.EvidenceSnapshots[content] = contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerSocial, SnapshotID: snapshotID}
		return registry.Place(ctx, preservation.OwnerSocial, snapshotID,
			preservation.Holder{Kind: preservation.HolderMatchReview, ID: event.ReviewID.UUID()})
	})
	assessed, err := f.assessMatch(t, AssessRepostInput{Identity: "identity",
		StoreID: target.StoreID, Content: content, Candidate: candidate, PDQDistance: 30, TitleJaccard: 0.5,
	})
	must(t, err)
	if assessed.Review == nil || assessed.Review.EvidenceRef == nil || assessed.Review.EvidenceRef.SnapshotID != snapshotID {
		t.Fatalf("opened review evidence = %+v, want snapshot %s", assessed.Review, snapshotID)
	}
	var held []uuid.UUID
	if err := f.db.InTx(context.Background(), func(ctx context.Context) error {
		var err error
		held, err = registry.PeekHeldSet(ctx, preservation.OwnerSocial, []uuid.UUID{snapshotID}, f.now)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(held) != 1 || held[0] != snapshotID {
		t.Fatalf("opened review preservation holds = %v, want [%s]", held, snapshotID)
	}
	released, err := f.resolveMatch(t, ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: assessed.Review.ID,
		ExpectedVersion: assessed.Review.Version, Decision: MatchReviewRelease, Correction: CorrectionInput{Reason: CorrectionNoViolation},
	})
	must(t, err)
	if released.Review.Status != MatchReviewReleased {
		t.Fatalf("released review status = %s", released.Review.Status)
	}
	if got := closed.all(); len(got) != 1 || got[0].ReviewID != assessed.Review.ID || got[0].Status != MatchReviewReleased {
		t.Fatalf("MatchReviewClosed release event = %+v", got)
	}
	if err := f.db.InTx(context.Background(), func(ctx context.Context) error {
		var err error
		held, err = registry.PeekHeldSet(ctx, preservation.OwnerSocial, []uuid.UUID{snapshotID}, f.now)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(held) != 0 {
		t.Fatalf("release retained MatchReview preservation hold: %v", held)
	}
}

func TestHighConfidenceMatchReviewReleasePublishesClosedEvent(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	_, target := f.open(t)
	root := f.contentMatchRoot(t, target.StoreID, contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, policy.Spam, SeverityLow)
	candidate := f.registerMatchCandidate(t, root, root, contentkind.Post)
	assessed, err := f.assessMatch(t, AssessRepostInput{Identity: "identity",
		StoreID: target.StoreID, Content: contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, Candidate: candidate, PDQDistance: 17,
	})
	must(t, err)
	if assessed.Measure == nil || assessed.Review == nil || assessed.Review.MeasureID == nil {
		t.Fatalf("expected high-confidence review and measure: %+v", assessed)
	}
	closed := recordClosedReviews(t, f)
	released, err := f.resolveMatch(t, ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: assessed.Review.ID,
		ExpectedVersion: assessed.Review.Version, Decision: MatchReviewRelease, Correction: CorrectionInput{Reason: CorrectionNoViolation},
	})
	must(t, err)
	if released.Review.Status != MatchReviewReleased {
		t.Fatalf("high-confidence released review status = %s", released.Review.Status)
	}
	if got := closed.all(); len(got) != 1 || got[0].ReviewID != assessed.Review.ID || got[0].Status != MatchReviewReleased || got[0].MeasureID == nil || *got[0].MeasureID != assessed.Measure.ID {
		t.Fatalf("high-confidence MatchReviewClosed release event = %+v", got)
	}
}
