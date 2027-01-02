//go:build integration

package payment_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	. "github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (f *chargeFixture) disputeReviews(t *testing.T) []string {
	t.Helper()
	ctx := context.Background()
	rows, err := f.db.Conn(ctx).Query(ctx, `
		SELECT kind || ' ' || item_id || ' ' || COALESCE(store_id::text, '-') || ' ' || order_no
		FROM payment.pub_review_items($1)
		WHERE kind LIKE 'PAYMENT_DISPUTE%' AND due_at = start_at + INTERVAL '24 hours'
		ORDER BY 1`, f.now)
	must(t, err)
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var s string
		must(t, rows.Scan(&s))
		out = append(out, s)
	}
	must(t, rows.Err())
	return out
}

func (f *chargeFixture) wantDisputeReviews(t *testing.T, want ...string) {
	t.Helper()
	if got := f.disputeReviews(t); !slices.Equal(got, append([]string{}, want...)) {
		t.Fatalf("待辦=%q，預期 %q", got, want)
	}
}

func TestADisputeWaitingForAssignmentIsAReviewItemUntilItIsAssignedAbsorbedOrWon(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for name, resolve := range map[string]func(*testing.T, *chargeFixture, string){
		"assigned": func(t *testing.T, f *chargeFixture, ext string) {
			must(t, f.module.AssignDispute(ctx, f.admin(), f.disputeUUID(t, ext), f.paymentOrderID(t, "PO-B"), "買家指 B 店商品"))
		},
		"absorbed": func(t *testing.T, f *chargeFixture, ext string) {
			must(t, f.module.SetDisputeAbsorbed(ctx, f.admin(), f.disputeUUID(t, ext), true, "有送達證明"))
		},
		"won": func(t *testing.T, f *chargeFixture, ext string) {
			f.ruled(t, ext, ChargeDisputeWon)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := setupDispute(t)
			f.twoStores(t)
			f.wantDisputeReviews(t)
			ext := f.disputeOf(t, "PO-A", ChargeDisputeNeedsResponse, 50, 50)
			f.wantDisputeReviews(t, "PAYMENT_DISPUTE_NEEDS_ASSIGNMENT "+f.disputeUUID(t, ext).String()+" - PO-A")
			resolve(t, f, ext)
			f.wantDisputeReviews(t)
		})
	}
}

