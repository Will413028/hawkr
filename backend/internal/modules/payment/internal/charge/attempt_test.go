package charge

import (
	"errors"
	"os"
	"regexp"
	"slices"
	"testing"
	"time"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestNewPaymentParamsCarryTheDescriptionAndTheTotalOfTheOrders(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 23, 4, 0, 0, 0, time.UTC)
	orders := []Order{{OrderNo: "O-1", StoreID: idfixture.Store(7), BuyerID: idfixture.Buyer(11), Amount: 100, Description: " 藍色 T 恤 "}, {OrderNo: "O-2", StoreID: idfixture.Store(8), BuyerID: idfixture.Buyer(11), Amount: 250}}
	got := newPaymentParams(ids.New[ids.PaymentID](uuid.NewV7), idfixture.Buyer(11), orders, FakeName, now)
	if got.Description != "藍色 T 恤" || got.BuyerID != idfixture.Buyer(11) || got.Amount != 350 || got.Provider != FakeName || !got.Now.Equal(now) {
		t.Fatalf("參數=%+v", got)
	}
	if empty := newPaymentParams(ids.New[ids.PaymentID](uuid.NewV7), idfixture.Buyer(11), []Order{{OrderNo: "O-2", Amount: 5}}, FakeName, now); empty.Description != "O-2" {
		t.Fatalf("沒有商品名稱時說明=%q", empty.Description)
	}
}

func TestAnIncompleteSuccessIsTransientNotAnAnomaly(t *testing.T) {
	t.Parallel()
	paid := time.Date(2026, 11, 23, 4, 0, 0, 0, time.UTC)
	for name, snap := range map[string]Snapshot{
		"沒有 charge": {State: StateSucceeded, PaidAt: paid},
		"沒有入帳時間":    {State: StateSucceeded, ChargeID: "ch_1"},
		"兩者都沒有":     {State: StateSucceeded},
	} {
		err := checkSucceededSnapshot(snap)
		if !errors.Is(err, errIncompleteSuccess) || errors.Is(err, ErrAnomaly) || errors.Is(err, ErrPermanent) {
			t.Errorf("%s：%v", name, err)
		}
	}
	if err := checkSucceededSnapshot(Snapshot{State: StateSucceeded, ChargeID: "ch_1", PaidAt: paid}); err != nil {
		t.Errorf("完整的入帳：%v", err)
	}
	if err := checkSucceededSnapshot(Snapshot{State: StateAwaitingPayment}); err != nil {
		t.Errorf("不是入帳的快照：%v", err)
	}
}

func TestLateOutcomeFollowsTheDecisionTable(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		row  model.PaymentStatus
		snap State
		want lateOutcome
	}{
		{"late success while the new intent is awaiting", model.PaymentAwaitingPayment, StateSucceeded, lateAdopt},
		{"late success while the row is creating", model.PaymentCreating, StateSucceeded, lateAdopt},
		{"late success while the row is canceled", model.PaymentCanceled, StateSucceeded, lateAdopt},
		{"both succeeded", model.PaymentSucceeded, StateSucceeded, lateExcess},
		{"paid row, old intent still awaiting", model.PaymentSucceeded, StateAwaitingPayment, lateCancel},
		{"paid row, old intent processing", model.PaymentSucceeded, StateProcessing, lateCancel},
		{"paid row, old intent canceled", model.PaymentSucceeded, StateCanceled, lateRecord},
		{"unpaid row, old intent canceled", model.PaymentAwaitingPayment, StateCanceled, lateRecord},
		{"unpaid row, old intent awaiting", model.PaymentAwaitingPayment, StateAwaitingPayment, lateRecord},
	} {
		if got := lateOutcomeOf(c.row, c.snap); got != c.want {
			t.Errorf("%s：%d，want %d", c.name, got, c.want)
		}
	}
}

func TestAttemptStatesMatchTheSchemaCheck(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../db/schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`CONSTRAINT payment_attempts_state_check CHECK \(state IS NULL OR state IN \(([^)]*)\)\)`).FindSubmatch(raw)
	if m == nil {
		t.Fatal("schema.sql 沒有 payment_attempts_state_check")
	}
	var want []string
	for _, v := range regexp.MustCompile(`'([A-Z_]+)'`).FindAllSubmatch(m[1], -1) {
		want = append(want, string(v[1]))
	}
	var got []string
	for _, s := range []State{StateAwaitingPayment, StateProcessing, StateSucceeded, StateCanceled} {
		v := attemptState(s)
		if v == "" {
			t.Fatalf("%s 沒有對應的嘗試狀態", s)
		}
		got = append(got, v)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("Go=%v schema=%v", got, want)
	}
	if attemptState(StateUnknown) != "" || attemptState("") != "" {
		t.Fatal("不認得的狀態不得對應成有效值")
	}
}

func TestAttemptClosedOnlyForSucceededOrCanceled(t *testing.T) {
	t.Parallel()
	s := func(v string) *string { return &v }
	if attemptClosed(nil) || attemptClosed(s("AWAITING_PAYMENT")) || attemptClosed(s("PROCESSING")) || !attemptClosed(s("SUCCEEDED")) || !attemptClosed(s("CANCELED")) {
		t.Fatal("attemptClosed 判斷錯誤")
	}
}
