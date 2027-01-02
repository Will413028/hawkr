//go:build integration

package ordering

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type shippedOrder struct {
	fulfillmentOrder
	shippedAt time.Time
	due       time.Time
}

func (f *lifecycleFixture) shippedOrder(t *testing.T, key string) shippedOrder {
	t.Helper()
	o := f.paidOrder(t, key, nil, 2)
	res := f.ship(t, o)
	return shippedOrder{fulfillmentOrder: o, shippedAt: res.ShippedAt, due: res.CompletionDueAt}
}

func (f *lifecycleFixture) giveStoreAddress(t *testing.T, storeID ids.StoreID) {
	t.Helper()
	if _, err := f.d.Pool().Exec(context.Background(), `UPDATE seller.stores SET region_code = 'TW', postal_code = '106', administrative_area = '63000',
		locality = '63000030', address_line1 = '信義路 2 號', contact_name = '倉管', contact_mobile = '0987654321' WHERE store_id = $1`, storeID); err != nil {
		t.Fatal(err)
	}
}

func (f *lifecycleFixture) clearStoreAddress(t *testing.T, storeID ids.StoreID) {
	t.Helper()
	if _, err := f.d.Pool().Exec(context.Background(), `UPDATE seller.stores SET region_code = NULL, postal_code = NULL, administrative_area = NULL,
		locality = NULL, address_line1 = NULL, address_line2 = NULL WHERE store_id = $1`, storeID); err != nil {
		t.Fatal(err)
	}
}

func (f *lifecycleFixture) requestReturn(t *testing.T, o shippedOrder, reason ReturnReasonCode) ids.ReturnRequestID {
	t.Helper()
	id, err := f.ordering.CreateReturnRequest(context.Background(), CreateReturnRequestInput{Owner: o.Owner, OrderNo: o.No, Reason: reason, RequestID: uuid.NewV4()})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (f *lifecycleFixture) afterSale(t *testing.T, id uuid.UUID) AfterSale {
	t.Helper()
	v, err := f.ordering.AfterSale(context.Background(), ids.From[ids.AfterSaleCaseID](id))
	if err != nil {
		t.Fatal(err)
	}
	return v.AfterSale
}

func (f *lifecycleFixture) returnAddressInput(o shippedOrder, id ids.ReturnRequestID) ApproveReturnRequestInput {
	return ApproveReturnRequestInput{
		StoreID: o.StoreID, ReturnID: id, Payer: ShippingPaidByBuyer,
		Address: ShippingRecipient{ReceiverName: "倉管", ReceiverPhone: "0987654321", Destination: checkoutTWDest()},
	}
}

func (f *lifecycleFixture) sellerPaidInput(o shippedOrder, id ids.ReturnRequestID, token string) ApproveReturnRequestInput {
	in := f.returnAddressInput(o, id)
	in.AccountID, in.Payer = idfixture.Account(1), ShippingPaidBySeller
	in.Label = &ReturnLabelInput{StagedToken: token, Carrier: CarrierBlackCat, TrackingNo: "LABEL-1"}
	return in
}

func (f *lifecycleFixture) approveReturn(t *testing.T, o shippedOrder, id ids.ReturnRequestID) {
	t.Helper()
	in := f.returnAddressInput(o, id)
	if r := f.afterSale(t, id.UUID()).Return; !r.Reason.Rejectable() {
		in = f.sellerPaidInput(o, id, "label-"+id.String())
	}
	if err := f.ordering.ApproveReturnRequest(context.Background(), in); err != nil {
		t.Fatal(err)
	}
}

func (f *lifecycleFixture) shipReturn(t *testing.T, o shippedOrder, id ids.ReturnRequestID) {
	t.Helper()
	in := ShipReturnInput{BuyerID: o.Owner.BuyerID, ReturnID: id}
	if f.afterSale(t, id.UUID()).Return.Label == nil {
		in.Carrier, in.TrackingNo = CarrierBlackCat, "BACK-1"
	}
	if err := f.ordering.ShipReturn(context.Background(), in); err != nil {
		t.Fatal(err)
	}
}

func (f *lifecycleFixture) confirmInput(o shippedOrder, id ids.ReturnRequestID, amount int64, reason string, tokens ...string) ConfirmReturnReceiptInput {
	return ConfirmReturnReceiptInput{StoreID: o.StoreID, AccountID: idfixture.Account(1), ReturnID: id, Currency: "TWD", Amount: amount, Reason: reason, EvidenceTokens: tokens}
}

func count[E any](f *lifecycleFixture) *int {
	n := new(int)
	events.Subscribe(f.bus, func(context.Context, E) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		*n++
		return nil
	})
	return n
}

