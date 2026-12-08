package usecase

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"

	"github.com/Will413028/hawkr/invoice-service/internal/client/amego"
	"go.uber.org/zap"

	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

type corrOps struct {
	domain.OperationRepository
	holdOK         bool
	holdErr        error
	holdCalls      int
	releaseOK      bool
	releaseErr     error
	releaseCall    int
	createCalls    int
	gotHoldID      int64
	promoteCalls   int
	promoteOK      bool
	gotPromoteID   int64
	gotPromoteTo   string
	gotOpCreatedID int64
	gotPromoteType string
	opTypeByID     map[int64]string
	keyByType      map[string]string
	gotOpKey       string
	gotOpType      string
	order          *[]string

	voidGateHeld bool
	byKey        map[string]domain.Operation
}

func (f *corrOps) GetByKey(_ context.Context, key string) (domain.Operation, error) {
	op, ok := f.byKey[key]
	if !ok {
		return domain.Operation{}, errors.New("fake: operation_key not found")
	}
	return op, nil
}

func (f *corrOps) Hold(_ context.Context, id int64, _, _ time.Time) (bool, error) {
	f.holdCalls++
	f.gotHoldID = id
	*f.order = append(*f.order, "hold")
	return f.holdOK, f.holdErr
}

func (f *corrOps) Create(_ context.Context, in domain.NewOperation) (domain.Operation, bool, error) {
	f.createCalls++
	f.gotOpKey = in.OperationKey
	f.gotOpCreatedID = in.ID
	if f.opTypeByID == nil {
		f.opTypeByID = map[int64]string{}
	}
	f.opTypeByID[in.ID] = in.OperationType
	if f.keyByType == nil {
		f.keyByType = map[string]string{}
	}
	f.keyByType[in.OperationType] = in.OperationKey
	f.gotOpType = in.OperationType
	*f.order = append(*f.order, "create_operation")
	if in.MaxAttempts < 1 {
		return domain.Operation{}, false,
			fmt.Errorf("fake: chk_invop_attempts violated: max_attempts=%d (must be >= 1)", in.MaxAttempts)
	}
	if in.OperationKey == "" {
		return domain.Operation{}, false, errors.New("fake: operation_key must not be empty")
	}
	if f.byKey == nil {
		f.byKey = map[string]domain.Operation{}
	}
	if f.voidGateHeld && in.OperationType == codemeta.InvoiceOperationTypeVoid.Value {
		return domain.Operation{}, false, nil
	}
	op := domain.Operation{ID: in.ID}
	f.byKey[in.OperationKey] = op
	return op, true, nil
}

func (f *corrOps) Promote(_ context.Context, id int64, next string, _, _ time.Time) (bool, error) {
	f.promoteCalls++
	f.gotPromoteID, f.gotPromoteTo = id, next
	f.gotPromoteType = f.opTypeByID[id]
	*f.order = append(*f.order, "promote_operation")
	if next != codemeta.InvoiceOperationStatusReady.Value {
		return false, fmt.Errorf("fake: void operation must be promoted to READY, got %q", next)
	}
	return f.promoteOK, nil
}

func (f *corrOps) ReleaseHold(_ context.Context, _ int64, _ time.Time) (bool, error) {
	f.releaseCall++
	*f.order = append(*f.order, "release")
	return f.releaseOK, f.releaseErr
}

type corrDocs struct {
	domain.DocumentRepository
	reviseOK           bool
	reviseErr          error
	deleteCall         int
	insertCall         int
	reviseCall         int
	lockCalls          int
	gotRevise          domain.ReviseDocumentSnapshot
	gotLines           []domain.NewDocumentLine
	lockErr            error
	docSnapshotVersion int32
	order              *[]string

	orig             domain.Document
	createdDoc       domain.NewDocument
	createCalls      int
	createInserted   bool
	insertLineDocIDs []int64
}

func (f *corrDocs) LockForCorrection(context.Context, int64) (domain.Document, error) {
	f.lockCalls++
	*f.order = append(*f.order, "lock_document")
	return domain.Document{ID: 2002, SnapshotVersion: f.docSnapshotVersion}, f.lockErr
}

func (f *corrDocs) DeleteLines(context.Context, int64) (int64, error) {
	f.deleteCall++
	*f.order = append(*f.order, "delete_lines")
	return 0, nil
}

func (f *corrDocs) InsertLines(_ context.Context, documentID int64, lines []domain.NewDocumentLine, _ time.Time) error {
	f.insertCall++
	f.gotLines = lines
	f.insertLineDocIDs = append(f.insertLineDocIDs, documentID)
	*f.order = append(*f.order, "insert_lines")
	return nil
}

func (f *corrDocs) ReviseSnapshot(_ context.Context, in domain.ReviseDocumentSnapshot) (bool, error) {
	f.reviseCall++
	f.gotRevise = in
	*f.order = append(*f.order, "revise_doc")
	if err := assertDocumentCheckConstraints(in); err != nil {
		return false, err
	}
	return f.reviseOK, f.reviseErr
}

func assertDocumentCheckConstraints(in domain.ReviseDocumentSnapshot) error {
	if !reDocTaxIDShape.MatchString(in.RecipientTaxID) {
		return fmt.Errorf("corrDocs: 違反 chk_invdoc_taxid_shape（真實 DB 回 23514）：recipient_tax_id=%q", in.RecipientTaxID)
	}
	if in.DocumentKind == codemeta.InvoiceDocumentKindB2c.Value &&
		(in.TaxAmount != 0 || in.RecipientTaxID != domain.B2CBuyerIdentifier) {
		return fmt.Errorf("corrDocs: 違反 chk_invdoc_b2c（真實 DB 回 23514）："+
			"tax_amount=%d recipient_tax_id=%q", in.TaxAmount, in.RecipientTaxID)
	}
	if in.DocumentKind == codemeta.InvoiceDocumentKindB2b.Value && !reDocB2BTaxID.MatchString(in.RecipientTaxID) {
		return fmt.Errorf("corrDocs: 違反 chk_invdoc_b2b（真實 DB 回 23514）：recipient_tax_id=%q", in.RecipientTaxID)
	}
	if in.TotalAmount != in.SalesAmount+in.FreeTaxSalesAmount+in.ZeroTaxSalesAmount+in.TaxAmount {
		return fmt.Errorf("corrDocs: 違反 chk_invdoc_total（真實 DB 回 23514）："+
			"total=%d sales=%d free=%d zero=%d tax=%d",
			in.TotalAmount, in.SalesAmount, in.FreeTaxSalesAmount, in.ZeroTaxSalesAmount, in.TaxAmount)
	}
	if in.SalesAmount < 0 || in.FreeTaxSalesAmount < 0 || in.ZeroTaxSalesAmount < 0 ||
		in.TaxAmount < 0 || in.TotalAmount < 0 {
		return fmt.Errorf("corrDocs: 違反 chk_invdoc_amounts_nonneg（真實 DB 回 23514）：%+v", in)
	}
	return nil
}

var (
	reDocTaxIDShape = regexp.MustCompile(`^([0-9]{8}|0000000000)$`)
	reDocB2BTaxID   = regexp.MustCompile(`^[0-9]{8}$`)
)

