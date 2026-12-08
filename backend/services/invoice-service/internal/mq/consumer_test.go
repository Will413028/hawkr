package mq

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	pkgerrors "github.com/Will413028/hawkr/go-pkg/errors"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	pkgmq "github.com/Will413028/hawkr/go-pkg/mq"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/usecase"
)

type fakeInbox struct {
	byEventID map[string]bool
	byBizKey  map[string]bool
	rows      []domain.InboxEvent
	nextID    int64
	inserts   int
	processed []int64
	failed    []int64
	insertErr error
}

func newFakeInbox() *fakeInbox {
	return &fakeInbox{byEventID: map[string]bool{}, byBizKey: map[string]bool{}, nextID: 1}
}

func (f *fakeInbox) Insert(_ context.Context, in domain.NewInboxEvent) (int64, bool, error) {
	if f.insertErr != nil {
		return 0, false, f.insertErr
	}
	f.inserts++
	bizKey := in.EventType + "\x00" + in.BusinessDedupKey
	if f.byEventID[in.EventID] || f.byBizKey[bizKey] {
		return 0, false, nil
	}
	f.byEventID[in.EventID] = true
	f.byBizKey[bizKey] = true
	id := f.nextID
	f.rows = append(f.rows, domain.InboxEvent{
		ID: id, EventID: in.EventID, EventType: in.EventType,
		BusinessDedupKey: in.BusinessDedupKey, AggregateRef: in.AggregateRef,
		Payload: in.Payload, Status: in.Status, OccurredAt: in.OccurredAt,
		NextAttemptAt: in.NextAttemptAt,
	})
	f.nextID++
	return id, true, nil
}

func (f *fakeInbox) FetchDue(context.Context, time.Time, int32) ([]domain.InboxEvent, error) {
	return nil, nil
}

func (f *fakeInbox) FetchDueByType(_ context.Context, eventType string, now time.Time, limit int32) ([]domain.InboxEvent, error) {
	var out []domain.InboxEvent
	for _, r := range f.rows {
		switch r.Status {
		case inboxStatusReceived, inboxStatusDeferred, "FAILED":
		default:
			continue
		}
		if r.EventType != eventType || r.NextAttemptAt.After(now) {
			continue
		}
		out = append(out, r)
		if int32(len(out)) >= limit {
			break
		}
	}
	return out, nil
}

func (f *fakeInbox) FetchDueActionableByType(_ context.Context, eventType string, now time.Time, limit int32) ([]domain.InboxEvent, error) {
	var out []domain.InboxEvent
	for _, r := range f.rows {
		switch r.Status {
		case inboxStatusReceived, "FAILED":
		default:
			continue
		}
		if r.EventType != eventType || r.NextAttemptAt.After(now) {
			continue
		}
		out = append(out, r)
		if int32(len(out)) >= limit {
			break
		}
	}
	return out, nil
}

func (f *fakeInbox) UpdateAttempt(_ context.Context, id int64, attemptCount int32, nextAttemptAt time.Time, lastError *string) (bool, error) {
	for i := range f.rows {
		if f.rows[i].ID != id {
			continue
		}
		f.rows[i].AttemptCount = attemptCount
		f.rows[i].NextAttemptAt = nextAttemptAt
		f.rows[i].LastError = lastError
		return true, nil
	}
	return false, nil
}
func (f *fakeInbox) Claim(context.Context, int64, time.Time, time.Time) (bool, error) {
	return true, nil
}
func (f *fakeInbox) MarkProcessed(_ context.Context, id int64, _ time.Time) (bool, error) {
	f.processed = append(f.processed, id)
	f.setStatus(id, "PROCESSED")
	return true, nil
}
func (f *fakeInbox) MarkSkipped(_ context.Context, id int64, _, _ string, _ time.Time) (bool, error) {
	f.setStatus(id, "SKIPPED")
	return true, nil
}
func (f *fakeInbox) MarkDeferred(_ context.Context, id int64, deferredUntil time.Time) (bool, error) {
	f.setStatus(id, inboxStatusDeferred)
	f.setNextAttempt(id, deferredUntil)
	return true, nil
}
func (f *fakeInbox) MarkFailed(_ context.Context, id int64, _ string, nextAttemptAt time.Time) (bool, error) {
	f.failed = append(f.failed, id)
	f.setStatus(id, "FAILED")
	f.setNextAttempt(id, nextAttemptAt)
	return true, nil
}