func wantReason(t *testing.T, err error, reason apperr.Reason) {
	t.Helper()
	var e *apperr.Error
	if !errors.As(err, &e) || e.Reason != reason {
		t.Fatalf("err = %v, want reason %s", err, reason)
	}
}

func wantNotFound(t *testing.T, err error) {
	t.Helper()
	if apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("err = %v, want not found", err)
	}
}

func TestB8AfterSaleReturnPathRefundsOnceAndReplaysWithoutSideEffects(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	opened, approved, shippedBack, confirmed := count[ReturnRequestOpened](f), count[ReturnRequestApproved](f), count[ReturnShipped](f), count[ReturnReceiptConfirmed](f)
	o := f.shippedOrder(t, "as-return")

	in := CreateReturnRequestInput{Owner: o.Owner, OrderNo: o.No, Reason: ReturnReasonDefective, Description: "壞了", EvidenceTokens: []string{"claim-1"}, RequestID: uuid.NewV4()}
	id, err := f.ordering.CreateReturnRequest(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := f.ordering.CreateReturnRequest(ctx, in); err != nil || again != id {
		t.Fatalf("replay = %v, %v, want %v", again, err, id)
	}
	if !f.media.IsConfirmed(mediatest.AssetFor("claim-1")) {
		t.Fatal("claim photo must be registered")
	}
	r := f.afterSale(t, id.UUID()).Return
	if r.Status != ReturnRequested || !r.RespondDueAt.Equal(f.now.Add(72*time.Hour)) || len(r.Evidence) != 1 || r.Evidence[0].Role != EvidenceBuyerClaim {
		t.Fatalf("return = %+v", r)
	}
	wantReason(t, f.ordering.RejectReturnRequest(ctx, o.StoreID, id, "不收"), apperr.ReasonReturnRejectionNotAllowed)
	f.approveReturn(t, o, id)
	f.approveReturn(t, o, id)
	r = f.afterSale(t, id.UUID()).Return
	if r.Status != ReturnApproved || !r.ShipBackDueAt.Equal(f.now.Add(7*24*time.Hour)) || r.ReturnAddress == nil || r.ShippingPayer != ShippingPaidBySeller {
		t.Fatalf("approved = %+v", r)
	}
	f.shipReturn(t, o, id)
	f.shipReturn(t, o, id)
	wantReason(t, f.ordering.ConfirmReturnReceipt(ctx, f.confirmInput(o, id, o.Amount+1, "")), apperr.ReasonRefundAmountExceeded)
	minimum := o.Amount - o.Amount/2
	wantReason(t, f.ordering.ConfirmReturnReceipt(ctx, f.confirmInput(o, id, minimum-1, "缺件", "inspect-1")), apperr.ReasonRefundAmountTooLow)
	wantReason(t, f.ordering.ConfirmReturnReceipt(ctx, f.confirmInput(o, id, minimum, "", "inspect-1")), apperr.ReasonRefundShortReasonRequired)
	wantReason(t, f.ordering.ConfirmReturnReceipt(ctx, f.confirmInput(o, id, minimum, "缺件")), apperr.ReasonAfterSaleEvidenceRequired)
	confirm := f.confirmInput(o, id, minimum, "缺件", "inspect-2")
	for range 2 {
		if err := f.ordering.ConfirmReturnReceipt(ctx, confirm); err != nil {
			t.Fatal(err)
		}
	}
	r = f.afterSale(t, id.UUID()).Return
	if r.Status != ReturnReceived || r.RefundAmount == nil || *r.RefundAmount != minimum || r.ReceivedBy != "SELLER" {
		t.Fatalf("received = %+v", r)
	}
	if *opened != 1 || *approved != 1 || *shippedBack != 1 || *confirmed != 1 || f.jobCount(t, "ordering.submit_refund") != 1 {
		t.Fatalf("events = %d %d %d %d, refund jobs = %d", *opened, *approved, *shippedBack, *confirmed, f.jobCount(t, "ordering.submit_refund"))
	}
	_, err = f.ordering.CreateReturnRequest(ctx, CreateReturnRequestInput{Owner: o.Owner, OrderNo: o.No, Reason: ReturnReasonOther, RequestID: uuid.NewV4()})
	wantReason(t, err, apperr.ReasonAfterSaleNotAllowed)

	if err := f.ordering.ReleaseOrderEvidence(ctx, o.ID); err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"claim-1", "inspect-2"} {
		if !f.media.IsDeleted(mediatest.AssetFor(token)) {
			t.Fatalf("%s must be released", token)
		}
	}
	if left := f.afterSale(t, id.UUID()).Return.Evidence; len(left) != 0 {
		t.Fatalf("evidence rows left = %+v", left)
	}
	f.assertLockOrderClean(t)
}