type corrReqs struct {
	domain.CorrectionRequestRepository
	rejectOK           bool
	markOK             bool
	gotReason          string
	rejectCalls        int
	markCalls          int
	startVoidCalls     int
	startVoidOK        bool
	gotVoidAdjID       int64
	insertCalls        int
	insertCreated      bool
	gotExpectedVersion int32
	order              *[]string
}

func (f *corrReqs) Insert(_ context.Context, in domain.NewCorrectionRequest) (domain.CorrectionRequest, bool, error) {
	f.insertCalls++
	f.gotExpectedVersion = in.ExpectedSnapshotVersion
	*f.order = append(*f.order, "insert_correction")
	return domain.CorrectionRequest{ID: in.ID}, f.insertCreated, nil
}

func (f *corrReqs) Reject(_ context.Context, in domain.RejectCorrection) (bool, error) {
	f.rejectCalls++
	f.gotReason = in.ReasonCode
	*f.order = append(*f.order, "reject")
	return f.rejectOK, nil
}

func (f *corrReqs) StartVoidReissue(_ context.Context, _, adjustmentID int64, _ time.Time) (bool, error) {
	f.startVoidCalls++
	f.gotVoidAdjID = adjustmentID
	*f.order = append(*f.order, "start_void_reissue")
	return f.startVoidOK, nil
}

func (f *corrReqs) MarkUpdatedBeforeIssue(context.Context, int64, time.Time) (bool, error) {
	f.markCalls++
	*f.order = append(*f.order, "mark")
	return f.markOK, nil
}

type corrAdjs struct {
	domain.AdjustmentRepository
	created    bool
	existingID int64
	calls      int
	gotType    string
	gotStatus  string
	listed     []domain.Adjustment
	order      *[]string
}

func (f *corrAdjs) Insert(_ context.Context, in domain.NewAdjustment) (domain.Adjustment, bool, error) {
	f.calls++
	f.gotType, f.gotStatus = in.AdjustmentType, in.Status
	*f.order = append(*f.order, "insert_adjustment")
	if !f.created {
		return domain.Adjustment{ID: f.existingID}, false, nil
	}
	return domain.Adjustment{ID: in.ID}, true, nil
}

type corrOrders struct {
	version int64
	err     error
	calls   int
	order   *[]string
	got     domain.ReviseSnapshotInput
}

func (f *corrOrders) ReviseOrderInvoiceSnapshot(_ context.Context, in domain.ReviseSnapshotInput) (int64, error) {
	f.calls++
	f.got = in
	*f.order = append(*f.order, "grpc_revise")
	if _, ok := codemeta.InvoiceDocumentKindFromValue(in.InvoiceKind); !ok {
		return 0, fmt.Errorf("corrOrders: order-service 對 invoiceKind 走 "+
			"CodeMetaValidator.requireValidValue（必填＋值域），實得 %q ⇒ 真實環境回 400", in.InvoiceKind)
	}
	if _, ok := codemeta.InvoiceCarrierSelectionModeFromValue(in.CarrierSelectionMode); !ok {
		return 0, fmt.Errorf("corrOrders: order-service 對 carrierSelectionMode 走 "+
			"CodeMetaValidator.requireValidValue，實得 %q ⇒ 真實環境回 400", in.CarrierSelectionMode)
	}
	return f.version, f.err
}

type corrHarness struct {
	uc     *Correction
	ops    *corrOps
	docs   *corrDocs
	reqs   *corrReqs
	orders *corrOrders
	adjs   *corrAdjs
	calls  *[]string
	audit  *fakeAudit
}

func newCorrHarness(t *testing.T) *corrHarness {
	t.Helper()
	seq := &[]string{}
	ops := &corrOps{holdOK: true, releaseOK: true, promoteOK: true, order: seq}
	docs := &corrDocs{reviseOK: true, docSnapshotVersion: 1, order: seq, createInserted: true}
	reqs := &corrReqs{rejectOK: true, markOK: true, startVoidOK: true, insertCreated: true, order: seq}
	orders := &corrOrders{version: 2, order: seq}
	adjs := &corrAdjs{created: true, order: seq}
	at := time.Date(2026, 8, 31, 12, 0, 0, 0, time.UTC)
	audit := &fakeAudit{}
	return &corrHarness{
		uc: NewCorrection(directTx{}, reqs, ops, docs, adjs, orders, audit, zap.NewNop(),
			func() time.Time { return at }, func() int64 { return 9001 }, 5),
		ops: ops, docs: docs, reqs: reqs, orders: orders, adjs: adjs, calls: seq, audit: audit,
	}
}

func issuedFacts() CorrectionFacts {
	return CorrectionFacts{
		DocumentStatus:  codemeta.InvoiceDocumentStatusIssued.Value,
		TrackSufficient: true, CarrierValid: true, WithinVoidDeadline: true,
		NoExistingAllowance: true, ProviderAvailable: true,
	}
}

func pendingFacts() CorrectionFacts {
	f := issuedFacts()
	f.DocumentStatus = codemeta.InvoiceDocumentStatusPending.Value
	f.OperationOpen = true
	return f
}

func execInput(f CorrectionFacts) ExecuteCorrectionInput {
	return ExecuteCorrectionInput{
		CorrectionID: 1001, DocumentID: 2002, DocumentVersion: 3, OperationID: 3003,
		OrderNo: "O20260831001", ExpectedSnapshotVersion: 1, Facts: f,
		OrderRevision: domain.ReviseSnapshotInput{
			OrderNo:                 "O20260831001",
			ExpectedSnapshotVersion: 1,
			InvoiceKind:             codemeta.InvoiceDocumentKindB2b.Value,
			CarrierSelectionMode:    codemeta.InvoiceCarrierSelectionModeNone.Value,
			BuyerTaxID:              "12345678",
			BuyerTitle:              "整合測試股份有限公司",
			IdempotencyKey:          "correction-1001",
		},
		Revised: domain.ReviseDocumentSnapshot{
			RecipientType:  codemeta.InvoiceRecipientTypeBuyer.Value,
			RecipientName:  "整合測試股份有限公司",
			RecipientTaxID: "12345678",
			DocumentKind:   codemeta.InvoiceDocumentKindB2b.Value,
			SalesAmount:    1000, TaxAmount: 50, TotalAmount: 1050,
		},
		RevisedLines: []domain.NewDocumentLine{{
			LineSeq: 1, LineType: codemeta.InvoiceLineTypeProduct.Value,
			Description: "測試商品", Quantity: 1, UnitPrice: 1050, NetAmount: 1050,
			TaxCategory: 1, TaxRateBps: 500, AllowanceableBase: 1050,
		}},
	}
}

