package charge

import (
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
)

func TestDeriveRefundStatusFollowsTheDecisionTable(t *testing.T) {
	t.Parallel()
	closedAt := time.Unix(1, 0)
	open := func(state string) store.PaymentRefundAttempt {
		a := store.PaymentRefundAttempt{}
		if state != "" {
			a.State = &state
		}
		return a
	}
	closed := func(state string) store.PaymentRefundAttempt {
		a := open(state)
		a.ClosedAt = &closedAt
		return a
	}
	for _, c := range []struct {
		name     string
		closure  model.RefundClosureKind
		attempts []store.PaymentRefundAttempt
		want     model.RefundStatus
	}{
		{"externally closed wins over a success", model.ClosureExternal, []store.PaymentRefundAttempt{closed("SUCCEEDED")}, model.RefundRefundedExternally},
		{"dispute closure", model.ClosureDispute, []store.PaymentRefundAttempt{closed("FAILED")}, model.RefundRecoveredByDispute},
		{"waived closure", model.ClosureWaived, []store.PaymentRefundAttempt{closed("FAILED")}, model.RefundWaived},
		{"any success", "", []store.PaymentRefundAttempt{closed("SUCCEEDED"), open("")}, model.RefundSucceeded},
		{"success after a failure", "", []store.PaymentRefundAttempt{closed("FAILED"), closed("SUCCEEDED")}, model.RefundSucceeded},
		{"unknown outcome", "", []store.PaymentRefundAttempt{open("ANOMALY")}, model.RefundAnomaly},
		{"accepted", "", []store.PaymentRefundAttempt{open("REFUNDING")}, model.RefundRefunding},
		{"revived attempt next to an uncalled one", "", []store.PaymentRefundAttempt{closed("REFUNDING"), closed("")}, model.RefundRefunding},
		{"not yet accepted", "", []store.PaymentRefundAttempt{closed("FAILED"), open("")}, model.RefundPending},
		{"latest attempt failed", "", []store.PaymentRefundAttempt{closed(""), closed("FAILED")}, model.RefundNeedsAction},
	} {
		if got := deriveRefundStatus(c.closure, c.attempts); got != c.want {
			t.Errorf("%s：%s，want %s", c.name, got, c.want)
		}
	}
}
