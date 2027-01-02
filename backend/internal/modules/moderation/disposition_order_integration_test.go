//go:build integration

package moderation

import (
	"context"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (f *fixture) receive(t *testing.T, done <-chan error, what string) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(20 * time.Second):
		t.Fatalf("%s沒有結束", what)
		return nil
	}
}

func TestContentMatchMeasureRereadsItsSourceAfterWaitingForARevoke(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, storeA := f.open(t)
	_, storeB := f.open(t)
	root := f.contentMatchRoot(t, storeA.StoreID, contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, policy.Spam, SeverityLow)
	held, proceed := make(chan struct{}), make(chan struct{})
	var once sync.Once
	f.content.onRelease = append(f.content.onRelease, func(context.Context, []contentaction.Release, []contentaction.ReviewClosing) error {
		once.Do(func() {
			close(held)
			<-proceed
		})
		return nil
	})
	revoked := make(chan error, 1)
	go func() {
		_, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: root.ID, ExpectedVersion: root.Version, AdminID: idfixture.Admin(7), Reason: RevokeAdminCorrection, RevokeFindings: true})
		revoked <- err
	}()
	select {
	case <-held:
	case err := <-revoked:
		t.Fatalf("撤銷沒有放出內容：%v", err)
	}
	created := make(chan error, 1)
	go func() {
		created <- f.db.InTx(ctx, func(ctx context.Context) error {
			_, err := f.module.CreateContentMatchMeasureInTx(ctx, CreateContentMatchMeasureInput{
				MatchEventID: ids.New[ids.MatchEventID](uuid.NewV7), StoreID: storeB.StoreID, Statement: "內容比對命中", DerivedFromMeasureID: root.ID,
				Takedown: ContentTakedown{Contents: targetsOf([]contentkind.ContentRef{{Kind: contentkind.Post, ID: uuid.NewV7()}})},
			})
			return err
		})
	}()
	f.waitForLockWaiters(t, 1)
	close(proceed)
	must(t, f.receive(t, revoked, "撤銷"))
	if err := f.receive(t, created, "建立衍生處分"); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Errorf("來源已撤銷時要拒絕衍生處分：%v", err)
	}
	if n := f.countRows(t, "SELECT count(*) FROM moderation.measures WHERE derived_from_measure_id = $1", root.ID); n != 0 {
		t.Errorf("撤銷的來源不能衍生處分：%d", n)
	}
}

