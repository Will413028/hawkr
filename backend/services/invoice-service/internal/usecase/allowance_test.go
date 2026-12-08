//go:build !integration

package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	"github.com/Will413028/hawkr/invoice-service/internal/client/amego"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

const (
	alwOpID  = int64(6101)
	alwAdjID = int64(7101)
	alwDocID = int64(5101)
)

type alwAdjs struct {
	domain.AdjustmentRepository
	adj       domain.Adjustment
	lines     []domain.AdjustmentLine
	steps     []string
	nextNo    string
	completed bool
}

func (f *alwAdjs) ListByDocument(context.Context, int64) ([]domain.Adjustment, error) {
	return []domain.Adjustment{f.adj}, nil
}
func (f *alwAdjs) GetByID(context.Context, int64) (domain.Adjustment, error) { return f.adj, nil }
func (f *alwAdjs) ListLines(context.Context, int64) ([]domain.AdjustmentLine, error) {
	return f.lines, nil
}
func (f *alwAdjs) NextAllowanceNumber(context.Context) (string, error) { return f.nextNo, nil }

func (f *alwAdjs) transition(to string, from ...string) bool {
	for _, s := range from {
		if f.adj.Status == s {
			f.steps = append(f.steps, to)
			f.adj.Status = to
			return true
		}
	}
	return false
}

func (f *alwAdjs) MarkSending(context.Context, int64, time.Time) (bool, error) {
	return f.transition(codemeta.InvoiceAdjustmentStatusSending.Value,
		codemeta.InvoiceAdjustmentStatusPending.Value,
		codemeta.InvoiceAdjustmentStatusSending.Value), nil
}

func (f *alwAdjs) MarkCompleted(context.Context, domain.MarkAdjustmentCompleted) (bool, error) {
	ok := f.transition(codemeta.InvoiceAdjustmentStatusCompleted.Value,
		codemeta.InvoiceAdjustmentStatusSending.Value,
		codemeta.InvoiceAdjustmentStatusWaitingConfirmation.Value,
		codemeta.InvoiceAdjustmentStatusFailedUnknown.Value)
	f.completed = f.completed || ok
	return ok, nil
}

func (f *alwAdjs) MarkWaitingConfirmation(context.Context, int64, time.Time) (bool, error) {
	return f.transition(codemeta.InvoiceAdjustmentStatusWaitingConfirmation.Value,
		codemeta.InvoiceAdjustmentStatusSending.Value), nil
}

func (f *alwAdjs) MarkFailedPermanent(context.Context, int64, string, time.Time) (bool, error) {
	return f.transition(codemeta.InvoiceAdjustmentStatusFailedPermanent.Value,
		codemeta.InvoiceAdjustmentStatusSending.Value,
		codemeta.InvoiceAdjustmentStatusWaitingConfirmation.Value), nil
}

func (f *alwAdjs) Reschedule(context.Context, int64, time.Time) (bool, error) {
	return f.transition(codemeta.InvoiceAdjustmentStatusPending.Value,
		codemeta.InvoiceAdjustmentStatusSending.Value), nil
}

func (f *alwAdjs) MarkFailedUnknown(context.Context, int64, time.Time) (bool, error) {
	return f.transition(codemeta.InvoiceAdjustmentStatusFailedUnknown.Value,
		codemeta.InvoiceAdjustmentStatusWaitingConfirmation.Value), nil
}

type alwDocs struct {
	domain.DocumentRepository
	doc          domain.Document
	allowanceAdd []int64
	lineAdd      map[int64]int64
}

func (f *alwDocs) GetByID(context.Context, int64) (domain.Document, error) { return f.doc, nil }
func (f *alwDocs) AddAllowanceTotal(_ context.Context, _ int64, amount int64, _ time.Time) (bool, error) {
	var sum int64
	for _, a := range f.allowanceAdd {
		sum += a
	}
	if next := f.doc.AllowanceTotalAmount + sum + amount; next > f.doc.TotalAmount || next < 0 {
		return false, nil
	}
	f.allowanceAdd = append(f.allowanceAdd, amount)
	return true, nil
}
func (f *alwDocs) AddLineAllowancedAmount(_ context.Context, lineID, amount int64, _ time.Time) (bool, error) {
	if f.lineAdd == nil {
		f.lineAdd = map[int64]int64{}
	}
	f.lineAdd[lineID] += amount
	return true, nil
}