func (f *fakeInbox) setStatus(id int64, status string) {
	for i := range f.rows {
		if f.rows[i].ID == id {
			f.rows[i].Status = status
			return
		}
	}
}

func (f *fakeInbox) setNextAttempt(id int64, at time.Time) {
	for i := range f.rows {
		if f.rows[i].ID == id {
			f.rows[i].NextAttemptAt = at
			return
		}
	}
}
func (f *fakeInbox) ListDeferredByAggregateRef(_ context.Context, ref string) ([]domain.InboxEvent, error) {
	var out []domain.InboxEvent
	for _, r := range f.rows {
		if r.Status == inboxStatusDeferred && r.AggregateRef != nil && *r.AggregateRef == ref {
			out = append(out, r)
		}
	}
	return out, nil
}
func (f *fakeInbox) CountStaleDeferred(context.Context, time.Time) (int64, error) { return 0, nil }
func (f *fakeInbox) PurgeProcessedPayloads(context.Context, time.Time, time.Time, int32) (int64, error) {
	return 0, nil
}

type fakeDocs struct {
	domain.DocumentRepository
	bySourceRef map[string]domain.Document
}

func (f *fakeDocs) GetBySourceRef(_ context.Context, ref string) (domain.Document, error) {
	if d, ok := f.bySourceRef[ref]; ok {
		return d, nil
	}
	return domain.Document{}, pkgerrors.NewBusiness(bizcode.InvoiceDocumentNotFound, "not found")
}

type fakePreparer struct {
	calls int
	res   usecase.PrepareResult
	err   error
}

func (f *fakePreparer) Prepare(context.Context, usecase.OrderPaidInput) (usecase.PrepareResult, error) {
	f.calls++
	return f.res, f.err
}

type fakeOrderFacts struct {
	calls      int
	facts      OrderFacts
	err        error
	gotBuyerID int64
}

func (f *fakeOrderFacts) GetOrderInvoiceSnapshot(_ context.Context, _ string, buyerID int64) (OrderFacts, error) {
	f.calls++
	f.gotBuyerID = buyerID
	return f.facts, f.err
}

type fakePayFacts struct {
	facts PaymentFacts
	err   error
}

func (f *fakePayFacts) GetPaymentFacts(context.Context, string) (PaymentFacts, error) {
	return f.facts, f.err
}

type fakeApplier struct {
	calls int
	err   error
	skip  *RefundDisposition
}

func (f *fakeApplier) ApplyRefund(
	context.Context, RefundFinalized, domain.Document,
) (*RefundDisposition, error) {
	f.calls++
	return f.skip, f.err
}

type recordingApplier struct {
	calls int
	last  RefundFinalized
	err   error
	skip  *RefundDisposition
}

func (f *recordingApplier) ApplyRefund(
	_ context.Context, in RefundFinalized, _ domain.Document,
) (*RefundDisposition, error) {
	f.calls++
	f.last = in
	return f.skip, f.err
}

func orderPaidBody(t *testing.T, eventID, orderNo, occurredAt string) []byte {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"event_id": eventID, "order_no": orderNo, "occurred_at": occurredAt,
		"buyer_id": 2623900520, "store_id": 2685914682, "total_actual_amount": 100,
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return b
}

func newPaidConsumer(inbox *fakeInbox, prep *fakePreparer, of *fakeOrderFacts, docs *fakeDocs, ap *fakeApplier) *OrderPaidConsumer {
	return NewOrderPaidConsumer(inbox, prep, of, &fakePayFacts{facts: PaymentFacts{PayTime: time.Now().UTC()}}, ap, docs, nil)
}

func TestOrderPaid_Idempotent(t *testing.T) {
	inbox := newFakeInbox()
	prep := &fakePreparer{res: usecase.PrepareResult{DocumentID: 7, OperationID: 8}}
	of := &fakeOrderFacts{}
	c := newPaidConsumer(inbox, prep, of, &fakeDocs{bySourceRef: map[string]domain.Document{}}, &fakeApplier{})

	body := orderPaidBody(t, "evt-1", "O000000001", "2026-08-25T09:41")
	for i := range 3 {
		if err := c.Handle(context.Background(), "order.paid", body); err != nil {
			t.Fatalf("第 %d 次 Handle: %v", i+1, err)
		}
	}
	if prep.calls != 1 {
		t.Fatalf("Prepare 被呼叫 %d 次，want 1（重送必須被 inbox 去重擋下）", prep.calls)
	}
	if of.calls != 1 {
		t.Fatalf("GetOrderInvoiceSnapshot 被呼叫 %d 次，want 1", of.calls)
	}
}