func TestB8AfterSaleLimitsOpenRequestsAttemptsAndOwnership(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	o := f.shippedOrder(t, "as-limits")
	other := f.newBuyer(t, "as-limits-other")

	_, err := f.ordering.CreateReturnRequest(ctx, CreateReturnRequestInput{Owner: other, OrderNo: o.No, Reason: ReturnReasonOther, RequestID: uuid.NewV4()})
	wantNotFound(t, err)
	_, err = f.ordering.ReportNotReceived(ctx, ReportNotReceivedInput{Owner: other, OrderNo: o.No, RequestID: uuid.NewV4()})
	wantNotFound(t, err)
	_, err = f.ordering.RefundSellerOrder(ctx, RefundSellerOrderInput{StoreID: ids.New[ids.StoreID](uuid.NewV7), OrderNo: o.No, Currency: "TWD", Amount: 1, Reason: "x"})
	wantNotFound(t, err)

	first := f.requestReturn(t, o, ReturnReasonChangeOfMind)
	_, err = f.ordering.CreateReturnRequest(ctx, CreateReturnRequestInput{Owner: o.Owner, OrderNo: o.No, Reason: ReturnReasonOther, RequestID: uuid.NewV4()})
	wantReason(t, err, apperr.ReasonAfterSaleAlreadyOpen)
	_, err = f.ordering.RefundSellerOrder(ctx, RefundSellerOrderInput{StoreID: o.StoreID, OrderNo: o.No, Currency: "TWD", Amount: 1, Reason: "x"})
	wantReason(t, err, apperr.ReasonAfterSaleAlreadyOpen)
	wantNotFound(t, f.ordering.WithdrawAfterSale(ctx, other.BuyerID, ids.CaseOfReturnRequest(first)))
	wantNotFound(t, f.ordering.RejectReturnRequest(ctx, ids.New[ids.StoreID](uuid.NewV7), first, "不"))
	wantNotFound(t, f.ordering.ExtendReturnConfirmation(ctx, ids.New[ids.StoreID](uuid.NewV7), first))
	for range 2 {
		if err := f.ordering.RejectReturnRequest(ctx, o.StoreID, first, "超過約定"); err != nil {
			t.Fatal(err)
		}
	}
	second := f.requestReturn(t, o, ReturnReasonOther)
	for range 2 {
		if err := f.ordering.WithdrawAfterSale(ctx, o.Owner.BuyerID, ids.CaseOfReturnRequest(second)); err != nil {
			t.Fatal(err)
		}
	}
	_, err = f.ordering.CreateReturnRequest(ctx, CreateReturnRequestInput{Owner: o.Owner, OrderNo: o.No, Reason: ReturnReasonOther, RequestID: uuid.NewV4()})
	wantReason(t, err, apperr.ReasonAfterSaleLimitReached)
	f.assertLockOrderClean(t)
}