type alwOps struct {
	domain.OperationRepository
	op                 domain.Operation
	claimOK            bool
	claimed            int
	doneCnt            int
	recheckDoneCnt     int
	waitNextAt         time.Time
	gotProviderCode    string
	gotProviderMessage string

	claimNow        time.Time
	claimLeaseUntil time.Time

	recheckUnresolvedCnt int
	gotUnresolvedNextAt  time.Time
	gotResolved          *domain.MarkRecheckResult
}

func (f *alwOps) GetByID(context.Context, int64) (domain.Operation, error) { return f.op, nil }

func (f *alwOps) Claim(_ context.Context, _ int64, now, leaseUntil time.Time) (bool, error) {
	f.claimed++
	f.claimNow, f.claimLeaseUntil = now, leaseUntil
	if f.claimOK {
		f.op.Status = codemeta.InvoiceOperationStatusSending.Value
	}
	return f.claimOK, nil
}

func (f *alwOps) MarkDone(context.Context, int64, time.Time) (bool, error) {
	if f.op.Status != codemeta.InvoiceOperationStatusSending.Value {
		return false, nil
	}
	f.doneCnt++
	f.op.Status = codemeta.InvoiceOperationStatusSucceeded.Value
	return true, nil
}

func (f *alwOps) MarkRecheckResolved(_ context.Context, in domain.MarkRecheckResult) (bool, error) {
	if f.op.Status != codemeta.InvoiceOperationStatusProviderStatusRecheck.Value {
		return false, nil
	}
	f.recheckDoneCnt++
	f.op.Status = in.NextStatus
	got := in
	f.gotResolved = &got
	return true, nil
}

func (f *alwOps) MarkFailed(context.Context, int64, string, time.Time) (bool, error) {
	f.op.Status = codemeta.InvoiceOperationStatusFailedPermanent.Value
	return true, nil
}

func (f *alwOps) MarkFailedWithProviderResult(_ context.Context, in domain.MarkOperationProviderResult) (bool, error) {
	f.op.Status = codemeta.InvoiceOperationStatusFailedPermanent.Value
	f.gotProviderCode = in.ProviderCode
	f.gotProviderMessage = in.ProviderMessage
	return true, nil
}

func (f *alwOps) MarkWaitingConfirmation(_ context.Context, in domain.MarkOperationUnknown) (bool, error) {
	if f.op.Status != codemeta.InvoiceOperationStatusSending.Value &&
		f.op.Status != codemeta.InvoiceOperationStatusProviderStatusRecheck.Value {
		return false, nil
	}
	f.op.Status = codemeta.InvoiceOperationStatusWaitingConfirmation.Value
	if f.op.UnknownSince == nil {
		at := in.Now
		f.op.UnknownSince = &at
	}
	f.waitNextAt = in.NextAttemptAt
	return true, nil
}

func (f *alwOps) MarkRetryExhausted(context.Context, int64, string, time.Time) (bool, error) {
	f.op.Status = codemeta.InvoiceOperationStatusFailedRetryExhausted.Value
	return true, nil
}

func (f *alwOps) UpdateAttempt(_ context.Context, _ int64, attempt int32, nextAt time.Time, _ *string, _ time.Time) error {
	f.op.AttemptCount = attempt
	f.op.NextAttemptAt = nextAt
	return nil
}

func (f *alwOps) MarkRecheckUnresolved(_ context.Context, in domain.MarkRecheckResult) (bool, error) {
	if f.op.Status != codemeta.InvoiceOperationStatusProviderStatusRecheck.Value {
		return false, nil
	}
	f.recheckUnresolvedCnt++
	f.op.Status = in.NextStatus
	f.gotUnresolvedNextAt = in.NextAttemptAt
	return true, nil
}

type alwHarness struct {
	uc    *Allowance
	adjs  *alwAdjs
	docs  *alwDocs
	ops   *alwOps
	prov  *fakeProvider
	out   *fakeOutbox
	audit *fakeAudit
}

