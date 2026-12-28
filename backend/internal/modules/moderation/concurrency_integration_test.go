//go:build integration

package moderation

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

func (f *fixture) raceOnStore(t *testing.T, storeID int64, first, second func() error) (firstErr, secondErr error) {
	t.Helper()
	ctx := context.Background()
	holder, err := f.db.Pool().Begin(ctx)
	must(t, err)
	defer func() { _ = holder.Rollback(ctx) }()
	_, err = holder.Exec(ctx, "SELECT 1 FROM seller.stores WHERE store_id=$1 FOR UPDATE", storeID)
	must(t, err)
	firstDone, secondDone := make(chan error, 1), make(chan error, 1)
	go func() { firstDone <- first() }()
	f.waitForLockWaiters(t, 1)
	go func() { secondDone <- second() }()
	f.waitForLockWaiters(t, 2)
	must(t, holder.Commit(ctx))
	return <-firstDone, <-secondDone
}

func TestAppealDecisionAndRevokeConcurrently(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name        string
		outcome     RequestState
		revokeFirst bool
	}{
		{"accept before revoke", RequestAccepted, false},
		{"reject before revoke", RequestRejected, false},
		{"revoke before accept", RequestAccepted, true},
		{"revoke before reject", RequestRejected, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := setupSanctions(t)
			ctx := context.Background()
			accountID, s, m := f.appealable(t)
			appealed := f.appeal(t, accountID, m, "誤判")
			f.afterCreation(appealed)
			decide := func() error {
				_, err := decideMeasureAppeal(ctx, f.module, m.ID, DecideAppealInput{Action: "test", AdminID: 7, ExpectedVersion: appealed.Version, Outcome: c.outcome, Reason: "裁決"})
				return err
			}
			revoke := func() error {
				_, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: m.ID, ExpectedVersion: appealed.Version, AdminID: 8, Reason: RevokeAdminCorrection, RevokeFindings: true})
				return err
			}
			first, second := decide, revoke
			if c.revokeFirst {
				first, second = revoke, decide
			}
			decideErr, revokeErr := f.raceOnStore(t, s.StoreID, first, second)
			if c.revokeFirst {
				decideErr, revokeErr = revokeErr, decideErr
			}
			must(t, decideErr)
			if kind := apperr.KindOf(revokeErr); kind != apperr.KindVersionConflict && kind != apperr.KindFailedPrecondition {
				t.Fatalf("revoke error = %v", revokeErr)
			}
			after := f.measureOf(t, m.ID)
			if a := after.Appeal(); a == nil || a.State != c.outcome {
				t.Fatalf("appeal = %+v, want %s", a, c.outcome)
			}
			want := int64(0)
			if c.outcome == RequestRejected {
				want = 1
			}
			if n := f.countRows(t, "SELECT count(*) FROM seller.restrictions WHERE source_id=$1 AND lifted_at IS NULL", m.ID.String()); n != want {
				t.Fatalf("restrictions in force = %d, want %d", n, want)
			}
		})
	}
}

func TestAppealSubmissionAndRevokeConcurrently(t *testing.T) {
	t.Parallel()
	for name, revokeFirst := range map[string]bool{"submit before revoke": false, "revoke before submit": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := setupSanctions(t)
			ctx := context.Background()
			accountID, s, m := f.appealable(t)
			f.afterCreation(m)
			submit := func() error {
				_, err := f.module.SubmitAppeal(ctx, SubmitAppealInput{AccountID: accountID, MeasureID: m.ID, ExpectedVersion: m.SellerVersion(), Reason: "誤判"})
				return err
			}
			revoke := func() error {
				_, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: m.ID, ExpectedVersion: m.Version, AdminID: 8, Reason: RevokeAdminCorrection, RevokeFindings: true})
				return err
			}
			first, second := submit, revoke
			if revokeFirst {
				first, second = revoke, submit
			}
			firstErr, secondErr := f.raceOnStore(t, s.StoreID, first, second)
			must(t, firstErr)
			if kind := apperr.KindOf(secondErr); kind != apperr.KindVersionConflict && kind != apperr.KindFailedPrecondition {
				t.Fatalf("loser error = %v", secondErr)
			}
			pending, inForce := int64(1), int64(1)
			if revokeFirst {
				pending, inForce = 0, 0
			}
			if n := f.countRows(t, "SELECT count(*) FROM moderation.measure_requests WHERE measure_id=$1 AND state='PENDING'", m.ID); n != pending {
				t.Fatalf("pending appeals = %d, want %d", n, pending)
			}
			if n := f.countRows(t, "SELECT count(*) FROM seller.restrictions WHERE source_id=$1 AND lifted_at IS NULL", m.ID.String()); n != inForce {
				t.Fatalf("restrictions in force = %d, want %d", n, inForce)
			}
		})
	}
}