func TestReleasingAMatchReviewWhilePayoutRegistrationHoldsTheStoreClosure(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, storeA := f.open(t)
	_, storeB := f.open(t)
	root := f.contentMatchRoot(t, storeA.StoreID, contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, policy.Spam, SeverityLow)
	rootCandidate := f.registerMatchCandidate(t, root, root, contentkind.Post)
	auto, err := f.assessMatch(t, AssessRepostInput{Identity: "identity", StoreID: storeB.StoreID, Content: contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, Candidate: rootCandidate, PDQDistance: 17})
	must(t, err)
	childCandidate := f.registerMatchCandidate(t, root, *auto.Measure, contentkind.Post)
	child, err := f.assessMatch(t, AssessRepostInput{Identity: "identity", StoreID: storeB.StoreID, Content: contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, Candidate: childCandidate, PDQDistance: 18, TitleJaccard: 0.5})
	must(t, err)
	confirmed, err := f.resolveMatch(t, ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: child.Review.ID, ExpectedVersion: child.Review.Version,
		Decision: MatchReviewConfirm, Category: policy.Spam,
	})
	must(t, err)
	if confirmed.Measure == nil || len(confirmed.Measure.Findings) != 1 {
		t.Fatalf("確認待審要產生帶認定的處分：%+v", confirmed)
	}

	f.now = f.now.Add(8 * 24 * time.Hour)
	created, err := f.createTermination(storeB.StoreID, seller.GroundMaterialBreach, func(in *CreateMeasureInput) {
		in.Termination.Violation = &ViolationBasis{CitedFindingIDs: []uuid.UUID{confirmed.Measure.Findings[0].ID}}
	})
	must(t, err)
	termination := created.Measure
	f.effect(t, termination)
	if got := f.storeRow(t, storeB.StoreID); got.Status != seller.Closed {
		t.Fatalf("終止合作要關閉店家：%s", got.Status)
	}
	current := f.measureOf(t, auto.Measure.ID)
	_, err = f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: current.ID, ExpectedVersion: current.Version, AdminID: idfixture.Admin(7), Reason: RevokeAdminCorrection, Correction: CorrectionInput{Reason: CorrectionNoViolation}})
	must(t, err)
	reopened, err := f.module.GetMatchReview(ctx, child.Review.ID)
	must(t, err)
	if reopened.Status != MatchReviewOpen || reopened.MeasureID == nil || *reopened.MeasureID != confirmed.Measure.ID {
		t.Fatalf("撤銷中間下架要重開已確認的待審：%+v", reopened)
	}

	locked, proceed := make(chan struct{}), make(chan struct{})
	var once sync.Once
	registered := make(chan error, 1)
	go func() {
		registered <- f.db.InTx(ctx, func(ctx context.Context) error {
			if err := f.payments.LockStoreClosures(ctx, []ids.StoreID{storeB.StoreID}); err != nil {
				return err
			}
			once.Do(func() { close(locked) })
			<-proceed
			return f.seller.OnPayoutAccountChanged(ctx, payment.PayoutAccountChanged{OccurredAt: f.now, StoreID: storeB.StoreID, Provider: "stripe", TransfersActive: true})
		})
	}()
	select {
	case <-locked:
	case err := <-registered:
		t.Fatalf("撥款登記沒有取得鎖：%v", err)
	}
	released := make(chan error, 1)
	go func() {
		_, err := f.module.ResolveMatchReview(ctx, ResolveMatchReviewInput{
			Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: reopened.ID, ExpectedVersion: reopened.Version, Decision: MatchReviewRelease, Correction: CorrectionInput{Reason: CorrectionNoViolation},
		})
		released <- err
	}()
	f.waitForLockWaiters(t, 1)
	if _, err := f.db.Conn(ctx).Exec(ctx, "SELECT 1 FROM seller.stores WHERE store_id = $1 FOR UPDATE NOWAIT", storeB.StoreID); err != nil {
		t.Errorf("放行在等收款端的鎖時不能先鎖住店家：%v", err)
	}
	close(proceed)
	must(t, f.receive(t, registered, "撥款登記"))
	must(t, f.receive(t, released, "放行"))

	if n := f.countRows(t, "SELECT count(*) FROM moderation.measures WHERE id = $1 AND status = 'REVOKED'", termination.ID); n != 1 {
		t.Errorf("放行要連帶撤銷引用認定的終止處分：%d", n)
	}
	if got := f.storeRow(t, storeB.StoreID); got.Status == seller.Closed {
		t.Error("終止處分撤銷後店家要重開")
	}
	if n := f.countRows(t, "SELECT count(*) FROM payment.closed_stores WHERE store_id = $1", storeB.StoreID); n != 0 {
		t.Errorf("收款端的關店紀錄要清掉：%d", n)
	}
	if n := f.countRows(t, "SELECT count(*) FROM seller.payout_capabilities WHERE store_id = $1 AND transfers_active", storeB.StoreID); n != 1 {
		t.Errorf("撥款能力要登記：%d", n)
	}
}

func TestClosingAStoreWhileRevokingItsNoticeTermination(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	notice := f.terminate(t, s.StoreID, seller.GroundNotice)
	f.now = f.now.Add(time.Second)
	start := make(chan struct{})
	closed, revoked := make(chan error, 1), make(chan error, 1)
	go func() {
		<-start
		closed <- f.ownerClose(ctx, accountID, s.StoreID)
	}()
	go func() {
		<-start
		_, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: notice.ID, ExpectedVersion: notice.Version, AdminID: idfixture.Admin(7), Reason: RevokeAdminCorrection})
		revoked <- err
	}()
	close(start)
	must(t, f.receive(t, closed, "關店"))
	revokeErr := f.receive(t, revoked, "撤銷")
	if revokeErr != nil && apperr.KindOf(revokeErr) != apperr.KindVersionConflict {
		t.Fatalf("撤銷只能成功或版本衝突：%v", revokeErr)
	}
	if got := f.storeRow(t, s.StoreID); got.Status != seller.Closed {
		t.Errorf("店主關店要完成：%s", got.Status)
	}
	wantRevoked := int64(0)
	if revokeErr == nil {
		wantRevoked = 1
	}
	if n := f.countRows(t, "SELECT count(*) FROM moderation.measures WHERE id = $1 AND status = 'REVOKED'", notice.ID); n != wantRevoked {
		t.Errorf("措施狀態要和撤銷結果一致：%d", n)
	}
	if n := f.countRows(t, "SELECT count(*) FROM seller.restrictions WHERE source_id = $1 AND (lifted_at IS NOT NULL) = $2", notice.ID.String(), revokeErr == nil); n != 1 {
		t.Errorf("限制要和撤銷結果一致：%d", n)
	}
}
