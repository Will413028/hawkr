//go:build integration

package moderation

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var buyerMeasureActor = adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/BuyerMeasure"}

func (f *fixture) buyerMeasure(t *testing.T, buyerID ids.BuyerID, kind BuyerMeasureKind, period BuyerMeasurePeriod) BuyerMeasure {
	t.Helper()
	res, err := f.module.CreateBuyerMeasure(context.Background(), CreateBuyerMeasureInput{
		Actor: buyerMeasureActor, BuyerID: buyerID, Kind: kind, Category: policy.Harassment, Severity: string(SeverityValues()[0]), Statement: "違反社群規範", Period: period,
	})
	if err != nil {
		t.Fatal(err)
	}
	return res.Measure
}

func (f *fixture) revokeBuyerMeasure(t *testing.T, m BuyerMeasure) BuyerMeasure {
	t.Helper()
	out, err := f.module.RevokeBuyerMeasure(context.Background(), RevokeBuyerMeasureInput{Actor: buyerMeasureActor, MeasureID: m.ID, ExpectedVersion: m.Version, Reason: RevokeAdminCorrection})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func (f *fixture) restricted(t *testing.T, buyerID ids.BuyerID) bool {
	t.Helper()
	err := f.buyer.RequireUnrestricted(context.Background(), buyerID)
	if err != nil && apperr.KindOf(err) != apperr.KindPermissionDenied {
		t.Fatal(err)
	}
	return err != nil
}

func TestEveryBuyerMeasurePublishesWhetherAnotherIsStillActive(t *testing.T) {
	t.Parallel()
	f := setup(t)
	var created []BuyerMeasureCreated
	var ended []BuyerMeasureEnded
	events.Subscribe(f.bus, func(_ context.Context, e BuyerMeasureCreated) error {
		created = append(created, e)
		return nil
	})
	events.Subscribe(f.bus, func(_ context.Context, e BuyerMeasureEnded) error {
		ended = append(ended, e)
		return nil
	})
	buyerID, _ := f.newBuyer(t)

	first := f.buyerMeasure(t, buyerID, BuyerRestriction, BuyerMeasurePeriod{UntilLifted: true})
	second := f.buyerMeasure(t, buyerID, BuyerRestriction, BuyerMeasurePeriod{UntilLifted: true})
	warning := f.buyerMeasure(t, buyerID, BuyerWarning, BuyerMeasurePeriod{})
	if len(created) != 3 || created[0].OtherActive || !created[1].OtherActive || !created[2].OtherActive {
		t.Fatalf("成立事件 = %+v", created)
	}
	for _, e := range created {
		if e.AppealDeadline == nil || !e.AppealDeadline.Equal(f.clock().Add(appealPeriod)) {
			t.Fatalf("成立事件要帶申覆期限 = %+v", e)
		}
	}

	f.revokeBuyerMeasure(t, first)
	if !f.restricted(t, buyerID) {
		t.Fatal("兩筆限制撤一筆仍要受限")
	}
	f.revokeBuyerMeasure(t, second)
	if f.restricted(t, buyerID) {
		t.Fatal("全部撤銷後不受限")
	}
	f.revokeBuyerMeasure(t, warning)
	if len(ended) != 3 || !ended[0].OtherActive || ended[1].OtherActive || ended[2].OtherActive || ended[0].Cause != BuyerMeasureRevokedEnd {
		t.Fatalf("結束事件 = %+v", ended)
	}
	for _, e := range ended {
		if e.AppealDeadline != nil {
			t.Fatalf("撤銷後不能申覆，事件不帶期限 = %+v", e)
		}
	}
}

func TestAWarningDoesNotCountAsAnotherActiveMeasure(t *testing.T) {
	t.Parallel()
	f := setup(t)
	var created []BuyerMeasureCreated
	events.Subscribe(f.bus, func(_ context.Context, e BuyerMeasureCreated) error {
		created = append(created, e)
		return nil
	})
	buyerID, _ := f.newBuyer(t)

	f.buyerMeasure(t, buyerID, BuyerWarning, BuyerMeasurePeriod{})
	f.buyerMeasure(t, buyerID, BuyerRestriction, BuyerMeasurePeriod{UntilLifted: true})
	if len(created) != 2 || created[1].OtherActive {
		t.Fatalf("成立事件 = %+v", created)
	}
}

func TestBuyerMeasurePeriodEndsWithoutAnyJobAndCanBeRescheduled(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	buyerID, _ := f.newBuyer(t)
	start := f.clock()
	end := start.Add(24 * time.Hour)
	m := f.buyerMeasure(t, buyerID, BuyerRestriction, BuyerMeasurePeriod{EndsAt: &end})

	update := func(period BuyerMeasurePeriod) error {
		out, err := f.module.UpdateBuyerMeasure(ctx, UpdateBuyerMeasureInput{Actor: buyerMeasureActor, MeasureID: m.ID, ExpectedVersion: m.Version, Period: period})
		if err == nil {
			m = out
		}
		return err
	}
	past := start.Add(-time.Hour)
	if err := update(BuyerMeasurePeriod{EndsAt: &past}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("改成過去時間 = %v", err)
	}
	later := end.Add(24 * time.Hour)
	must(t, update(BuyerMeasurePeriod{EndsAt: &later}))
	f.advance(25 * time.Hour)
	if !f.restricted(t, buyerID) {
		t.Fatal("延長後原期限到了仍要受限")
	}
	sooner := f.clock().Add(time.Hour)
	must(t, update(BuyerMeasurePeriod{EndsAt: &sooner}))
	must(t, update(BuyerMeasurePeriod{UntilLifted: true}))
	f.advance(2 * time.Hour)
	if !f.restricted(t, buyerID) {
		t.Fatal("改為直到解除後不應到期")
	}
	soon := f.clock().Add(time.Hour)
	must(t, update(BuyerMeasurePeriod{EndsAt: &soon}))
	f.advance(time.Hour)
	if f.restricted(t, buyerID) {
		t.Fatal("期限到了不跑任何工作就要失效")
	}
	if n := f.count(t, "SELECT count(*) FROM buyer.restrictions WHERE measure_id = $1 AND released_at IS NULL AND ends_at = $2", m.ID, soon); n != 1 {
		t.Fatalf("限制表的期限要跟著措施：%d", n)
	}
	if err := update(BuyerMeasurePeriod{UntilLifted: true}); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("已到期的措施改期 = %v", err)
	}
}

