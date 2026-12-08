package usecase

import (
	"context"
	"errors"
	pkgmq "github.com/Will413028/hawkr/go-pkg/mq"
	"testing"
	"time"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	pkgerrors "github.com/Will413028/hawkr/go-pkg/errors"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	"github.com/Will413028/hawkr/invoice-service/internal/client/amego"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

type voidDocs struct {
	domain.DocumentRepository
	byID         map[int64]domain.Document
	byRequestNo  map[string]domain.Document
	voidingCalls int
	voidedCalls  int
	restoreCalls int
	cancelCalls  []int64
	markVoidedOK bool
	restoreOK    bool
	order        *[]string
}

func (f *voidDocs) GetByID(_ context.Context, id int64) (domain.Document, error) {
	d, ok := f.byID[id]
	if !ok {
		return domain.Document{}, errors.New("voidDocs: no such document")
	}
	return d, nil
}

func (f *voidDocs) GetByProviderRequestNo(_ context.Context, no string) (domain.Document, error) {
	d, ok := f.byRequestNo[no]
	if !ok {
		return domain.Document{}, bizNotFound()
	}
	return d, nil
}

func (f *voidDocs) MarkVoiding(_ context.Context, _ int64, _ time.Time) (bool, error) {
	f.voidingCalls++
	*f.order = append(*f.order, "doc_voiding")
	return true, nil
}

func (f *voidDocs) MarkVoided(_ context.Context, _ int64, _ time.Time) (bool, error) {
	f.voidedCalls++
	*f.order = append(*f.order, "doc_voided")
	return f.markVoidedOK, nil
}

func (f *voidDocs) RestoreToIssued(_ context.Context, _ int64, _ time.Time) (bool, error) {
	f.restoreCalls++
	*f.order = append(*f.order, "doc_restore_issued")
	return f.restoreOK, nil
}

func (f *voidDocs) CancelBeforeIssue(_ context.Context, id int64, _, _ string, _ time.Time) (bool, error) {
	f.cancelCalls = append(f.cancelCalls, id)
	*f.order = append(*f.order, "doc_cancel_before_issue")
	return true, nil
}

type voidOps struct {
	domain.OperationRepository
	byID             map[int64]domain.Operation
	byDoc            map[int64][]domain.Operation
	claimOK          bool
	failCalls        int
	waitCalls        int
	doneCalls        int
	recheckDoneCalls int
	cancelCalls      []int64
	promoted         []int64
	promoteTo        string
	attempts         []int32
	exhaustCalls     int
	unresolved       []string
	order            *[]string
	gotProviderCode  string
}

func (f *voidOps) GetByID(_ context.Context, id int64) (domain.Operation, error) {
	op, ok := f.byID[id]
	if !ok {
		return domain.Operation{}, errors.New("voidOps: no such operation")
	}
	return op, nil
}

func (f *voidOps) ListByDocument(_ context.Context, id int64) ([]domain.Operation, error) {
	return f.byDoc[id], nil
}

func (f *voidOps) Claim(_ context.Context, _ int64, _, _ time.Time) (bool, error) {
	*f.order = append(*f.order, "op_claim")
	return f.claimOK, nil
}

func (f *voidOps) MarkFailed(_ context.Context, _ int64, _ string, _ time.Time) (bool, error) {
	f.failCalls++
	*f.order = append(*f.order, "op_failed_permanent")
	return true, nil
}

func (f *voidOps) MarkFailedWithProviderResult(_ context.Context, in domain.MarkOperationProviderResult) (bool, error) {
	f.failCalls++
	f.gotProviderCode = in.ProviderCode
	*f.order = append(*f.order, "op_failed_permanent")
	return true, nil
}

func (f *voidOps) MarkWaitingConfirmation(_ context.Context, in domain.MarkOperationUnknown) (bool, error) {
	op := f.byID[in.ID]
	if op.Status != codemeta.InvoiceOperationStatusSending.Value &&
		op.Status != codemeta.InvoiceOperationStatusProviderStatusRecheck.Value {
		return false, nil
	}
	f.waitCalls++
	if op.UnknownSince == nil {
		at := in.Now
		op.UnknownSince = &at
	}
	op.Status = codemeta.InvoiceOperationStatusWaitingConfirmation.Value
	f.byID[in.ID] = op
	*f.order = append(*f.order, "op_waiting_confirmation")
	return true, nil
}

func (f *voidOps) MarkDone(_ context.Context, id int64, _ time.Time) (bool, error) {
	if f.byID[id].Status != codemeta.InvoiceOperationStatusSending.Value {
		return false, nil
	}
	f.doneCalls++
	f.setStatus(id, codemeta.InvoiceOperationStatusSucceeded.Value)
	*f.order = append(*f.order, "op_succeeded")
	return true, nil
}

func (f *voidOps) MarkRecheckResolved(_ context.Context, in domain.MarkRecheckResult) (bool, error) {
	if f.byID[in.ID].Status != codemeta.InvoiceOperationStatusProviderStatusRecheck.Value {
		return false, nil
	}
	f.recheckDoneCalls++
	f.setStatus(in.ID, in.NextStatus)
	*f.order = append(*f.order, "op_succeeded")
	return true, nil
}

func (f *voidOps) setStatus(id int64, status string) {
	op := f.byID[id]
	op.Status = status
	f.byID[id] = op
}

func (f *voidOps) settledCalls() int { return f.doneCalls + f.recheckDoneCalls }

func (f *voidOps) enterRecheckLane(id int64) domain.Operation {
	snapshot := f.byID[id]
	snapshot.Status = codemeta.InvoiceOperationStatusWaitingConfirmation.Value
	f.setStatus(id, codemeta.InvoiceOperationStatusProviderStatusRecheck.Value)
	return snapshot
}

func (f *voidOps) CancelBeforeIssue(_ context.Context, id int64, _, _ string, _ time.Time) (bool, error) {
	f.cancelCalls = append(f.cancelCalls, id)
	*f.order = append(*f.order, "op_cancel_before_issue")
	return true, nil
}

func (f *voidOps) Promote(_ context.Context, id int64, next string, _, _ time.Time) (bool, error) {
	f.promoted = append(f.promoted, id)
	f.promoteTo = next
	*f.order = append(*f.order, "op_promote")
	return true, nil
}

type voidCorrs struct {
	domain.CorrectionRequestRepository
	open     map[int64]domain.CorrectionRequest
	rejected []domain.RejectCorrection
	rejectOK bool
	order    *[]string
}

func (f *voidCorrs) GetOpenByDocument(_ context.Context, id int64) (domain.CorrectionRequest, error) {
	c, ok := f.open[id]
	if !ok {
		return domain.CorrectionRequest{}, bizNotFoundCorrection()
	}
	return c, nil
}

func (f *voidCorrs) Reject(_ context.Context, in domain.RejectCorrection) (bool, error) {
	f.rejected = append(f.rejected, in)
	*f.order = append(*f.order, "corr_rejected")
	return f.rejectOK, nil
}

type voidProvider struct {
	ProviderClient
	voidErr   error
	sentTo    []string
	detail    *amego.InvoiceDetail
	detailErr error
	queried   []string
}

func (f *voidProvider) VoidInvoice(_ context.Context, _ amego.Credential, req amego.VoidRequest) (*amego.VoidAccepted, error) {
	f.sentTo = append(f.sentTo, req.CancelInvoiceNumber)
	if f.voidErr != nil {
		return nil, f.voidErr
	}
	return &amego.VoidAccepted{Accepted: true}, nil
}

func (f *voidProvider) QueryInvoiceByNumber(_ context.Context, _ amego.Credential, n string) (*amego.InvoiceDetail, error) {
	f.queried = append(f.queried, n)
	return f.detail, f.detailErr
}

func bizNotFound() error {
	return pkgerrors.NewBusiness(bizcode.InvoiceDocumentNotFound, "not found")
}

func bizNotFoundCorrection() error {
	return pkgerrors.NewBusiness(bizcode.InvoiceCorrectionNotAllowed, "no open correction")
}

type voidHarness struct {
	uc     *Voiding
	adjs   *voidAdjs
	docs   *voidDocs
	ops    *voidOps
	corrs  *voidCorrs
	prov   *voidProvider
	outbox *fakeOutbox
	calls  *[]string
}

const (
	voidDocID = int64(5001)
	voidOpID  = int64(6001)
	voidOrder = "O123456789"
	voidInvNo = "ZA10068421"
	voidAdjID = int64(7001)
)

var voidAdjIDVar = voidAdjID

type voidAdjs struct {
	domain.AdjustmentRepository
	adj      domain.Adjustment
	steps    []string
	reasons  []string
	markFail bool
}

func (f *voidAdjs) GetByID(context.Context, int64) (domain.Adjustment, error) { return f.adj, nil }

func (f *voidAdjs) MarkSending(context.Context, int64, time.Time) (bool, error) {
	f.steps = append(f.steps, "SENDING")
	return !f.markFail, nil
}

func (f *voidAdjs) MarkCompleted(context.Context, domain.MarkAdjustmentCompleted) (bool, error) {
	f.steps = append(f.steps, "COMPLETED")
	return !f.markFail, nil
}

func (f *voidAdjs) MarkFailedPermanent(_ context.Context, _ int64, reasonCode string, _ time.Time) (bool, error) {
	f.steps = append(f.steps, "FAILED_PERMANENT")
	f.reasons = append(f.reasons, reasonCode)
	return !f.markFail, nil
}

func (f *voidAdjs) MarkWaitingConfirmation(context.Context, int64, time.Time) (bool, error) {
	f.steps = append(f.steps, "WAITING_CONFIRMATION")
	return !f.markFail, nil
}

func (f *voidAdjs) MarkFailedUnknown(context.Context, int64, time.Time) (bool, error) {
	f.steps = append(f.steps, "FAILED_UNKNOWN")
	return !f.markFail, nil
}

func newVoidHarness(t *testing.T) *voidHarness {
	t.Helper()
	seq := &[]string{}
	orderRef := voidOrder
	invNo := voidInvNo
	doc := domain.Document{
		ID: voidDocID, IssuerID: 700001, SourceType: "ORDER", SourceRef: &orderRef,
		DocumentKind: "B2C", SnapshotVersion: 1, IssueAttemptSeq: 1,
		Status: codemeta.InvoiceDocumentStatusVoiding.Value, ProviderInvoiceNo: &invNo,
	}
	docs := &voidDocs{
		byID:         map[int64]domain.Document{voidDocID: doc},
		byRequestNo:  map[string]domain.Document{},
		markVoidedOK: true, restoreOK: true, order: seq,
	}
	ops := &voidOps{
		byID: map[int64]domain.Operation{voidOpID: {
			ID: voidOpID, DocumentID: voidDocID, AdjustmentID: &voidAdjIDVar,
			OperationType: codemeta.InvoiceOperationTypeVoid.Value,
			Status:        codemeta.InvoiceOperationStatusSending.Value,
			MaxAttempts:   13,
		}},
		byDoc: map[int64][]domain.Operation{}, claimOK: true, order: seq,
	}
	corrs := &voidCorrs{open: map[int64]domain.CorrectionRequest{}, rejectOK: true, order: seq}
	adjs := &voidAdjs{adj: domain.Adjustment{
		ID: voidAdjID, DocumentID: voidDocID,
		AdjustmentType: codemeta.InvoiceAdjustmentTypeVoid.Value,
		Status:         codemeta.InvoiceAdjustmentStatusPending.Value,
		TriggerKind:    codemeta.InvoiceAdjustmentTriggerBuyerCorrection.Value,
	}}
	prov := &voidProvider{}
	outbox := &fakeOutbox{}
	uc := NewVoiding(directTx{}, docs, ops, corrs,
		&fakeAccountRepo{account: domain.ProviderAccount{ID: 42}, taxID: "12345678", appKey: "k"},
		&fakeAudit{}, prov,
		outbox,
		&fakeIssuerRepo{issuer: domain.Issuer{ID: 700001, IssuerRefID: 2636840881}},
		adjs,
		IssuanceConfig{MaxAttempts: 13, BaseBackoff: 30 * time.Second, MaxBackoff: 30 * time.Minute,
			IssueLease: 120 * time.Second, RecheckBase: 30 * time.Second},
		nil,
	).WithClock(func() time.Time { return testNow })
	return &voidHarness{uc: uc, adjs: adjs, docs: docs, ops: ops, corrs: corrs, prov: prov, outbox: outbox, calls: seq}
}

func TestSubmitVoid_AcceptedGoesToWaitingConfirmationNotVoided(t *testing.T) {
	h := newVoidHarness(t)

	if err := h.uc.SubmitVoid(context.Background(), voidOpID); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := h.prov.sentTo; len(got) != 1 || got[0] != voidInvNo {
		t.Fatalf("送出的發票號碼 = %v, want [%s]", got, voidInvNo)
	}
	if h.ops.waitCalls != 1 {
		t.Errorf("WAITING_CONFIRMATION 寫了 %d 次, want 1", h.ops.waitCalls)
	}
	if h.docs.voidedCalls != 0 {
		t.Error("受理當下就把 document 寫成 VOIDED —— 那會讓 R10 在原票還沒作廢時開出新票")
	}
}

func TestSubmitVoid_RejectedRestoresDocumentAndRejectsCorrection(t *testing.T) {
	h := newVoidHarness(t)
	h.corrs.open[voidDocID] = domain.CorrectionRequest{
		ID: 8001, Status: codemeta.InvoiceCorrectionStatusVoidReissueInProgress.Value}
	h.prov.voidErr = &amego.APIError{Code: "3050141", Msg: "已存在折讓單", Class: amego.ClassPermanent}

	if err := h.uc.SubmitVoid(context.Background(), voidOpID); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if h.ops.failCalls != 1 {
		t.Errorf("operation 沒進 FAILED_PERMANENT")
	}
	if h.docs.restoreCalls != 1 {
		t.Fatalf("document 沒有從 VOIDING 回到 ISSUED —— 它會永遠停在 VOIDING（無掃描器）")
	}
	if len(h.corrs.rejected) != 1 {
		t.Fatalf("correction 沒被拒絕，買家會一直看到「處理中」")
	}
	if got := h.corrs.rejected[0].ReasonCode; got != codemeta.InvoiceCorrectionRejectReasonAllowanceExists.Value {
		t.Errorf("reject_reason_code = %q, want ALLOWANCE_EXISTS（3050141）", got)
	}
}

func TestSubmitVoid_RejectedMapsPastVoidDeadline(t *testing.T) {
	h := newVoidHarness(t)
	h.corrs.open[voidDocID] = domain.CorrectionRequest{ID: 8001}
	h.prov.voidErr = &amego.APIError{Code: "3050126", Msg: "已超過修改期限", Class: amego.ClassPermanent}

	if err := h.uc.SubmitVoid(context.Background(), voidOpID); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := h.corrs.rejected[0].ReasonCode; got != codemeta.InvoiceCorrectionRejectReasonPastVoidDeadline.Value {
		t.Errorf("reject_reason_code = %q, want PAST_VOID_DEADLINE（3050126）", got)
	}
}

func TestSubmitVoid_InProgressCodeRetriesNotRejects(t *testing.T) {
	h := newVoidHarness(t)
	h.corrs.open[voidDocID] = domain.CorrectionRequest{ID: 8001}
	h.prov.voidErr = &amego.APIError{Code: "3050121", Msg: "開立中", Class: amego.ClassRetryable}

	if err := h.uc.SubmitVoid(context.Background(), voidOpID); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(h.corrs.rejected) != 0 {
		t.Fatal("3050121 被當成拒絕 —— 買家會在還能作廢時被擋掉")
	}
	if h.docs.restoreCalls != 0 {
		t.Error("重試中不該把 document 還原成 ISSUED（下一輪 claim 的述詞含 SENDING）")
	}
}

func TestSubmitVoid_RejectedCancelsPendingReissue(t *testing.T) {
	h := newVoidHarness(t)
	h.corrs.open[voidDocID] = domain.CorrectionRequest{ID: 8001}
	reissueNo := domain.ProviderRequestNoForOrder(voidOrder, 1, 2)
	h.docs.byRequestNo[reissueNo] = domain.Document{
		ID: 5002, Status: codemeta.InvoiceDocumentStatusPending.Value}
	h.ops.byDoc[5002] = []domain.Operation{{
		ID: 6002, DocumentID: 5002,
		OperationType: codemeta.InvoiceOperationTypeReissue.Value,
		Status:        codemeta.InvoiceOperationStatusCreated.Value,
	}}
	h.prov.voidErr = &amego.APIError{Code: "3050141", Class: amego.ClassPermanent}

	if err := h.uc.SubmitVoid(context.Background(), voidOpID); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(h.docs.cancelCalls) != 1 || h.docs.cancelCalls[0] != 5002 {
		t.Errorf("重開票沒被取消：%v", h.docs.cancelCalls)
	}
	if len(h.ops.cancelCalls) != 1 || h.ops.cancelCalls[0] != 6002 {
		t.Errorf("REISSUE operation 沒被取消：%v", h.ops.cancelCalls)
	}
}

func TestConfirmVoid_StillPendingReschedules(t *testing.T) {
	h := newVoidHarness(t)
	h.prov.detail = &amego.InvoiceDetail{InvoiceNumber: voidInvNo, InvoiceType: "C0401"}

	if err := h.uc.ConfirmVoid(context.Background(), h.ops.enterRecheckLane(voidOpID)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if h.docs.voidedCalls != 0 {
		t.Fatal("C0401 就寫 VOIDED —— 那是把「動作受理」當成「憑證已作廢」")
	}
	if h.ops.waitCalls != 1 {
		t.Errorf("沒有排回重查迴圈（waitCalls=%d）", h.ops.waitCalls)
	}
}

func TestConfirmVoid_EmitsVoidedEvent(t *testing.T) {
	h := newVoidHarness(t)
	h.prov.detail = &amego.InvoiceDetail{InvoiceNumber: voidInvNo, InvoiceType: "C0501"}

	if err := h.uc.ConfirmVoid(context.Background(), h.ops.enterRecheckLane(voidOpID)); err != nil {
		t.Fatalf("ConfirmVoid: %v", err)
	}
	if len(h.outbox.inserted) != 1 {
		t.Fatalf("outbox 應恰有一列 invoice.voided，實得 %d —— 少了它，買家手上那張憑證"+
			"失效了卻沒有任何人告訴他", len(h.outbox.inserted))
	}
	ev := h.outbox.inserted[0]
	if ev.RoutingKey != pkgmq.RoutingKeyInvoiceVoided ||
		ev.EventType != string(pkgmq.EventTypeInvoiceVoided) ||
		ev.Exchange != pkgmq.ExchangeInvoice {
		t.Fatalf("routing key／event_type／exchange = %q／%q／%q",
			ev.RoutingKey, ev.EventType, ev.Exchange)
	}
	if !containsBytes(ev.Payload, `"store_id":"2636840881"`) {
		t.Errorf("store_id 不是 issuer_ref_id：%s", ev.Payload)
	}
	if containsBytes(ev.Payload, `"store_id":"700001"`) {
		t.Error("store_id 取到 issuer PK 了")
	}
	if !containsBytes(ev.Payload, `"voided_invoice_no":"`+voidInvNo+`"`) {
		t.Errorf("voided_invoice_no 不是被作廢的那個號碼：%s", ev.Payload)
	}
}

func TestConfirmVoid_StillPendingEmitsNothing(t *testing.T) {
	h := newVoidHarness(t)
	h.prov.detail = &amego.InvoiceDetail{InvoiceNumber: voidInvNo, InvoiceType: "C0401"}

	if err := h.uc.ConfirmVoid(context.Background(), h.ops.enterRecheckLane(voidOpID)); err != nil {
		t.Fatalf("ConfirmVoid: %v", err)
	}
	if len(h.outbox.inserted) != 0 {
		t.Fatalf("憑證還沒作廢就發了 invoice.voided：%v —— 買家會收到一封說明"+
			"還沒發生的事的通知", h.outbox.inserted)
	}
}

func TestConfirmVoid_ConfirmedMarksVoidedAndPromotesReissue(t *testing.T) {
	h := newVoidHarness(t)
	h.prov.detail = &amego.InvoiceDetail{InvoiceNumber: voidInvNo, InvoiceType: "C0501"}
	reissueNo := domain.ProviderRequestNoForOrder(voidOrder, 1, 2)
	h.docs.byRequestNo[reissueNo] = domain.Document{ID: 5002}
	h.ops.byDoc[5002] = []domain.Operation{{
		ID: 6002, DocumentID: 5002,
		OperationType: codemeta.InvoiceOperationTypeReissue.Value,
		Status:        codemeta.InvoiceOperationStatusCreated.Value,
	}}

	if err := h.uc.ConfirmVoid(context.Background(), h.ops.enterRecheckLane(voidOpID)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if h.docs.voidedCalls != 1 {
		t.Fatalf("document 沒進 VOIDED")
	}
	if len(h.ops.promoted) != 1 || h.ops.promoted[0] != 6002 {
		t.Fatalf("REISSUE operation 沒被推進：%v —— 新票永遠不會開", h.ops.promoted)
	}
	if h.ops.promoteTo != codemeta.InvoiceOperationStatusReady.Value {
		t.Errorf("推到 %q, want READY", h.ops.promoteTo)
	}
}

func TestConfirmVoid_NoReissueIsNotAnError(t *testing.T) {
	h := newVoidHarness(t)
	h.prov.detail = &amego.InvoiceDetail{InvoiceNumber: voidInvNo, InvoiceType: "C0501"}

	if err := h.uc.ConfirmVoid(context.Background(), h.ops.enterRecheckLane(voidOpID)); err != nil {
		t.Fatalf("退款折讓路徑沒有重開票，不該報錯：%v", err)
	}
	if len(h.ops.promoted) != 0 {
		t.Errorf("不該推進任何 operation：%v", h.ops.promoted)
	}
}

func (f *voidOps) UpdateAttempt(_ context.Context, _ int64, attempt int32, _ time.Time, _ *string, _ time.Time) error {
	f.attempts = append(f.attempts, attempt)
	*f.order = append(*f.order, "op_update_attempt")
	return nil
}

func (f *voidOps) MarkRetryExhausted(_ context.Context, _ int64, _ string, _ time.Time) (bool, error) {
	f.exhaustCalls++
	*f.order = append(*f.order, "op_retry_exhausted")
	return true, nil
}

func TestSubmitVoid_AlreadyCancelledMapsProviderStateConflict(t *testing.T) {
	h := newVoidHarness(t)
	h.corrs.open[voidDocID] = domain.CorrectionRequest{ID: 8001}
	h.prov.voidErr = &amego.APIError{Code: "3050123", Msg: "指定發票號碼 已存在註銷", Class: amego.ClassManual}

	if err := h.uc.SubmitVoid(context.Background(), voidOpID); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(h.corrs.rejected) != 1 {
		t.Fatalf("3050123 沒有落成 R05 的自動終局，correction 會停在進行中")
	}
	got := h.corrs.rejected[0].ReasonCode
	if got == codemeta.InvoiceCorrectionRejectReasonAlreadyReported.Value {
		t.Fatal("3050123 對映回 ALREADY_REPORTED —— 那是 DEC-20260831-234750 推翻的舊對映；" +
			"買家會讀到「發票已申報」而實際原因是「已存在註銷」")
	}
	if got != codemeta.InvoiceCorrectionRejectReasonProviderStateConflict.Value {
		t.Errorf("reject_reason_code = %q, want PROVIDER_STATE_CONFLICT", got)
	}
}

func TestVoidRejectReasonOf_NeverMapsToAlreadyReported(t *testing.T) {
	for _, code := range []string{"3050121", "3050122", "3050123", "3050125", "3050126", "3050131", "3050141", "9999999"} {
		if got := voidRejectReasonOf(code); got == codemeta.InvoiceCorrectionRejectReasonAlreadyReported.Value {
			t.Errorf("f0501 的 %s 對映到 ALREADY_REPORTED —— 該理由碼只能由 R02 預檢寫入", code)
		}
	}
}

func (f *voidOps) MarkRecheckUnresolved(_ context.Context, in domain.MarkRecheckResult) (bool, error) {
	f.unresolved = append(f.unresolved, in.NextStatus)
	*f.order = append(*f.order, "op_recheck_unresolved")
	return true, nil
}

func TestConfirmVoid_GivesUpAfterWindow(t *testing.T) {
	h := newVoidHarness(t)
	h.prov.detail = &amego.InvoiceDetail{InvoiceNumber: voidInvNo, InvoiceType: "C0401"}
	old := testNow.Add(-25 * time.Hour)
	op := h.ops.byID[voidOpID]
	op.UnknownSince = &old
	h.ops.byID[voidOpID] = op

	if err := h.uc.ConfirmVoid(context.Background(), op); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(h.ops.unresolved) != 1 {
		t.Fatalf("超過 24h 仍在無界重查（unresolved=%v）", h.ops.unresolved)
	}
	if h.ops.unresolved[0] != codemeta.InvoiceOperationStatusFailedUnknown.Value {
		t.Errorf("落點 = %q, want FAILED_UNKNOWN", h.ops.unresolved[0])
	}
	if h.docs.restoreCalls != 0 {
		t.Error("結果未明卻把 document 還原成 ISSUED —— 那是在宣稱一件我方並不知道的事")
	}
	if h.docs.voidedCalls != 0 {
		t.Error("結果未明卻把 document 寫成 VOIDED")
	}
}

func TestConfirmVoid_WithinWindowKeepsWaiting(t *testing.T) {
	h := newVoidHarness(t)
	h.prov.detail = &amego.InvoiceDetail{InvoiceNumber: voidInvNo, InvoiceType: "C0401"}
	recent := testNow.Add(-2 * time.Hour)
	op := h.ops.byID[voidOpID]
	op.UnknownSince = &recent
	h.ops.byID[voidOpID] = op

	if err := h.uc.ConfirmVoid(context.Background(), op); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(h.ops.unresolved) != 0 {
		t.Fatalf("才 2 小時就放棄了 —— AMEGO 的 wait[] 佇列本來就會花時間")
	}
	if h.ops.waitCalls != 1 {
		t.Errorf("沒有排回重查迴圈（waitCalls=%d）", h.ops.waitCalls)
	}
}

func TestVoidAxis_AdvancesAdjustmentAlongsideOperation(t *testing.T) {
	t.Run("claim ⇒ SENDING", func(t *testing.T) {
		h := newVoidHarness(t)
		ok, err := h.uc.ClaimForVoidAt(context.Background(), voidOpID, testNow, testNow.Add(time.Minute))
		if err != nil || !ok {
			t.Fatalf("ClaimForVoidAt: ok=%v err=%v", ok, err)
		}
		if got := h.adjs.steps; len(got) != 1 || got[0] != "SENDING" {
			t.Errorf("adjustment 走到 %v，want [SENDING] —— "+
				"claim 了卻不推進 adjustment，它會永遠停在 PENDING", got)
		}
	})

	t.Run("f0501 受理 ⇒ WAITING_CONFIRMATION", func(t *testing.T) {
		h := newVoidHarness(t)
		if err := h.uc.SubmitVoid(context.Background(), voidOpID); err != nil {
			t.Fatalf("SubmitVoid: %v", err)
		}
		if got := h.adjs.steps; len(got) != 1 || got[0] != "WAITING_CONFIRMATION" {
			t.Errorf("adjustment 走到 %v，want [WAITING_CONFIRMATION] —— "+
				"f0501 回 code:0 只代表受理，作廢是非同步的", got)
		}
	})

	t.Run("被拒 ⇒ FAILED_PERMANENT ＋ 理由碼", func(t *testing.T) {
		h := newVoidHarness(t)
		h.prov.voidErr = &amego.APIError{Code: "3050141", Class: amego.ClassPermanent, KnownCode: true}

		if err := h.uc.SubmitVoid(context.Background(), voidOpID); err != nil {
			t.Fatalf("SubmitVoid: %v", err)
		}
		if got := h.adjs.steps; len(got) != 1 || got[0] != "FAILED_PERMANENT" {
			t.Fatalf("adjustment 走到 %v，want [FAILED_PERMANENT]", got)
		}
		if len(h.adjs.reasons) != 1 || h.adjs.reasons[0] == "" {
			t.Errorf("理由碼 = %v，不得為空 —— chk_invadj_blocked_reason 會當場 23514",
				h.adjs.reasons)
		}
	})
}

func TestVoidAxis_AdjustmentNoRowsIsNotAnError(t *testing.T) {
	h := newVoidHarness(t)
	h.adjs.markFail = true

	ok, err := h.uc.ClaimForVoidAt(context.Background(), voidOpID, testNow, testNow.Add(time.Minute))
	if err != nil {
		t.Fatalf("adjustment rows=0 讓 claim 失敗了：%v —— 一批歷史列會讓作廢全面卡住", err)
	}
	if !ok {
		t.Fatal("claim 回 false —— rows=0 不該影響 operation 的搶佔結果")
	}
}

func TestConfirmVoid_SupersededDocumentSettlesInsteadOfLooping(t *testing.T) {
	h := newVoidHarness(t)
	doc := h.docs.byID[voidDocID]
	doc.Status = codemeta.InvoiceDocumentStatusSuperseded.Value
	h.docs.byID[voidDocID] = doc
	h.docs.markVoidedOK = false
	h.prov.detail = &amego.InvoiceDetail{InvoiceNumber: voidInvNo, InvoiceType: "C0501"}

	if err := h.uc.ConfirmVoid(context.Background(), h.ops.enterRecheckLane(voidOpID)); err != nil {
		t.Fatalf("SUPERSEDED 的 document 讓 ConfirmVoid 回錯 ⇒ INV.rc 會永遠重試："+
			"%v", err)
	}
	if h.ops.settledCalls() != 1 {
		t.Errorf("operation 沒有被收尾（done=%d recheckDone=%d）⇒ 它會留在 PROVIDER_STATUS_RECHECK",
			h.ops.doneCalls, h.ops.recheckDoneCalls)
	}
	if len(h.adjs.steps) == 0 || h.adjs.steps[len(h.adjs.steps)-1] != "COMPLETED" {
		t.Errorf("adjustment 沒有到終點，steps=%v", h.adjs.steps)
	}
	if len(h.outbox.inserted) != 0 {
		t.Errorf("重發了 %d 筆 invoice.voided —— document 早就過了那一格，"+
			"當初那個事務就發過了", len(h.outbox.inserted))
	}
}

func TestConfirmVoid_AlreadyVoidedStillSettlesOperation(t *testing.T) {
	h := newVoidHarness(t)
	doc := h.docs.byID[voidDocID]
	doc.Status = codemeta.InvoiceDocumentStatusVoided.Value
	h.docs.byID[voidDocID] = doc

	if err := h.uc.ConfirmVoid(context.Background(), h.ops.enterRecheckLane(voidOpID)); err != nil {
		t.Fatalf("ConfirmVoid: %v", err)
	}
	if h.ops.settledCalls() != 1 {
		t.Fatalf("document 已 VOIDED 的重投分支沒有收尾 operation（done=%d recheckDone=%d）"+
			"⇒ 這一列會永遠留在 INV.rc 的候選集合裡被每 60 秒 claim 一次",
			h.ops.doneCalls, h.ops.recheckDoneCalls)
	}
	if got := h.ops.byID[voidOpID].Status; got != codemeta.InvoiceOperationStatusSucceeded.Value {
		t.Errorf("operation status = %q，want SUCCEEDED", got)
	}
	if len(h.prov.queried) != 0 {
		t.Errorf("重投分支打了 %d 次 AMEGO（%v）—— document 已 VOIDED，沒有東西需要再查",
			len(h.prov.queried), h.prov.queried)
	}
	if len(h.outbox.inserted) != 0 {
		t.Errorf("重發了 %d 筆 invoice.voided —— 當初推進 VOIDED 的那個事務就發過了",
			len(h.outbox.inserted))
	}
}

func TestConfirmVoid_UnexpectedStatusStillErrorsOnZeroRows(t *testing.T) {
	h := newVoidHarness(t)
	doc := h.docs.byID[voidDocID]
	doc.Status = codemeta.InvoiceDocumentStatusIssued.Value
	h.docs.byID[voidDocID] = doc
	h.docs.markVoidedOK = false
	h.prov.detail = &amego.InvoiceDetail{InvoiceNumber: voidInvNo, InvoiceType: "C0501"}

	if err := h.uc.ConfirmVoid(context.Background(), h.ops.enterRecheckLane(voidOpID)); err == nil {
		t.Fatal("document 在非預期狀態下 rows=0 卻沒有報錯 —— " +
			"那等於把 MarkVoided 的 allowed-from 檢查整個關掉")
	}
	if h.ops.settledCalls() != 0 {
		t.Errorf("非預期狀態卻把 operation 收尾了（done=%d recheckDone=%d）",
			h.ops.doneCalls, h.ops.recheckDoneCalls)
	}
}

func TestConfirmVoid_GiveUpAlsoAdvancesAdjustment(t *testing.T) {
	h := newVoidHarness(t)
	h.prov.detail = &amego.InvoiceDetail{InvoiceNumber: voidInvNo, InvoiceType: "C0401"}
	old := testNow.Add(-25 * time.Hour)
	op := h.ops.byID[voidOpID]
	op.UnknownSince = &old
	h.ops.byID[voidOpID] = op

	if err := h.uc.ConfirmVoid(context.Background(), op); err != nil {
		t.Fatalf("ConfirmVoid: %v", err)
	}
	found := false
	for _, s := range h.adjs.steps {
		if s == "FAILED_UNKNOWN" {
			found = true
		}
	}
	if !found {
		t.Errorf("operation 放棄了，adjustment 卻沒跟著走（steps=%v）——"+
			"它會永遠停在 WAITING_CONFIRMATION，而 stuck 指標看不到那一格", h.adjs.steps)
	}
}
