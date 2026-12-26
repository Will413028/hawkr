//go:build integration

package seller_test

import (
	"context"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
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
	f := setup(t)
	ctx := context.Background()
	_, storeA := f.open(t)
	_, storeB := f.open(t)
	root := f.contentMatchRoot(t, storeA.StoreID, ContentRef{Kind: ContentPost, ID: uuid.NewV7()}, policy.Spam, SeverityLow)
	held, proceed := make(chan struct{}), make(chan struct{})
	var once sync.Once
	events.Subscribe(f.bus, func(context.Context, ContentReleased) error {
		once.Do(func() {
			close(held)
			<-proceed
		})
		return nil
	})
	revoked := make(chan error, 1)
	go func() {
		_, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{MeasureID: root.ID, ExpectedVersion: root.Version, AdminID: 7, Reason: RevokeAdminCorrection, RevokeFindings: true})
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
				MatchEventID: uuid.NewV7(), StoreID: storeB.StoreID, StatementToSeller: "內容比對命中", DerivedFromMeasureID: root.ID,
				Takedown: ContentTakedown{Contents: targetsOf([]ContentRef{{Kind: ContentPost, ID: uuid.NewV7()}})},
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
	if n := f.count(t, "SELECT count(*) FROM seller.measures WHERE derived_from_measure_id = $1", root.ID); n != 0 {
		t.Errorf("撤銷的來源不能衍生處分：%d", n)
	}
}

func TestReleasingAMatchReviewWhilePayoutRegistrationHoldsTheStoreClosure(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, storeA := f.open(t)
	_, storeB := f.open(t)
	root := f.contentMatchRoot(t, storeA.StoreID, ContentRef{Kind: ContentPost, ID: uuid.NewV7()}, policy.Spam, SeverityLow)
	candidate := f.registerMatchCandidate(t, root, root, contentkind.Post)
	high, err := f.assessMatch(t, AssessRepostInput{StoreID: storeB.StoreID, Content: ContentRef{Kind: ContentPost, ID: uuid.NewV7()}, Candidate: candidate, PDQDistance: 17})
	must(t, err)
	locked, proceed := make(chan struct{}), make(chan struct{})
	var once sync.Once
	registered := make(chan error, 1)
	go func() {
		registered <- f.db.InTx(ctx, func(ctx context.Context) error {
			if err := f.payments.LockStoreClosures(ctx, []int64{storeB.StoreID}); err != nil {
				return err
			}
			once.Do(func() { close(locked) })
			<-proceed
			return f.module.OnPayoutAccountChanged(ctx, payment.PayoutAccountChanged{OccurredAt: f.now, StoreID: storeB.StoreID, Provider: "stripe", TransfersActive: true})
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
			Actor: adminaudit.Actor{AdminID: 7, Action: "test.match_review.resolve"}, ReviewID: high.Review.ID, ExpectedVersion: high.Review.Version, Decision: MatchReviewRelease,
		})
		released <- err
	}()
	close(proceed)
	must(t, f.receive(t, registered, "撥款登記"))
	must(t, f.receive(t, released, "放行"))
	if n := f.count(t, "SELECT count(*) FROM seller.match_reviews r JOIN seller.measures m ON m.id = r.measure_id WHERE r.id = $1 AND r.status = 'RELEASED' AND m.status = 'REVOKED'", high.Review.ID); n != 1 {
		t.Errorf("待審要放行、自動下架要撤銷：%d", n)
	}
	if n := f.count(t, "SELECT count(*) FROM seller.payout_capabilities WHERE store_id = $1 AND transfers_active", storeB.StoreID); n != 1 {
		t.Errorf("撥款能力要登記：%d", n)
	}
}

func TestClosingAStoreWhileRevokingItsNoticeTermination(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	notice := f.terminate(t, s.StoreID, GroundNotice)
	start := make(chan struct{})
	closed, revoked := make(chan error, 1), make(chan error, 1)
	go func() {
		<-start
		closed <- f.ownerClose(ctx, accountID, s.StoreID)
	}()
	go func() {
		<-start
		_, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{MeasureID: notice.ID, ExpectedVersion: notice.Version, AdminID: 7, Reason: RevokeAdminCorrection})
		revoked <- err
	}()
	close(start)
	must(t, f.receive(t, closed, "關店"))
	revokeErr := f.receive(t, revoked, "撤銷")
	if revokeErr != nil && apperr.KindOf(revokeErr) != apperr.KindVersionConflict {
		t.Fatalf("撤銷只能成功或版本衝突：%v", revokeErr)
	}
	if got := f.storeRow(t, s.StoreID); got.Status != Closed {
		t.Errorf("店主關店要完成：%s", got.Status)
	}
	wantRevoked := int64(0)
	if revokeErr == nil {
		wantRevoked = 1
	}
	if n := f.count(t, "SELECT count(*) FROM seller.measures WHERE id = $1 AND status = 'REVOKED'", notice.ID); n != wantRevoked {
		t.Errorf("措施狀態要和撤銷結果一致：%d", n)
	}
	if n := f.count(t, "SELECT count(*) FROM seller.restrictions WHERE source_id = $1 AND (lifted_at IS NOT NULL) = $2", notice.ID.String(), revokeErr == nil); n != 1 {
		t.Errorf("限制要和撤銷結果一致：%d", n)
	}
}