func TestB8AfterSaleRespondDeadlineFollowsTheReturnReason(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	approved := count[ReturnRequestApproved](f)
	cases := []struct {
		key       string
		reason    ReturnReasonCode
		address   bool
		withBuyer bool
	}{
		{"as-auto-defective", ReturnReasonDefective, true, false},
		{"as-auto-wrong", ReturnReasonWrongItem, true, false},
		{"as-auto-described", ReturnReasonNotAsDescribed, true, false},
		{"as-auto-mind", ReturnReasonChangeOfMind, true, true},
		{"as-auto-other", ReturnReasonOther, true, true},
		{"as-auto-no-address", ReturnReasonChangeOfMind, false, false},
	}
	orders := make([]shippedOrder, len(cases))
	for i, c := range cases {
		orders[i] = f.shippedOrder(t, c.key)
		if c.address {
			f.giveStoreAddress(t, orders[i].StoreID)
		} else {
			f.clearStoreAddress(t, orders[i].StoreID)
		}
	}
	start := f.now
	requests := make([]ids.ReturnRequestID, len(cases))
	for i, c := range cases {
		requests[i] = f.requestReturn(t, orders[i], c.reason)
	}

	f.setNow(start.Add(72*time.Hour - time.Second))
	if err := f.ordering.RespondOverdueAfterSales(ctx); err != nil {
		t.Fatal(err)
	}
	for i, c := range cases {
		if got := f.afterSale(t, requests[i].UUID()).Return.Status; got != ReturnRequested {
			t.Fatalf("%s before the deadline = %s", c.key, got)
		}
	}
	f.setNow(start.Add(72 * time.Hour))
	wantReason(t, f.ordering.ApproveReturnRequest(ctx, f.sellerPaidInput(orders[0], requests[0], "label-late")), apperr.ReasonAfterSaleStatusInvalid)
	wantReason(t, f.ordering.RefundReturnWithoutShipping(ctx, orders[5].StoreID, requests[5]), apperr.ReasonAfterSaleStatusInvalid)
	for range 2 {
		if err := f.ordering.RespondOverdueAfterSales(ctx); err != nil {
			t.Fatal(err)
		}
	}
	refunds := 0
	for i, c := range cases {
		got := f.afterSale(t, requests[i].UUID()).Return
		if c.withBuyer {
			if got.Status != ReturnApproved || got.ReturnAddress == nil || got.ReturnAddress.ReceiverName != "倉管" ||
				got.ShippingPayer != ShippingPaidByBuyer || got.RespondedAt != nil || got.Label != nil {
				t.Fatalf("%s = %+v", c.key, got)
			}
			continue
		}
		refunds++
		if got.Status != ReturnReceived || got.ReturnAddress != nil || got.RefundAmount == nil || *got.RefundAmount != orders[i].Amount || got.ReceivedBy != "DEADLINE" {
			t.Fatalf("%s = %+v", c.key, got)
		}
	}
	if n := f.jobCount(t, "ordering.submit_refund"); n != refunds || *approved != 2 {
		t.Fatalf("refund jobs = %d, approvals = %d", n, *approved)
	}
	f.assertLockOrderClean(t)
}

func TestB8AfterSaleSellerPaidApprovalNeedsOneReturnLabel(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	var approvals []ReturnRequestApproved
	events.Subscribe(f.bus, func(_ context.Context, e ReturnRequestApproved) error {
		approvals = append(approvals, e)
		return nil
	})
	o := f.shippedOrder(t, "as-label")
	id := f.requestReturn(t, o, ReturnReasonDefective)

	missing := f.sellerPaidInput(o, id, "label-a")
	missing.Label = nil
	if err := f.ordering.ApproveReturnRequest(ctx, missing); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("approval without a label = %v", err)
	}
	if r := f.afterSale(t, id.UUID()).Return; r.Status != ReturnRequested || r.Label != nil {
		t.Fatalf("after a rejected approval = %+v", r)
	}
	in := f.sellerPaidInput(o, id, "label-a")
	for range 2 {
		if err := f.ordering.ApproveReturnRequest(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	r := f.afterSale(t, id.UUID()).Return
	if r.Status != ReturnApproved || r.Label == nil || r.Label.AssetID != mediatest.AssetFor("label-a") || len(r.Evidence) != 0 ||
		r.ReturnCarrier != CarrierBlackCat || r.ReturnTrackingNo != "LABEL-1" || r.ShippedBackAt != nil {
		t.Fatalf("approved = %+v", r)
	}
	var labels int
	if err := f.d.Pool().QueryRow(ctx, `SELECT count(*) FROM ordering.after_sale_evidence WHERE return_request_id = $1 AND role = 'RETURN_LABEL'`, id).Scan(&labels); err != nil {
		t.Fatal(err)
	}
	if labels != 1 || len(approvals) != 1 || !approvals[0].HasReturnLabel {
		t.Fatalf("labels = %d, approvals = %+v", labels, approvals)
	}
	_, buyerID, storeID, err := f.ordering.EvidenceAsset(ctx, r.Label.ID)
	if err != nil || buyerID != o.Owner.BuyerID || storeID != o.StoreID {
		t.Fatalf("label owner = %s %s, %v", buyerID, storeID, err)
	}
	revealed, err := f.ordering.AdminRevealReturnDetails(ctx, adminaudit.Actor{AdminID: idfixture.Admin(1), Action: "/hawkr.admin.ordering.v1.OrderingAdminService/RevealReturnDetails"}, id, RevealGrounds{Reason: RevealReasonLegalRequest})
	if err != nil || revealed.Label == nil || revealed.Label.ID != r.Label.ID || len(revealed.Evidence) != 0 {
		t.Fatalf("revealed = %+v, %v", revealed, err)
	}

	if err := f.ordering.ShipReturn(ctx, ShipReturnInput{BuyerID: o.Owner.BuyerID, ReturnID: id, Carrier: CarrierBlackCat, TrackingNo: "mine"}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("shipping with own tracking = %v", err)
	}
	f.shipReturn(t, o, id)
	r = f.afterSale(t, id.UUID()).Return
	if r.Status != ReturnShippedBack || r.ReturnCarrier != CarrierBlackCat || r.ReturnTrackingNo != "LABEL-1" {
		t.Fatalf("shipped = %+v", r)
	}

	if err := f.ordering.ReleaseOrderEvidence(ctx, o.ID); err != nil {
		t.Fatal(err)
	}
	if !f.media.IsDeleted(mediatest.AssetFor("label-a")) || f.afterSale(t, id.UUID()).Return.Label != nil {
		t.Fatal("the return label must be released")
	}
	f.assertLockOrderClean(t)
}

func TestB8AfterSaleBuyerPaidApprovalTakesNoReturnLabel(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	o := f.shippedOrder(t, "as-label-buyer")
	id := f.requestReturn(t, o, ReturnReasonChangeOfMind)
	in := f.sellerPaidInput(o, id, "label-b")
	in.Payer = ShippingPaidByBuyer
	if err := f.ordering.ApproveReturnRequest(ctx, in); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("approval with a label = %v", err)
	}
	if r := f.afterSale(t, id.UUID()).Return; r.Status != ReturnRequested || r.Label != nil {
		t.Fatalf("after a rejected approval = %+v", r)
	}
	f.approveReturn(t, o, id)
	if err := f.ordering.ShipReturn(ctx, ShipReturnInput{BuyerID: o.Owner.BuyerID, ReturnID: id}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("shipping without carrier = %v", err)
	}
	f.shipReturn(t, o, id)
	f.assertLockOrderClean(t)
}