func TestOrderPaid_IdempotentAcrossEventIDs(t *testing.T) {
	inbox := newFakeInbox()
	prep := &fakePreparer{}
	c := newPaidConsumer(inbox, prep, &fakeOrderFacts{}, &fakeDocs{bySourceRef: map[string]domain.Document{}}, &fakeApplier{})

	for i, id := range []string{"evt-a", "evt-b", "evt-c"} {
		if err := c.Handle(context.Background(), "order.paid", orderPaidBody(t, id, "O000000002", "2026-08-25T09:41:02")); err != nil {
			t.Fatalf("第 %d 次 Handle: %v", i+1, err)
		}
	}
	if prep.calls != 1 {
		t.Fatalf("Prepare 被呼叫 %d 次，want 1（business_dedup_key 必須擋住換 event_id 的重送）", prep.calls)
	}
}

func TestOrderPaid_MalformedBodyGoesToDLQ(t *testing.T) {
	inbox := newFakeInbox()
	c := newPaidConsumer(inbox, &fakePreparer{}, &fakeOrderFacts{}, &fakeDocs{}, &fakeApplier{})
	if err := c.Handle(context.Background(), "order.paid", []byte("{not json")); err == nil {
		t.Fatal("反序列化失敗必須 return error（→ retry → DLQ）；ACK 丟棄等於一張已收款訂單永遠不開票且無法重放")
	}
	if inbox.inserts != 0 {
		t.Fatal("壞掉的 payload 不該落 inbox")
	}
	if ConsumerMaxRetries <= 0 {
		t.Fatalf("ConsumerMaxRetries = %d：回 error 只有在 MaxRetries > 0 時才有上界", ConsumerMaxRetries)
	}
}

func TestOrderPaid_FailLoudOnUnparseableFields(t *testing.T) {
	cases := map[string][]byte{
		"occurred_at 無法解析": orderPaidBody(t, "e1", "O1", "yesterday"),
		"occurred_at 空":    orderPaidBody(t, "e2", "O2", ""),
		"order_no 空":       orderPaidBody(t, "e3", "", "2026-08-25T09:41:02Z"),
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			c := newPaidConsumer(newFakeInbox(), &fakePreparer{}, &fakeOrderFacts{}, &fakeDocs{}, &fakeApplier{})
			if err := c.Handle(context.Background(), "order.paid", body); err == nil {
				t.Fatal("必須 return error（fail-loud），got nil")
			}
		})
	}
}

func TestOrderPaid_PeerClientFailureGoesToDLQ(t *testing.T) {
	c := NewOrderPaidConsumer(newFakeInbox(), &fakePreparer{},
		UnavailableOrderFactsClient{}, UnavailablePaymentFactsClient{},
		&fakeApplier{}, &fakeDocs{}, nil)
	err := c.Handle(context.Background(), "order.paid", orderPaidBody(t, "e", "O9", "2026-08-25T09:41:02Z"))
	if !errors.Is(err, ErrPeerClientUnavailable) {
		t.Fatalf("want ErrPeerClientUnavailable, got %v", err)
	}
}

func TestOrderPaid_ReclaimsDeferredRefund(t *testing.T) {
	ctx := context.Background()
	orderNo := "O000000003"
	inbox := newFakeInbox()
	docs := &fakeDocs{bySourceRef: map[string]domain.Document{}}
	applier := &fakeApplier{}

	refund := NewRefundFinalizedConsumer(inbox, docs, applier, nil)
	refundBody := producerShapedRefundBody(t, map[string]any{
		"event_id": "r-1", "order_no": orderNo, "occurred_at": "2026-08-25T09:40:00Z",
		"refunded_at": "2026-08-25T09:40:00Z", "refund_ref": "TXN-001", "refund_amount": "100",
	})
	if err := refund.Handle(ctx, "order.refund.finalized", refundBody); err != nil {
		t.Fatalf("refund handle: %v", err)
	}
	if applier.calls != 0 {
		t.Fatal("查不到 document 時不得套用調整")
	}
	if inbox.rows[0].Status != inboxStatusDeferred {
		t.Fatalf("退款先到時 status 應為 DEFERRED，got %s", inbox.rows[0].Status)
	}

	docs.bySourceRef[orderNo] = domain.Document{ID: 42}
	paid := newPaidConsumer(inbox, &fakePreparer{res: usecase.PrepareResult{DocumentID: 42}}, &fakeOrderFacts{}, docs, applier)
	if err := paid.Handle(ctx, "order.paid", orderPaidBody(t, "p-1", orderNo, "2026-08-25T09:41:02")); err != nil {
		t.Fatalf("paid handle: %v", err)
	}
	if applier.calls != 1 {
		t.Fatalf("反向認領應套用 1 筆退款，實際 %d", applier.calls)
	}
	if want := []int64{2, 1}; !slices.Equal(inbox.processed, want) {
		t.Fatalf("兩列都應被推進 PROCESSED，want %v 實際 %v", want, inbox.processed)
	}
}