func newAllowanceHarness(t *testing.T) *alwHarness {
	t.Helper()
	invNo := "AB12345678"
	orderRef := "O000000123"
	date := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	no, netEx, tax, gross := "A000000000001", int64(286), int64(14), int64(300)

	adjs := &alwAdjs{
		nextNo: no,
		adj: domain.Adjustment{
			ID: alwAdjID, DocumentID: alwDocID,
			AdjustmentType:  codemeta.InvoiceAdjustmentTypeAllowance.Value,
			Status:          codemeta.InvoiceAdjustmentStatusPending.Value,
			TriggerKind:     codemeta.InvoiceAdjustmentTriggerOrderRefund.Value,
			AllowanceNumber: &no, NetAmountExTax: &netEx, TaxAmount: &tax, GrossAmount: &gross,
		},
		lines: []domain.AdjustmentLine{{
			ID: 9101, AdjustmentID: alwAdjID, LineSeq: 1, SourceLineID: ptrInt64(8001),
			OriginalInvoiceNo: invNo, OriginalInvoiceDate: &date,
			OriginalDescription: "有機高麗菜", Quantity: 1,
			UnitPriceExTax: 286, NetAmountExTax: 286, TaxAmount: 14, TaxCategory: 1,
		}},
	}
	docs := &alwDocs{doc: domain.Document{
		ID: alwDocID, IssuerID: 700001, SourceRef: &orderRef,
		Status:       codemeta.InvoiceDocumentStatusIssued.Value,
		DocumentKind: codemeta.InvoiceDocumentKindB2c.Value,
		TotalAmount:  1000, TaxAmount: 0, AllowanceTotalAmount: 0,
		ProviderInvoiceNo: &invNo, InvoiceDateTaipei: &date,
	}}
	ops := &alwOps{claimOK: true, op: domain.Operation{
		ID: alwOpID, DocumentID: alwDocID, AdjustmentID: ptrInt64(alwAdjID),
		OperationType: codemeta.InvoiceOperationTypeAllowance.Value,
		Status:        codemeta.InvoiceOperationStatusReady.Value,
		MaxAttempts:   13,
	}}
	prov := &fakeProvider{allowanceFn: func(amego.AllowanceRequest) (*amego.AllowanceResult, error) {
		return &amego.AllowanceResult{}, nil
	}}
	out := &fakeOutbox{}

	audit := &fakeAudit{}
	uc := NewAllowance(directTx{}, docs, ops, adjs,
		&fakeAccountRepo{account: domain.ProviderAccount{ID: 42}, taxID: "12345678", appKey: "k"},
		&fakeIssuerRepo{issuer: domain.Issuer{ID: 700001, IssuerRefID: 2685914682}},
		audit, out, prov,
		IssuanceConfig{MaxAttempts: 13, BaseBackoff: 30 * time.Second, MaxBackoff: 30 * time.Minute,
			IssueLease: 120 * time.Second, RecheckBase: 30 * time.Second},
		true, nil).WithClock(func() time.Time { return testNow })

	return &alwHarness{uc: uc, adjs: adjs, docs: docs, ops: ops, prov: prov, out: out, audit: audit}
}

func TestAllowance_ClaimThenSubmitReachesCompleted(t *testing.T) {
	h := newAllowanceHarness(t)
	ctx := context.Background()

	ok, err := h.uc.ClaimForAllowanceAt(ctx, alwOpID, testNow, testNow.Add(2*time.Minute))
	if err != nil || !ok {
		t.Fatalf("ClaimForAllowanceAt: ok=%v err=%v", ok, err)
	}
	if got := h.adjs.adj.Status; got != codemeta.InvoiceAdjustmentStatusSending.Value {
		t.Fatalf("claim 之後 adjustment = %q，want SENDING —— "+
			"停在 PENDING 的話 MarkCompleted 的 allowed-from 對不上，每一筆折讓都會失敗", got)
	}

	if err := h.uc.SubmitAllowance(ctx, alwOpID); err != nil {
		t.Fatalf("SubmitAllowance: %v", err)
	}
	if !h.adjs.completed {
		t.Fatalf("adjustment 沒有進 COMPLETED（走過 %v）—— AMEGO 已經開好折讓單了，"+
			"我方的帳卻是失敗的", h.adjs.steps)
	}

	if len(h.docs.allowanceAdd) != 1 || h.docs.allowanceAdd[0] != 300 {
		t.Errorf("allowance_total_amount 累加 = %v，want [300]", h.docs.allowanceAdd)
	}
	if got := h.docs.lineAdd[8001]; got != 300 {
		t.Errorf("line 8001 的 allowanced_amount 加了 %d，want 300（286 未稅 ＋ 14 稅）", got)
	}

	if len(h.out.inserted) != 1 {
		t.Fatalf("outbox 有 %d 筆事件，want 1（invoice.allowance.issued）", len(h.out.inserted))
	}
	var ev map[string]any
	if err := json.Unmarshal(h.out.inserted[0].Payload, &ev); err != nil {
		t.Fatalf("payload 解不開：%v", err)
	}
	for _, k := range []string{"notification_ref_id", "invoice_document_id", "cumulative_allowance_amount"} {
		if _, ok := ev[k]; !ok {
			t.Errorf("payload 缺 %q —— notification 模板讀不到就走 Debug + ACK，訊息直接消失", k)
		}
	}
	if got := ev["cumulative_allowance_amount"]; got != "300" {
		t.Errorf("cumulative_allowance_amount = %v，want \"300\"（本次落帳後的累計）", got)
	}
}