func TestB8AfterSaleShipBackAndConfirmDeadlines(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	lapsing := f.shippedOrder(t, "as-lapse")
	confirming := f.shippedOrder(t, "as-confirm")
	start := f.now
	a := f.requestReturn(t, lapsing, ReturnReasonOther)
	b := f.requestReturn(t, confirming, ReturnReasonOther)
	f.approveReturn(t, lapsing, a)
	f.approveReturn(t, confirming, b)
	f.shipReturn(t, confirming, b)
	confirmDue := *f.afterSale(t, b.UUID()).Return.ConfirmDueAt

	f.setNow(start.Add(7*24*time.Hour - time.Second))
	if err := f.ordering.LapseUnshippedReturns(ctx); err != nil {
		t.Fatal(err)
	}
	if got := f.afterSale(t, a.UUID()).Return.Status; got != ReturnApproved {
		t.Fatalf("before ship-back deadline = %s", got)
	}
	f.setNow(start.Add(7 * 24 * time.Hour))
	wantReason(t, f.ordering.ShipReturn(ctx, ShipReturnInput{BuyerID: lapsing.Owner.BuyerID, ReturnID: a, Carrier: CarrierBlackCat, TrackingNo: "late"}), apperr.ReasonAfterSaleStatusInvalid)
	if err := f.ordering.LapseUnshippedReturns(ctx); err != nil {
		t.Fatal(err)
	}
	if got := f.afterSale(t, a.UUID()).Return.Status; got != ReturnLapsed {
		t.Fatalf("after ship-back deadline = %s", got)
	}

	for range 2 {
		if err := f.ordering.ExtendReturnConfirmation(ctx, confirming.StoreID, b); err != nil {
			t.Fatal(err)
		}
	}
	extended := confirmDue.Add(14 * 24 * time.Hour)
	if got := *f.afterSale(t, b.UUID()).Return.ConfirmDueAt; !got.Equal(extended) {
		t.Fatalf("confirm due = %v, want %v", got, extended)
	}
	f.setNow(extended.Add(-time.Second))
	if err := f.ordering.ConfirmOverdueReturns(ctx); err != nil {
		t.Fatal(err)
	}
	if got := f.afterSale(t, b.UUID()).Return.Status; got != ReturnShippedBack {
		t.Fatalf("before confirm deadline = %s", got)
	}
	f.setNow(extended)
	wantReason(t, f.ordering.ConfirmReturnReceipt(ctx, f.confirmInput(confirming, b, confirming.Amount, "")), apperr.ReasonAfterSaleStatusInvalid)
	if err := f.ordering.ConfirmOverdueReturns(ctx); err != nil {
		t.Fatal(err)
	}
	got := f.afterSale(t, b.UUID()).Return
	if got.Status != ReturnReceived || *got.RefundAmount != confirming.Amount || got.ReceivedBy != "DEADLINE" {
		t.Fatalf("after confirm deadline = %+v", got)
	}
	if due := f.timeColumn(t, confirming.No, "completion_due_at"); due.Before(extended.Add(3 * 24 * time.Hour)) {
		t.Fatalf("completion due = %v, must be at least three days after closing", due)
	}
	f.assertLockOrderClean(t)
}