func producerShapedRefundBody(t *testing.T, overrides map[string]any) []byte {
	t.Helper()
	body := map[string]any{
		"event_id":                  "8f1c9a3e-0000-4b2a-9c31-000000000001",
		"order_no":                  "O000000001",
		"occurred_at":               "2026-08-30T09:41:02Z",
		"store_id":                  "2685914682",
		"buyer_id":                  "2623900520",
		"refund_ref":                "AS_REFUND_C2026083000001",
		"refund_source":             "AFTERSALE_CASE",
		"refund_outcome":            "PARTIAL_REFUND",
		"refund_amount":             "200",
		"order_total_actual_amount": "1000",
		"cumulative_refund_amount":  "350",
		"case_no":                   "C2026083000001",
		"cancel_id":                 nil,
		"payment_method":            "CREDIT_CARD",
		"refunded_at":               "2026-08-30T09:41:02Z",
		"correlation_id":            "0af7651916cd43dd8448eb211c80319c",
	}
	for k, v := range overrides {
		body[k] = v
	}
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return b
}

func TestRefund_RealProducerPayloadIsConsumed(t *testing.T) {
	ctx := context.Background()
	orderNo := "O000000001"
	inbox := newFakeInbox()
	docs := &fakeDocs{bySourceRef: map[string]domain.Document{orderNo: {ID: 77}}}
	applier := &recordingApplier{}
	c := NewRefundFinalizedConsumer(inbox, docs, applier, nil)

	if err := c.Handle(ctx, "order.refund.finalized", producerShapedRefundBody(t, nil)); err != nil {
		t.Fatalf("真實 producer 形狀的 payload 必須被消費，卻回了：%v", err)
	}
	if len(inbox.rows) != 1 {
		t.Fatalf("inbox 應落 1 列，實際 %d —— 解不開的事件連列都沒有，那正是原缺陷「DB 零痕跡」的形狀", len(inbox.rows))
	}
	if applier.calls != 1 {
		t.Fatalf("applier 被呼叫 %d 次，want 1", applier.calls)
	}

	got := applier.last
	want := RefundFinalized{
		OrderNo:                orderNo,
		RefundRef:              "AS_REFUND_C2026083000001",
		RefundSource:           "AFTERSALE_CASE",
		RefundOutcome:          "PARTIAL_REFUND",
		RefundAmount:           200,
		OrderTotalActualAmount: 1000,
		CumulativeRefundAmount: 350,
		CaseNo:                 "C2026083000001",
		CancelID:               "",
		PaymentMethod:          "CREDIT_CARD",
		RefundedAt:             time.Date(2026, 8, 30, 9, 41, 2, 0, time.UTC),
		OccurredAt:             time.Date(2026, 8, 30, 9, 41, 2, 0, time.UTC),
	}
	if !got.RefundedAt.Equal(want.RefundedAt) || !got.OccurredAt.Equal(want.OccurredAt) {
		t.Errorf("時間欄不符：got refunded_at=%v occurred_at=%v", got.RefundedAt, got.OccurredAt)
	}
	got.RefundedAt, got.OccurredAt = want.RefundedAt, want.OccurredAt
	if got != want {
		t.Errorf("applier 收到的輸入不符\n got  = %+v\n want = %+v", got, want)
	}
}

func TestRefund_UnmarshalFailureGoesToDLQNotSilentDiscard(t *testing.T) {
	inbox := newFakeInbox()
	c := NewRefundFinalizedConsumer(inbox, &fakeDocs{}, &fakeApplier{}, nil)
	err := c.Handle(context.Background(), "order.refund.finalized", []byte(`{"order_no": [破的}`))
	if err == nil {
		t.Fatal("解不開的 payload 必須回 error（→ retry → DLQ）；ACK 丟棄等於一筆真實退款永遠不產生折讓單且無法重放")
	}
	if len(inbox.rows) != 0 {
		t.Fatalf("解不開時不該落 inbox 列，實際 %d", len(inbox.rows))
	}
	if ConsumerMaxRetries <= 0 {
		t.Fatalf("ConsumerMaxRetries = %d：回 error 只有在 MaxRetries > 0 時才有上界，"+
			"否則 pkg/mq 走 legacy 無限 requeue ⇒ 毒訊息熱迴圈", ConsumerMaxRetries)
	}
}