func TestAllowance_SubmitWithoutClaimIsRejected(t *testing.T) {
	h := newAllowanceHarness(t)
	if err := h.uc.SubmitAllowance(context.Background(), alwOpID); err == nil {
		t.Fatal("沒有租約也送出去了 —— 兩個副本會同時打 AMEGO g0401")
	}
	if h.prov.allowanceCalls != 0 {
		t.Fatalf("打了 %d 次 AMEGO", h.prov.allowanceCalls)
	}
}

func TestAllowance_AlreadyCompletedDoesNotResend(t *testing.T) {
	h := newAllowanceHarness(t)
	ctx := context.Background()
	if _, err := h.uc.ClaimForAllowanceAt(ctx, alwOpID, testNow, testNow.Add(2*time.Minute)); err != nil {
		t.Fatalf("claim: %v", err)
	}
	h.adjs.adj.Status = codemeta.InvoiceAdjustmentStatusCompleted.Value

	if err := h.uc.SubmitAllowance(ctx, alwOpID); err != nil {
		t.Fatalf("SubmitAllowance: %v", err)
	}
	if h.prov.allowanceCalls != 0 {
		t.Fatalf("已經 COMPLETED 還打了 %d 次 AMEGO —— 第二張同號折讓單", h.prov.allowanceCalls)
	}
}

func TestAllowance_FailureLandingsMatchTheStateMachine(t *testing.T) {
	for _, c := range []struct {
		name string
		err  error
		want string
	}{
		{"永久失敗 ⇒ FAILED_PERMANENT",
			&amego.APIError{Code: "4040173", Class: amego.ClassPermanent, KnownCode: true},
			codemeta.InvoiceAdjustmentStatusFailedPermanent.Value},

		{"可重試 ⇒ 退回 PENDING 等下一輪",
			&amego.APIError{Code: "3050121", Class: amego.ClassRetryable, KnownCode: true},
			codemeta.InvoiceAdjustmentStatusPending.Value},

		{"結果不明 ⇒ WAITING_CONFIRMATION（不重送）",
			errors.New("context deadline exceeded"),
			codemeta.InvoiceAdjustmentStatusWaitingConfirmation.Value},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newAllowanceHarness(t)
			ctx := context.Background()
			sendErr := c.err
			h.prov.allowanceFn = func(amego.AllowanceRequest) (*amego.AllowanceResult, error) {
				return nil, sendErr
			}

			if _, err := h.uc.ClaimForAllowanceAt(ctx, alwOpID, testNow, testNow.Add(2*time.Minute)); err != nil {
				t.Fatalf("claim: %v", err)
			}
			if err := h.uc.SubmitAllowance(ctx, alwOpID); err != nil {
				t.Fatalf("SubmitAllowance 回了 error：%v —— 業務落點必須回 nil，"+
					"否則 worker 的 attempt 簿記會打在錯的前提上", err)
			}
			if got := h.adjs.adj.Status; got != c.want {
				t.Errorf("adjustment = %q，want %q（走過 %v）", got, c.want, h.adjs.steps)
			}
			if len(h.out.inserted) != 0 {
				t.Errorf("失敗卻寫了 %d 筆 outbox 事件", len(h.out.inserted))
			}
		})
	}
}