func TestCorrectionExecute_R03_OrderAndTransactionBoundary(t *testing.T) {
	h := newCorrHarness(t)

	got, err := h.uc.Execute(context.Background(), execInput(pendingFacts()))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Route != RouteUpdateBeforeIssue || got.NewSnapshotVersion != 2 {
		t.Fatalf("result = %+v, want R03 ＋ version 2", got)
	}

	want := []string{"hold", "grpc_revise", "delete_lines", "insert_lines", "revise_doc", "release", "mark"}
	if len(*h.calls) != len(want) {
		t.Fatalf("呼叫序列 = %v, want %v", *h.calls, want)
	}
	for i := range want {
		if (*h.calls)[i] != want[i] {
			t.Fatalf("呼叫序列 = %v, want %v（第 %d 步不同）", *h.calls, want, i)
		}
	}

	if (*h.calls)[0] != "hold" || (*h.calls)[1] != "grpc_revise" {
		t.Error("Hold 必須在跨服務呼叫之前——反了就是「對方已用舊內容開票，我們才改快照」")
	}
	if h.orders.calls != 1 {
		t.Errorf("gRPC 呼叫 %d 次, want 1（版本號的唯一來源）", h.orders.calls)
	}
}

func TestCorrectionExecute_HoldLostIsExplicitNotRetry(t *testing.T) {
	h := newCorrHarness(t)
	h.ops.holdOK = false

	_, err := h.uc.Execute(context.Background(), execInput(pendingFacts()))
	if !errors.Is(err, ErrCorrectionSendInFlight) {
		t.Fatalf("error = %v, want ErrCorrectionSendInFlight（搶不到 HELD 且 document 尚未 ISSUED ⇒ 兩條邊都不成立）", err)
	}
	if h.orders.calls != 0 {
		t.Errorf("搶不到 HELD 就不該打 order-service（實得 %d 次）", h.orders.calls)
	}
	if h.docs.reviseCall != 0 || h.reqs.markCalls != 0 {
		t.Error("搶不到 HELD 不得有任何落地寫入")
	}
}

func TestCorrectionExecute_OrderFailureLeavesHoldToLease(t *testing.T) {
	h := newCorrHarness(t)
	h.orders.err = errors.New("amego peer down")

	if _, err := h.uc.Execute(context.Background(), execInput(pendingFacts())); err == nil {
		t.Fatal("order-service 失敗必須往上拋")
	}
	if h.ops.releaseCall != 0 {
		t.Errorf("不得主動放掉 HELD（實得 %d 次）——讓租約做它本來就要做的事", h.ops.releaseCall)
	}
	if h.docs.deleteCall != 0 {
		t.Error("跨服務失敗後不得動任何明細")
	}
}

func TestCorrectionExecute_DocumentDriftRollsBackEverything(t *testing.T) {
	h := newCorrHarness(t)
	h.docs.reviseOK = false

	if _, err := h.uc.Execute(context.Background(), execInput(pendingFacts())); err == nil {
		t.Fatal("document CAS rows=0 必須整筆失敗——放行會留下「明細換了但快照沒換」")
	}
	if h.reqs.markCalls != 0 {
		t.Error("document 沒改成功就不得把 correction 標成終態")
	}
}

func TestCorrectionExecute_R02RejectsWithRoutedReason(t *testing.T) {
	f := issuedFacts()
	f.AlreadyReported = true
	h := newCorrHarness(t)

	got, err := h.uc.Execute(context.Background(), execInput(f))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Route != RouteReject {
		t.Fatalf("Route = %v, want RouteReject", got.Route)
	}
	if got.RejectReason != codemeta.InvoiceCorrectionRejectReasonAlreadyReported.Value {
		t.Errorf("RejectReason = %q, want ALREADY_REPORTED（買家直接讀到這個碼）", got.RejectReason)
	}
	if h.ops.holdCalls != 0 || h.orders.calls != 0 {
		t.Error("婉拒路徑不得碰 operation 或 order-service")
	}
}

func TestCorrectionExecute_R04CreatesVoidAdjustmentThenOperation(t *testing.T) {
	h := newCorrHarness(t)

	got, err := h.uc.Execute(context.Background(), execInput(issuedFacts()))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Route != RouteVoidAndReissue {
		t.Fatalf("Route = %v, want RouteVoidAndReissue", got.Route)
	}

	want := []string{
		"insert_adjustment", "create_operation", "promote_operation",
		"create_reissue_document", "insert_lines", "create_operation",
		"start_void_reissue",
	}
	if len(*h.calls) != len(want) {
		t.Fatalf("呼叫序列 = %v, want %v", *h.calls, want)
	}
	for i := range want {
		if (*h.calls)[i] != want[i] {
			t.Fatalf("呼叫序列 = %v, want %v", *h.calls, want)
		}
	}
	if h.adjs.gotType != codemeta.InvoiceAdjustmentTypeVoid.Value {
		t.Errorf("adjustment type = %q, want VOID", h.adjs.gotType)
	}
	if got := h.ops.keyByType[codemeta.InvoiceOperationTypeVoid.Value]; got != "void:9001" {
		t.Errorf("VOID operation_key = %q, want void:9001（綁 adjustment 而非 document）", got)
	}
	if got := h.ops.keyByType[codemeta.InvoiceOperationTypeReissue.Value]; got == "" {
		t.Error("沒有 REISSUE operation ⇒ 作廢成功之後沒有東西會開新票")
	}
	if h.reqs.gotVoidAdjID != 9001 {
		t.Errorf("correction 指向的 adjustment = %d, want 9001（fk_invcorr_void）", h.reqs.gotVoidAdjID)
	}
	if h.ops.holdCalls != 0 || h.orders.calls != 0 {
		t.Error("R04 不得 Hold、也不得打 order-service")
	}
}

func TestCorrectionExecute_R04VoidSequenceGateHeldRollsBack(t *testing.T) {
	h := newCorrHarness(t)
	h.ops.voidGateHeld = true

	if _, err := h.uc.Execute(context.Background(), execInput(issuedFacts())); err == nil {
		t.Fatal("序列閘門被佔住卻回 nil —— correction 會進 VOID_REISSUE_IN_PROGRESS，" +
			"而那筆作廢沒有任何執行者：買家看到「處理中」，永遠不會有事情發生")
	}
	if h.ops.promoteCalls != 0 {
		t.Errorf("沒建成卻 promote 了 %d 次", h.ops.promoteCalls)
	}
	if h.reqs.gotVoidAdjID != 0 {
		t.Errorf("correction 已經指向 adjustment %d —— 那一步應該在 rollback 之內",
			h.reqs.gotVoidAdjID)
	}
}

func TestCorrectionExecute_R04ExistingAdjustmentSkipsOperation(t *testing.T) {
	h := newCorrHarness(t)
	h.adjs.created = false
	h.adjs.existingID = 7777

	got, err := h.uc.Execute(context.Background(), execInput(issuedFacts()))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Route != RouteVoidAndReissue {
		t.Fatalf("Route = %v, want RouteVoidAndReissue", got.Route)
	}
	if h.ops.createCalls != 0 {
		t.Fatalf("已有 VOID adjustment 時建了 %d 筆 operation ——那會送出第二次作廢",
			h.ops.createCalls)
	}
	if h.reqs.gotVoidAdjID != 7777 {
		t.Errorf("correction 應指向既有的 adjustment 7777，實得 %d", h.reqs.gotVoidAdjID)
	}
}