func TestRefund_MissingAmountFieldsFailLoud(t *testing.T) {
	for _, field := range []string{"refund_amount", "order_total_actual_amount", "cumulative_refund_amount"} {
		t.Run(field+"=null", func(t *testing.T) {
			inbox := newFakeInbox()
			docs := &fakeDocs{bySourceRef: map[string]domain.Document{"O000000001": {ID: 1}}}
			c := NewRefundFinalizedConsumer(inbox, docs, &fakeApplier{}, nil)
			body := producerShapedRefundBody(t, map[string]any{field: nil})
			if err := c.Handle(context.Background(), "order.refund.finalized", body); err == nil {
				t.Fatalf("%s 缺值必須 fail-loud，不得吞成 0", field)
			}
			if len(inbox.rows) != 0 {
				t.Fatalf("解析失敗必須發生在 Insert 之前（否則去重鍵已落庫、重投會被擋掉、"+
					"這則事件連 retry 都用不上），實際落了 %d 列", len(inbox.rows))
			}
		})
	}
}

func TestRefund_ReclaimUsesTheSameConversion(t *testing.T) {
	ctx := context.Background()
	orderNo := "O000000001"
	inbox := newFakeInbox()
	docs := &fakeDocs{bySourceRef: map[string]domain.Document{}}
	applier := &recordingApplier{}

	refund := NewRefundFinalizedConsumer(inbox, docs, applier, nil)
	if err := refund.Handle(ctx, "order.refund.finalized", producerShapedRefundBody(t, nil)); err != nil {
		t.Fatalf("refund handle: %v", err)
	}
	if applier.calls != 0 {
		t.Fatal("查不到 document 時不得套用調整")
	}

	docs.bySourceRef[orderNo] = domain.Document{ID: 77}
	paid := NewOrderPaidConsumer(inbox, &fakePreparer{res: usecase.PrepareResult{DocumentID: 77}},
		&fakeOrderFacts{}, &fakePayFacts{facts: PaymentFacts{PayTime: time.Now().UTC()}}, applier, docs, nil)
	if err := paid.Handle(ctx, "order.paid", orderPaidBody(t, "p-9", orderNo, "2026-08-30T09:42:00")); err != nil {
		t.Fatalf("paid handle: %v", err)
	}
	if applier.calls != 1 {
		t.Fatalf("反向認領應套用 1 筆退款，實際 %d", applier.calls)
	}
	if applier.last.CumulativeRefundAmount != 350 || applier.last.RefundOutcome != "PARTIAL_REFUND" {
		t.Fatalf("反向認領走的是第二份組裝、沒帶上新欄位：cumulative=%d outcome=%q",
			applier.last.CumulativeRefundAmount, applier.last.RefundOutcome)
	}
}

func TestRefund_FailLoudOnMissingRefundRef(t *testing.T) {
	body := producerShapedRefundBody(t, map[string]any{
		"event_id": "r", "order_no": "O1", "occurred_at": "2026-08-25T09:40:00Z", "refund_ref": nil,
	})
	c := NewRefundFinalizedConsumer(newFakeInbox(), &fakeDocs{}, &fakeApplier{}, nil)
	if err := c.Handle(context.Background(), "order.refund.finalized", body); err == nil {
		t.Fatal("refund_ref 缺失必須 fail-loud —— 退回 event_id 當冪等鍵會讓同一筆退款每小時開一張新折讓單")
	}
}

func TestRefund_IdempotentAcrossEventIDs(t *testing.T) {
	inbox := newFakeInbox()
	docs := &fakeDocs{bySourceRef: map[string]domain.Document{"O5": {ID: 1}}}
	applier := &fakeApplier{}
	c := NewRefundFinalizedConsumer(inbox, docs, applier, nil)

	for _, eventID := range []string{"u1", "u2", "u3"} {
		body := producerShapedRefundBody(t, map[string]any{
			"event_id": eventID, "order_no": "O5", "occurred_at": "2026-08-25T09:40:00Z",
			"refunded_at": "2026-08-25T09:40:00Z", "refund_ref": "TXN-SAME", "refund_amount": "50",
		})
		if err := c.Handle(context.Background(), "order.refund.finalized", body); err != nil {
			t.Fatalf("handle(%s): %v", eventID, err)
		}
	}
	if applier.calls != 1 {
		t.Fatalf("套用 %d 次，want 1", applier.calls)
	}
}