func TestAllowance_ClaimReclaimsAdjustmentStuckInSending(t *testing.T) {
	h := newAllowanceHarness(t)
	ctx := context.Background()
	h.adjs.adj.Status = codemeta.InvoiceAdjustmentStatusSending.Value
	h.ops.op.Status = codemeta.InvoiceOperationStatusRetryScheduled.Value

	ok, err := h.uc.ClaimForAllowanceAt(ctx, alwOpID, testNow, testNow.Add(2*time.Minute))
	if err != nil {
		t.Fatalf("adjustment 停在 SENDING 讓 claim 回了 error：%v\n"+
			"—— 那會讓整個 claim 交易 rollback，operation 原地不動，"+
			"INV.op 每 10 秒重試一次、每次都失敗，而且沒有任何指標看得到", err)
	}
	if !ok {
		t.Fatalf("claim 回 false —— 這一列再也回不來了（steps=%v）", h.adjs.steps)
	}
	if got := h.adjs.adj.Status; got != codemeta.InvoiceAdjustmentStatusSending.Value {
		t.Errorf("adjustment = %q，want SENDING", got)
	}
}

func TestAllowance_ClaimRefusesAdjustmentInTerminalState(t *testing.T) {
	for _, st := range []string{
		codemeta.InvoiceAdjustmentStatusCompleted.Value,
		codemeta.InvoiceAdjustmentStatusFailedPermanent.Value,
		codemeta.InvoiceAdjustmentStatusCancelled.Value,
	} {
		t.Run(st, func(t *testing.T) {
			h := newAllowanceHarness(t)
			h.adjs.adj.Status = st
			h.ops.op.Status = codemeta.InvoiceOperationStatusRetryScheduled.Value
			if _, err := h.uc.ClaimForAllowanceAt(context.Background(), alwOpID,
				testNow, testNow.Add(2*time.Minute)); err == nil {
				t.Fatalf("adjustment 在 %s 卻讓 claim 通過 —— "+
					"那等於把 MarkSending 的 allowed-from 整個關掉", st)
			}
		})
	}
}

func TestAllowance_LongProviderMessageDoesNotBreakFailureHandling(t *testing.T) {
	longMsg := "查無此發票號碼，請確認發票號碼與開立日期是否正確，" +
		"或該發票已被作廢／已逾可折讓期間，詳見折讓作業說明第三節"
	for _, c := range []struct {
		name string
		err  *amego.APIError
		want string
	}{
		{"可重試 ⇒ 退回 PENDING",
			&amego.APIError{Endpoint: "g0401", Code: "3050121", Msg: longMsg,
				Class: amego.ClassRetryable, KnownCode: true},
			codemeta.InvoiceAdjustmentStatusPending.Value},
		{"永久失敗 ⇒ FAILED_PERMANENT",
			&amego.APIError{Endpoint: "g0401", Code: "4040173", Msg: longMsg,
				Class: amego.ClassPermanent, KnownCode: true},
			codemeta.InvoiceAdjustmentStatusFailedPermanent.Value},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newAllowanceHarness(t)
			ctx := context.Background()
			if n := len(c.err.Error()); n <= 64 {
				t.Fatalf("這支測試的前提是訊息超過 correlation_id 的 varchar(64)，"+
					"實際只有 %d 字元 —— 前提不成立就零鑑別力", n)
			}
			h.prov.allowanceFn = func(amego.AllowanceRequest) (*amego.AllowanceResult, error) {
				return nil, c.err
			}
			if _, err := h.uc.ClaimForAllowanceAt(ctx, alwOpID, testNow, testNow.Add(2*time.Minute)); err != nil {
				t.Fatalf("claim: %v", err)
			}
			if err := h.uc.SubmitAllowance(ctx, alwOpID); err != nil {
				t.Fatalf("長訊息讓失敗處置自己失敗了：%v\n"+
					"—— 這正是 dev 上 SQLSTATE 22001 的形狀：錢退了、折讓沒開成，"+
					"而連「為什麼沒開成」都寫不進去", err)
			}
			if got := h.adjs.adj.Status; got != c.want {
				t.Errorf("adjustment = %q，want %q（走過 %v）", got, c.want, h.adjs.steps)
			}
			var found bool
			for _, e := range h.audit.entries {
				if e.ReasonDetail != nil && strings.Contains(*e.ReasonDetail, "查無此發票號碼") {
					found = true
				}
				if e.CorrelationID != nil && strings.Contains(*e.CorrelationID, "查無此發票號碼") {
					t.Errorf("provider 訊息被寫進 correlation_id —— 那是追蹤 id 欄位，" +
						"且只有 varchar(64)")
				}
			}
			if !found {
				t.Errorf("provider 的錯誤原文沒有被保存進 reason_detail —— " +
					"ADM 會看不到「為什麼這筆折讓開不出來」")
			}
		})
	}
}