func submitInput(f CorrectionFacts) SubmitCorrectionInput {
	return SubmitCorrectionInput{
		DocumentID: 2002, BuyerID: 5005, ExpectedSnapshotVersion: 1,
		OperationID: 3003, OrderNo: "O20260831001", Facts: f,
		OrderRevision: domain.ReviseSnapshotInput{
			OrderNo:                 "O20260831001",
			ExpectedSnapshotVersion: 1,
			InvoiceKind:             codemeta.InvoiceDocumentKindB2c.Value,
			CarrierSelectionMode:    codemeta.InvoiceCarrierSelectionModeUseBuyerDefault.Value,
			IdempotencyKey:          "correction-2002",
		},
		Revised: domain.ReviseDocumentSnapshot{
			ExpectedVersion: 3,
			DocumentKind:    codemeta.InvoiceDocumentKindB2c.Value,
			RecipientTaxID:  domain.B2CBuyerIdentifier,
			SalesAmount:     1050, TotalAmount: 1050,
		},
	}
}

func TestCorrectionSubmit_R01ImmediatelyRunsBranch(t *testing.T) {
	h := newCorrHarness(t)

	got, err := h.uc.Submit(context.Background(), submitInput(pendingFacts()))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Route != RouteUpdateBeforeIssue {
		t.Fatalf("Route = %v, want R03（R01 之後必須立刻執行分支）", got.Route)
	}

	want := []string{"lock_document", "insert_correction", "hold", "grpc_revise",
		"delete_lines", "insert_lines", "revise_doc", "release", "mark"}
	for i := range want {
		if i >= len(*h.calls) || (*h.calls)[i] != want[i] {
			t.Fatalf("呼叫序列 = %v, want %v", *h.calls, want)
		}
	}
	if (*h.calls)[0] != "lock_document" {
		t.Error("LockForCorrection 必須在 Insert 之前")
	}
}

func TestCorrectionSubmit_StaleSnapshotRejectedBeforeInsert(t *testing.T) {
	h := newCorrHarness(t)
	h.docs.docSnapshotVersion = 5

	_, err := h.uc.Submit(context.Background(), submitInput(pendingFacts()))
	if !errors.Is(err, ErrCorrectionSnapshotStale) {
		t.Fatalf("error = %v, want ErrCorrectionSnapshotStale", err)
	}
	if h.reqs.insertCalls != 0 {
		t.Error("版本過期就不得建立——那會寫進一個過期的樂觀鎖基準，之後在跨服務那層才炸")
	}
}

func TestCorrectionSubmit_SequenceGateBlocksSecondRequest(t *testing.T) {
	h := newCorrHarness(t)
	h.reqs.insertCreated = false

	_, err := h.uc.Submit(context.Background(), submitInput(pendingFacts()))
	if !errors.Is(err, ErrCorrectionAlreadyInProgress) {
		t.Fatalf("error = %v, want ErrCorrectionAlreadyInProgress（呼叫端回 9351，不是重試）", err)
	}
	if h.ops.holdCalls != 0 {
		t.Error("閘門擋下後不得執行任何分支")
	}
}

type corrTracks struct {
	list  []amego.Track
	err   error
	calls int
}

func (f *corrTracks) ListTracks(context.Context, amego.Credential, int, int) ([]amego.Track, error) {
	f.calls++
	return f.list, f.err
}

func (f *corrAdjs) ListByDocument(context.Context, int64) ([]domain.Adjustment, error) {
	return f.listed, nil
}

func TestGatherCorrectionFacts_TrackProbeFailsClosed(t *testing.T) {
	h := newCorrHarness(t)
	period := "11504"
	doc := domain.Document{
		ID: 2002, Status: codemeta.InvoiceDocumentStatusIssued.Value, TaxPeriodCode: &period,
	}
	tracks := &corrTracks{err: errors.New("amego timeout")}

	got, err := h.uc.GatherCorrectionFacts(context.Background(), tracks, CorrectionFactsInput{
		Document: doc, ProviderStatus: codemeta.InvoiceProviderAccountStatusActive.Value,
	})
	if err != nil {
		t.Fatalf("探測失敗不該讓整段失敗（那會讓買家看到 500 而不是理由）：%v", err)
	}
	if got.TrackSufficient {
		t.Fatal("字軌探測失敗必須當成不足 —— 放行會先作廢再發現開不出來，而作廢不可逆")
	}
}