func TestRepostAssessmentAndSourceRevokeConcurrently(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name         string
		distance     int16
		similarity   float64
		assessFirst  bool
		assessedKind AssessRepostAction
	}{
		{"automatic takedown before revoke", 17, 0, true, AssessActionAutoTakedown},
		{"review before revoke", 18, 0.5, true, AssessActionPendingReview},
		{"revoke before automatic takedown", 17, 0, false, AssessActionNone},
		{"revoke before review", 18, 0.5, false, AssessActionNone},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := setupSanctions(t)
			ctx := context.Background()
			_, s := f.open(t)
			root := f.contentMatchRoot(t, s.StoreID, contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, policy.Spam, SeverityLow)
			candidate := f.registerMatchCandidate(t, root, root, contentkind.Post)
			f.afterCreation(root)
			var assessed AssessRepostResult
			assess := func() error {
				var err error
				assessed, err = f.assessMatch(t, AssessRepostInput{Identity: "identity", StoreID: s.StoreID, Content: contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, Candidate: candidate, PDQDistance: c.distance, TitleJaccard: c.similarity})
				return err
			}
			revoke := func() error {
				_, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: root.ID, ExpectedVersion: root.Version, AdminID: 7, Reason: RevokeAdminCorrection, RevokeFindings: true})
				return err
			}
			first, second := revoke, assess
			if c.assessFirst {
				first, second = assess, revoke
			}
			firstErr, secondErr := f.raceOnStore(t, s.StoreID, first, second)
			must(t, firstErr)
			must(t, secondErr)
			if assessed.Action != c.assessedKind {
				t.Fatalf("assessment = %s, want %s", assessed.Action, c.assessedKind)
			}
			if n := f.countRows(t, "SELECT count(*) FROM moderation.measures WHERE status='ENFORCED' AND (id=$1 OR derived_from_measure_id=$1)", root.ID); n != 0 {
				t.Fatalf("enforced measures left after the source was revoked: %d", n)
			}
			if n := f.countRows(t, "SELECT count(*) FROM moderation.match_reviews WHERE source_measure_id=$1 AND status='OPEN'", root.ID); n != 0 {
				t.Fatalf("open reviews left after the source was revoked: %d", n)
			}
		})
	}
}