func TestRevokingABuyerMeasureRevokesItsFindingAndClosesPendingRequests(t *testing.T) {
	t.Parallel()
	f := setup(t)
	buyerID, accountID := f.newBuyer(t)
	m := f.buyerMeasure(t, buyerID, AccountSuspension, BuyerMeasurePeriod{UntilLifted: true})
	if !f.suspended(t, accountID) {
		t.Fatal("要停權")
	}
	f.exec(t, `INSERT INTO moderation.measure_requests (id, measure_id, kind, state, reason, revision, submitted_at, basis)
		VALUES ($1, $2, 'APPEAL', 'PENDING', '申覆', 1, $3, 'VIOLATION')`, uuid.NewV7(), m.ID, f.clock())

	out := f.revokeBuyerMeasure(t, m)
	if out.Status != MeasureStatusRevoked || f.suspended(t, accountID) {
		t.Fatalf("撤銷後 = %+v", out)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.violations WHERE origin_measure_id = $1 AND status <> 'ENFORCED'", m.ID); n != 1 {
		t.Fatalf("撤銷的認定 %d 筆", n)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.measure_requests WHERE measure_id = $1 AND state = 'CLOSED'", m.ID); n != 1 {
		t.Fatalf("關閉的申覆 %d 筆", n)
	}
}

func TestSuspensionMeasureRefusesAStoreOwnerButRestrictionDoesNot(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	buyerID, accountID := f.newBuyer(t)
	if _, err := f.seller.Apply(ctx, seller.ApplyInput{AcceptedAgreements: seller.CurrentApplyAcceptances(), AccountID: accountID, StoreName: "測試小店"}); err != nil {
		t.Fatal(err)
	}
	_, err := f.module.CreateBuyerMeasure(ctx, CreateBuyerMeasureInput{
		Actor: buyerMeasureActor, BuyerID: buyerID, Kind: AccountSuspension, Category: policy.Fraud, Severity: string(SeverityValues()[0]), Statement: "停權", Period: BuyerMeasurePeriod{UntilLifted: true},
	})
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Reason != apperr.ReasonAccountHasStore {
		t.Fatalf("有店的帳號停權 = %v", err)
	}
	f.buyerMeasure(t, buyerID, BuyerRestriction, BuyerMeasurePeriod{UntilLifted: true})
	mine := mustV[MeasurePage](t)(f.module.AccountMeasures(ctx, AccountMeasureListInput{AccountID: accountID, PageSize: 10}))
	if len(mine.Items) != 0 {
		t.Fatalf("賣家的措施清單不含買家措施：%+v", mine.Items)
	}
}

func TestBuyerMeasureRequestIDReplaysTheSameMeasure(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	buyerID, _ := f.newBuyer(t)
	rid := uuid.New()
	in := CreateBuyerMeasureInput{
		Actor: buyerMeasureActor, RequestID: &rid, BuyerID: buyerID, Kind: BuyerWarning, Category: policy.Spam, Severity: string(SeverityValues()[0]), Statement: "洗版",
	}
	first := mustV[CreateBuyerMeasureResult](t)(f.module.CreateBuyerMeasure(ctx, in))
	again := mustV[CreateBuyerMeasureResult](t)(f.module.CreateBuyerMeasure(ctx, in))
	if first.Replayed || !again.Replayed || again.Measure.ID != first.Measure.ID {
		t.Fatalf("重送 = %+v / %+v", first, again)
	}
	in.Statement = "別的理由"
	if _, err := f.module.CreateBuyerMeasure(ctx, in); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("同一 request_id 不同內容 = %v", err)
	}
}

func TestAFailingSubscriberRollsBackTheBuyerMeasure(t *testing.T) {
	t.Parallel()
	f := setup(t)
	events.Subscribe(f.bus, func(context.Context, BuyerMeasureCreated) error { return errors.New("reject") })
	buyerID, _ := f.newBuyer(t)
	_, err := f.module.CreateBuyerMeasure(context.Background(), CreateBuyerMeasureInput{
		Actor: buyerMeasureActor, BuyerID: buyerID, Kind: BuyerRestriction, Category: policy.Spam, Severity: string(SeverityValues()[0]), Statement: "洗版", Period: BuyerMeasurePeriod{UntilLifted: true},
	})
	if err == nil {
		t.Fatal("事件失敗被吞掉")
	}
	if f.restricted(t, buyerID) || f.count(t, "SELECT count(*) FROM moderation.measures") != 0 || f.count(t, "SELECT count(*) FROM moderation.violations") != 0 {
		t.Fatal("事件失敗後限制、措施或認定仍存在")
	}
}