func TestAllowance_ConfirmReachesCompleted(t *testing.T) {
	h := newAllowanceHarness(t)
	ctx := context.Background()
	h.adjs.adj.Status = codemeta.InvoiceAdjustmentStatusWaitingConfirmation.Value

	snapshot := h.ops.op
	snapshot.Status = codemeta.InvoiceOperationStatusWaitingConfirmation.Value
	h.ops.op.Status = codemeta.InvoiceOperationStatusProviderStatusRecheck.Value

	var queried string
	h.prov.allowanceQueryFn = func(no string) (*amego.AllowanceDetail, error) {
		queried = no
		return &amego.AllowanceDetail{AllowanceNumber: no}, nil
	}

	if err := h.uc.ConfirmAllowance(ctx, snapshot); err != nil {
		t.Fatalf("ConfirmAllowance: %v", err)
	}
	if h.ops.recheckDoneCnt != 1 {
		t.Errorf("operation 應經 INV.rc lane（MarkRecheckResolved）收尾 1 次，實際 %d 次；"+
			"doneCnt=%d —— 走 MarkDone 的話 DB 上會 rows=0 而完全無聲",
			h.ops.recheckDoneCnt, h.ops.doneCnt)
	}
	if h.ops.op.Status != codemeta.InvoiceOperationStatusSucceeded.Value {
		t.Errorf("operation status = %q，want SUCCEEDED —— 停在原狀就是「確認成功但永遠不收尾」，"+
			"它會每 60 秒被 INV.rc 重新 claim 一次，且 unknown_since 從不推進 ⇒ 24h 放棄門檻永遠到不了",
			h.ops.op.Status)
	}
	if queried != "A000000000001" {
		t.Errorf("查了 %q，want 折讓單號 A000000000001 —— 拿發票號碼去查會查到原發票", queried)
	}
	if !h.adjs.completed {
		t.Fatalf("adjustment 沒有進 COMPLETED（走過 %v）", h.adjs.steps)
	}
	if len(h.out.inserted) != 1 {
		t.Errorf("outbox 有 %d 筆，want 1 —— 確認路徑也要發 P4，"+
			"否則「送出當下就成功」與「事後查到成功」兩條路買家收到的東西不一樣",
			len(h.out.inserted))
	}
}

func TestAllowance_ConfirmKeepsWaitingWhenNotFound(t *testing.T) {
	h := newAllowanceHarness(t)
	ctx := context.Background()
	h.adjs.adj.Status = codemeta.InvoiceAdjustmentStatusWaitingConfirmation.Value

	snapshot := h.ops.op
	snapshot.Status = codemeta.InvoiceOperationStatusWaitingConfirmation.Value
	h.ops.op.Status = codemeta.InvoiceOperationStatusProviderStatusRecheck.Value

	h.prov.allowanceQueryFn = func(string) (*amego.AllowanceDetail, error) {
		return &amego.AllowanceDetail{}, nil
	}

	if err := h.uc.ConfirmAllowance(ctx, snapshot); err != nil {
		t.Fatalf("ConfirmAllowance: %v", err)
	}
	if got := h.ops.op.Status; got != codemeta.InvoiceOperationStatusWaitingConfirmation.Value {
		t.Fatalf("operation = %q，want 回到 WAITING_CONFIRMATION —— "+
			"留在重查中就是無限迴圈且 24h 門檻到不了", got)
	}
	if h.ops.op.UnknownSince == nil {
		t.Errorf("unknown_since 沒有起算 —— 它是退避階梯與 24h give-up 共用的事實時間戳")
	}
	if h.ops.waitNextAt.IsZero() {
		t.Errorf("next_attempt_at 沒有被設成退避值")
	}
	if got := h.adjs.adj.Status; got != codemeta.InvoiceAdjustmentStatusWaitingConfirmation.Value {
		t.Errorf("adjustment = %q，want 留在 WAITING_CONFIRMATION", got)
	}
	if h.prov.allowanceCalls != 0 {
		t.Fatalf("查不到就重送了 %d 次 —— 折讓單號已經送出，重送會產生第二張同號憑證",
			h.prov.allowanceCalls)
	}
	if len(h.out.inserted) != 0 {
		t.Errorf("還沒確認就寫了 %d 筆 outbox 事件", len(h.out.inserted))
	}
}