func (f *fixture) overlapOnStore(t *testing.T, storeID int64, first, second func() error) (firstErr, secondErr error) {
	t.Helper()
	ctx := context.Background()
	holder, err := f.db.Pool().Begin(ctx)
	must(t, err)
	defer func() { _ = holder.Rollback(ctx) }()
	_, err = holder.Exec(ctx, "SELECT 1 FROM seller.stores WHERE store_id=$1 FOR UPDATE", storeID)
	must(t, err)
	firstDone, secondDone, secondReturned := make(chan error, 1), make(chan error, 1), make(chan struct{})
	go func() { firstDone <- first() }()
	f.waitForLockWaiters(t, 1)
	go func() {
		secondDone <- second()
		close(secondReturned)
	}()
	deadline := time.Now().Add(15 * time.Second)
	for returned := false; !returned && f.countRows(t, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'") < 2; {
		select {
		case <-secondReturned:
			returned = true
		case <-time.After(10 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			t.Fatal("the second request neither returned nor waited on a lock")
		}
	}
	must(t, holder.Commit(ctx))
	return <-firstDone, <-secondDone
}

func TestAuthorityOrderExtensionAndRevocationConcurrently(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name        string
		extendFirst bool
	}{
		{"extension before revocation", true},
		{"revocation before extension", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := setupSanctions(t)
			ctx := context.Background()
			accountID, s := f.open(t)
			order := f.holdOrder(t, accountID)
			extend := func() error {
				_, err := f.module.ExtendAuthorityOrderHold(ctx, ExtendAuthorityOrderHoldInput{
					ID: order.ID, AdminID: authorityRegistrar, Action: "/test/ExtendAuthorityOrderHold", ExpectedVersion: order.Version, HoldUntil: order.HoldUntil.Add(365 * 24 * time.Hour), Reason: "進入訴訟",
				})
				return err
			}
			revoke := func(version int64) error {
				_, err := f.module.RevokeAuthorityOrder(ctx, RevokeAuthorityOrderInput{ID: order.ID, AdminID: authorityCompleter, Action: "/test/RevokeAuthorityOrder", ExpectedVersion: version, Reason: "帳號登記錯了"})
				return err
			}
			revokeAsRead := func() error { return revoke(order.Version) }
			first, second := revokeAsRead, extend
			if c.extendFirst {
				first, second = extend, revokeAsRead
			}
			firstErr, secondErr := f.overlapOnStore(t, s.StoreID, first, second)
			must(t, firstErr)
			wantKind(t, secondErr, apperr.KindVersionConflict)
			if c.extendFirst {
				must(t, revoke(f.orderOf(t, order.ID).Version))
			}
			if f.orderOf(t, order.ID).HoldActive {
				t.Fatal("the revoked order still holds")
			}
			if n := f.holdsOfHolder(t, order.ID); n != 0 {
				t.Fatalf("preservation holds left after revocation = %d", n)
			}
		})
	}
}

func TestMeasureCitingAnOrderAndItsRevocationConcurrently(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name        string
		createFirst bool
	}{
		{"creation before revocation", true},
		{"revocation before creation", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := setupSanctions(t)
			ctx := context.Background()
			accountID, s := f.open(t)
			order := f.holdOrder(t, accountID)
			review := f.now.Add(7 * 24 * time.Hour)
			create := func() error {
				_, err := f.module.CreateMeasure(ctx, CreateMeasureInput{Action: "test",
					AdminID: 7, StoreID: s.StoreID, Kind: MeasureSuspension, Statement: "依主管機關來函暫停", Note: "來函導出", ReviewBy: &review,
					Risk: &RiskBasis{Ground: seller.RiskFraud}, SourceAuthorityOrderID: &order.ID,
				})
				return err
			}
			revoke := func() error {
				_, err := f.module.RevokeAuthorityOrder(ctx, RevokeAuthorityOrderInput{ID: order.ID, AdminID: authorityRegistrar, Action: "/test/RevokeAuthorityOrder", ExpectedVersion: order.Version, Reason: "帳號登記錯了"})
				return err
			}
			first, second := revoke, create
			if c.createFirst {
				first, second = create, revoke
			}
			firstErr, secondErr := f.overlapOnStore(t, s.StoreID, first, second)
			must(t, firstErr)
			want := int64(0)
			if c.createFirst {
				must(t, secondErr)
				want = 1
			} else {
				wantInvalid(t, secondErr, "SourceAuthorityOrderID", "撤銷")
			}
			if n := f.countRows(t, "SELECT count(*) FROM moderation.measures WHERE account_id=$1", accountID); n != want {
				t.Fatalf("measures citing the order = %d, want %d", n, want)
			}
		})
	}
}