func TestB8AfterSaleClosingAfterTheOriginalDeadlineDoesNotCompleteAtOnce(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	o := f.shippedOrder(t, "as-late-close")
	f.setNow(o.due.Add(-time.Hour))
	id := f.requestReturn(t, o, ReturnReasonOther)
	closedAt := o.due.Add(24 * time.Hour)
	f.setNow(closedAt)
	if err := f.ordering.RejectReturnRequest(ctx, o.StoreID, id, "不符"); err != nil {
		t.Fatal(err)
	}
	if due := f.timeColumn(t, o.No, "completion_due_at"); !due.Equal(closedAt.Add(3 * 24 * time.Hour)) {
		t.Fatalf("completion due = %v, want %v", due, closedAt.Add(3*24*time.Hour))
	}
	if err := f.ordering.CompleteDueOrders(ctx); err != nil {
		t.Fatal(err)
	}
	if f.orderStatus(t, o.No) != string(StatusShipped) {
		t.Fatal("must not complete right after closing")
	}
	f.assertLockOrderClean(t)
}

func TestB8AfterSaleNotReceivedReportableDateRejectionAndReceiptWithdrawal(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	withdrawn := count[AfterSaleWithdrawn](f)
	o := f.shippedOrder(t, "as-nr")
	in := ReportNotReceivedInput{Owner: o.Owner, OrderNo: o.No, RequestID: uuid.NewV4()}
	_, err := f.ordering.ReportNotReceived(ctx, in)
	wantReason(t, err, apperr.ReasonNotReceivedTooEarly)

	f.setNow(o.shippedAt.Add(14 * 24 * time.Hour))
	id, err := f.ordering.ReportNotReceived(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := f.ordering.ReportNotReceived(ctx, in); err != nil || again != id {
		t.Fatalf("replay = %v, %v", again, err)
	}
	for range 2 {
		if err := f.ordering.RejectNotReceivedReport(ctx, o.StoreID, id, "物流顯示已送達"); err != nil {
			t.Fatal(err)
		}
	}
	want := f.now.Add(7 * 24 * time.Hour)
	if o.due.After(want) {
		want = o.due
	}
	if due := f.timeColumn(t, o.No, "completion_due_at"); !due.Equal(want) {
		t.Fatalf("completion due = %v, want %v", due, want)
	}

	second, err := f.ordering.ReportNotReceived(ctx, ReportNotReceivedInput{Owner: o.Owner, OrderNo: o.No, RequestID: uuid.NewV4()})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := f.ordering.ConfirmReceipt(ctx, o.Owner.BuyerID, o.No); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.afterSale(t, second.UUID()).NotReceived.Status; got != NotReceivedWithdrawn || *withdrawn != 1 {
		t.Fatalf("status = %s, withdrawn events = %d", got, *withdrawn)
	}
	_, err = f.ordering.ReportNotReceived(ctx, ReportNotReceivedInput{Owner: o.Owner, OrderNo: o.No, RequestID: uuid.NewV4()})
	wantReason(t, err, apperr.ReasonAfterSaleNotAllowed)
	f.assertLockOrderClean(t)
}

func TestB8AfterSaleNotReceivedReportsAreCappedSoTheyCannotHoldThePayout(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	o := f.shippedOrder(t, "as-nr-cap")
	f.setNow(o.shippedAt.Add(14 * 24 * time.Hour))
	for range 2 {
		id, err := f.ordering.ReportNotReceived(ctx, ReportNotReceivedInput{Owner: o.Owner, OrderNo: o.No, RequestID: uuid.NewV4()})
		if err != nil {
			t.Fatal(err)
		}
		if err := f.ordering.WithdrawAfterSale(ctx, o.Owner.BuyerID, ids.CaseOfNotReceivedReport(id)); err != nil {
			t.Fatal(err)
		}
	}
	_, err := f.ordering.ReportNotReceived(ctx, ReportNotReceivedInput{Owner: o.Owner, OrderNo: o.No, RequestID: uuid.NewV4()})
	wantReason(t, err, apperr.ReasonAfterSaleLimitReached)
	if _, err := f.ordering.CreateReturnRequest(ctx, CreateReturnRequestInput{Owner: o.Owner, OrderNo: o.No, Reason: ReturnReasonDefective, RequestID: uuid.NewV4()}); err != nil {
		t.Fatal(err)
	}
}

func TestB8AfterSaleNotReceivedSilenceRefundsInFull(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	o := f.shippedOrder(t, "as-nr-auto")
	f.setNow(o.shippedAt.Add(14 * 24 * time.Hour))
	id, err := f.ordering.ReportNotReceived(ctx, ReportNotReceivedInput{Owner: o.Owner, OrderNo: o.No, RequestID: uuid.NewV4()})
	if err != nil {
		t.Fatal(err)
	}
	start := f.now
	f.setNow(start.Add(72*time.Hour - time.Second))
	if err := f.ordering.RespondOverdueAfterSales(ctx); err != nil {
		t.Fatal(err)
	}
	if got := f.afterSale(t, id.UUID()).NotReceived.Status; got != NotReceivedReported {
		t.Fatalf("before deadline = %s", got)
	}
	f.setNow(start.Add(72 * time.Hour))
	if err := f.ordering.RespondOverdueAfterSales(ctx); err != nil {
		t.Fatal(err)
	}
	wantReason(t, f.ordering.ApproveNotReceivedReport(ctx, o.StoreID, id), apperr.ReasonAfterSaleStatusInvalid)
	got := f.afterSale(t, id.UUID()).NotReceived
	if got.Status != NotReceivedApproved || got.RefundAmount == nil || *got.RefundAmount != o.Amount || f.jobCount(t, "ordering.submit_refund") != 1 {
		t.Fatalf("report = %+v", got)
	}
	f.assertLockOrderClean(t)
}

func TestB8AfterSaleSellerRefundsAccumulateUpToThePayableAmount(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	issued := count[SellerRefundIssued](f)
	o := f.shippedOrder(t, "as-seller-refund")
	in := RefundSellerOrderInput{StoreID: o.StoreID, OrderNo: o.No, Currency: "TWD", Amount: 100, Reason: "少一件"}
	if _, err := f.ordering.RefundSellerOrder(ctx, in); err != nil {
		t.Fatal(err)
	}
	over := in
	over.Amount = o.Amount - 99
	_, err := f.ordering.RefundSellerOrder(ctx, over)
	wantReason(t, err, apperr.ReasonRefundAmountExceeded)
	fullyRefunded := func() (bool, bool) {
		t.Helper()
		forReview, err := f.ordering.OrderForReview(ctx, o.No)
		if err != nil {
			t.Fatal(err)
		}
		view, err := f.ordering.BuyerOrderView(ctx, o.Owner.BuyerID, o.No)
		if err != nil {
			t.Fatal(err)
		}
		return forReview.FullyRefunded, view.FullyRefunded
	}
	if submit, shown := fullyRefunded(); submit || shown {
		t.Fatalf("部分退款不算全額退款：review=%t view=%t", submit, shown)
	}
	rest := in
	rest.Amount = o.Amount - 100
	if _, err := f.ordering.RefundSellerOrder(ctx, rest); err != nil {
		t.Fatal(err)
	}
	if submit, shown := fullyRefunded(); !submit || !shown {
		t.Fatalf("退滿應付金額後要是全額退款：review=%t view=%t", submit, shown)
	}
	if *issued != 2 || f.jobCount(t, "ordering.submit_refund") != 2 {
		t.Fatalf("events = %d, jobs = %d", *issued, f.jobCount(t, "ordering.submit_refund"))
	}
	_, err = f.ordering.CreateReturnRequest(ctx, CreateReturnRequestInput{Owner: o.Owner, OrderNo: o.No, Reason: ReturnReasonOther, RequestID: uuid.NewV4()})
	wantReason(t, err, apperr.ReasonAfterSaleNotAllowed)
	f.assertLockOrderClean(t)
}

func TestB8AfterSaleConcurrentSellerRefundsCannotExceedThePayableAmount(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	o := f.shippedOrder(t, "as-seller-refund-race")
	in := RefundSellerOrderInput{StoreID: o.StoreID, OrderNo: o.No, Currency: "TWD", Amount: o.Amount, Reason: "整筆"}
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Go(func() {
			_, errs[i] = f.ordering.RefundSellerOrder(ctx, in)
		})
	}
	wg.Wait()
	won := 0
	for _, err := range errs {
		if err == nil {
			won++
			continue
		}
		wantReason(t, err, apperr.ReasonRefundAmountExceeded)
	}
	if won != 1 || f.jobCount(t, "ordering.submit_refund") != 1 {
		t.Fatalf("winners = %d, jobs = %d", won, f.jobCount(t, "ordering.submit_refund"))
	}
	f.assertLockOrderClean(t)
}