func TestAllowance_PermanentFailureRecordsNeutralReasonAndProviderResult(t *testing.T) {
	h := newAllowanceHarness(t)
	ctx := context.Background()
	h.prov.allowanceFn = func(amego.AllowanceRequest) (*amego.AllowanceResult, error) {
		return nil, &amego.APIError{
			Code: "4040156", Class: amego.ClassPermanent, KnownCode: true,
			Msg: "AA99999999 原發票不存在",
		}
	}
	if _, err := h.uc.ClaimForAllowanceAt(ctx, alwOpID, testNow, testNow.Add(2*time.Minute)); err != nil {
		t.Fatalf("claim: %v", err)
	}
	if err := h.uc.SubmitAllowance(ctx, alwOpID); err != nil {
		t.Fatalf("SubmitAllowance: %v", err)
	}

	if h.ops.gotProviderCode != "4040156" {
		t.Errorf("provider_code = %q，want \"4040156\" —— 這兩欄在修復前從未被寫入",
			h.ops.gotProviderCode)
	}
	if h.ops.gotProviderMessage != "AA99999999 原發票不存在" {
		t.Errorf("provider_message = %q —— proto 逐字要求「必須同時保存 msg」",
			h.ops.gotProviderMessage)
	}

	var sawNeutral, sawExceeds bool
	for _, e := range h.audit.entries {
		if e.ReasonCode == nil {
			continue
		}
		switch *e.ReasonCode {
		case codemeta.InvoiceManualReasonProviderRejectedPermanent.Value:
			sawNeutral = true
		case codemeta.InvoiceManualReasonAllowanceExceedsInvoice.Value:
			sawExceeds = true
		}
	}
	if !sawNeutral {
		t.Errorf("狀態歷程沒有 PROVIDER_REJECTED_PERMANENT：%+v", reasonCodesOf(h.audit))
	}
	if sawExceeds {
		t.Errorf("真實原因是「原發票不存在」，卻被分類成「超額」 —— "+
			"猜一個具體分類比不分類更糟：%+v", reasonCodesOf(h.audit))
	}
}

func reasonCodesOf(a *fakeAudit) []string {
	out := make([]string, 0, len(a.entries))
	for _, e := range a.entries {
		if e.ReasonCode != nil {
			out = append(out, *e.ReasonCode)
		}
	}
	return out
}

func TestAllowance_ClaimPassesNowAndLeaseInSqlOrder(t *testing.T) {
	h := newAllowanceHarness(t)
	ctx := context.Background()

	lease := testNow.Add(2 * time.Minute)
	if _, err := h.uc.ClaimForAllowanceAt(ctx, alwOpID, testNow, lease); err != nil {
		t.Fatalf("ClaimForAllowanceAt: %v", err)
	}
	if h.ops.claimed != 1 {
		t.Fatalf("Claim 被呼叫 %d 次，want 1", h.ops.claimed)
	}
	if !h.ops.claimNow.Equal(testNow) {
		t.Errorf("Claim 收到的 now = %v，want %v —— 參數對調會讓 next_attempt_at 寫成當下（租約長度 0）",
			h.ops.claimNow, testNow)
	}
	if !h.ops.claimLeaseUntil.Equal(lease) {
		t.Errorf("Claim 收到的 leaseUntil = %v，want %v —— 參數對調會讓 started_at／updated_at 寫成未來",
			h.ops.claimLeaseUntil, lease)
	}
	if !h.ops.claimLeaseUntil.After(h.ops.claimNow) {
		t.Errorf("leaseUntil(%v) 沒有晚於 now(%v) —— 等於沒有租約",
			h.ops.claimLeaseUntil, h.ops.claimNow)
	}
}
