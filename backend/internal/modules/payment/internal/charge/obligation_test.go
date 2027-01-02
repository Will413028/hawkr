package charge

import (
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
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

func TestStaleDuplicatesKeepsOnlyRowsThatAreStillASecondPayment(t *testing.T) {
	t.Parallel()
	succeeded, failed, resolved := stateSucceeded, stateFailed, "RECOVERED"
	a, b, c := ids.New[ids.RefundAttemptID](uuid.NewV7), ids.New[ids.RefundAttemptID](uuid.NewV7), ids.New[ids.RefundAttemptID](uuid.NewV7)
	rowB, rowC := ids.New[ids.RefundDuplicateID](uuid.NewV7), ids.New[ids.RefundDuplicateID](uuid.NewV7)
	attempt := func(id ids.RefundAttemptID, state *string) store.PaymentRefundAttempt {
		return store.PaymentRefundAttempt{ID: id, State: state}
	}
	dupB, dupC := store.PaymentRefundDuplicate{ID: rowB, AttemptID: b}, store.PaymentRefundDuplicate{ID: rowC, AttemptID: c}
	resolvedB := store.PaymentRefundDuplicate{ID: rowB, AttemptID: b, Resolution: &resolved}
	cases := []struct {
		name     string
		closure  model.RefundClosureKind
		attempts []store.PaymentRefundAttempt
		rows     []store.PaymentRefundDuplicate
		want     []ids.RefundDuplicateID
	}{
		{"both succeeded", "", []store.PaymentRefundAttempt{attempt(a, &succeeded), attempt(b, &succeeded)}, []store.PaymentRefundDuplicate{dupB}, nil},
		{"first reversed", "", []store.PaymentRefundAttempt{attempt(a, &failed), attempt(b, &succeeded)}, []store.PaymentRefundDuplicate{dupB}, []ids.RefundDuplicateID{rowB}},
		{"second reversed", "", []store.PaymentRefundAttempt{attempt(a, &succeeded), attempt(b, &failed)}, []store.PaymentRefundDuplicate{dupB}, []ids.RefundDuplicateID{rowB}},
		{"closed another way", model.ClosureExternal, []store.PaymentRefundAttempt{attempt(b, &succeeded)}, []store.PaymentRefundDuplicate{dupB}, nil},
		{"one of three reversed", "", []store.PaymentRefundAttempt{attempt(a, &failed), attempt(b, &succeeded), attempt(c, &succeeded)}, []store.PaymentRefundDuplicate{dupB, dupC}, []ids.RefundDuplicateID{rowB}},
		{"resolved rows stay", "", []store.PaymentRefundAttempt{attempt(a, &failed), attempt(b, &succeeded)}, []store.PaymentRefundDuplicate{resolvedB}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := staleDuplicates(tc.closure, tc.attempts, tc.rows); !slices.Equal(got, tc.want) {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}
