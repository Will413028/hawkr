package payment

import (
	"slices"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/payment/v1"
	paymentpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/payment/v1"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

const (
	assignAction = adminpb.PaymentDisputeAction_PAYMENT_DISPUTE_ACTION_ASSIGN
	absorbAction = adminpb.PaymentDisputeAction_PAYMENT_DISPUTE_ACTION_ABSORB
	chargeAction = adminpb.PaymentDisputeAction_PAYMENT_DISPUTE_ACTION_CHARGE_SELLER
)

func disputeOrders(n int, allocated bool) []payment.DisputeOrder {
	out := make([]payment.DisputeOrder, n)
	for i := range out {
		out[i] = payment.DisputeOrder{PaymentOrderID: ids.New[ids.PaymentOrderID](uuid.NewV7), OrderNo: "O" + string(rune('A'+i)), StoreID: idfixture.Store(int64(7 + i)), OrderAmount: 100, Currency: "USD", Allocated: allocated}
		if allocated {
			debit := int64(30)
			out[i].Debited, out[i].Deduction = &debit, 30
		}
	}
	return out
}

func TestListDisputesOffersOnlyTheActionsTheDisputeAccepts(t *testing.T) {
	now := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	row := func(outcome payment.DisputeOutcome, allocation payment.DisputeAllocation, orders int, absorbed, superseded bool) payment.DisputeRecord {
		r := payment.DisputeRecord{ID: ids.New[ids.DisputeID](uuid.NewV7), Outcome: outcome, Allocation: allocation, OpenedAt: now, Orders: disputeOrders(orders, true), Superseded: superseded, SettlementCurrency: "USD"}
		if absorbed {
			r.PlatformAbsorbedAt = &now
		}
		return r
	}
	cases := []struct {
		name string
		row  payment.DisputeRecord
		want []adminpb.PaymentDisputeAction
	}{
		{"manual multi store", row(payment.DisputeOutcomeOpen, payment.DisputeAllocationManual, 2, false, false), []adminpb.PaymentDisputeAction{assignAction, absorbAction}},
		{"single store", row(payment.DisputeOutcomeLost, payment.DisputeAllocationAuto, 1, false, false), []adminpb.PaymentDisputeAction{absorbAction}},
		{"single store manual", row(payment.DisputeOutcomeLost, payment.DisputeAllocationManual, 1, false, false), []adminpb.PaymentDisputeAction{absorbAction}},
		{"automatic", row(payment.DisputeOutcomeLost, payment.DisputeAllocationAuto, 2, false, false), []adminpb.PaymentDisputeAction{absorbAction}},
		{"not allocated", row(payment.DisputeOutcomeOpen, "", 2, false, false), []adminpb.PaymentDisputeAction{absorbAction}},
		{"absorbed", row(payment.DisputeOutcomeLost, payment.DisputeAllocationManual, 2, true, false), []adminpb.PaymentDisputeAction{chargeAction}},
		{"closed without ruling", row(payment.DisputeOutcomeClosed, payment.DisputeAllocationManual, 2, false, false), nil},
		{"won", row(payment.DisputeOutcomeWon, payment.DisputeAllocationManual, 2, false, false), nil},
		{"won and absorbed", row(payment.DisputeOutcomeWon, payment.DisputeAllocationManual, 2, true, false), nil},
		{"superseded", row(payment.DisputeOutcomeLost, payment.DisputeAllocationManual, 2, false, true), nil},
	}
	records := make([]payment.DisputeRecord, len(cases))
	for i, c := range cases {
		records[i] = c.row
	}
	m := &paymentAdminModule{disputes: payment.DisputeRecordPage{Records: records}}
	got, err := NewAdmin(m).ListPaymentDisputes(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListPaymentDisputesRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range cases {
		if actions := got.Msg.GetDisputes()[i].GetAvailableActions(); !slices.Equal(actions, c.want) {
			t.Errorf("%s：actions = %v，預期 %v", c.name, actions, c.want)
		}
	}
}

func TestListDisputesMapsEveryFieldAndOnlyShowsWhatIsCharged(t *testing.T) {
	opened := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	closed := opened.Add(time.Hour)
	amount, debited := int64(50), int64(45)
	base := payment.DisputeRecord{
		ID: ids.New[ids.DisputeID](uuid.NewV7), PaymentID: ids.New[ids.PaymentID](uuid.NewV7), ExternalDisputeID: "dp_1", Outcome: payment.DisputeOutcomeLost, OpenedAt: opened, ClosedAt: &closed,
		Amount: &amount, Currency: "USD", Debited: &debited, SettlementCurrency: "USD", Allocation: payment.DisputeAllocationManual,
		NeedsAssignment: true, Orders: disputeOrders(1, true),
	}
	won, absorbed, closedRow, superseded := base, base, base, base
	won.Outcome = payment.DisputeOutcomeWon
	absorbed.PlatformAbsorbedAt = &closed
	closedRow.Outcome = payment.DisputeOutcomeClosed
	superseded.Superseded = true
	unallocated := base
	unallocated.Orders = disputeOrders(1, false)
	unreadable := base
	unreadable.DebitUnreadable, unreadable.DebitBlocked = true, true
	next := payment.RecordCursor[ids.DisputeID]{ID: ids.New[ids.DisputeID](uuid.NewV7)}
	m := &paymentAdminModule{disputes: payment.DisputeRecordPage{Records: []payment.DisputeRecord{base, won, absorbed, closedRow, superseded, unallocated, unreadable}, Next: &next}}
	got, err := NewAdmin(m).ListPaymentDisputes(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListPaymentDisputesRequest{OrderNo: "O1", NeedsAssignmentOnly: true, PageSize: 6}))
	if err != nil {
		t.Fatal(err)
	}
	if m.disputeFilter != (payment.DisputeFilter{OrderNo: "O1", NeedsAssignmentOnly: true}) || m.gotSize != 6 || got.Msg.GetNextPageToken() == "" {
		t.Fatalf("filter=%+v size=%d token=%q", m.disputeFilter, m.gotSize, got.Msg.GetNextPageToken())
	}
	d := got.Msg.GetDisputes()[0]
	o := d.GetOrders()[0]
	if d.GetExternalDisputeId() != "dp_1" || d.GetStatus() != paymentpb.PaymentDisputeStatus_PAYMENT_DISPUTE_STATUS_LOST || !proto.Equal(d.GetAmount(), moneyOf("USD", 50)) ||
		!proto.Equal(d.GetDebitedAmount(), moneyOf("USD", 45)) || !d.GetOpenTime().AsTime().Equal(opened) || !d.GetCloseTime().AsTime().Equal(closed) || !d.GetNeedsAssignment() ||
		o.GetOrderNo() != "OA" || o.GetStoreId() != idfixture.Store(7).String() || !o.GetAllocated() || !proto.Equal(o.GetDeduction(), moneyOf("USD", 30)) || !proto.Equal(o.GetAmount(), moneyOf("USD", 100)) {
		t.Fatalf("dispute = %v", d)
	}
	for i, r := range got.Msg.GetDisputes()[1:] {
		if r.GetOrders()[0].GetDeduction() != nil {
			t.Errorf("row %d 不該列出扣款：%v", i+1, r)
		}
	}
	blocked := got.Msg.GetDisputes()[6]
	if !blocked.GetDebitBlocked() || blocked.GetDebitedAmount() != nil || blocked.GetOrders()[0].GetDeduction() != nil || d.GetDebitBlocked() {
		t.Errorf("扣款讀不出來要標記且不帶過期金額：%v", blocked)
	}
	only := ids.New[ids.DisputeID](uuid.NewV7)
	if _, err := NewAdmin(m).ListPaymentDisputes(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListPaymentDisputesRequest{DisputeId: only.String()})); err != nil {
		t.Fatal(err)
	}
	if m.disputeFilter.DisputeID == nil || *m.disputeFilter.DisputeID != only {
		t.Fatalf("dispute_id 沒帶到 %+v", m.disputeFilter)
	}
	after, err := NewAdmin(m).ListPaymentDisputes(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListPaymentDisputesRequest{OrderNo: "O1", NeedsAssignmentOnly: true, PageToken: got.Msg.GetNextPageToken()}))
	if err != nil || after == nil || m.gotDisputeAfter == nil || m.gotDisputeAfter.ID != next.ID {
		t.Fatalf("下一頁 cursor=%v err=%v", m.gotDisputeAfter, err)
	}
	if _, err := NewAdmin(m).ListPaymentDisputes(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListPaymentDisputesRequest{PageToken: got.Msg.GetNextPageToken()})); err == nil {
		t.Fatal("換了篩選條件的 token 要拒絕")
	}
}

