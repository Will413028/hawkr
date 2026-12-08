package domain

import (
	"context"
	"encoding/json"
	"time"
)

type ProviderAccount struct {
	ID                   int64
	IssuerID             int64
	Provider             string
	ProviderTaxID        string
	CredentialKeyVersion int16
	CredentialLast4      string
	Status               string
	StatusReason         *string
	VerifiedAt           *time.Time
	AutomationCutoverAt  *time.Time
	LastHealthCheckedAt  *time.Time
	HealthCheckNextAt    time.Time
	BreakerOpenedAt      *time.Time
	BreakerProbeSuccess  int16

	HasPendingCredential bool
	PendingLast4         *string
	RotationStartedAt    *time.Time
	Version              int64
	CreatedAt            time.Time
	UpdatedAt            time.Time

	CredentialUpdatedAt *time.Time
}

type Issuer struct {
	ID          int64
	IssuerType  string
	IssuerRefID int64
	DisplayName string
	Status      string
	RetiredAt   *time.Time
	Version     int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type SellerTaxProfile struct {
	ID                int64
	IssuerID          int64
	ReviewStatus      string
	ClaimedObligation string
	EntityTaxType     *string
	LegalName         *string
	TaxID             *string
	ResponsiblePerson *string
	BusinessAddress   *string

	AttestedByAccountID     *int64
	AddressCity             *string
	AddressDistrict         *string
	DefaultTaxCategory      int16
	EvidenceObjectKeys      json.RawMessage
	AttestationVersion      *string
	AttestedAt              *time.Time
	SubmittedAt             *time.Time
	PendingValidUntil       *time.Time
	ExtensionCount          int16
	PendingOrderLimitCount  int32
	PendingOrderLimitAmount int64
	PendingOrderCount       int32
	PendingOrderAmount      int64
	ReviewNote              *string

	ReviewNoteAt       *time.Time
	ApprovedAt         *time.Time
	CooldownUntil      *time.Time
	ApprovalValidUntil *time.Time
	RecheckReason      *string

	ReceiptAuthorizedAt         *time.Time
	ReceiptConsentVersion       *string
	ReceiptApprovalBasisKey     *string
	ReceiptApprovalBasisAssetID *int64
	ViolationWindowDays         int16
	ViolationThreshold          int16
	SuspensionDays              int16
	Version                     int64
	CreatedAt                   time.Time
	UpdatedAt                   time.Time
}

type Document struct {
	ID                          int64
	IssuerID                    int64
	IssuerNameSnapshot          string
	IssuerTaxIDSnapshot         *string
	SourceType                  string
	SourceRef                   *string
	TriggerType                 string
	RecipientType               string
	RecipientRefID              *int64
	RecipientName               string
	RecipientTaxID              string
	RecipientEmailCiphertext    *string
	RecipientEmailHash          *string
	RecipientPhoneCiphertext    *string
	CarrierType                 *string
	CarrierId1Ciphertext        *string
	CarrierId2Ciphertext        *string
	CarrierValueHash            *string
	DonationCode                *string
	DocumentKind                string
	FulfillmentMode             string
	Status                      string
	NotApplicableReason         *string
	ManualReasonCode            *string
	CancelReasonCode            *string
	CancelReason                *string
	SnapshotVersion             int32
	IssueAttemptSeq             int32
	ProviderAccountVersion      *int64
	SupersededByID              *int64
	OriginalDocumentID          *int64
	SalesAmount                 int64
	FreeTaxSalesAmount          int64
	ZeroTaxSalesAmount          int64
	TaxAmount                   int64
	TotalAmount                 int64
	TaxType                     int16
	TaxRateBps                  int32
	AllowanceTotalAmount        int64
	VoidedAt                    *time.Time
	Provider                    *string
	ProviderRequestNo           *string
	ProviderInvoiceNo           *string
	ProviderRandomCode          *string
	ProviderIssuedAt            *time.Time
	ExternalInvoiceNo           *string
	ExternalInvoiceDate         *time.Time
	ExternalReportedAt          *time.Time
	ProviderUploadStatus        *int16
	ProviderUploadCheckedAt     *time.Time
	UploadRecheckNextAt         *time.Time
	UploadRecheckAttempts       int16
	ReceiptNo                   *string
	ReceiptAuthorizationVersion *string
	PdfObjectKey                *string
	PdfFetchNextAt              *time.Time
	PdfFetchAttempts            int16
	InvoiceDateTaipei           *time.Time
	TaxPeriodCode               *string
	IssueNotBefore              time.Time

	PaidAt              *time.Time
	StatutoryDeadlineAt *time.Time
	SourceSnapshot      json.RawMessage

	NotificationResentAt    *time.Time
	NotificationResendCount int32
	Version                 int64
	CreatedAt               time.Time
	UpdatedAt               time.Time
}

type DocumentLine struct {
	ID                int64
	DocumentID        int64
	LineSeq           int32
	LineType          string
	OrderItemID       *int64
	SkuID             *string
	Description       string
	Unit              *string
	Quantity          int32
	UnitPrice         int64
	NetAmount         int64
	TaxCategory       int16
	TaxRateBps        int32
	Remark            *string
	AllocatedDiscount int64
	AllowanceableBase int64
	AllowancedAmount  int64
	CreatedAt         time.Time
}

type Operation struct {
	ID                  int64
	DocumentID          int64
	AdjustmentID        *int64
	OperationType       string
	OperationKey        string
	ProviderRequestNo   string
	Status              string
	RequestSnapshotHash string
	AttemptCount        int32
	MaxAttempts         int32
	NextAttemptAt       time.Time
	HeldUntil           *time.Time
	RecheckListPage     int16
	StatutoryDeadlineAt *time.Time
	ProviderCode        *string
	ProviderMessage     *string
	UnknownResult       bool
	UnknownSince        *time.Time
	CancelRequestedBy   *int64
	CancelRequestedAt   *time.Time
	CancelConfirmedBy   *int64
	CancelConfirmedAt   *time.Time
	CancelReasonCode    *string
	CancelReason        *string
	StartedAt           *time.Time
	CompletedAt         *time.Time
	LastError           *string
	Version             int64
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

type Adjustment struct {
	ID                      int64
	DocumentID              int64
	AdjustmentType          string
	Status                  string
	TriggerKind             string
	RefundNo                *string
	CorrectionRequestID     *int64
	AllowanceNumber         *string
	AllowanceDateTaipei     *time.Time
	NetAmountExTax          *int64
	TaxAmount               *int64
	GrossAmount             *int64
	VoidReasonCode          *string
	VoidReasonDetail        *string
	BlockedReasonCode       *string
	CancelReasonCode        *string
	ProviderConfirmedAt     *time.Time
	ProviderUploadStatus    *int16
	ProviderUploadCheckedAt *time.Time
	PdfObjectKey            *string
	Version                 int64
	CreatedAt               time.Time
	UpdatedAt               time.Time
}

type AdjustmentLine struct {
	ID                  int64
	AdjustmentID        int64
	LineSeq             int32
	SourceLineID        *int64
	OriginalInvoiceNo   string
	OriginalInvoiceDate *time.Time
	OriginalDescription string
	Quantity            int32
	UnitPriceExTax      int64
	NetAmountExTax      int64
	TaxAmount           int64
	TaxCategory         int16
	CreatedAt           time.Time
}

type Complaint struct {
	ID                 int64
	DocumentID         int64
	IssuerID           int64
	OrderNo            *string
	ComplainantBuyerID int64
	ReasonCode         string
	Description        *string
	Status             string
	SlaDueAt           time.Time
	OverdueAt          *time.Time
	BuyerReviewDueAt   *time.Time
	FirstRespondedAt   *time.Time
	ResolvedAt         *time.Time
	ResolutionCode     *string
	ResolutionNote     *string
	ReopenCount        int16
	ReopenAllowedAfter *time.Time
	DecidedByAccountID *int64
	DecidedAt          *time.Time
	Version            int64
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

type ComplaintEvent struct {
	ID                   int64
	ComplaintID          int64
	EventType            string
	Action               *string
	ActorType            string
	ActorAccountID       *int64
	Message              *string
	AttachmentObjectKeys json.RawMessage
	OccurredAt           time.Time
}

type CorrectionRequest struct {
	ID                      int64
	DocumentID              int64
	RequestedByBuyerID      int64
	ExpectedSnapshotVersion int32
	BeforePayload           json.RawMessage
	AfterPayload            json.RawMessage
	Status                  string
	HandlingMode            *string
	RejectReasonCode        *string
	RejectReasonDetail      *string
	VoidAdjustmentID        *int64
	ReissuedDocumentID      *int64
	Version                 int64
	CreatedAt               time.Time
	UpdatedAt               time.Time
	CompletedAt             *time.Time
}

type BuyerPreference struct {
	ID                     int64
	BuyerID                int64
	PreferenceKind         string
	CarrierType            *string
	CarrierValueCiphertext *string
	CarrierValueHash       *string
	CarrierValueMask       *string
	TaxID                  *string
	TaxTitle               *string
	DonationCode           *string
	Label                  *string
	IsDefault              bool
	SupersededAt           *time.Time
	SupersededByID         *int64
	DeletedAt              *time.Time
	CreatedAt              time.Time
	UpdatedAt              time.Time
}

type InboxEvent struct {
	ID                int64
	EventID           string
	EventType         string
	RoutingKey        string
	Exchange          string
	BusinessDedupKey  string
	AggregateRef      *string
	Payload           json.RawMessage
	Status            string
	Disposition       *string
	DispositionReason *string
	AttemptCount      int32
	NextAttemptAt     time.Time
	DeferredUntil     *time.Time
	LastError         *string
	OccurredAt        time.Time
	ReceivedAt        time.Time
	ProcessedAt       *time.Time
	PayloadPurgedAt   *time.Time
}

type OutboxEvent struct {
	ID            int64
	AggregateType string
	AggregateID   int64
	EventType     string
	Exchange      string
	RoutingKey    string
	Payload       json.RawMessage
	Status        string
	AttemptCount  int32
	NextAttemptAt time.Time
	LastError     *string
	CreatedAt     time.Time
	CompletedAt   *time.Time
}

type StatusHistoryEntry struct {
	ID             int64
	SubjectType    string
	SubjectID      int64
	FromStatus     *string
	ToStatus       string
	ReasonCode     *string
	ReasonDetail   *string
	ActorType      string
	ActorAccountID *int64
	CorrelationID  *string
	OccurredAt     time.Time
}

type ProviderAuditLogEntry struct {
	ID              int64
	OperationID     *int64
	IssuerID        int64
	Provider        string
	Endpoint        string
	AttemptSeq      int32
	RequestMasked   json.RawMessage
	ResponseMasked  json.RawMessage
	RawBodyHash     string
	HttpStatus      *int32
	ProviderCode    *string
	ProviderMessage *string
	LatencyMs       *int32
	ErrorKind       *string
	CorrelationID   *string
	OccurredAt      time.Time
}

type AdminAuditLogEntry struct {
	ID                     int64
	ActorAccountID         int64
	Action                 string
	ResourceType           string
	ResourceID             int64
	BeforeState            json.RawMessage
	AfterState             json.RawMessage
	ReasonCode             string
	ReasonDetail           string
	ApprovalActorAccountID *int64
	TraceID                *string
	RequestID              *string
	CorrelationID          *string
	ClientIp               *string
	UserAgent              *string
	OccurredAt             time.Time
}

type NewProviderAccount struct {
	ID                int64
	IssuerID          int64
	Provider          string
	ProviderTaxID     string
	AppKey            string
	Status            string
	HealthCheckNextAt time.Time
}

type StartCredentialRotation struct {
	ID              int64
	ProviderTaxID   string
	AppKey          string
	ExpectedVersion int64
}

type PromoteCredential struct {
	ID              int64
	ProviderTaxID   string
	AppKey          string
	NextStatus      string
	ExpectedVersion int64
}

type UpdateProviderAccountStatus struct {
	ID                int64
	NextStatus        string
	StatusReason      *string
	VerifiedAt        *time.Time
	HealthCheckNextAt time.Time
	ExpectedVersion   int64
}

type ResubmitProviderCredential struct {
	ID                int64
	ProviderTaxID     string
	AppKey            string
	HealthCheckNextAt time.Time
	ExpectedVersion   int64
}

type LandProviderVerification struct {
	ID           int64
	NextStatus   string
	StatusReason string
	VerifiedAt   *time.Time

	BreakerOpenedAt *time.Time
	NextCheckAt     time.Time
	ExpectedVersion int64
	Now             time.Time
}

type RecordHealthCheckResult struct {
	ID                  int64
	CheckedAt           time.Time
	NextCheckAt         time.Time
	NextStatus          string
	StatusReason        *string
	BreakerOpenedAt     *time.Time
	BreakerProbeSuccess int16
}

type FailOpenOperationsForIssuer struct {
	IssuerID         int64
	CancelReasonCode string
	LastError        string
	Now              time.Time
}

type ProviderAccountRepository interface {
	GetByID(ctx context.Context, id int64) (ProviderAccount, error)
	GetByIssuer(ctx context.Context, issuerID int64, provider string) (ProviderAccount, error)
	ListActive(ctx context.Context) ([]ProviderAccount, error)

	FetchDueHealthChecks(ctx context.Context, now, unavailableSinceFloor time.Time, limit int32) ([]ProviderAccount, error)
	ClaimHealthCheck(ctx context.Context, id int64, now, leaseUntil, unavailableSinceFloor time.Time) (bool, error)
	RecordHealthCheckResult(ctx context.Context, in RecordHealthCheckResult) error

	Create(ctx context.Context, in NewProviderAccount) error
	StartCredentialRotation(ctx context.Context, in StartCredentialRotation) error
	PromoteCredential(ctx context.Context, in PromoteCredential) error
	UpdateStatus(ctx context.Context, in UpdateProviderAccountStatus) error

	ResubmitCredential(ctx context.Context, in ResubmitProviderCredential) (ok bool, taken bool, err error)

	StartVerification(ctx context.Context, id, expectedVersion int64, now time.Time) (bool, error)

	LandVerification(ctx context.Context, in LandProviderVerification) (bool, error)

	FailVerificationFromActive(ctx context.Context, in LandProviderVerification) (bool, error)

	TouchHealthCheck(ctx context.Context, id, expectedVersion int64, now, nextCheckAt time.Time) (bool, error)

	AbortCredentialRotation(ctx context.Context, id, expectedVersion int64, statusReason string, now time.Time) (bool, error)

	SetAutomationCutover(ctx context.Context, id, expectedVersion int64, cutoverAt, now time.Time) (bool, error)

	Suspend(ctx context.Context, id, expectedVersion int64, reason string, now time.Time) (bool, error)
	Revoke(ctx context.Context, id, expectedVersion int64, reason string, now time.Time) (bool, error)

	MatchesCurrentCredential(ctx context.Context, id int64, providerTaxID, appKey string) (bool, error)

	WithDecryptedCredential(ctx context.Context, id int64, fn func(providerTaxID, appKey string) error) error

	GetByStoreID(ctx context.Context, storeID int64, provider string) (ProviderAccount, error)

	ListForAdmin(ctx context.Context, in AdminProviderAccountQuery) ([]AdminProviderAccountItem, error)
	CountForAdmin(ctx context.Context, in AdminProviderAccountQuery) (int64, error)
}

type IssuerRepository interface {
	GetByID(ctx context.Context, id int64) (Issuer, error)
	GetByRef(ctx context.Context, issuerType string, issuerRefID int64) (Issuer, error)

	Create(ctx context.Context, in NewIssuer) (Issuer, bool, error)

	UpdateDisplayName(ctx context.Context, id int64, displayName string, now time.Time) (bool, error)
}

type NewIssuer struct {
	ID          int64
	IssuerType  string
	IssuerRefID int64
	DisplayName string
	Now         time.Time
}

func (p SellerTaxProfile) EvidenceKeys() []string {
	if len(p.EvidenceObjectKeys) == 0 {
		return nil
	}
	var out []string
	if err := json.Unmarshal(p.EvidenceObjectKeys, &out); err != nil {
		return nil
	}
	return out
}

type SellerTaxProfileRepository interface {
	GetByID(ctx context.Context, id int64) (SellerTaxProfile, error)
	GetByIssuer(ctx context.Context, issuerID int64) (SellerTaxProfile, error)
	CountApprovalRecheckDue(ctx context.Context, now time.Time) (int64, error)

	BumpPendingOrderCounters(ctx context.Context, id, orderAmount int64, now time.Time) error

	ExpirePending(ctx context.Context, now, cooldownUntil time.Time, limit int32) ([]SellerTaxProfile, error)

	ConfirmReceiptAuthorization(ctx context.Context, in ConfirmReceiptAuthorization) (bool, error)

	GetByStoreID(ctx context.Context, storeID int64) (SellerTaxProfile, error)
	ListReviewsForAdmin(ctx context.Context, in AdminTaxReviewQuery) ([]AdminTaxReviewItem, error)
	CountReviewsForAdmin(ctx context.Context, in AdminTaxReviewQuery) (int64, error)

	Create(ctx context.Context, id, issuerID int64, now time.Time) (SellerTaxProfile, bool, error)

	ResetToDraft(ctx context.Context, id int64, now time.Time) (bool, error)

	UpdateDraft(ctx context.Context, in UpdateSellerTaxDraft) (bool, error)

	Submit(ctx context.Context, id, expectedVersion int64, attestationVersion string, attestedBy int64, pendingValidUntil, now time.Time) (bool, error)

	Attest(ctx context.Context, id, expectedVersion int64, attestationVersion string, attestedBy int64, now time.Time) (bool, error)

	RequestSupplement(ctx context.Context, id, expectedVersion int64, note string, now time.Time) (bool, error)

	Approve(ctx context.Context, in ApproveSellerTaxProfile) (bool, error)

	Reject(ctx context.Context, id, expectedVersion int64, note string, cooldownUntil, now time.Time) (bool, error)

	ExtendPending(ctx context.Context, id, expectedVersion int64, pendingValidUntil time.Time, note string, now time.Time) (bool, error)

	ReopenReview(ctx context.Context, id, expectedVersion int64, recheckReason string, now time.Time) (bool, error)

	Revoke(ctx context.Context, id, expectedVersion int64, note string, now time.Time) (bool, error)

	KeepUnderReview(ctx context.Context, id, expectedVersion int64, note string, now time.Time) (bool, error)
}

type UpdateSellerTaxDraft struct {
	ID                 int64
	ExpectedVersion    int64
	ClaimedObligation  string
	EntityTaxType      string
	LegalName          string
	TaxID              string
	ResponsiblePerson  string
	BusinessAddress    string
	AddressCity        string
	AddressDistrict    string
	DefaultTaxCategory int16
	EvidenceObjectKeys []string
	ReviewNote         string
	Now                time.Time
}

type NewDocument struct {
	ID                  int64
	IssuerID            int64
	IssuerNameSnapshot  string
	IssuerTaxIDSnapshot string
	SourceType          string
	SourceRef           string
	TriggerType         string
	RecipientType       string
	RecipientRefID      *int64
	RecipientName       string
	RecipientTaxID      string

	RecipientEmail string
	RecipientPhone string
	CarrierID1     string
	CarrierID2     string

	CarrierType  string
	DonationCode string

	DocumentKind        string
	FulfillmentMode     string
	Status              string
	NotApplicableReason string

	SnapshotVersion        int32
	IssueAttemptSeq        int32
	ProviderAccountVersion *int64
	OriginalDocumentID     *int64

	SalesAmount        int64
	FreeTaxSalesAmount int64
	ZeroTaxSalesAmount int64
	TaxAmount          int64
	TotalAmount        int64
	TaxType            int16
	TaxRateBps         int32

	Provider          string
	ProviderRequestNo string

	ReceiptNo                   string
	ReceiptAuthorizationVersion string

	InvoiceDateTaipei *time.Time
	TaxPeriodCode     string

	IssueNotBefore time.Time

	PaidAt *time.Time

	StatutoryDeadlineAt *time.Time

	SourceSnapshot json.RawMessage
	Now            time.Time
}

type NewDocumentLine struct {
	LineSeq           int32
	LineType          string
	OrderItemID       int64
	SkuID             string
	Description       string
	Unit              string
	Quantity          int32
	UnitPrice         int64
	NetAmount         int64
	TaxCategory       int16
	TaxRateBps        int32
	Remark            string
	AllocatedDiscount int64
	AllowanceableBase int64
}

type MarkDocumentResolvedExternally struct {
	ID                  int64
	ExternalInvoiceNo   string
	ExternalInvoiceDate time.Time
	ExternalReportedAt  time.Time
	Now                 time.Time
}

type MarkReceiptIssued struct {
	ID int64

	PdfObjectKey string

	AuthorizationVersion string

	IssuedAt time.Time
	Now      time.Time
}

type MarkDocumentIssued struct {
	ID                  int64
	Provider            string
	ProviderInvoiceNo   string
	ProviderRandomCode  string
	ProviderIssuedAt    *time.Time
	InvoiceDateTaipei   *time.Time
	TaxPeriodCode       string
	PdfFetchNextAt      *time.Time
	UploadRecheckNextAt *time.Time
	Now                 time.Time
}

type RecipientSecrets struct {
	Email      string
	Phone      string
	CarrierID1 string
	CarrierID2 string
}

type DocumentRepository interface {
	Create(ctx context.Context, in NewDocument) (doc Document, inserted bool, err error)

	InsertLines(ctx context.Context, documentID int64, lines []NewDocumentLine, now time.Time) error

	LockForCorrection(ctx context.Context, documentID int64) (Document, error)

	DeleteLines(ctx context.Context, documentID int64) (int64, error)

	ReviseSnapshot(ctx context.Context, in ReviseDocumentSnapshot) (bool, error)

	NextReceiptNo(ctx context.Context) (string, error)

	MarkIssuing(ctx context.Context, id int64, now time.Time) (bool, error)
	MarkIssued(ctx context.Context, in MarkDocumentIssued) (bool, error)

	MarkIssueFailed(ctx context.Context, id int64, reasonCode string, now time.Time) (bool, error)
	MarkPendingRetry(ctx context.Context, id int64, now time.Time) (bool, error)
	MarkAwaitingManual(ctx context.Context, id int64, manualReasonCode string, now time.Time) (bool, error)

	MarkReceiptIssued(ctx context.Context, in MarkReceiptIssued) (bool, error)

	ResumeFromManual(ctx context.Context, id, expectedVersion int64, now time.Time) (bool, error)

	MarkVoiding(ctx context.Context, id int64, now time.Time) (bool, error)

	MarkVoided(ctx context.Context, id int64, now time.Time) (bool, error)

	RestoreToIssued(ctx context.Context, id int64, now time.Time) (bool, error)

	MarkSuperseded(ctx context.Context, id, supersededBy int64, now time.Time) (bool, error)

	CancelBeforeIssue(ctx context.Context, id int64, reasonCode, reason string, now time.Time) (bool, error)

	MarkResolvedExternally(ctx context.Context, in MarkDocumentResolvedExternally) (bool, error)

	WithDecryptedRecipient(ctx context.Context, id int64, fn func(RecipientSecrets) error) error

	GetByID(ctx context.Context, id int64) (Document, error)
	GetBySourceRef(ctx context.Context, sourceRef string) (Document, error)

	GetByProviderRequestNo(ctx context.Context, providerRequestNo string) (Document, error)

	GetForBuyer(ctx context.Context, sourceRef string, buyerID int64) (Document, error)
	ListLines(ctx context.Context, documentID int64) ([]DocumentLine, error)

	AddAllowanceTotal(ctx context.Context, documentID, delta int64, now time.Time) (bool, error)

	AddLineAllowancedAmount(ctx context.Context, lineID, delta int64, now time.Time) (bool, error)
	FetchApproachingStatutoryDeadlines(ctx context.Context, threshold time.Time, limit int32) ([]Document, error)

	ListOrderDocumentsForBuyer(ctx context.Context, sourceRef string, buyerID int64) ([]Document, error)

	GetForBuyerByID(ctx context.Context, id, buyerID int64) (Document, error)
	ListForBuyer(ctx context.Context, in BuyerDocumentQuery) ([]Document, error)
	CountForBuyer(ctx context.Context, in BuyerDocumentQuery) (int64, error)

	GetForSeller(ctx context.Context, id, storeID int64) (SellerDocumentItem, error)

	ClaimNotificationResend(ctx context.Context, id int64, windowStart, now time.Time) (seq int32, claimed bool, err error)
	ListForSeller(ctx context.Context, in SellerDocumentQuery) ([]SellerDocumentItem, error)
	CountForSeller(ctx context.Context, in SellerDocumentQuery) (int64, error)

	ListRecentForIssuer(ctx context.Context, issuerID int64, limit int32) ([]Document, error)

	ListReceivedForSeller(ctx context.Context, in ReceivedDocumentQuery) ([]ReceivedDocumentItem, error)
	CountReceivedForSeller(ctx context.Context, in ReceivedDocumentQuery) (int64, error)

	ListForAdmin(ctx context.Context, in AdminDocumentQuery) ([]AdminDocumentItem, error)
	CountForAdmin(ctx context.Context, in AdminDocumentQuery) (int64, error)

	FetchDuePdfFetches(ctx context.Context, now time.Time, limit int32) ([]Document, error)
	ClaimPdfFetch(ctx context.Context, id int64, now, leaseUntil time.Time) (bool, error)
	MarkPdfFetchDone(ctx context.Context, id int64, objectKey string, now time.Time) error
	MarkPdfFetchStopped(ctx context.Context, id int64, now time.Time) error
	UpdatePdfFetchAttempt(ctx context.Context, id int64, nextAttemptAt, now time.Time) error

	FetchDueUploadRechecks(ctx context.Context, now time.Time, limit int32) ([]Document, error)
	ClaimUploadRecheck(ctx context.Context, id int64, now, leaseUntil time.Time) (bool, error)
	RecordUploadRecheckResult(ctx context.Context, id int64, providerUploadStatus *int16, now time.Time, nextAt *time.Time) error
}

type MarkRecheckResult struct {
	ID              int64
	NextStatus      string
	NextAttemptAt   time.Time
	ProviderCode    *string
	ProviderMessage *string
	CompletedAt     *time.Time
	LastError       *string

	CancelEvidenceKind *string
	CancelConfirmedAt  *time.Time
	Now                time.Time
}

type UpdateRecheckAttempt struct {
	ID              int64
	NextStatus      string
	NextAttemptAt   time.Time
	RecheckListPage int16
	ProviderCode    *string
	ProviderMessage *string
	Now             time.Time
}

type OperationRepository interface {
	Create(ctx context.Context, in NewOperation) (op Operation, inserted bool, err error)
	GetByID(ctx context.Context, id int64) (Operation, error)
	GetByKey(ctx context.Context, operationKey string) (Operation, error)

	ListByDocument(ctx context.Context, documentID int64) ([]Operation, error)

	GetViewForSeller(ctx context.Context, id, storeID int64) (OperationView, error)
	GetViewForAdmin(ctx context.Context, id int64) (OperationView, error)

	ListOrderExternalIssuances(ctx context.Context, storeID int64, orderNo string, allowedStatuses []string, page Page) ([]OperationView, error)
	CountOrderExternalIssuances(ctx context.Context, storeID int64, orderNo string, allowedStatuses []string) (int64, error)
	ListViewsForAdmin(ctx context.Context, in AdminOperationQuery) ([]OperationView, error)
	CountViewsForAdmin(ctx context.Context, in AdminOperationQuery) (int64, error)

	ListPriorityViewsForAdmin(ctx context.Context, in PriorityOperationQuery) ([]OperationView, error)

	Promote(ctx context.Context, id int64, nextStatus string, nextAttemptAt, now time.Time) (bool, error)

	CancelBeforeIssue(ctx context.Context, id int64, reasonCode, reason string, now time.Time) (bool, error)

	MarkWaitingConfirmation(ctx context.Context, in MarkOperationUnknown) (bool, error)

	MarkRetryExhausted(ctx context.Context, id int64, lastError string, now time.Time) (bool, error)

	MarkSellerActionRequired(ctx context.Context, in MarkOperationProviderResult) (bool, error)

	ConfirmCancel(ctx context.Context, in ConfirmOperationCancel) (bool, error)

	FetchDue(ctx context.Context, now time.Time, limit int32) ([]Operation, error)
	Claim(ctx context.Context, id int64, now, leaseUntil time.Time) (bool, error)
	MarkDone(ctx context.Context, id int64, now time.Time) (bool, error)
	MarkFailed(ctx context.Context, id int64, lastError string, now time.Time) (bool, error)

	MarkFailedWithProviderResult(ctx context.Context, in MarkOperationProviderResult) (bool, error)
	UpdateAttempt(ctx context.Context, id int64, attemptCount int32, nextAttemptAt time.Time, lastError *string, now time.Time) error

	FetchPendingRechecks(ctx context.Context, now time.Time, limit int32) ([]Operation, error)
	ClaimRecheck(ctx context.Context, id int64, now, leaseUntil time.Time) (bool, error)
	MarkRecheckResolved(ctx context.Context, in MarkRecheckResult) (bool, error)
	MarkRecheckUnresolved(ctx context.Context, in MarkRecheckResult) (bool, error)
	UpdateRecheckAttempt(ctx context.Context, in UpdateRecheckAttempt) (bool, error)

	Hold(ctx context.Context, id int64, now, heldUntil time.Time) (bool, error)

	ReleaseHold(ctx context.Context, id int64, now time.Time) (bool, error)

	ReleaseExpiredHolds(ctx context.Context, now time.Time) (int64, error)
	PromoteDueTriggers(ctx context.Context, now time.Time) (int64, error)
	PromoteSellerActionRequired(ctx context.Context, issuerID int64, now time.Time) (int64, error)

	CountCrossPeriodPending(ctx context.Context, now time.Time) (int64, error)

	AdminRetryAfterFix(ctx context.Context, id, expectedVersion int64, requestSnapshotHash string, now time.Time) (bool, error)

	AdminResetAttempts(ctx context.Context, id, expectedVersion int64, now time.Time) (bool, error)

	RequestCancel(ctx context.Context, in RequestOperationCancel) (bool, error)

	MarkResolvedExternally(ctx context.Context, id, expectedVersion int64, now time.Time) (bool, error)

	AllowManualProcess(ctx context.Context, id, expectedVersion, actorAccountID int64, now time.Time) (bool, error)

	FailOpenForIssuer(ctx context.Context, in FailOpenOperationsForIssuer) (int64, error)
	CountOpenForIssuer(ctx context.Context, issuerID int64) (int64, error)
}

type RequestOperationCancel struct {
	ID              int64
	ExpectedVersion int64
	ActorAccountID  int64
	ReasonCode      string
	ReasonDetail    string
	Now             time.Time
}

type NewOperation struct {
	ID                  int64
	DocumentID          int64
	AdjustmentID        int64
	OperationType       string
	OperationKey        string
	ProviderRequestNo   string
	RequestSnapshotHash string
	MaxAttempts         int32
	NextAttemptAt       time.Time
	StatutoryDeadlineAt *time.Time
	Now                 time.Time
}

type MarkOperationUnknown struct {
	ID              int64
	NextAttemptAt   time.Time
	ProviderCode    string
	ProviderMessage string
	LastError       string
	Now             time.Time
}

type ConfirmOperationCancel struct {
	ID                int64
	ExpectedVersion   int64
	ConfirmedBy       int64
	EvidenceKind      string
	EvidenceObjectKey *string
	Now               time.Time
}

type MarkOperationProviderResult struct {
	ID              int64
	ProviderCode    string
	ProviderMessage string
	LastError       string
	Now             time.Time
}

type NewOutboxEvent struct {
	AggregateType string
	AggregateID   int64
	EventType     string
	Exchange      string
	RoutingKey    string
	Payload       json.RawMessage
	NextAttemptAt time.Time
	Now           time.Time
}

type OutboxRepository interface {
	Insert(ctx context.Context, in NewOutboxEvent) (OutboxEvent, error)
	FetchPending(ctx context.Context, now time.Time, limit int32) ([]OutboxEvent, error)
	Claim(ctx context.Context, id int64, leaseUntil, claimableBefore time.Time) (bool, error)
	MarkDone(ctx context.Context, id int64, now time.Time) error

	Park(ctx context.Context, id int64, parkUntil time.Time, lastError string) (bool, error)

	UpdateAttempt(ctx context.Context, id int64, attemptCount int32, nextAttemptAt time.Time, lastError *string) error
	CountPending(ctx context.Context) (int64, error)
	OldestPendingCreatedAt(ctx context.Context) (*time.Time, error)
	DeleteDoneBefore(ctx context.Context, cutoff time.Time, limit int32) (int64, error)
}

type NewInboxEvent struct {
	EventID          string
	EventType        string
	RoutingKey       string
	Exchange         string
	BusinessDedupKey string
	AggregateRef     *string
	Payload          json.RawMessage
	Status           string
	DeferredUntil    *time.Time
	NextAttemptAt    time.Time
	OccurredAt       time.Time
	Now              time.Time
}

type InboxRepository interface {
	Insert(ctx context.Context, in NewInboxEvent) (id int64, inserted bool, err error)
	FetchDue(ctx context.Context, now time.Time, limit int32) ([]InboxEvent, error)

	FetchDueByType(ctx context.Context, eventType string, now time.Time, limit int32) ([]InboxEvent, error)

	FetchDueActionableByType(ctx context.Context, eventType string, now time.Time, limit int32) ([]InboxEvent, error)

	Claim(ctx context.Context, id int64, leaseUntil, claimableBefore time.Time) (bool, error)

	UpdateAttempt(ctx context.Context, id int64, attemptCount int32, nextAttemptAt time.Time, lastError *string) (bool, error)

	MarkProcessed(ctx context.Context, id int64, now time.Time) (bool, error)
	MarkSkipped(ctx context.Context, id int64, disposition, reason string, now time.Time) (bool, error)
	MarkDeferred(ctx context.Context, id int64, deferredUntil time.Time) (bool, error)
	MarkFailed(ctx context.Context, id int64, lastError string, nextAttemptAt time.Time) (bool, error)
	ListDeferredByAggregateRef(ctx context.Context, aggregateRef string) ([]InboxEvent, error)
	CountStaleDeferred(ctx context.Context, cutoff time.Time) (int64, error)
	PurgeProcessedPayloads(ctx context.Context, now, cutoff time.Time, limit int32) (int64, error)
}

type CancelledOrder struct {
	OrderNo string

	BuyerID int64

	CancelReason string
	OccurredAt   time.Time
	Now          time.Time
}

type CancelledOrderRepository interface {
	Insert(ctx context.Context, in CancelledOrder) (inserted bool, err error)

	IsCancelledForBuyer(ctx context.Context, orderNo string, buyerID int64) (bool, error)
}

type NewAdjustment struct {
	ID         int64
	DocumentID int64

	AdjustmentType string

	Status      string
	TriggerKind string

	RefundNo            *string
	CorrectionRequestID *int64

	AllowanceNumber     *string
	AllowanceDateTaipei *time.Time
	NetAmountExTax      *int64
	TaxAmount           *int64
	GrossAmount         *int64

	VoidReasonCode   *string
	VoidReasonDetail *string

	Now time.Time
}

type NewAdjustmentLine struct {
	LineSeq             int32
	SourceLineID        *int64
	OriginalInvoiceNo   string
	OriginalInvoiceDate time.Time
	OriginalDescription string
	Quantity            int32
	UnitPriceExTax      int64
	NetAmountExTax      int64
	TaxAmount           int64
	TaxCategory         int16
}

type MarkAdjustmentCompleted struct {
	ID                      int64
	Now                     time.Time
	ProviderUploadStatus    *int16
	ProviderUploadCheckedAt *time.Time
}

type AdjustmentRepository interface {
	Insert(ctx context.Context, in NewAdjustment) (Adjustment, bool, error)
	GetByID(ctx context.Context, id int64) (Adjustment, error)
	ListByDocument(ctx context.Context, documentID int64) ([]Adjustment, error)
	ListStaleBlocked(ctx context.Context, staleBefore time.Time, limit int32) ([]Adjustment, error)
	ListLines(ctx context.Context, adjustmentID int64) ([]AdjustmentLine, error)

	InsertLines(ctx context.Context, adjustmentID int64, lines []NewAdjustmentLine, now time.Time) error

	NextAllowanceNumber(ctx context.Context) (string, error)

	MarkSending(ctx context.Context, id int64, now time.Time) (bool, error)

	MarkCompleted(ctx context.Context, in MarkAdjustmentCompleted) (bool, error)

	MarkFailedPermanent(ctx context.Context, id int64, reasonCode string, now time.Time) (bool, error)

	Reschedule(ctx context.Context, id int64, now time.Time) (bool, error)

	MarkWaitingConfirmation(ctx context.Context, id int64, now time.Time) (bool, error)

	MarkFailedUnknown(ctx context.Context, id int64, now time.Time) (bool, error)

	GetByRefund(ctx context.Context, documentID int64, refundNo string) (Adjustment, bool, error)

	CancelUnsentForIssuer(ctx context.Context, issuerID int64, cancelReasonCode string, now time.Time) (int64, error)

	AdminRetry(ctx context.Context, id int64, expectedVersion int64, now time.Time) (bool, error)
	AdminCancel(ctx context.Context, id int64, expectedVersion int64, cancelReasonCode string, now time.Time) (bool, error)
}

type NewComplaint struct {
	ID                 int64
	DocumentID         int64
	IssuerID           int64
	OrderNo            string
	ComplainantBuyerID int64
	ReasonCode         string
	Description        string
	SlaDueAt           time.Time
	Now                time.Time
}

type NewComplaintEvent struct {
	ComplaintID    int64
	EventType      string
	Action         string
	ActorType      string
	ActorAccountID int64
	Message        string
	Now            time.Time
}

type DecideComplaint struct {
	ID                 int64
	ExpectedVersion    int64
	NextStatus         string
	ResolutionCode     string
	ResolutionNote     string
	ReopenAllowedAfter *time.Time
	DecidedByAccountID int64
	Now                time.Time
}

type ComplaintRepository interface {
	GetByID(ctx context.Context, id int64) (Complaint, error)

	Create(ctx context.Context, in NewComplaint) (c Complaint, inserted bool, err error)

	CountWithdrawnByDocument(ctx context.Context, documentID int64) (int64, error)

	EscalateByBuyer(ctx context.Context, id, buyerID, expectedVersion int64, now time.Time) (bool, error)

	Withdraw(ctx context.Context, id, buyerID, expectedVersion int64, now time.Time) (bool, error)

	Reopen(ctx context.Context, id, buyerID, expectedVersion int64, slaDueAt, now time.Time) (bool, error)

	DecideEscalated(ctx context.Context, in DecideComplaint) (bool, error)

	ReturnToSeller(ctx context.Context, id, expectedVersion int64, slaDueAt, now time.Time) (bool, error)

	MarkSellerResponded(ctx context.Context, id, storeID, expectedVersion int64, buyerReviewDueAt, now time.Time) (bool, error)

	EscalateBySeller(ctx context.Context, id, storeID, expectedVersion int64, now time.Time) (bool, error)

	AppendEvent(ctx context.Context, in NewComplaintEvent) (ComplaintEvent, error)

	GetForBuyer(ctx context.Context, id, buyerID int64) (Complaint, error)
	ListEvents(ctx context.Context, complaintID int64) ([]ComplaintEvent, error)

	CountConfirmedViolationOrders(ctx context.Context, issuerID int64, windowStart time.Time) (int64, error)

	GetForSeller(ctx context.Context, id, storeID int64) (Complaint, error)
	ListForBuyerOrder(ctx context.Context, in BuyerComplaintQuery) ([]Complaint, error)
	CountForBuyerOrder(ctx context.Context, in BuyerComplaintQuery) (int64, error)
	ListForSeller(ctx context.Context, in SellerComplaintQuery) ([]Complaint, error)
	CountForSeller(ctx context.Context, in SellerComplaintQuery) (int64, error)
	ListForAdmin(ctx context.Context, in AdminComplaintQuery) ([]AdminComplaintItem, error)
	CountForAdmin(ctx context.Context, in AdminComplaintQuery) (int64, error)
	MarkOverdue(ctx context.Context, now time.Time, limit int32) ([]Complaint, error)
	EscalateOverdue(ctx context.Context, now, escalateBefore time.Time, limit int32) ([]Complaint, error)
	ResolveExpiredBuyerReviews(ctx context.Context, now, reopenAllowedAfter time.Time, resolutionCode string, limit int32) ([]Complaint, error)
}

type ReviseSnapshotInput struct {
	OrderNo string

	ExpectedSnapshotVersion int64

	InvoiceKind              string
	CarrierSelectionMode     string
	BuyerInvoicePreferenceID int64
	BuyerTaxID               string
	BuyerTitle               string
	DonationCode             string

	IdempotencyKey string
}

type ReviseDocumentSnapshot struct {
	ID int64

	DocumentKind       string
	SalesAmount        int64
	FreeTaxSalesAmount int64
	ZeroTaxSalesAmount int64
	TaxAmount          int64
	TotalAmount        int64

	StatutoryDeadline *time.Time

	ExpectedVersion int64

	SnapshotVersion int32

	RecipientType  string
	RecipientRefID *int64
	RecipientName  string
	RecipientTaxID string

	RecipientEmail string
	CarrierID1     string
	CarrierID2     string

	CarrierType  *string
	DonationCode *string

	Now time.Time
}

type CorrectionRequestRepository interface {
	GetByID(ctx context.Context, id int64) (CorrectionRequest, error)

	GetOpenByDocument(ctx context.Context, documentID int64) (CorrectionRequest, error)

	GetLatestByOrder(ctx context.Context, orderNo string, buyerID int64) (CorrectionRequest, error)

	GetReissueFailedByDocument(ctx context.Context, documentID int64) (CorrectionRequest, error)

	RetryReissue(ctx context.Context, id, expectedVersion int64, now time.Time) (bool, error)

	GetForBuyer(ctx context.Context, id, buyerID int64, sourceRef string) (CorrectionRequest, error)

	Insert(ctx context.Context, in NewCorrectionRequest) (CorrectionRequest, bool, error)

	Reject(ctx context.Context, in RejectCorrection) (bool, error)

	MarkUpdatedBeforeIssue(ctx context.Context, id int64, now time.Time) (bool, error)

	StartVoidReissue(ctx context.Context, id, voidAdjustmentID int64, now time.Time) (bool, error)

	MarkReissueFailed(ctx context.Context, id int64, now time.Time) (bool, error)

	Complete(ctx context.Context, id, reissuedDocumentID int64, now time.Time) (bool, error)
}

type NewCorrectionRequest struct {
	ID         int64
	DocumentID int64

	RequestedByBuyerID int64

	ExpectedSnapshotVersion int32

	BeforePayload []byte
	AfterPayload  []byte

	Now time.Time
}

type RejectCorrection struct {
	ID         int64
	ReasonCode string

	ReasonDetail *string
	Now          time.Time
}

type BuyerPreferenceRepository interface {
	GetByID(ctx context.Context, id, buyerID int64) (BuyerPreference, error)

	ListByBuyer(ctx context.Context, buyerID int64, limit int32) ([]BuyerPreference, error)

	GetDefault(ctx context.Context, buyerID int64) (pref BuyerPreference, found bool, err error)

	WithDecryptedCarrierValue(ctx context.Context, id, buyerID int64, fn func(carrierType, carrierValue string) error) error

	Create(ctx context.Context, in NewBuyerPreference, now time.Time) (pref BuyerPreference, inserted bool, err error)

	ClearDefault(ctx context.Context, buyerID int64, now time.Time) (int64, error)

	SetDefault(ctx context.Context, id, buyerID int64, now time.Time) (ok bool, err error)

	Supersede(ctx context.Context, id, buyerID, supersededByID int64, now time.Time) (ok bool, err error)

	SoftDelete(ctx context.Context, id, buyerID int64, now time.Time) (ok bool, err error)
}

type NewBuyerPreference struct {
	ID      int64
	BuyerID int64

	PreferenceKind string

	CarrierType  string
	CarrierValue string

	CarrierMask  string
	TaxID        string
	TaxTitle     string
	DonationCode string
	Label        string
	IsDefault    bool
}

type NewStatusHistoryEntry struct {
	SubjectType    string
	SubjectID      int64
	FromStatus     *string
	ToStatus       string
	ReasonCode     *string
	ReasonDetail   *string
	ActorType      string
	ActorAccountID *int64
	CorrelationID  *string
	Now            time.Time
}

type NewProviderAuditLogEntry struct {
	OperationID     *int64
	IssuerID        int64
	Provider        string
	Endpoint        string
	AttemptSeq      int32
	RequestMasked   json.RawMessage
	ResponseMasked  json.RawMessage
	RawBodyHash     string
	HTTPStatus      *int32
	ProviderCode    *string
	ProviderMessage *string
	LatencyMs       *int32
	ErrorKind       *string
	CorrelationID   *string
	Now             time.Time
}

type NewAdminAuditLogEntry struct {
	ActorAccountID         int64
	Action                 string
	ResourceType           string
	ResourceID             int64
	BeforeState            json.RawMessage
	AfterState             json.RawMessage
	ReasonCode             string
	ReasonDetail           string
	ApprovalActorAccountID *int64
	TraceID                *string
	RequestID              *string
	CorrelationID          *string
	ClientIP               *string
	UserAgent              *string
	Now                    time.Time
}

type AuditRepository interface {
	AppendStatusHistory(ctx context.Context, in NewStatusHistoryEntry) error
	ListStatusHistory(ctx context.Context, subjectType string, subjectID int64) ([]StatusHistoryEntry, error)
	AppendProviderAuditLog(ctx context.Context, in NewProviderAuditLogEntry) error
	ListProviderAuditLogsByOperation(ctx context.Context, operationID int64) ([]ProviderAuditLogEntry, error)

	LatestProviderCorrelationID(ctx context.Context, issuerID int64) (string, error)
	AppendAdminAuditLog(ctx context.Context, in NewAdminAuditLogEntry) (int64, error)
	ListAdminAuditLogsByResource(ctx context.Context, resourceType string, resourceID int64, limit int32) ([]AdminAuditLogEntry, error)

	ListAdminAuditLogsForAdmin(ctx context.Context, in AdminAuditLogQuery) ([]AdminAuditLogItem, error)
	CountAdminAuditLogsForAdmin(ctx context.Context, in AdminAuditLogQuery) (int64, error)
}

type BusinessDayRepository interface {
	DeleteAll(ctx context.Context) (int64, error)
	Insert(ctx context.Context, holidayDate, syncedAt time.Time) error

	SetCoverage(ctx context.Context, from, to, syncedAt time.Time) error

	Snapshot(ctx context.Context, from, to time.Time) ([]time.Time, *BusinessDayCoverage, error)
}

type Page struct {
	Limit  int32
	Offset int32
}

type DateRange struct {
	From *time.Time
	To   *time.Time
}

type BuyerDocumentQuery struct {
	BuyerID      int64
	Dates        DateRange
	Status       string
	DocumentKind string
	Page         Page
}

type SellerDocumentQuery struct {
	StoreID          int64
	Dates            DateRange
	Mode             string
	Status           string
	OrderNo          string
	AbnormalOnly     bool
	AbnormalStatuses []string
	Page             Page
}

type SellerDocumentItem struct {
	Document Document

	LatestOperationID int64
}

type ReceivedDocumentQuery struct {
	StoreID int64
	Dates   DateRange
	Status  string
	Page    Page
}

type ReceivedDocumentItem struct {
	Document             Document
	FirstLineDescription string
	LineCount            int64
}

type AdminDocumentQuery struct {
	StoreID *int64
	OrderNo string
	Status  string
	Mode    string
	Dates   DateRange
	Page    Page
}

type AdminDocumentItem struct {
	Document          Document
	IssuerType        string
	IssuerRefID       int64
	LatestOperationID int64
}

type OperationView struct {
	Operation Operation

	IssuerRefID int64

	DocumentStatus           string
	DocumentSourceRef        string
	DocumentManualReasonCode string

	DocumentKind        string
	ExternalInvoiceNo   string
	ExternalInvoiceDate *time.Time
	ExternalReportedAt  *time.Time
}

type AdminOperationQuery struct {
	StatusFilters          []string
	IncludeManualDocuments bool
	ManualDocumentStatuses []string
	StoreID                *int64
	OrderNo                string
	OperationType          string

	HasUploadStatus         bool
	UploadStatusCodes       []int16
	UploadStatusIncludeNull bool

	ManualReason string
	Page         Page

	ExcludeResolvedDocuments bool
	ResolvedDocumentStatuses []string
}

type PriorityOperationQuery struct {
	OpenStatuses           []string
	ManualDocumentStatuses []string

	ResolvedDocumentStatuses []string
	Limit                    int32
}

type BuyerComplaintQuery struct {
	BuyerID int64
	OrderNo string
	Page    Page
}

type SellerComplaintQuery struct {
	StoreID       int64
	StatusFilters []string
	SortByDue     bool
	Page          Page
}

type AdminComplaintQuery struct {
	StatusFilters      []string
	IncludeDueOverdue  bool
	DueOverdueStatuses []string
	Now                time.Time

	StoreID   *int64
	OrderNo   string
	SortByDue bool

	ViolationStatus      string
	ViolationWindowStart time.Time

	Page Page
}

type AdminComplaintItem struct {
	Complaint              Complaint
	IssuerRefID            int64
	ViolationCountInWindow int64
}

type AdminTaxReviewQuery struct {
	StatusFilters      []string
	NearDeadlineOnly   bool
	NearDeadlineBefore time.Time
	ExtendedOnly       bool
	Keyword            string

	OpenComplaintStatuses []string
	Page                  Page
}

type AdminTaxReviewItem struct {
	Profile SellerTaxProfile
	StoreID int64

	OpenComplaintCount int64
}

type AdminProviderAccountQuery struct {
	Provider        string
	StatusFilter    string
	MatchNotStarted bool
	Keyword         string
	Page            Page
}

type ProviderAccountSummary struct {
	ID                  int64
	Provider            string
	ProviderTaxID       string
	Status              string
	StatusReason        *string
	CredentialLast4     string
	VerifiedAt          *time.Time
	AutomationCutoverAt *time.Time
	LastHealthCheckedAt *time.Time
	Version             int64
	UpdatedAt           time.Time
}

type AdminProviderAccountItem struct {
	Issuer  Issuer
	Account *ProviderAccountSummary
}

type AuditResourceTypes struct {
	TaxProfile      string
	ProviderAccount string
	Job             string
	Document        string
	Complaint       string
}

type AdminAuditLogQuery struct {
	ResourceTypes        AuditResourceTypes
	TargetActorAccountID *int64
	StoreID              *int64
	OrderNo              string
	DocumentID           *int64
	JobID                *int64
	OperationType        string
	Dates                DateRange
	Page                 Page
}

type AdminAuditLogItem struct {
	Entry                 AdminAuditLogEntry
	StoreID               *int64
	OrderNo               string
	ResolvedDocumentID    *int64
	ResolvedOperationID   *int64
	ResolvedOperationType string
}

type SellerOverviewCountsQuery struct {
	IssuerID                int64
	PendingDocumentStatuses []string
	OpenComplaintStatuses   []string

	OverdueComplaintStatuses []string
	Now                      time.Time
}

type SellerOverviewCounts struct {
	PendingDocumentCount  int64
	OpenComplaintCount    int64
	OverdueComplaintCount int64
}

type AdminOverviewCountsQuery struct {
	TaxReviewQueueStatuses []string
	NearDeadlineBefore     time.Time
	ProviderErrorStatuses  []string
	PendingJobStatuses     []string
	NeedsManualJobStatuses []string
	ManualDocumentStatuses []string

	ResolvedDocumentStatuses []string
	OpenComplaintStatuses    []string
	OverdueComplaintStatuses []string
	Now                      time.Time
}

type AdminOverviewCounts struct {
	PendingTaxReviewCount int64
	NearDeadlineCount     int64
	ProviderErrorCount    int64
	PendingJobCount       int64
	NeedsManualCount      int64
	OpenComplaintCount    int64
	OverdueComplaintCount int64
}

type OverviewRepository interface {
	SellerCounts(ctx context.Context, in SellerOverviewCountsQuery) (SellerOverviewCounts, error)
	AdminCounts(ctx context.Context, in AdminOverviewCountsQuery) (AdminOverviewCounts, error)
}

type ManualUnlock struct {
	ID                    int64
	OperationID           int64
	Status                string
	RequestedByAccountID  int64
	RequestReason         string
	ProviderCheckEvidence string
	ProviderCheckedAt     time.Time
	RequestedAt           time.Time
	ExpiresAt             time.Time

	CancelEvidenceKind      *string
	CancelEvidenceObjectKey *string
	ApprovedByAccountID     *int64
	DecisionReason          *string
	DecidedAt               *time.Time
	Version                 int64
}

type NewManualUnlock struct {
	ID                    int64
	OperationID           int64
	RequestedByAccountID  int64
	RequestReason         string
	ProviderCheckEvidence string
	ProviderCheckedAt     time.Time
	ExpiresAt             time.Time

	CancelEvidenceKind      *string
	CancelEvidenceObjectKey *string
	Now                     time.Time
}

type DecideManualUnlock struct {
	ID                  int64
	OperationID         int64
	NextStatus          string
	ApprovedByAccountID int64
	DecisionReason      string
	ExpectedVersion     int64
	Now                 time.Time
}

type ManualUnlockRepository interface {
	ExpireStale(ctx context.Context, operationID int64, now time.Time) (int64, error)

	Create(ctx context.Context, in NewManualUnlock) (ManualUnlock, bool, error)

	GetByID(ctx context.Context, id int64) (ManualUnlock, error)

	GetOpen(ctx context.Context, operationID int64, now time.Time) (ManualUnlock, bool, error)

	GetLatest(ctx context.Context, operationID int64) (ManualUnlock, bool, error)

	Decide(ctx context.Context, in DecideManualUnlock) (bool, error)
}

type ProviderCutover struct {
	ID                 int64
	ProviderAccountID  int64
	IssuerID           int64
	AccountVersion     int64
	CutoverAt          time.Time
	DeactivatedAt      *time.Time
	Mode               string
	CreatedByAccountID int64
	Reason             *string
	CreatedAt          time.Time
}

type NewProviderCutover struct {
	ProviderAccountID  int64
	IssuerID           int64
	AccountVersion     int64
	CutoverAt          time.Time
	CreatedByAccountID int64
	Reason             string
	Now                time.Time
}

type ProviderCutoverRepository interface {
	CloseOpen(ctx context.Context, providerAccountID int64, now time.Time) (int64, error)
	Create(ctx context.Context, in NewProviderCutover) (ProviderCutover, error)
	ListForAdmin(ctx context.Context, providerAccountID int64, page Page) ([]ProviderCutover, error)
	CountForAdmin(ctx context.Context, providerAccountID int64) (int64, error)
}

type ConfirmReceiptAuthorization struct {
	ID              int64
	AuthorizedAt    *time.Time
	ConsentVersion  *string
	ExpectedVersion int64
	Now             time.Time
}

type ApproveSellerTaxProfile struct {
	ID                   int64
	ExpectedVersion      int64
	NextStatus           string
	ApprovalValidUntil   time.Time
	ApprovalBasisKey     *string
	ApprovalBasisAssetID *int64
	Now                  time.Time
}

type ClaimIdempotency struct {
	Scope string

	ActorID int64
	Key     string

	RequestHash string
	Now         time.Time
}

type IdempotencyRecord struct {
	Scope       string
	ActorID     int64
	Key         string
	RequestHash string

	ResultRef *int64
}

type IdempotencyRepository interface {
	Claim(ctx context.Context, in ClaimIdempotency) (IdempotencyRecord, bool, error)
	SetResult(ctx context.Context, scope string, actorID int64, key string, resultRef int64) error
}