func TestB8AfterSaleDeadlineJobAndSellerActionHaveOneWinner(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	approved, confirmed := count[ReturnRequestApproved](f), count[ReturnReceiptConfirmed](f)
	o := f.shippedOrder(t, "as-race")
	f.clearStoreAddress(t, o.StoreID)
	id := f.requestReturn(t, o, ReturnReasonDefective)
	start := f.now
	f.setNow(start.Add(72*time.Hour - time.Second))
	var wg sync.WaitGroup
	var sellerErr, jobErr error
	wg.Add(2)
	go func() {
		defer wg.Done()
		sellerErr = f.ordering.RefundReturnWithoutShipping(ctx, o.StoreID, id)
	}()
	go func() {
		defer wg.Done()
		f.setNow(start.Add(72 * time.Hour))
		jobErr = f.ordering.RespondOverdueAfterSales(ctx)
	}()
	wg.Wait()
	if jobErr != nil {
		t.Fatal(jobErr)
	}
	if sellerErr != nil {
		wantReason(t, sellerErr, apperr.ReasonAfterSaleStatusInvalid)
	}
	if got := f.afterSale(t, id.UUID()).Return.Status; got != ReturnReceived {
		t.Fatalf("status = %s", got)
	}
	if *approved != 0 || *confirmed != 1 || f.jobCount(t, "ordering.submit_refund") != 1 {
		t.Fatalf("approved = %d, confirmed = %d, jobs = %d", *approved, *confirmed, f.jobCount(t, "ordering.submit_refund"))
	}
	f.assertLockOrderClean(t)
}