func TestRefund_ApplierFailureIsNotAcked(t *testing.T) {
	inbox := newFakeInbox()
	docs := &fakeDocs{bySourceRef: map[string]domain.Document{"O6": {ID: 2}}}
	c := NewRefundFinalizedConsumer(inbox, docs, UnimplementedAdjustmentApplier{}, nil)
	body := producerShapedRefundBody(t, map[string]any{
		"event_id": "x", "order_no": "O6", "occurred_at": "2026-08-25T09:40:00Z",
		"refunded_at": "2026-08-25T09:40:00Z", "refund_ref": "TXN-9", "refund_amount": "10",
	})
	if err := c.Handle(context.Background(), "order.refund.finalized", body); !errors.Is(err, ErrAdjustmentNotImplemented) {
		t.Fatalf("want ErrAdjustmentNotImplemented, got %v", err)
	}
	if len(inbox.failed) != 1 {
		t.Fatalf("MarkFailed 被呼叫 %d 次，want 1（失敗的歸宿是 inbox 的 FAILED，不是 DLQ）", len(inbox.failed))
	}
}

func TestOrderPaid_InsertReservesLeaseWhileHandlerRuns(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 8, 30, 12, 0, 0, 0, time.UTC)
	inbox := newFakeInbox()
	c := NewOrderPaidConsumer(inbox, &fakePreparer{},
		UnavailableOrderFactsClient{}, UnavailablePaymentFactsClient{},
		&fakeApplier{}, &fakeDocs{}, nil).WithClock(func() time.Time { return now })

	if err := c.Handle(ctx, "order.paid", orderPaidBody(t, "e-lease", "O000000010", "2026-08-30T11:59:00Z")); err == nil {
		t.Fatal("peer client 不可用時必須 fail-loud")
	}

	paid := string(pkgmq.EventTypeOrderPaid)
	if due, err := inbox.FetchDueByType(ctx, paid, now, 10); err != nil || len(due) != 0 {
		t.Fatalf("剛落庫的列在 handler 執行期間就已到期（%d 列，err=%v）—— INV.dl 可以搶走它",
			len(due), err)
	}
	if due, err := inbox.FetchDueByType(ctx, paid, now.Add(handlerLease), 10); err != nil || len(due) != 1 {
		t.Fatalf("租約到期後該列沒有回到兜底候選集合（%d 列，err=%v）—— 這則事件將永遠停在 RECEIVED",
			len(due), err)
	}
}

func TestRefund_SkipMarksInboxSkippedNotProcessed(t *testing.T) {
	ctx := context.Background()
	orderNo := "O000000001"
	inbox := newFakeInbox()
	docs := &fakeDocs{bySourceRef: map[string]domain.Document{orderNo: {ID: 77}}}
	applier := &recordingApplier{skip: &RefundDisposition{
		Disposition: "NOT_AMEGO_AUTO", Reason: "fulfillment_mode=SELLER_SELF_ISSUE",
	}}
	c := NewRefundFinalizedConsumer(inbox, docs, applier, nil)

	if err := c.Handle(ctx, "order.refund.finalized", producerShapedRefundBody(t, nil)); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if len(inbox.rows) != 1 {
		t.Fatalf("inbox 應落 1 列，實際 %d", len(inbox.rows))
	}
	if got := inbox.rows[0].Status; got != "SKIPPED" {
		t.Fatalf("inbox status = %q，want SKIPPED —— PROCESSED 會讓「刻意不處理」"+
			"與「處理完成」在帳上變成同一件事", got)
	}
}

func TestRefund_SuccessStillMarksProcessed(t *testing.T) {
	ctx := context.Background()
	orderNo := "O000000001"
	inbox := newFakeInbox()
	docs := &fakeDocs{bySourceRef: map[string]domain.Document{orderNo: {ID: 77}}}
	c := NewRefundFinalizedConsumer(inbox, docs, &recordingApplier{}, nil)

	if err := c.Handle(ctx, "order.refund.finalized", producerShapedRefundBody(t, nil)); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if got := inbox.rows[0].Status; got != "PROCESSED" {
		t.Fatalf("inbox status = %q，want PROCESSED", got)
	}
}