func TestDisputeWriteHandlersPassTheInputAndTheCallingAdmin(t *testing.T) {
	m := &paymentAdminModule{}
	h := NewAdmin(m)
	id, order := ids.New[ids.DisputeID](uuid.NewV7), ids.New[ids.PaymentOrderID](uuid.NewV7)
	ctx := adminCtx(idfixture.Admin(77))
	if _, err := h.AssignPaymentDispute(ctx, connect.NewRequest(&adminpb.AssignPaymentDisputeRequest{DisputeId: id.String(), PaymentOrderId: order.String(), Reason: "指定"})); err != nil {
		t.Fatal(err)
	}
	if _, err := h.SetPaymentDisputeAbsorbed(ctx, connect.NewRequest(&adminpb.SetPaymentDisputeAbsorbedRequest{DisputeId: id.String(), PlatformAbsorbed: true, Reason: "承擔"})); err != nil {
		t.Fatal(err)
	}
	if len(m.disputeCalls) != 2 || m.disputeCalls[0].id != id || m.disputeCalls[0].paymentOrderID != order || m.disputeCalls[0].reason != "指定" || m.disputeCalls[0].actor.AdminID != idfixture.Admin(77) ||
		m.disputeCalls[1].id != id || !m.disputeCalls[1].absorbed || m.disputeCalls[1].reason != "承擔" || m.disputeCalls[1].actor.AdminID != idfixture.Admin(77) {
		t.Fatalf("calls = %+v", m.disputeCalls)
	}
	_, badID := h.AssignPaymentDispute(ctx, connect.NewRequest(&adminpb.AssignPaymentDisputeRequest{DisputeId: "x", PaymentOrderId: order.String()}))
	_, badOrder := h.AssignPaymentDispute(ctx, connect.NewRequest(&adminpb.AssignPaymentDisputeRequest{DisputeId: id.String(), PaymentOrderId: "x"}))
	if apperr.KindOf(badID) != apperr.KindInvalidInput || apperr.KindOf(badOrder) != apperr.KindInvalidInput || len(m.disputeCalls) != 2 {
		t.Fatalf("壞的 ID 要在呼叫模組前擋下：%v %v", badID, badOrder)
	}
}