func TestGatherCorrectionFacts_PendingDocumentSkipsTrackProbe(t *testing.T) {
	h := newCorrHarness(t)
	period := "11504"
	doc := domain.Document{
		ID: 2002, Status: codemeta.InvoiceDocumentStatusPending.Value, TaxPeriodCode: &period,
	}
	tracks := &corrTracks{err: errors.New("should not be called")}

	got, err := h.uc.GatherCorrectionFacts(context.Background(), tracks, CorrectionFactsInput{
		Document: doc, OpenOperationID: 3003,
		ProviderStatus: codemeta.InvoiceProviderAccountStatusActive.Value,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if tracks.calls != 0 {
		t.Errorf("未開立時打了 %d 次 AMEGO，應為 0", tracks.calls)
	}
	if !got.OperationOpen {
		t.Error("OperationOpen 應由 OpenOperationID 推出")
	}
}

func TestGatherCorrectionFacts_NilPeriodFailsClosed(t *testing.T) {
	h := newCorrHarness(t)
	doc := domain.Document{ID: 2002, Status: codemeta.InvoiceDocumentStatusIssued.Value}
	tracks := &corrTracks{}

	got, err := h.uc.GatherCorrectionFacts(context.Background(), tracks, CorrectionFactsInput{
		Document: doc, ProviderStatus: codemeta.InvoiceProviderAccountStatusActive.Value,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !got.AlreadyReported || got.WithinVoidDeadline {
		t.Error("沒有期別時必須 fail-closed（當成已申報、已逾期限），不得放行走作廢")
	}
}

func TestGatherCorrectionFacts_ExistingAllowanceBlocksVoid(t *testing.T) {
	h := newCorrHarness(t)
	h.adjs.listed = []domain.Adjustment{
		{ID: 1, AdjustmentType: codemeta.InvoiceAdjustmentTypeAllowance.Value},
	}
	period := "11504"
	doc := domain.Document{
		ID: 2002, Status: codemeta.InvoiceDocumentStatusIssued.Value, TaxPeriodCode: &period,
	}

	got, err := h.uc.GatherCorrectionFacts(context.Background(), &corrTracks{}, CorrectionFactsInput{
		Document: doc, ProviderStatus: codemeta.InvoiceProviderAccountStatusActive.Value,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.NoExistingAllowance {
		t.Fatal("已有 ALLOWANCE 時 NoExistingAllowance 必須為 false")
	}
}

type intakeDocs struct {
	corrDocs
	doc   domain.Document
	lines []domain.DocumentLine
}

func (f *intakeDocs) GetForBuyer(context.Context, string, int64) (domain.Document, error) {
	return f.doc, nil
}

func (f *intakeDocs) ListOrderDocumentsForBuyer(context.Context, string, int64) ([]domain.Document, error) {
	superseded := f.doc
	superseded.ID = f.doc.ID - 1
	superseded.Status = codemeta.InvoiceDocumentStatusSuperseded.Value
	superseded.IssueAttemptSeq = f.doc.IssueAttemptSeq - 1
	supersededBy := f.doc.ID
	superseded.SupersededByID = &supersededBy
	return []domain.Document{f.doc, superseded}, nil
}

func (f *intakeDocs) ListLines(context.Context, int64) ([]domain.DocumentLine, error) {
	return f.lines, nil
}

type intakeOps struct {
	corrOps
	listed []domain.Operation
}

func (f *intakeOps) ListByDocument(context.Context, int64) ([]domain.Operation, error) {
	return f.listed, nil
}

type intakeAccounts struct {
	domain.ProviderAccountRepository
	acct domain.ProviderAccount
}

func (f *intakeAccounts) GetByIssuer(context.Context, int64, string) (domain.ProviderAccount, error) {
	return f.acct, nil
}

func (f *intakeAccounts) WithDecryptedCredential(_ context.Context, _ int64, fn func(string, string) error) error {
	return fn("12345678", "test-app-key")
}

func TestCorrectionIntake_OpenOperationUsesPositiveList(t *testing.T) {
	h := newCorrHarness(t)
	period := "11504"
	docs := &intakeDocs{
		doc: domain.Document{
			ID: 2002, IssuerID: 7, Status: codemeta.InvoiceDocumentStatusPending.Value,
			TaxPeriodCode: &period, Version: 3,
		},
		lines: []domain.DocumentLine{{LineSeq: 1, LineType: "PRODUCT", Quantity: 1, UnitPrice: 100, NetAmount: 100}},
	}
	docs.corrDocs = corrDocs{reviseOK: true, docSnapshotVersion: 1, order: h.calls, createInserted: true}
	ops := &intakeOps{listed: []domain.Operation{
		{ID: 9, Status: codemeta.InvoiceOperationStatusSucceeded.Value},
		{ID: 3003, Status: codemeta.InvoiceOperationStatusReady.Value},
	}}
	ops.corrOps = corrOps{holdOK: true, releaseOK: true, promoteOK: true, order: h.calls}

	intake := NewCorrectionIntake(CorrectionIntakeDeps{
		Documents:  docs,
		Operations: ops,
		Accounts:   &intakeAccounts{acct: domain.ProviderAccount{ID: 5, Status: codemeta.InvoiceProviderAccountStatusActive.Value}},
		Tracks:     &corrTracks{},
	}, h.uc)

	out, err := intake.Submit(context.Background(), SubmitCorrectionRequest{
		BuyerID: 5005, OrderNo: "O20260831001", ExpectedSnapshotVersion: 1,
		NewInvoice:     CheckoutInvoiceSpec{BuyerTaxID: "12345678", BuyerName: "範例生鮮"},
		IdempotencyKey: "correction-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Route != RouteUpdateBeforeIssue {
		t.Fatalf("Route = %v, want R03（有 READY operation ⇒ 攔得下來）", out.Route)
	}
	if out.HandlingMode != handlingModeUpdateSnapshot {
		t.Errorf("HandlingMode = %q, want UPDATE_SNAPSHOT", out.HandlingMode)
	}
	if out.Status != correctionStatusUpdatedBeforeIssue {
		t.Errorf("Status = %q, want UPDATED_BEFORE_ISSUE", out.Status)
	}
	if out.HandlingMode == out.Status {
		t.Error("handling_mode 與 status 不得同值：前者是做法、後者是進度")
	}
	if h.ops.gotHoldID != 3003 {
		t.Fatalf("Hold 對象 = %d, want 3003（READY 那一筆）——選中已完成的 operation 會讓 R03 恆失敗",
			h.ops.gotHoldID)
	}
}

func TestCorrectionIntake_RebuildsLinesFromExisting(t *testing.T) {
	h := newCorrHarness(t)
	period := "11504"
	docs := &intakeDocs{
		doc: domain.Document{
			ID: 2002, IssuerID: 7, Status: codemeta.InvoiceDocumentStatusPending.Value,
			TaxPeriodCode: &period, Version: 3,
		},
		lines: []domain.DocumentLine{
			{LineSeq: 1, LineType: "PRODUCT", Description: "有機高麗菜", Quantity: 2, UnitPrice: 60, NetAmount: 120},
			{LineSeq: 2, LineType: "SHIPPING", Description: "運費", Quantity: 1, UnitPrice: 60, NetAmount: 60},
		},
	}
	docs.corrDocs = corrDocs{reviseOK: true, docSnapshotVersion: 1, order: h.calls, createInserted: true}
	ops := &intakeOps{listed: []domain.Operation{{ID: 3003, Status: codemeta.InvoiceOperationStatusReady.Value}}}
	ops.corrOps = corrOps{holdOK: true, releaseOK: true, promoteOK: true, order: h.calls}

	intake := NewCorrectionIntake(CorrectionIntakeDeps{
		Documents: docs, Operations: ops,
		Accounts: &intakeAccounts{acct: domain.ProviderAccount{ID: 5, Status: codemeta.InvoiceProviderAccountStatusActive.Value}},
		Tracks:   &corrTracks{},
	}, h.uc)

	if _, err := intake.Submit(context.Background(), SubmitCorrectionRequest{
		BuyerID: 5005, OrderNo: "O20260831001", ExpectedSnapshotVersion: 1,
		NewInvoice: CheckoutInvoiceSpec{BuyerTaxID: "12345678"}, IdempotencyKey: "c-2",
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if h.docs.insertCall != 1 {
		t.Fatalf("InsertLines 呼叫 %d 次, want 1", h.docs.insertCall)
	}
	if len(h.docs.gotLines) != 2 {
		t.Fatalf("重建了 %d 行, want 2（從既有明細來，不是憑空造）", len(h.docs.gotLines))
	}
}

func TestCorrectionSubmit_BranchFailureReleasesGate(t *testing.T) {
	h := newCorrHarness(t)
	h.orders.err = errors.New("order-service unavailable")

	_, err := h.uc.Submit(context.Background(), submitInput(pendingFacts()))
	if err == nil {
		t.Fatal("分支失敗必須往上拋")
	}
	if h.reqs.rejectCalls != 1 {
		t.Fatalf("Reject 呼叫 %d 次, want 1 —— 沒婉拒就會永久佔住序列閘門", h.reqs.rejectCalls)
	}
	if h.reqs.gotReason != codemeta.InvoiceCorrectionRejectReasonProviderUnavailable.Value {
		t.Errorf("理由碼 = %q, want PROVIDER_UNAVAILABLE（給買家的下一步是「稍後再送」）",
			h.reqs.gotReason)
	}
}

func TestCorrectionSubmit_RejectPathDoesNotDoubleReject(t *testing.T) {
	f := issuedFacts()
	f.AlreadyReported = true
	h := newCorrHarness(t)

	if _, err := h.uc.Submit(context.Background(), submitInput(f)); err != nil {
		t.Fatalf("R02 是正常路徑不該失敗：%v", err)
	}
	if h.reqs.rejectCalls != 1 {
		t.Fatalf("Reject 呼叫 %d 次, want 1（R02 本身那一次）", h.reqs.rejectCalls)
	}
}

func TestCorrectionExecute_AllRoutesReturnCorrectionID(t *testing.T) {
	cases := []struct {
		name  string
		facts CorrectionFacts
		mut   func(*corrHarness)
	}{
		{name: "R02 婉拒", facts: func() CorrectionFacts {
			f := issuedFacts()
			f.AlreadyReported = true
			return f
		}()},
		{name: "R03 開立前直接改", facts: pendingFacts()},
		{name: "R04 作廢重開", facts: issuedFacts()},
		{name: "R04 已有 adjustment", facts: issuedFacts(),
			mut: func(h *corrHarness) { h.adjs.created = false; h.adjs.existingID = 7777 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newCorrHarness(t)
			if tc.mut != nil {
				tc.mut(h)
			}
			in := execInput(tc.facts)
			got, err := h.uc.Execute(context.Background(), in)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.CorrectionID != in.CorrectionID {
				t.Fatalf("CorrectionID = %d, want %d —— 回空的話買家查不到自己的申請",
					got.CorrectionID, in.CorrectionID)
			}
		})
	}
}

func TestCorrectionExecute_R04PromotesOperationToReady(t *testing.T) {
	h := newCorrHarness(t)

	if _, err := h.uc.Execute(context.Background(), execInput(issuedFacts())); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if h.ops.promoteCalls != 1 {
		t.Fatalf("Promote 呼叫 %d 次, want 1 —— 停在 CREATED 就沒有 worker 會撿它", h.ops.promoteCalls)
	}
	if h.ops.gotPromoteTo != codemeta.InvoiceOperationStatusReady.Value {
		t.Errorf("推到 %q, want READY", h.ops.gotPromoteTo)
	}
	if h.ops.gotPromoteID != h.ops.gotOpCreatedID {
		t.Errorf("推的是 %d 但建的是 %d —— 推錯對象等於沒推",
			h.ops.gotPromoteID, h.ops.gotOpCreatedID)
	}
}

func TestCorrectionExecute_R04ExistingAdjustmentSkipsPromote(t *testing.T) {
	h := newCorrHarness(t)
	h.adjs.created = false
	h.adjs.existingID = 7777

	if _, err := h.uc.Execute(context.Background(), execInput(issuedFacts())); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if h.ops.promoteCalls != 0 {
		t.Fatalf("沒建 operation 卻 promote 了 %d 次", h.ops.promoteCalls)
	}
}

func (f *corrDocs) GetByID(_ context.Context, id int64) (domain.Document, error) {
	d := f.orig
	d.ID = id
	return d, nil
}

func (f *corrDocs) Create(_ context.Context, in domain.NewDocument) (domain.Document, bool, error) {
	f.createCalls++
	f.createdDoc = in
	*f.order = append(*f.order, "create_reissue_document")
	if in.IssueAttemptSeq < 2 {
		return domain.Document{}, false, fmt.Errorf("fake: 重開票的 issue_attempt_seq = %d, 必須 >= 2", in.IssueAttemptSeq)
	}
	if in.OriginalDocumentID == nil {
		return domain.Document{}, false, errors.New("fake: 重開票沒有 original_document_id ⇒ R10 永遠不會觸發")
	}
	if in.Status != codemeta.InvoiceDocumentStatusPending.Value {
		return domain.Document{}, false, fmt.Errorf("fake: 重開票 status = %q, want PENDING", in.Status)
	}
	rn := in.ProviderRequestNo
	return domain.Document{ID: in.ID, ProviderRequestNo: &rn}, f.createInserted, nil
}

func TestCorrectionExecute_R04CreatesReissueDocumentInSameTx(t *testing.T) {
	h := newCorrHarness(t)
	h.docs.orig = domain.Document{
		IssuerID: 700001, SourceType: "ORDER", DocumentKind: "B2C",
		SnapshotVersion: 1, TotalAmount: 1050, TaxAmount: 50, SalesAmount: 1000,
	}

	if _, err := h.uc.Execute(context.Background(), execInput(issuedFacts())); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if h.docs.createCalls != 1 {
		t.Fatalf("重開票建了 %d 次, want 1", h.docs.createCalls)
	}
	got := h.docs.createdDoc
	if got.IssueAttemptSeq != 2 {
		t.Errorf("issue_attempt_seq = %d, want 2（實體軸 +1）", got.IssueAttemptSeq)
	}
	if got.SnapshotVersion != 1 {
		t.Errorf("snapshot_version = %d, want 1 —— 內容軸的唯一寫入者是 order-service（I-50）",
			got.SnapshotVersion)
	}
	if got.OriginalDocumentID == nil {
		t.Error("original_document_id 是 nil ⇒ R10 永遠不會觸發")
	} else if *got.OriginalDocumentID != 2002 {
		t.Errorf("original_document_id = %d, want 2002（原票）", *got.OriginalDocumentID)
	}
	if got.DocumentKind != codemeta.InvoiceDocumentKindB2b.Value {
		t.Errorf("document_kind = %q, want B2B —— 修正後的買受人有統編", got.DocumentKind)
	}
	if got.TaxAmount == 0 {
		t.Error("B2B 的 tax_amount 是 0 —— 三聯式必須把稅額從含稅總額裡拆出來")
	}
	if got.SalesAmount+got.TaxAmount != got.TotalAmount {
		t.Errorf("表頭不自洽：sales=%d + tax=%d != total=%d",
			got.SalesAmount, got.TaxAmount, got.TotalAmount)
	}
}

func TestCorrectionExecute_R04ReissueKeepsB2CWhenNoTaxID(t *testing.T) {
	h := newCorrHarness(t)
	h.docs.orig = domain.Document{IssuerID: 700001, SourceType: "ORDER", DocumentKind: "B2C", SnapshotVersion: 1}
	in := execInput(issuedFacts())
	in.Revised.RecipientTaxID = domain.B2CBuyerIdentifier

	if _, err := h.uc.Execute(context.Background(), in); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got := h.docs.createdDoc
	if got.DocumentKind != codemeta.InvoiceDocumentKindB2c.Value {
		t.Errorf("document_kind = %q, want B2C", got.DocumentKind)
	}
	if got.TaxAmount != 0 {
		t.Errorf("B2C 的 tax_amount = %d, want 0（chk_invdoc_b2c 雙向守著）", got.TaxAmount)
	}
}

func TestCorrectionExecute_R04LeavesReissueOperationUnpromoted(t *testing.T) {
	h := newCorrHarness(t)
	h.docs.orig = domain.Document{IssuerID: 700001, SourceType: "ORDER", DocumentKind: "B2C", SnapshotVersion: 1}

	if _, err := h.uc.Execute(context.Background(), execInput(issuedFacts())); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if h.ops.promoteCalls != 1 {
		t.Fatalf("Promote 呼叫 %d 次, want 1 —— 只有 VOID 該被推，REISSUE 要等作廢確認",
			h.ops.promoteCalls)
	}
	if h.ops.gotPromoteType != codemeta.InvoiceOperationTypeVoid.Value {
		t.Errorf("被推的是 %q, want VOID", h.ops.gotPromoteType)
	}
}

func TestCorrectionIntake_PicksCurrentDocumentNotSupersededOriginal(t *testing.T) {
	current := domain.Document{
		ID:              7500795387054129152,
		Status:          codemeta.InvoiceDocumentStatusIssued.Value,
		SnapshotVersion: 1,
		IssueAttemptSeq: 2,
		RecipientTaxID:  domain.B2CBuyerIdentifier,
		DocumentKind:    codemeta.InvoiceDocumentKindB2c.Value,
	}
	docs := &intakeDocs{doc: current}

	got, err := docs.ListOrderDocumentsForBuyer(context.Background(), "O194628819", 2623900520)
	if err != nil {
		t.Fatalf("ListOrderDocumentsForBuyer: %v", err)
	}
	if len(got) < 2 {
		t.Fatalf("替身只回了 %d 列 —— 本測試需要「一張訂單多份文件」才有鑑別力", len(got))
	}
	if got[0].ID != current.ID {
		t.Fatalf("第一列 = %d，want %d（排序必須讓現行那一份排最前）", got[0].ID, current.ID)
	}
	if got[0].Status == codemeta.InvoiceDocumentStatusSuperseded.Value {
		t.Fatal("取到了 SUPERSEDED 的原票 —— 買家將再也無法更正重開後的發票")
	}
	var sawSuperseded bool
	for _, d := range got {
		if d.Status == codemeta.InvoiceDocumentStatusSuperseded.Value {
			sawSuperseded = true
		}
	}
	if !sawSuperseded {
		t.Fatal("替身沒有回任何 SUPERSEDED 列 —— 本測試零鑑別力")
	}
}

func intakeFixtureFor(t *testing.T, doc domain.Document, lines []domain.DocumentLine) (*corrHarness, *CorrectionIntake) {
	t.Helper()
	h := newCorrHarness(t)
	docs := &intakeDocs{doc: doc, lines: lines}
	docs.corrDocs = corrDocs{reviseOK: true, docSnapshotVersion: 1, order: h.calls, createInserted: true}
	ops := &intakeOps{listed: []domain.Operation{
		{ID: 3003, Status: codemeta.InvoiceOperationStatusReady.Value},
	}}
	ops.corrOps = corrOps{holdOK: true, releaseOK: true, promoteOK: true, order: h.calls}
	intake := NewCorrectionIntake(CorrectionIntakeDeps{
		Documents:  docs,
		Operations: ops,
		Accounts:   &intakeAccounts{acct: domain.ProviderAccount{ID: 5, Status: codemeta.InvoiceProviderAccountStatusActive.Value}},
		Tracks:     &corrTracks{},
	}, h.uc)
	return h, intake
}

func pendingB2CDoc() domain.Document {
	period := "11504"
	paid := time.Date(2026, 9, 1, 2, 0, 0, 0, time.UTC)
	return domain.Document{
		ID: 2002, IssuerID: 7, Status: codemeta.InvoiceDocumentStatusPending.Value,
		DocumentKind:  codemeta.InvoiceDocumentKindB2c.Value,
		TaxPeriodCode: &period, Version: 3, PaidAt: &paid,
	}
}

func TestCorrectionIntake_FillsOrderRevisionRequiredFields(t *testing.T) {
	h, intake := intakeFixtureFor(t, pendingB2CDoc(),
		[]domain.DocumentLine{{LineSeq: 1, LineType: "PRODUCT", Quantity: 1, UnitPrice: 1050, NetAmount: 1050, TaxCategory: 1}})

	if _, err := intake.Submit(context.Background(), SubmitCorrectionRequest{
		BuyerID: 5005, OrderNo: "O20260831001", ExpectedSnapshotVersion: 1,
		NewInvoice:     CheckoutInvoiceSpec{Present: true, CarrierType: codemeta.InvoiceCarrierTypeTaxId.Value, BuyerTaxID: "12345678", BuyerName: "範例生鮮"},
		IdempotencyKey: "correction-1",
	}); err != nil {
		t.Fatalf("R03 應成功：%v", err)
	}

	got := h.orders.got
	if got.InvoiceKind != codemeta.InvoiceDocumentKindB2b.Value {
		t.Errorf("invoice_kind = %q，統編有值就該是 B2B", got.InvoiceKind)
	}
	if got.CarrierSelectionMode == "" {
		t.Error("carrier_selection_mode 空字串 —— order-service 對它同樣走 requireValidValue")
	}
	if got.BuyerTaxID != "12345678" || got.BuyerTitle != "範例生鮮" {
		t.Errorf("買受人沒帶上：taxID=%q title=%q", got.BuyerTaxID, got.BuyerTitle)
	}
}

func TestCorrectionIntake_RecomputesKindAndAmountsOnRevise(t *testing.T) {
	h, intake := intakeFixtureFor(t, pendingB2CDoc(),
		[]domain.DocumentLine{{LineSeq: 1, LineType: "PRODUCT", Quantity: 1, UnitPrice: 1050, NetAmount: 1050, TaxCategory: 1}})

	if _, err := intake.Submit(context.Background(), SubmitCorrectionRequest{
		BuyerID: 5005, OrderNo: "O20260831001", ExpectedSnapshotVersion: 1,
		NewInvoice:     CheckoutInvoiceSpec{Present: true, CarrierType: codemeta.InvoiceCarrierTypeTaxId.Value, BuyerTaxID: "12345678", BuyerName: "範例生鮮"},
		IdempotencyKey: "correction-1",
	}); err != nil {
		t.Fatalf("B2C 文件補打統編應成功（這正是端點 11 的主要使用情境）：%v", err)
	}

	rev := h.docs.gotRevise
	if rev.DocumentKind != codemeta.InvoiceDocumentKindB2b.Value {
		t.Fatalf("document_kind = %q，補了統編就該變 B2B", rev.DocumentKind)
	}
	if rev.RecipientTaxID != "12345678" {
		t.Errorf("recipient_tax_id = %q", rev.RecipientTaxID)
	}
	if rev.TaxAmount == 0 {
		t.Error("B2B 的 tax_amount 不該是 0 —— 那是 B2C 的形狀，代表金額沒重算")
	}
	if rev.TotalAmount != rev.SalesAmount+rev.FreeTaxSalesAmount+rev.ZeroTaxSalesAmount+rev.TaxAmount {
		t.Errorf("違反 chk_invdoc_total：%+v", rev)
	}
	if rev.StatutoryDeadline == nil {
		t.Fatal("statutory_deadline 沒重算 —— B2C 2 天與 B2B 7 天差 5 天，" +
			"不重算不會有任何東西轉紅，只會讓這批發票在錯的時點被告警")
	}
}

func TestCorrectionIntake_ClearingTaxIDFallsBackToB2C(t *testing.T) {
	doc := pendingB2CDoc()
	doc.DocumentKind = codemeta.InvoiceDocumentKindB2b.Value
	h, intake := intakeFixtureFor(t, doc,
		[]domain.DocumentLine{{LineSeq: 1, LineType: "PRODUCT", Quantity: 1, UnitPrice: 1050, NetAmount: 1050, TaxCategory: 1}})

	if _, err := intake.Submit(context.Background(), SubmitCorrectionRequest{
		BuyerID: 5005, OrderNo: "O20260831001", ExpectedSnapshotVersion: 1,
		NewInvoice:     CheckoutInvoiceSpec{Present: true, BuyerName: "王小明"},
		IdempotencyKey: "correction-2",
	}); err != nil {
		t.Fatalf("清掉統編應成功：%v", err)
	}
	rev := h.docs.gotRevise
	if rev.DocumentKind != codemeta.InvoiceDocumentKindB2c.Value {
		t.Fatalf("document_kind = %q，沒有統編就該是 B2C", rev.DocumentKind)
	}
	if rev.RecipientTaxID != domain.B2CBuyerIdentifier {
		t.Errorf("recipient_tax_id = %q，B2C 應為 %q", rev.RecipientTaxID, domain.B2CBuyerIdentifier)
	}
	if rev.TaxAmount != 0 {
		t.Errorf("B2C 的 tax_amount 必須是 0（chk_invdoc_b2c），實得 %d", rev.TaxAmount)
	}
}

func TestCorrectionIntake_RejectsMalformedTaxID(t *testing.T) {
	for _, bad := range []string{"1234567", "ABCDEFGH", "123456789"} {
		t.Run(bad, func(t *testing.T) {
			_, intake := intakeFixtureFor(t, pendingB2CDoc(),
				[]domain.DocumentLine{{LineSeq: 1, LineType: "PRODUCT", Quantity: 1, UnitPrice: 1050, NetAmount: 1050, TaxCategory: 1}})
			_, err := intake.Submit(context.Background(), SubmitCorrectionRequest{
				BuyerID: 5005, OrderNo: "O20260831001", ExpectedSnapshotVersion: 1,
				NewInvoice:     CheckoutInvoiceSpec{Present: true, CarrierType: codemeta.InvoiceCarrierTypeTaxId.Value, BuyerTaxID: bad, BuyerName: "範例生鮮"},
				IdempotencyKey: "correction-3",
			})
			if err == nil {
				t.Fatalf("taxID=%q 應被擋下（9305），而不是落到 DB 變成 500", bad)
			}
			if !isBizCode(err, bizcode.InvoiceCarrierInvalid) {
				t.Fatalf("taxID=%q 應回 9305，實得 %v", bad, err)
			}
		})
	}
}

func TestCorrectionIntake_RejectsOverlongBuyerName(t *testing.T) {
	_, intake := intakeFixtureFor(t, pendingB2CDoc(),
		[]domain.DocumentLine{{LineSeq: 1, LineType: "PRODUCT", Quantity: 1, UnitPrice: 1050, NetAmount: 1050, TaxCategory: 1}})
	_, err := intake.Submit(context.Background(), SubmitCorrectionRequest{
		BuyerID: 5005, OrderNo: "O20260831001", ExpectedSnapshotVersion: 1,
		NewInvoice:     CheckoutInvoiceSpec{Present: true, BuyerName: strings.Repeat("字", 61)},
		IdempotencyKey: "correction-long",
	})
	if err == nil {
		t.Fatal("61 字的抬頭應被擋下，而不是落到 recipient_name varchar(60) 變成 500")
	}
	if !isBizCode(err, bizcode.InvoiceCarrierInvalid) {
		t.Fatalf("應回 9305，實得 %v", err)
	}
}

func TestCorrectionIntake_SequenceGateSeesTheOriginalNotTheReplacement(t *testing.T) {
	const originalID = 2001
	replacement := pendingB2CDoc()
	replacement.ID = 2002
	orig := int64(originalID)
	replacement.OriginalDocumentID = &orig

	h, _ := intakeFixtureFor(t, replacement, nil)
	docs := &intakeDocs{doc: replacement}
	docs.corrDocs = corrDocs{reviseOK: true, docSnapshotVersion: 1, order: h.calls, createInserted: true}
	corrs := &fakeCorrections{
		openByDoc: map[int64]domain.CorrectionRequest{
			originalID: {ID: 6001, Status: codemeta.InvoiceCorrectionStatusVoidReissueInProgress.Value},
		},
	}
	intake := NewCorrectionIntake(CorrectionIntakeDeps{
		Documents:   docs,
		Operations:  &intakeOps{},
		Accounts:    &intakeAccounts{acct: domain.ProviderAccount{ID: 5, Status: codemeta.InvoiceProviderAccountStatusActive.Value}},
		Corrections: corrs,
		Tracks:      &corrTracks{},
	}, h.uc)

	_, err := intake.Submit(context.Background(), SubmitCorrectionRequest{
		BuyerID: 5005, OrderNo: "O20260831001", ExpectedSnapshotVersion: 1,
		NewInvoice:     CheckoutInvoiceSpec{Present: true, CarrierType: codemeta.InvoiceCarrierTypeTaxId.Value, BuyerTaxID: "12345678", BuyerName: "範例生鮮"},
		IdempotencyKey: "correction-second",
	})
	if err == nil {
		t.Fatal("作廢重開進行中，第二次更正必須被序列閘門擋下 —— " +
			"放行的話兩條更正會同時對同一份憑證動作")
	}
	if !isBizCode(err, bizcode.InvoiceOperationInProgress) {
		t.Fatalf("應回 9351（本張發票有處理中的作業），實得 %v —— "+
			"回 PAST_VOID_DEADLINE 會讓買家以為是自己太晚提出", err)
	}
}

func TestCorrectionIntake_CompletedReissueStillAllowsNewCorrection(t *testing.T) {
	const originalID = 2001
	replacement := pendingB2CDoc()
	replacement.ID = 2002
	orig := int64(originalID)
	replacement.OriginalDocumentID = &orig

	h, _ := intakeFixtureFor(t, replacement,
		[]domain.DocumentLine{{LineSeq: 1, LineType: "PRODUCT", Quantity: 1, UnitPrice: 1050, NetAmount: 1050, TaxCategory: 1}})
	docs := &intakeDocs{doc: replacement,
		lines: []domain.DocumentLine{{LineSeq: 1, LineType: "PRODUCT", Quantity: 1, UnitPrice: 1050, NetAmount: 1050, TaxCategory: 1}}}
	docs.corrDocs = corrDocs{reviseOK: true, docSnapshotVersion: 1, order: h.calls, createInserted: true}
	ops := &intakeOps{listed: []domain.Operation{{ID: 3003, Status: codemeta.InvoiceOperationStatusReady.Value}}}
	ops.corrOps = corrOps{holdOK: true, releaseOK: true, promoteOK: true, order: h.calls}
	intake := NewCorrectionIntake(CorrectionIntakeDeps{
		Documents:   docs,
		Operations:  ops,
		Accounts:    &intakeAccounts{acct: domain.ProviderAccount{ID: 5, Status: codemeta.InvoiceProviderAccountStatusActive.Value}},
		Corrections: &fakeCorrections{},
		Tracks:      &corrTracks{},
	}, h.uc)

	if _, err := intake.Submit(context.Background(), SubmitCorrectionRequest{
		BuyerID: 5005, OrderNo: "O20260831001", ExpectedSnapshotVersion: 1,
		NewInvoice:     CheckoutInvoiceSpec{Present: true, CarrierType: codemeta.InvoiceCarrierTypeTaxId.Value, BuyerTaxID: "12345678", BuyerName: "範例生鮮"},
		IdempotencyKey: "correction-after-reissue",
	}); err != nil {
		t.Fatalf("重開完成後的發票必須還能再更正，實得 %v —— "+
			"把守衛寫成「有 original_document_id 就擋」會讓買家再也改不了", err)
	}
}
