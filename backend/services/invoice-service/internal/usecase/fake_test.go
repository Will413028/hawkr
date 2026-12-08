package usecase

import (
	"context"
	"errors"
	"fmt"
	"time"

	pkgerrors "github.com/Will413028/hawkr/go-pkg/errors"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	"github.com/Will413028/hawkr/invoice-service/internal/client/amego"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

type directTx struct{}

func (directTx) WithTx(ctx context.Context, fn func(ctx context.Context) error) error { return fn(ctx) }

type fakeIssuerRepo struct {
	domain.IssuerRepository
	issuer domain.Issuer
	err    error
}

func (f *fakeIssuerRepo) GetByRef(context.Context, string, int64) (domain.Issuer, error) {
	return f.issuer, f.err
}

type fakeProfileRepo struct {
	domain.SellerTaxProfileRepository
	profile domain.SellerTaxProfile
	err     error
}

func (f *fakeProfileRepo) GetByIssuer(context.Context, int64) (domain.SellerTaxProfile, error) {
	return f.profile, f.err
}

type fakeAccountRepo struct {
	domain.ProviderAccountRepository
	account domain.ProviderAccount
	err     error
	taxID   string
	appKey  string
}

func (f *fakeAccountRepo) GetByIssuer(context.Context, int64, string) (domain.ProviderAccount, error) {
	return f.account, f.err
}

func (f *fakeAccountRepo) WithDecryptedCredential(_ context.Context, _ int64, fn func(string, string) error) error {
	return fn(f.taxID, f.appKey)
}

type fakeDocRepo struct {
	domain.DocumentRepository

	created  []domain.NewDocument
	lines    []domain.NewDocumentLine
	receipts []string

	notInserted bool

	byID map[int64]domain.Document

	superseded     [][2]int64
	supersedeFails bool

	awaitingManual     []string
	issuing            int
	issued             []domain.MarkDocumentIssued
	receiptIssued      []domain.MarkReceiptIssued
	issueFailedReasons []string
	issueFailed        int
	pendingRetry       int

	deadlineRows      []domain.Document
	deadlineCalls     int
	deadlineThreshold time.Time
	deadlineErr       error

	stored  domain.Document
	secrets domain.RecipientSecrets
	docLine []domain.DocumentLine

	resumed            [][2]int64
	resumeFails        bool
	resolvedExternally []domain.MarkDocumentResolvedExternally
	resolveDocFails    bool
	byRequestNo        map[string]domain.Document

	ownerStoreID int64
}

func (f *fakeDocRepo) Create(_ context.Context, in domain.NewDocument) (domain.Document, bool, error) {
	f.created = append(f.created, in)
	if f.notInserted {
		return domain.Document{}, false, nil
	}
	d := domain.Document{
		ID: in.ID, IssuerID: in.IssuerID, SourceRef: strPtrOrNil(in.SourceRef),
		DocumentKind: in.DocumentKind, FulfillmentMode: in.FulfillmentMode, Status: in.Status,
		NotApplicableReason: strPtrOrNil(in.NotApplicableReason),
		TotalAmount:         in.TotalAmount, RecipientTaxID: in.RecipientTaxID,
		CarrierType: strPtrOrNil(in.CarrierType), InvoiceDateTaipei: in.InvoiceDateTaipei,
		TaxPeriodCode: strPtrOrNil(in.TaxPeriodCode), ProviderRequestNo: strPtrOrNil(in.ProviderRequestNo),
	}
	f.stored = d
	return d, true, nil
}

func (f *fakeDocRepo) InsertLines(_ context.Context, _ int64, lines []domain.NewDocumentLine, _ time.Time) error {
	f.lines = append(f.lines, lines...)
	return nil
}

func (f *fakeDocRepo) NextReceiptNo(context.Context) (string, error) {
	no := fmt.Sprintf("R%012d", len(f.receipts)+1)
	f.receipts = append(f.receipts, no)
	return no, nil
}

func (f *fakeDocRepo) MarkAwaitingManual(_ context.Context, _ int64, code string, _ time.Time) (bool, error) {
	f.awaitingManual = append(f.awaitingManual, code)
	if f.stored.Status != "PENDING" && f.stored.Status != "ISSUE_FAILED" {
		return false, nil
	}
	f.stored.Status = "AWAITING_MANUAL"
	f.stored.ManualReasonCode = &code
	return true, nil
}

func (f *fakeDocRepo) MarkSuperseded(_ context.Context, id, supersededBy int64, _ time.Time) (bool, error) {
	f.superseded = append(f.superseded, [2]int64{id, supersededBy})
	if f.supersedeFails {
		return false, nil
	}
	target, ok := f.byID[id]
	if !ok {
		target = f.stored
	}
	if target.Status != "VOIDED" && target.Status != "ISSUED" {
		return false, nil
	}
	target.Status = "SUPERSEDED"
	target.SupersededByID = &supersededBy
	if _, exists := f.byID[id]; exists {
		f.byID[id] = target
	}
	if f.stored.ID == id {
		f.stored = target
	}
	return true, nil
}

func (f *fakeDocRepo) GetByID(_ context.Context, id int64) (domain.Document, error) {
	if d, ok := f.byID[id]; ok {
		return d, nil
	}
	return f.stored, nil
}

func (f *fakeDocRepo) ListLines(context.Context, int64) ([]domain.DocumentLine, error) {
	return f.docLine, nil
}

func (f *fakeDocRepo) FetchApproachingStatutoryDeadlines(_ context.Context, threshold time.Time, _ int32) ([]domain.Document, error) {
	f.deadlineCalls++
	f.deadlineThreshold = threshold
	return f.deadlineRows, f.deadlineErr
}

func (f *fakeDocRepo) WithDecryptedRecipient(_ context.Context, _ int64, fn func(domain.RecipientSecrets) error) error {
	return fn(f.secrets)
}

func (f *fakeDocRepo) MarkIssuing(context.Context, int64, time.Time) (bool, error) {
	f.issuing++
	return true, nil
}

func (f *fakeDocRepo) MarkIssued(_ context.Context, in domain.MarkDocumentIssued) (bool, error) {
	f.issued = append(f.issued, in)
	return true, nil
}

func (f *fakeDocRepo) MarkReceiptIssued(_ context.Context, in domain.MarkReceiptIssued) (bool, error) {
	f.receiptIssued = append(f.receiptIssued, in)
	return true, nil
}

func (f *fakeDocRepo) MarkIssueFailed(_ context.Context, _ int64, reasonCode string, _ time.Time) (bool, error) {
	f.issueFailed++
	f.issueFailedReasons = append(f.issueFailedReasons, reasonCode)
	return true, nil
}

func (f *fakeDocRepo) MarkPendingRetry(context.Context, int64, time.Time) (bool, error) {
	f.pendingRetry++
	if f.stored.Status != "ISSUING" {
		return false, nil
	}
	f.stored.Status = "PENDING"
	return true, nil
}

func (f *fakeDocRepo) GetForSeller(_ context.Context, id, storeID int64) (domain.SellerDocumentItem, error) {
	if f.stored.ID != id || f.ownerStoreID != storeID {
		return domain.SellerDocumentItem{}, notFoundErr(bizcode.InvoiceDocumentNotFound)
	}
	return domain.SellerDocumentItem{Document: f.stored}, nil
}

func (f *fakeDocRepo) GetForBuyerByID(_ context.Context, id, buyerID int64) (domain.Document, error) {
	if f.stored.ID != id || f.stored.RecipientRefID == nil || *f.stored.RecipientRefID != buyerID {
		return domain.Document{}, notFoundErr(bizcode.InvoiceDocumentNotFound)
	}
	return f.stored, nil
}

func (f *fakeDocRepo) ClaimNotificationResend(
	_ context.Context, id int64, windowStart, now time.Time,
) (int32, bool, error) {
	if f.stored.ID != id {
		return 0, false, nil
	}
	if f.stored.NotificationResentAt != nil && f.stored.NotificationResentAt.After(windowStart) {
		return 0, false, nil
	}
	at := now
	f.stored.NotificationResentAt = &at
	f.stored.NotificationResendCount++
	return f.stored.NotificationResendCount, true, nil
}

type fakeOpRepo struct {
	domain.OperationRepository

	created  []domain.NewOperation
	promoted []string

	stored domain.Operation

	claimed  int
	done     int
	failed   int
	unknown  []domain.MarkOperationUnknown
	attempts []int32
	exhaust  int
	seller   int

	casFails           bool
	failOpen           []domain.FailOpenOperationsForIssuer
	openCount          int64
	sellerViews        [][2]int64
	sellerViewErr      error
	retryAfterFix      []adminRetryCall
	resetAttempts      []adminRetryCall
	cancels            []domain.RequestOperationCancel
	resolvedExternally []adminRetryCall
	allowManual        []adminRetryCall
	confirmCancel      []confirmCancelCall
	gotProviderCode    string
	gotProviderMessage string

	byDocument map[int64][]domain.Operation
}

func (f *fakeOpRepo) Create(_ context.Context, in domain.NewOperation) (domain.Operation, bool, error) {
	f.created = append(f.created, in)
	op := domain.Operation{ID: in.ID, DocumentID: in.DocumentID, OperationKey: in.OperationKey,
		Status: "CREATED", MaxAttempts: in.MaxAttempts}
	f.stored = op
	return op, true, nil
}

func (f *fakeOpRepo) Promote(_ context.Context, _ int64, next string, _, _ time.Time) (bool, error) {
	f.promoted = append(f.promoted, next)
	f.stored.Status = next
	return true, nil
}

func (f *fakeOpRepo) GetByID(context.Context, int64) (domain.Operation, error) { return f.stored, nil }

func (f *fakeOpRepo) ListByDocument(_ context.Context, documentID int64) ([]domain.Operation, error) {
	return f.byDocument[documentID], nil
}

func (f *fakeOpRepo) Claim(context.Context, int64, time.Time, time.Time) (bool, error) {
	f.claimed++
	f.stored.Status = "SENDING"
	return true, nil
}

func (f *fakeOpRepo) MarkDone(context.Context, int64, time.Time) (bool, error) {
	f.done++
	return true, nil
}

func (f *fakeOpRepo) MarkFailed(context.Context, int64, string, time.Time) (bool, error) {
	f.failed++
	return true, nil
}

func (f *fakeOpRepo) MarkFailedWithProviderResult(_ context.Context, in domain.MarkOperationProviderResult) (bool, error) {
	f.failed++
	f.gotProviderCode = in.ProviderCode
	f.gotProviderMessage = in.ProviderMessage
	return true, nil
}

func (f *fakeOpRepo) MarkWaitingConfirmation(_ context.Context, in domain.MarkOperationUnknown) (bool, error) {
	f.unknown = append(f.unknown, in)
	return true, nil
}

func (f *fakeOpRepo) UpdateAttempt(_ context.Context, _ int64, n int32, _ time.Time, _ *string, _ time.Time) error {
	f.attempts = append(f.attempts, n)
	return nil
}

func (f *fakeOpRepo) MarkRetryExhausted(context.Context, int64, string, time.Time) (bool, error) {
	f.exhaust++
	return true, nil
}

func (f *fakeOpRepo) MarkSellerActionRequired(context.Context, domain.MarkOperationProviderResult) (bool, error) {
	f.seller++
	return true, nil
}

type fakeOutbox struct {
	domain.OutboxRepository
	inserted []domain.NewOutboxEvent
	err      error
}

func (f *fakeOutbox) Insert(_ context.Context, in domain.NewOutboxEvent) (domain.OutboxEvent, error) {
	if f.err != nil {
		return domain.OutboxEvent{}, f.err
	}
	f.inserted = append(f.inserted, in)
	return domain.OutboxEvent{}, nil
}

type fakeAudit struct {
	domain.AuditRepository
	entries []domain.NewStatusHistoryEntry
	admin   []domain.NewAdminAuditLogEntry
}

func (f *fakeAudit) AppendStatusHistory(_ context.Context, in domain.NewStatusHistoryEntry) error {
	if in.CorrelationID != nil && len(*in.CorrelationID) > 64 {
		return fmt.Errorf("fakeAudit: correlation_id 長度 %d 超過 varchar(64) —— "+
			"真實 DB 會回 SQLSTATE 22001 並讓整個交易 rollback；"+
			"人看的說明要走 reason_detail（text），不要借位 correlation_id",
			len(*in.CorrelationID))
	}
	if in.ReasonCode != nil && len(*in.ReasonCode) > 48 {
		return fmt.Errorf("fakeAudit: reason_code 長度 %d 超過 varchar(48)", len(*in.ReasonCode))
	}
	f.entries = append(f.entries, in)
	return nil
}

type fakeProvider struct {
	allowanceCalls   int
	allowanceFn      func(amego.AllowanceRequest) (*amego.AllowanceResult, error)
	allowanceQueryFn func(string) (*amego.AllowanceDetail, error)
	requests         []amego.IssueRequest
	result           *amego.IssueResult
	err              error
	verify           fakeProviderVerify
	voidFn           func(amego.VoidRequest) (*amego.VoidAccepted, error)
	queryByNumberFn  func(string) (*amego.InvoiceDetail, error)

	barcodeErr   error
	barcodeCalls []string
}

func (f *fakeProvider) VerifyMobileBarcode(_ context.Context, _ amego.Credential, barcode string) error {
	f.barcodeCalls = append(f.barcodeCalls, barcode)
	return f.barcodeErr
}

func (f *fakeProvider) IssueInvoice(_ context.Context, _ amego.Credential, req amego.IssueRequest) (*amego.IssueResult, error) {
	f.requests = append(f.requests, req)
	if f.err != nil {
		return nil, f.err
	}
	return f.result, nil
}

type fakeProviderVerify struct {
	banCalls  [][]string
	banErr    error
	trackErr  error
	tracks    []amego.Track
	trackArgs [][2]int
}

func (f *fakeProvider) QueryCompanyNames(_ context.Context, _ amego.Credential, bans []string) (map[string]string, error) {
	f.verify.banCalls = append(f.verify.banCalls, bans)
	if f.verify.banErr != nil {
		return nil, f.verify.banErr
	}
	out := map[string]string{}
	for _, b := range bans {
		out[b] = "測試股份有限公司"
	}
	return out, nil
}

func (f *fakeProvider) ListTracks(_ context.Context, _ amego.Credential, year, period int) ([]amego.Track, error) {
	f.verify.trackArgs = append(f.verify.trackArgs, [2]int{year, period})
	if f.verify.trackErr != nil {
		return nil, f.verify.trackErr
	}
	return f.verify.tracks, nil
}

func strPtrOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func notFoundErr(code int32) error {
	return pkgerrors.NewBusiness(code, bizcode.Message(code))
}

func amegoResult() amego.IssueResult {
	return amego.IssueResult{
		InvoiceNumber: "AB12345678",
		InvoiceTime:   1756512000,
		RandomNumber:  "4321",
	}
}

var _ = errors.New
var _ = notFoundErr

func (f *fakeIssuerRepo) GetByID(context.Context, int64) (domain.Issuer, error) {
	return f.issuer, f.err
}

func (f *fakeDocRepo) ResumeFromManual(_ context.Context, id, expectedVersion int64, _ time.Time) (bool, error) {
	f.resumed = append(f.resumed, [2]int64{id, expectedVersion})
	if f.resumeFails {
		return false, nil
	}
	if f.stored.Status != "AWAITING_MANUAL" || f.stored.Version != expectedVersion {
		return false, nil
	}
	f.stored.Status = "PENDING"
	f.stored.Version++
	return true, nil
}

func (f *fakeDocRepo) MarkResolvedExternally(_ context.Context, in domain.MarkDocumentResolvedExternally) (bool, error) {
	f.resolvedExternally = append(f.resolvedExternally, in)
	if f.resolveDocFails {
		return false, nil
	}
	if f.stored.Status != "ISSUE_FAILED" && f.stored.Status != "AWAITING_MANUAL" {
		return false, nil
	}
	f.stored.Status = "RESOLVED_EXTERNALLY"
	return true, nil
}

func (f *fakeDocRepo) GetByProviderRequestNo(_ context.Context, no string) (domain.Document, error) {
	if f.byRequestNo == nil {
		return domain.Document{}, notFoundErr(bizcode.InvoiceDocumentNotFound)
	}
	d, ok := f.byRequestNo[no]
	if !ok {
		return domain.Document{}, notFoundErr(bizcode.InvoiceDocumentNotFound)
	}
	return d, nil
}

func (f *fakeOpRepo) AdminRetryAfterFix(_ context.Context, id, expectedVersion int64, hash string, _ time.Time) (bool, error) {
	f.retryAfterFix = append(f.retryAfterFix, adminRetryCall{ID: id, Version: expectedVersion, Hash: hash})
	if f.casFails {
		return false, nil
	}
	f.stored.Status = "READY"
	f.stored.Version++
	return true, nil
}

func (f *fakeOpRepo) AdminResetAttempts(_ context.Context, id, expectedVersion int64, _ time.Time) (bool, error) {
	f.resetAttempts = append(f.resetAttempts, adminRetryCall{ID: id, Version: expectedVersion})
	if f.casFails {
		return false, nil
	}
	f.stored.Status = "READY"
	f.stored.Version++
	return true, nil
}

func (f *fakeOpRepo) RequestCancel(_ context.Context, in domain.RequestOperationCancel) (bool, error) {
	f.cancels = append(f.cancels, in)
	if f.casFails {
		return false, nil
	}
	f.stored.Status = "CANCEL_REQUESTED"
	f.stored.Version++
	return true, nil
}

func (f *fakeOpRepo) MarkResolvedExternally(_ context.Context, id, expectedVersion int64, _ time.Time) (bool, error) {
	f.resolvedExternally = append(f.resolvedExternally, adminRetryCall{ID: id, Version: expectedVersion})
	if f.casFails {
		return false, nil
	}
	if f.stored.Status != "MANUAL_PROCESS_ALLOWED" || f.stored.Version != expectedVersion {
		return false, nil
	}
	f.stored.Status = "RESOLVED_EXTERNALLY"
	f.stored.Version++
	return true, nil
}

func (f *fakeOpRepo) AllowManualProcess(_ context.Context, id, expectedVersion, actorAccountID int64, _ time.Time) (bool, error) {
	f.allowManual = append(f.allowManual, adminRetryCall{ID: id, Version: expectedVersion})
	if f.casFails {
		return false, nil
	}
	if f.stored.Status != "CANCELLED_BY_ADMIN" {
		return false, nil
	}
	if f.stored.CancelRequestedBy == nil || *f.stored.CancelRequestedBy == actorAccountID {
		return false, nil
	}
	if f.stored.Version != expectedVersion {
		return false, nil
	}
	f.stored.Status = "MANUAL_PROCESS_ALLOWED"
	f.stored.Version++
	return true, nil
}

func (f *fakeOpRepo) ConfirmCancel(_ context.Context, in domain.ConfirmOperationCancel) (bool, error) {
	f.confirmCancel = append(f.confirmCancel, confirmCancelCall{
		ID: in.ID, Version: in.ExpectedVersion, ConfirmedBy: in.ConfirmedBy,
		Kind: in.EvidenceKind, ObjectKey: in.EvidenceObjectKey,
	})
	if f.casFails {
		return false, nil
	}
	if f.stored.Status != "CANCEL_BLOCKED_UNKNOWN" {
		return false, nil
	}
	if f.stored.CancelRequestedBy == nil {
		return false, nil
	}
	if f.stored.CancelConfirmedAt != nil {
		return false, nil
	}
	if f.stored.Version != in.ExpectedVersion {
		return false, nil
	}
	if *f.stored.CancelRequestedBy == in.ConfirmedBy {
		return false, errFakeTwoPersonViolation
	}
	f.stored.Status = "CANCELLED_BY_ADMIN"
	f.stored.CancelConfirmedBy = &in.ConfirmedBy
	confirmedAt := in.Now
	f.stored.CancelConfirmedAt = &confirmedAt
	f.stored.Version++
	return true, nil
}

var errFakeTwoPersonViolation = errors.New("fake: chk_invop_two_person violated")

type confirmCancelCall struct {
	ID          int64
	Version     int64
	ConfirmedBy int64
	Kind        string
	ObjectKey   *string
}

func (f *fakeOpRepo) GetByKey(context.Context, string) (domain.Operation, error) {
	return f.stored, nil
}

type adminRetryCall struct {
	ID      int64
	Version int64
	Hash    string
}

func (f *fakeAudit) AppendAdminAuditLog(_ context.Context, in domain.NewAdminAuditLogEntry) (int64, error) {
	f.admin = append(f.admin, in)
	return int64(len(f.admin)), nil
}

type fakeComplaintRepo struct {
	domain.ComplaintRepository

	stored domain.Complaint
	err    error

	casFails bool

	decided  []domain.DecideComplaint
	returned []adminRetryCall
	events   []domain.NewComplaintEvent

	sellerErr   error
	sellerReads [][2]int64
	responded   []complaintSellerCall
	escalated   []complaintSellerCall

	violationCount int64
}

func (f *fakeComplaintRepo) GetByID(context.Context, int64) (domain.Complaint, error) {
	return f.stored, f.err
}

func (f *fakeComplaintRepo) DecideEscalated(_ context.Context, in domain.DecideComplaint) (bool, error) {
	f.decided = append(f.decided, in)
	if f.casFails {
		return false, nil
	}
	f.stored.Status = in.NextStatus
	f.stored.Version++
	return true, nil
}

func (f *fakeComplaintRepo) ReturnToSeller(_ context.Context, id, expectedVersion int64, _, _ time.Time) (bool, error) {
	f.returned = append(f.returned, adminRetryCall{ID: id, Version: expectedVersion})
	if f.casFails {
		return false, nil
	}
	f.stored.Status = "OPEN"
	f.stored.Version++
	return true, nil
}

func (f *fakeComplaintRepo) AppendEvent(_ context.Context, in domain.NewComplaintEvent) (domain.ComplaintEvent, error) {
	f.events = append(f.events, in)
	return domain.ComplaintEvent{}, nil
}

func (f *fakeComplaintRepo) CountConfirmedViolationOrders(context.Context, int64, time.Time) (int64, error) {
	return f.violationCount, nil
}

type fakeBizDays struct {
	domain.BusinessDayRepository
	synced *time.Time
}

func (f *fakeBizDays) SetCoverage(context.Context, time.Time, time.Time, time.Time) error { return nil }

func (f *fakeBizDays) Snapshot(context.Context, time.Time, time.Time) ([]time.Time, *domain.BusinessDayCoverage, error) {
	if f.synced == nil {
		return nil, nil, nil
	}
	base := *f.synced
	return nil, &domain.BusinessDayCoverage{From: base.AddDate(0, 0, -30), To: base.AddDate(0, 0, 400), SyncedAt: base}, nil
}

type providerCall struct {
	ID      int64
	Version int64
	Status  string
	Reason  string
	Extra   string
}

type fakeProviderAccountRepo struct {
	domain.ProviderAccountRepository

	account domain.ProviderAccount
	getErr  error

	taxID   string
	appKey  string
	openErr error

	seenAppKeys []string

	created    []domain.NewProviderAccount
	createErr  error
	resubmit   []providerCall
	resubmitOK bool
	taken      bool

	startVerify   []providerCall
	startVerifyOK bool
	landed        []domain.LandProviderVerification
	landOK        bool
	failedActive  []domain.LandProviderVerification
	failActiveOK  bool
	touched       []providerCall
	touchOK       bool

	rotationStarted []providerCall
	rotationErr     error
	promoted        []domain.PromoteCredential
	promoteErr      error
	aborted         []providerCall
	abortOK         bool
	matches         bool

	cutovers  []providerCall
	cutoverOK bool
	suspended []providerCall
	suspendOK bool
	revoked   []providerCall
	revokeOK  bool
}

func newFakeProviderAccountRepo(account domain.ProviderAccount) *fakeProviderAccountRepo {
	return &fakeProviderAccountRepo{
		account: account, taxID: "12345678", appKey: "stored-app-key",
		resubmitOK: true, startVerifyOK: true, landOK: true, failActiveOK: true,
		touchOK: true, abortOK: true, cutoverOK: true, suspendOK: true, revokeOK: true,
	}
}

func (f *fakeProviderAccountRepo) GetByIssuer(context.Context, int64, string) (domain.ProviderAccount, error) {
	if f.getErr != nil {
		return domain.ProviderAccount{}, f.getErr
	}
	return f.account, nil
}

func (f *fakeProviderAccountRepo) WithDecryptedCredential(_ context.Context, _ int64, fn func(string, string) error) error {
	if f.openErr != nil {
		return f.openErr
	}
	return fn(f.taxID, f.appKey)
}

func (f *fakeProviderAccountRepo) Create(_ context.Context, in domain.NewProviderAccount) error {
	f.seenAppKeys = append(f.seenAppKeys, in.AppKey)
	f.created = append(f.created, in)
	if f.createErr != nil {
		return f.createErr
	}
	f.account = domain.ProviderAccount{
		ID: in.ID, IssuerID: in.IssuerID, Provider: in.Provider,
		ProviderTaxID: in.ProviderTaxID, Status: in.Status, Version: 0,
	}
	f.getErr = nil
	return nil
}

func (f *fakeProviderAccountRepo) ResubmitCredential(_ context.Context, in domain.ResubmitProviderCredential) (bool, bool, error) {
	f.seenAppKeys = append(f.seenAppKeys, in.AppKey)
	f.resubmit = append(f.resubmit, providerCall{ID: in.ID, Version: in.ExpectedVersion, Extra: in.ProviderTaxID})
	if f.taken {
		return false, true, nil
	}
	if !f.resubmitOK {
		return false, false, nil
	}
	f.account.Status = "CREDENTIAL_VERIFYING"
	f.account.ProviderTaxID = in.ProviderTaxID
	f.account.Version++
	return true, false, nil
}

func (f *fakeProviderAccountRepo) StartVerification(_ context.Context, id, expectedVersion int64, _ time.Time) (bool, error) {
	f.startVerify = append(f.startVerify, providerCall{ID: id, Version: expectedVersion})
	if !f.startVerifyOK {
		return false, nil
	}
	f.account.Status = "CREDENTIAL_VERIFYING"
	f.account.Version++
	return true, nil
}

func (f *fakeProviderAccountRepo) LandVerification(_ context.Context, in domain.LandProviderVerification) (bool, error) {
	f.landed = append(f.landed, in)
	if !f.landOK {
		return false, nil
	}
	f.account.Status = in.NextStatus
	f.account.VerifiedAt = in.VerifiedAt
	f.account.Version++
	return true, nil
}

func (f *fakeProviderAccountRepo) FailVerificationFromActive(_ context.Context, in domain.LandProviderVerification) (bool, error) {
	f.failedActive = append(f.failedActive, in)
	if !f.failActiveOK {
		return false, nil
	}
	f.account.Status = in.NextStatus
	f.account.Version++
	return true, nil
}

func (f *fakeProviderAccountRepo) TouchHealthCheck(_ context.Context, id, expectedVersion int64, _, _ time.Time) (bool, error) {
	f.touched = append(f.touched, providerCall{ID: id, Version: expectedVersion})
	if !f.touchOK {
		return false, nil
	}
	f.account.Version++
	return true, nil
}

func (f *fakeProviderAccountRepo) StartCredentialRotation(_ context.Context, in domain.StartCredentialRotation) error {
	f.seenAppKeys = append(f.seenAppKeys, in.AppKey)
	f.rotationStarted = append(f.rotationStarted, providerCall{ID: in.ID, Version: in.ExpectedVersion})
	if f.rotationErr != nil {
		return f.rotationErr
	}
	f.account.Status = "ROTATION_PENDING"
	f.account.Version++
	return nil
}

func (f *fakeProviderAccountRepo) PromoteCredential(_ context.Context, in domain.PromoteCredential) error {
	f.seenAppKeys = append(f.seenAppKeys, in.AppKey)
	f.promoted = append(f.promoted, in)
	if f.promoteErr != nil {
		return f.promoteErr
	}
	f.account.Status = in.NextStatus
	f.account.Version++
	return nil
}

func (f *fakeProviderAccountRepo) AbortCredentialRotation(_ context.Context, id, expectedVersion int64, reason string, _ time.Time) (bool, error) {
	f.aborted = append(f.aborted, providerCall{ID: id, Version: expectedVersion, Reason: reason})
	if !f.abortOK {
		return false, nil
	}
	f.account.Status = "ACTIVE"
	f.account.Version++
	return true, nil
}

func (f *fakeProviderAccountRepo) MatchesCurrentCredential(context.Context, int64, string, string) (bool, error) {
	return f.matches, nil
}

func (f *fakeProviderAccountRepo) SetAutomationCutover(_ context.Context, id, expectedVersion int64, cutoverAt, _ time.Time) (bool, error) {
	f.cutovers = append(f.cutovers, providerCall{ID: id, Version: expectedVersion, Extra: cutoverAt.Format(time.RFC3339)})
	if !f.cutoverOK {
		return false, nil
	}
	f.account.AutomationCutoverAt = &cutoverAt
	f.account.Version++
	return true, nil
}

func (f *fakeProviderAccountRepo) Suspend(_ context.Context, id, expectedVersion int64, reason string, _ time.Time) (bool, error) {
	f.suspended = append(f.suspended, providerCall{ID: id, Version: expectedVersion, Reason: reason})
	if !f.suspendOK {
		return false, nil
	}
	f.account.Status = "SUSPENDED"
	f.account.Version++
	return true, nil
}

func (f *fakeProviderAccountRepo) Revoke(_ context.Context, id, expectedVersion int64, reason string, _ time.Time) (bool, error) {
	f.revoked = append(f.revoked, providerCall{ID: id, Version: expectedVersion, Reason: reason})
	if !f.revokeOK {
		return false, nil
	}
	f.account.Status = "REVOKED"
	f.account.Version++
	return true, nil
}

func (f *fakeOpRepo) FailOpenForIssuer(_ context.Context, in domain.FailOpenOperationsForIssuer) (int64, error) {
	f.failOpen = append(f.failOpen, in)
	return f.openCount, nil
}

func (f *fakeOpRepo) CountOpenForIssuer(context.Context, int64) (int64, error) {
	return f.openCount, nil
}

func (f *fakeOpRepo) GetViewForSeller(_ context.Context, id, storeID int64) (domain.OperationView, error) {
	if f.sellerViewErr != nil {
		return domain.OperationView{}, f.sellerViewErr
	}
	f.sellerViews = append(f.sellerViews, [2]int64{id, storeID})
	return domain.OperationView{Operation: f.stored, IssuerRefID: storeID}, nil
}

func (f *fakeComplaintRepo) GetForSeller(_ context.Context, id, storeID int64) (domain.Complaint, error) {
	if f.sellerErr != nil {
		return domain.Complaint{}, f.sellerErr
	}
	f.sellerReads = append(f.sellerReads, [2]int64{id, storeID})
	return f.stored, nil
}

func (f *fakeComplaintRepo) MarkSellerResponded(_ context.Context, id, storeID, expectedVersion int64, dueAt, _ time.Time) (bool, error) {
	f.responded = append(f.responded, complaintSellerCall{ID: id, StoreID: storeID, Version: expectedVersion, DueAt: dueAt})
	if f.casFails {
		return false, nil
	}
	f.stored.Status = "SELLER_RESPONDED"
	f.stored.BuyerReviewDueAt = &dueAt
	f.stored.Version++
	return true, nil
}

func (f *fakeComplaintRepo) EscalateBySeller(_ context.Context, id, storeID, expectedVersion int64, _ time.Time) (bool, error) {
	f.escalated = append(f.escalated, complaintSellerCall{ID: id, StoreID: storeID, Version: expectedVersion})
	if f.casFails {
		return false, nil
	}
	f.stored.Status = "ESCALATED_TO_ADM"
	f.stored.Version++
	return true, nil
}

func (f *fakeComplaintRepo) ListEvents(context.Context, int64) ([]domain.ComplaintEvent, error) {
	return nil, nil
}

type complaintSellerCall struct {
	ID      int64
	StoreID int64
	Version int64
	DueAt   time.Time
}

type fakeUnlockRepo struct {
	domain.ManualUnlockRepository

	rows []domain.ManualUnlock

	expired  int
	created  []domain.NewManualUnlock
	decided  []domain.DecideManualUnlock
	takenNow bool
}

func (f *fakeUnlockRepo) ExpireStale(_ context.Context, operationID int64, now time.Time) (int64, error) {
	n := int64(0)
	for i := range f.rows {
		r := &f.rows[i]
		if r.OperationID == operationID && r.Status == domain.ManualUnlockAwaitingSecondApproval && !now.Before(r.ExpiresAt) {
			r.Status = domain.ManualUnlockExpired
			n++
		}
	}
	f.expired += int(n)
	return n, nil
}

func (f *fakeUnlockRepo) Create(_ context.Context, in domain.NewManualUnlock) (domain.ManualUnlock, bool, error) {
	f.created = append(f.created, in)
	if f.takenNow {
		return domain.ManualUnlock{}, true, nil
	}
	row := domain.ManualUnlock{
		ID:                      in.ID,
		OperationID:             in.OperationID,
		Status:                  domain.ManualUnlockAwaitingSecondApproval,
		RequestedByAccountID:    in.RequestedByAccountID,
		RequestReason:           in.RequestReason,
		ProviderCheckEvidence:   in.ProviderCheckEvidence,
		ProviderCheckedAt:       in.ProviderCheckedAt,
		RequestedAt:             in.Now,
		ExpiresAt:               in.ExpiresAt,
		CancelEvidenceKind:      in.CancelEvidenceKind,
		CancelEvidenceObjectKey: in.CancelEvidenceObjectKey,
	}
	f.rows = append(f.rows, row)
	return row, false, nil
}

func (f *fakeUnlockRepo) GetByID(_ context.Context, id int64) (domain.ManualUnlock, error) {
	for _, r := range f.rows {
		if r.ID == id {
			return r, nil
		}
	}
	return domain.ManualUnlock{}, notFoundErr(bizcode.InvoiceJobNotFound)
}

func (f *fakeUnlockRepo) GetOpen(_ context.Context, operationID int64, now time.Time) (domain.ManualUnlock, bool, error) {
	for _, r := range f.rows {
		if r.OperationID == operationID && r.Status == domain.ManualUnlockAwaitingSecondApproval && now.Before(r.ExpiresAt) {
			return r, true, nil
		}
	}
	return domain.ManualUnlock{}, false, nil
}

func (f *fakeUnlockRepo) GetLatest(_ context.Context, operationID int64) (domain.ManualUnlock, bool, error) {
	for i := len(f.rows) - 1; i >= 0; i-- {
		if f.rows[i].OperationID == operationID {
			return f.rows[i], true, nil
		}
	}
	return domain.ManualUnlock{}, false, nil
}

func (f *fakeUnlockRepo) Decide(_ context.Context, in domain.DecideManualUnlock) (bool, error) {
	f.decided = append(f.decided, in)
	for i := range f.rows {
		r := &f.rows[i]
		switch {
		case r.ID != in.ID, r.OperationID != in.OperationID:
			continue
		case r.Status != domain.ManualUnlockAwaitingSecondApproval:
			return false, nil
		case !in.Now.Before(r.ExpiresAt):
			return false, nil
		case r.RequestedByAccountID == in.ApprovedByAccountID:
			return false, nil
		case r.Version != in.ExpectedVersion:
			return false, nil
		}
		approver := in.ApprovedByAccountID
		decidedAt := in.Now
		reason := in.DecisionReason
		r.Status = in.NextStatus
		r.ApprovedByAccountID = &approver
		r.DecidedAt = &decidedAt
		r.DecisionReason = &reason
		r.Version++
		return true, nil
	}
	return false, nil
}

type fakeCutoverRepo struct {
	domain.ProviderCutoverRepository

	rows   []domain.ProviderCutover
	closed int
}

func (f *fakeCutoverRepo) CloseOpen(_ context.Context, providerAccountID int64, now time.Time) (int64, error) {
	n := int64(0)
	for i := range f.rows {
		r := &f.rows[i]
		if r.ProviderAccountID == providerAccountID && r.DeactivatedAt == nil {
			t := now
			r.DeactivatedAt = &t
			n++
		}
	}
	f.closed += int(n)
	return n, nil
}

func (f *fakeCutoverRepo) Create(_ context.Context, in domain.NewProviderCutover) (domain.ProviderCutover, error) {
	row := domain.ProviderCutover{
		ID:                 int64(len(f.rows) + 1),
		ProviderAccountID:  in.ProviderAccountID,
		IssuerID:           in.IssuerID,
		AccountVersion:     in.AccountVersion,
		CutoverAt:          in.CutoverAt,
		Mode:               "AMEGO_AUTO",
		CreatedByAccountID: in.CreatedByAccountID,
		CreatedAt:          in.Now,
	}
	f.rows = append(f.rows, row)
	return row, nil
}

func (f *fakeCutoverRepo) ListForAdmin(_ context.Context, providerAccountID int64, _ domain.Page) ([]domain.ProviderCutover, error) {
	out := make([]domain.ProviderCutover, 0, len(f.rows))
	for i := len(f.rows) - 1; i >= 0; i-- {
		if f.rows[i].ProviderAccountID == providerAccountID {
			out = append(out, f.rows[i])
		}
	}
	return out, nil
}

func (f *fakeCutoverRepo) CountForAdmin(_ context.Context, providerAccountID int64) (int64, error) {
	n := int64(0)
	for _, r := range f.rows {
		if r.ProviderAccountID == providerAccountID {
			n++
		}
	}
	return n, nil
}

func (f *fakeProvider) IssueAllowance(_ context.Context, _ amego.Credential, req amego.AllowanceRequest) (*amego.AllowanceResult, error) {
	f.allowanceCalls++
	if f.allowanceFn != nil {
		return f.allowanceFn(req)
	}
	return nil, fmt.Errorf("fakeProvider: unexpected IssueAllowance(%s)", req.AllowanceNumber)
}

func (f *fakeProvider) QueryAllowance(_ context.Context, _ amego.Credential, no string) (*amego.AllowanceDetail, error) {
	if f.allowanceQueryFn != nil {
		return f.allowanceQueryFn(no)
	}
	return nil, fmt.Errorf("fakeProvider: unexpected QueryAllowance(%s)", no)
}

func (f *fakeProvider) VoidInvoice(_ context.Context, _ amego.Credential, req amego.VoidRequest) (*amego.VoidAccepted, error) {
	if f.voidFn != nil {
		return f.voidFn(req)
	}
	return nil, fmt.Errorf("fakeProvider: unexpected VoidInvoice(%s) — 開票軸的測試不該打 f0501", req.CancelInvoiceNumber)
}

func (f *fakeProvider) QueryInvoiceByNumber(_ context.Context, _ amego.Credential, number string) (*amego.InvoiceDetail, error) {
	if f.queryByNumberFn != nil {
		return f.queryByNumberFn(number)
	}
	return nil, fmt.Errorf("fakeProvider: unexpected QueryInvoiceByNumber(%s)", number)
}

type fakeCorrections struct {
	openByDoc     map[int64]domain.CorrectionRequest
	failedByDoc   map[int64]domain.CorrectionRequest
	latestByOrder map[string]domain.CorrectionRequest
	completed     []int64
	reissueFail   []int64
	retried       []int64
	completeOK    bool
	failErr       error
}

func (f *fakeCorrections) GetByID(context.Context, int64) (domain.CorrectionRequest, error) {
	return domain.CorrectionRequest{}, pkgerrors.NewBusiness(bizcode.InvoiceCorrectionNotAllowed, "no correction")
}

func (f *fakeCorrections) GetOpenByDocument(_ context.Context, documentID int64) (domain.CorrectionRequest, error) {
	if c, ok := f.openByDoc[documentID]; ok {
		return c, nil
	}
	return domain.CorrectionRequest{}, pkgerrors.NewBusiness(bizcode.InvoiceCorrectionNotAllowed, "no open correction")
}

func (f *fakeCorrections) GetReissueFailedByDocument(_ context.Context, documentID int64) (domain.CorrectionRequest, error) {
	if c, ok := f.failedByDoc[documentID]; ok {
		return c, nil
	}
	return domain.CorrectionRequest{}, pkgerrors.NewBusiness(bizcode.InvoiceCorrectionNotAllowed, "no reissue-failed correction")
}

func (f *fakeCorrections) GetLatestByOrder(_ context.Context, orderNo string, _ int64) (domain.CorrectionRequest, error) {
	if c, ok := f.latestByOrder[orderNo]; ok {
		return c, nil
	}
	return domain.CorrectionRequest{}, pkgerrors.NewBusiness(bizcode.InvoiceCorrectionNotAllowed, "no correction")
}

func (f *fakeCorrections) RetryReissue(_ context.Context, id, _ int64, _ time.Time) (bool, error) {
	f.retried = append(f.retried, id)
	return true, nil
}

func (f *fakeCorrections) GetForBuyer(context.Context, int64, int64, string) (domain.CorrectionRequest, error) {
	return domain.CorrectionRequest{}, pkgerrors.NewBusiness(bizcode.InvoiceCorrectionNotAllowed, "no correction")
}

func (f *fakeCorrections) Insert(context.Context, domain.NewCorrectionRequest) (domain.CorrectionRequest, bool, error) {
	return domain.CorrectionRequest{}, false, errors.New("fakeCorrections: unexpected Insert")
}

func (f *fakeCorrections) Reject(context.Context, domain.RejectCorrection) (bool, error) {
	return false, errors.New("fakeCorrections: unexpected Reject")
}

func (f *fakeCorrections) MarkUpdatedBeforeIssue(context.Context, int64, time.Time) (bool, error) {
	return false, errors.New("fakeCorrections: unexpected MarkUpdatedBeforeIssue")
}

func (f *fakeCorrections) StartVoidReissue(context.Context, int64, int64, time.Time) (bool, error) {
	return false, errors.New("fakeCorrections: unexpected StartVoidReissue")
}

func (f *fakeCorrections) MarkReissueFailed(_ context.Context, id int64, _ time.Time) (bool, error) {
	f.reissueFail = append(f.reissueFail, id)
	return true, f.failErr
}

func (f *fakeCorrections) Complete(_ context.Context, id, _ int64, _ time.Time) (bool, error) {
	f.completed = append(f.completed, id)
	return f.completeOK, f.failErr
}

type fakeReceiptRenderer struct {
	in    domain.ReceiptData
	calls int
	err   error
}

func (f *fakeReceiptRenderer) Render(d domain.ReceiptData) ([]byte, error) {
	f.calls++
	f.in = d
	if f.err != nil {
		return nil, f.err
	}
	return []byte("%PDF-1.3\nfake\n%%EOF"), nil
}

type fakeReceiptUploader struct {
	data        []byte
	filename    string
	contentType string
	refID       string
	calls       int
	key         string
	err         error
}

func (f *fakeReceiptUploader) UploadSecure(
	_ context.Context, data []byte, filename, contentType, refID string,
) (string, error) {
	f.calls++
	f.data, f.filename, f.contentType, f.refID = data, filename, contentType, refID
	if f.err != nil {
		return "", f.err
	}
	if f.key == "" {
		return "secure/receipt/fake.pdf", nil
	}
	return f.key, nil
}