func TestB8AfterSaleAdminRevealNeedsAReasonAndLeavesARecord(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	ctx := context.Background()
	o := f.shippedOrder(t, "as-admin-reveal")
	id, err := f.ordering.CreateReturnRequest(ctx, CreateReturnRequestInput{Owner: o.Owner, OrderNo: o.No, Reason: ReturnReasonDefective, EvidenceTokens: []string{"claim-reveal"}, RequestID: uuid.NewV4()})
	if err != nil {
		t.Fatal(err)
	}
	actor := adminaudit.Actor{AdminID: idfixture.Admin(1), Action: "/hawkr.admin.ordering.v1.OrderingAdminService/RevealReturnDetails"}
	records := func() int {
		t.Helper()
		var n int
		if err := f.d.Pool().QueryRow(ctx, `SELECT count(*) FROM adminaudit.records WHERE target_type = 'return_request' AND target_id = $1`, id.String()).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if _, err := f.ordering.AdminRevealReturnDetails(ctx, actor, id, RevealGrounds{}); apperr.KindOf(err) != apperr.KindInvalidInput || records() != 0 {
		t.Fatalf("reveal without a reason = %v, %d records", err, records())
	}
	if _, err := f.ordering.AdminRevealReturnDetails(ctx, actor, ids.New[ids.ReturnRequestID](uuid.NewV7), RevealGrounds{Reason: RevealReasonLegalRequest}); !errors.Is(err, ErrAfterSaleNotFound) {
		t.Fatalf("unknown return request = %v", err)
	}
	got, err := f.ordering.AdminRevealReturnDetails(ctx, actor, id, RevealGrounds{Reason: RevealReasonLegalRequest})
	if err != nil || len(got.Evidence) != 1 || records() != 1 {
		t.Fatalf("revealed = %+v, %v, %d records", got, err, records())
	}
}