func TestAnUnreadableDebitIsAReviewItemUntilItIsReadOrAbsorbed(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for name, resolve := range map[string]func(*testing.T, *chargeFixture, string){
		"read again": func(t *testing.T, f *chargeFixture, ext string) {
			must(t, f.fake.SetDisputeDebitError(ext, nil))
			f.syncDispute(t, ext)
		},
		"absorbed": func(t *testing.T, f *chargeFixture, ext string) {
			must(t, f.module.SetDisputeAbsorbed(ctx, f.admin(), f.disputeUUID(t, ext), true, "到 Stripe 核對後由平台承擔"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := setupRecovery(t)
			f.paidPayment(t, "U-2", 1100)
			ext := f.disputeOf(t, "U-2", ChargeDisputeNeedsResponse, 1100, 1007)
			f.wantDisputeReviews(t)
			must(t, f.fake.SetDisputeDebitError(ext, errors.New("幣別混雜")))
			f.syncDispute(t, ext)
			f.wantDisputeReviews(t, "PAYMENT_DISPUTE_DEBIT_UNREADABLE "+f.disputeUUID(t, ext).String()+" "+idfixture.Store(7).String()+" U-2")
			resolve(t, f, ext)
			f.wantDisputeReviews(t)
		})
	}
}

func (f *chargeFixture) wantReviewStart(t *testing.T, kind string, want time.Time) {
	t.Helper()
	ctx := context.Background()
	var got time.Time
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT start_at FROM payment.pub_review_items($1) WHERE kind = $2", f.now, kind).Scan(&got))
	if !got.Equal(want) {
		t.Fatalf("%s 的開始時間 = %v，預期 %v", kind, got.UTC(), want)
	}
}

func TestTheAssignmentReviewItemStartsWhenTheAllocationWasDecided(t *testing.T) {
	t.Parallel()
	f := setupDispute(t)
	f.twoStores(t)
	ext := f.openOn(t, "PO-A", ChargeDisputeNeedsResponse)
	f.now = f.now.Add(48 * time.Hour)
	f.disputeFunds(t, ext, 50, amountOf(50))
	f.syncDispute(t, ext)
	decided := f.now
	f.wantReviewStart(t, "PAYMENT_DISPUTE_NEEDS_ASSIGNMENT", decided)

	f.now = f.now.Add(time.Hour)
	f.syncDispute(t, ext)
	f.wantReviewStart(t, "PAYMENT_DISPUTE_NEEDS_ASSIGNMENT", decided)
}

func TestTheUnreadableDebitReviewItemStartsAtTheFirstFailedRead(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	f.paidPayment(t, "U-4", 1100)
	ext := f.openOn(t, "U-4", ChargeDisputeNeedsResponse)
	f.now = f.now.Add(48 * time.Hour)
	must(t, f.fake.SetDisputeDebitError(ext, errors.New("幣別混雜")))
	f.syncDispute(t, ext)
	first := f.now
	f.wantReviewStart(t, "PAYMENT_DISPUTE_DEBIT_UNREADABLE", first)

	f.now = f.now.Add(time.Hour)
	f.syncDispute(t, ext)
	f.wantReviewStart(t, "PAYMENT_DISPUTE_DEBIT_UNREADABLE", first)

	must(t, f.fake.SetDisputeDebitError(ext, nil))
	f.syncDispute(t, ext)
	f.wantDisputeReviews(t)

	f.now = f.now.Add(time.Hour)
	must(t, f.fake.SetDisputeDebitError(ext, errors.New("幣別混雜")))
	f.syncDispute(t, ext)
	f.wantReviewStart(t, "PAYMENT_DISPUTE_DEBIT_UNREADABLE", f.now)
}

func TestTheDisputeListCanBeNarrowedToTheOneWithTheUnreadableDebit(t *testing.T) {
	t.Parallel()
	f := setupRecovery(t)
	f.paidPayment(t, "U-6", 1100)
	f.disputeOf(t, "U-6", ChargeDisputeNeedsResponse, 500, 503)
	ext := f.disputeOf(t, "U-6", ChargeDisputeNeedsResponse, 600, 603)
	must(t, f.fake.SetDisputeDebitError(ext, errors.New("幣別混雜")))
	f.syncDispute(t, ext)

	if rows := f.listedDisputes(t, DisputeFilter{}); len(rows) != 2 {
		t.Fatalf("同一付款的兩筆爭議 = %+v", rows)
	}
	id := f.disputeUUID(t, ext)
	rows := f.listedDisputes(t, DisputeFilter{DisputeID: &id})
	if len(rows) != 1 || rows[0].ID != id || !rows[0].DebitBlocked {
		t.Fatalf("依爭議篩選 = %+v", rows)
	}
}

func TestAClosedDisputeWithAnUnreadableDebitStaysOpenUntilThePlatformAbsorbsIt(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, status := range []ChargeDisputeStatus{ChargeDisputeWarningClosed, ChargeDisputePrevented} {
		t.Run(string(status), func(t *testing.T) {
			t.Parallel()
			f := setupRecovery(t)
			f.paidPayment(t, "U-5", 100)
			f.enableAccount(t, idfixture.Store(7), "acct_7", true)
			ext := f.openOn(t, "U-5", status)
			must(t, f.fake.SetDisputeDebitError(ext, errors.New("幣別混雜")))
			f.syncDispute(t, ext)
			f.release(t, "U-5")
			f.settle(t)
			f.wantMoved(t, "U-5", 0)
			if rows := f.listedDisputes(t, DisputeFilter{}); len(rows) != 1 || rows[0].Outcome != DisputeOutcomeOpen {
				t.Fatalf("後台看到 %+v", rows)
			}
			if got := f.sellerDisputes(t, idfixture.Store(7), "U-5"); len(got) != 1 || got[0].Outcome != DisputeOutcomeOpen || got[0].Amount != nil {
				t.Fatalf("賣家看到 %+v", got)
			}
			f.wantDisputeReviews(t, "PAYMENT_DISPUTE_DEBIT_UNREADABLE "+f.disputeUUID(t, ext).String()+" "+idfixture.Store(7).String()+" U-5")

			must(t, f.module.SetDisputeAbsorbed(ctx, f.admin(), f.disputeUUID(t, ext), true, "到 Stripe 核對後由平台承擔"))
			f.settle(t)
			f.wantMoved(t, "U-5", 97)
			f.wantDisputeReviews(t)
		})
	}
}
