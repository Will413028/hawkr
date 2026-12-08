package usecase

import (
	"context"
	"time"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	pkgerrors "github.com/Will413028/hawkr/go-pkg/errors"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	"github.com/Will413028/hawkr/go-pkg/middleware/grpc/interceptor"
	"github.com/Will413028/hawkr/go-pkg/pagination"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"go.uber.org/zap"
)

type Query struct {
	issuers         domain.IssuerRepository
	profiles        domain.SellerTaxProfileRepository
	accounts        domain.ProviderAccountRepository
	prefs           domain.BuyerPreferenceRepository
	documents       domain.DocumentRepository
	operations      domain.OperationRepository
	complaints      domain.ComplaintRepository
	audit           domain.AuditRepository
	adjustments     domain.AdjustmentRepository
	corrections     domain.CorrectionRequestRepository
	overview        domain.OverviewRepository
	businessDay     domain.BusinessDayRepository
	cutovers        domain.ProviderCutoverRepository
	unlocks         domain.ManualUnlockRepository
	cancelledOrders domain.CancelledOrderRepository
	cfg             IssuanceConfig
	now             func() time.Time
	log             *zap.Logger
}

func NewQuery(
	issuers domain.IssuerRepository,
	profiles domain.SellerTaxProfileRepository,
	accounts domain.ProviderAccountRepository,
	prefs domain.BuyerPreferenceRepository,
	documents domain.DocumentRepository,
	operations domain.OperationRepository,
	complaints domain.ComplaintRepository,
	audit domain.AuditRepository,
	adjustments domain.AdjustmentRepository,
	corrections domain.CorrectionRequestRepository,
	overview domain.OverviewRepository,
	businessDay domain.BusinessDayRepository,
	cutovers domain.ProviderCutoverRepository,
	unlocks domain.ManualUnlockRepository,
	cancelledOrders domain.CancelledOrderRepository,
	cfg IssuanceConfig,
	log *zap.Logger,
) *Query {
	return &Query{
		issuers:         issuers,
		profiles:        profiles,
		accounts:        accounts,
		prefs:           prefs,
		documents:       documents,
		operations:      operations,
		complaints:      complaints,
		audit:           audit,
		adjustments:     adjustments,
		corrections:     corrections,
		overview:        overview,
		businessDay:     businessDay,
		cutovers:        cutovers,
		unlocks:         unlocks,
		cancelledOrders: cancelledOrders,
		cfg:             cfg,
		now:             func() time.Time { return time.Now().UTC() },
		log:             log,
	}
}

func (u *Query) WithClock(now func() time.Time) *Query {
	if now != nil {
		u.now = now
	}
	return u
}

const (
	auditActionPIIReveal = "INVOICE_PII_REVEAL"

	auditResourceDocument  = "INVOICE_DOCUMENT"
	auditResourceComplaint = "INVOICE_COMPLAINT"

	auditReasonRead       = "READ"
	auditReasonDetailRead = "ADM 讀取含 P 類欄位的發票詳情（58 §8.1.3(c) 裁定 2）"
)

func (u *Query) recordPIIReveal(ctx context.Context, actorAccountID int64, resourceType string, resourceID int64) error {
	corr := interceptor.CorrelationIDFromContext(ctx)
	var corrPtr *string
	if corr != "" {
		corrPtr = &corr
	}
	if _, err := u.audit.AppendAdminAuditLog(ctx, domain.NewAdminAuditLogEntry{
		ActorAccountID: actorAccountID,
		Action:         auditActionPIIReveal,
		ResourceType:   resourceType,
		ResourceID:     resourceID,
		ReasonCode:     auditReasonRead,
		ReasonDetail:   auditReasonDetailRead,
		CorrelationID:  corrPtr,
		Now:            u.now(),
	}); err != nil {
		u.logger().Error("invoice.query.pii_reveal_audit.failed",
			zap.String("resource_type", resourceType), zap.Int64("resource_id", resourceID), zap.Error(err))
		return err
	}
	observeAdminPIIReveal()
	return nil
}

const buyerProfileCap = 20

const (
	buyerProfileDefaultPageSize = 10
	buyerProfileMaxPageSize     = buyerProfileCap
)

type BuyerProfilePage struct {
	Records  []CheckoutProfile
	Total    int32
	Page     int32
	PageSize int32
}

func (u *Query) ListBuyerProfiles(ctx context.Context, buyerID int64, page, pageSize int32) (BuyerProfilePage, error) {
	normPage, normSize, offset := pagination.NormalizePage(page, pageSize, buyerProfileDefaultPageSize, buyerProfileMaxPageSize)

	rows, err := u.prefs.ListByBuyer(ctx, buyerID, buyerProfileCap+1)
	if err != nil {
		return BuyerProfilePage{}, err
	}
	if len(rows) > buyerProfileCap {
		u.logger().Error("invoice.query.buyer_profiles.cap_exceeded",
			zap.Int64("buyer_id", buyerID), zap.Int("alive_rows", len(rows)), zap.Int("cap", buyerProfileCap))
	}

	total := int32(len(rows)) //nolint:gosec // 上限 cap+1，不可能溢位
	out := BuyerProfilePage{Records: []CheckoutProfile{}, Total: total, Page: normPage, PageSize: normSize}
	if offset >= total {
		return out, nil
	}
	end := offset + normSize
	if end > total {
		end = total
	}
	for _, row := range rows[offset:end] {
		out.Records = append(out.Records, toCheckoutProfile(row))
	}
	return out, nil
}

type ComplaintView struct {
	Complaint             domain.Complaint
	Events                []domain.ComplaintEvent
	RemainingBusinessDays *int32
	OverdueBusinessDays   *int32

	ExpectedDocKind string

	StoreID int64
}

func (u *Query) GetBuyerComplaint(ctx context.Context, buyerID int64, orderNo string, complaintID int64) (ComplaintView, error) {
	c, err := u.complaints.GetForBuyer(ctx, complaintID, buyerID)
	if err != nil {
		return ComplaintView{}, err
	}
	if orderNo != "" && derefString(c.OrderNo) != orderNo {
		return ComplaintView{}, complaintNotFound()
	}
	return u.complaintView(ctx, c)
}

func (u *Query) GetComplaintForAdmin(ctx context.Context, actorAccountID, complaintID int64) (ComplaintView, error) {
	c, err := u.complaints.GetByID(ctx, complaintID)
	if err != nil {
		return ComplaintView{}, err
	}
	if err := u.recordPIIReveal(ctx, actorAccountID, auditResourceComplaint, c.ID); err != nil {
		return ComplaintView{}, err
	}
	v, err := u.complaintView(ctx, c)
	if err != nil {
		return ComplaintView{}, err
	}
	if issuer, ierr := u.issuers.GetByID(ctx, c.IssuerID); ierr == nil {
		v.StoreID = issuer.IssuerRefID
	}
	return v, nil
}

func (u *Query) complaintView(ctx context.Context, c domain.Complaint) (ComplaintView, error) {
	events, err := u.complaints.ListEvents(ctx, c.ID)
	if err != nil {
		return ComplaintView{}, err
	}
	now := u.now()
	cal, err := loadBusinessCalendar(ctx, u.businessDay, minTime(now, c.SlaDueAt), maxTime(now, c.SlaDueAt))
	if err != nil {
		return ComplaintView{}, err
	}
	v := viewWith(c, events, cal, now)
	v.ExpectedDocKind = u.expectedDocKind(ctx, c.DocumentID, nil)
	return v, nil
}

func (u *Query) expectedDocKind(ctx context.Context, documentID int64, memo map[int64]string) string {
	if documentID == 0 || u.documents == nil {
		return ""
	}
	if memo != nil {
		if v, ok := memo[documentID]; ok {
			return v
		}
	}
	kind := ""
	if doc, err := u.documents.GetByID(ctx, documentID); err == nil {
		kind = doc.DocumentKind
	}
	if memo != nil {
		memo[documentID] = kind
	}
	return kind
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func complaintNotFound() error {
	return pkgerrors.NewBusiness(bizcode.InvoiceComplaintNotFound, bizcode.Message(bizcode.InvoiceComplaintNotFound))
}

type SellerTaxProfileView struct {
	StoreID int64
	Issuer  domain.Issuer
	Profile domain.SellerTaxProfile
}

func (u *Query) GetSellerTaxProfile(ctx context.Context, storeID int64) (SellerTaxProfileView, error) {
	issuer, err := u.sellerIssuer(ctx, storeID, bizcode.SellerTaxProfileNotFound)
	if err != nil {
		return SellerTaxProfileView{}, err
	}
	profile, err := u.profiles.GetByIssuer(ctx, issuer.ID)
	if err != nil {
		return SellerTaxProfileView{}, err
	}
	return SellerTaxProfileView{StoreID: storeID, Issuer: issuer, Profile: profile}, nil
}

func (u *Query) GetTaxReviewForAdmin(ctx context.Context, storeID int64) (SellerTaxProfileView, error) {
	return u.GetSellerTaxProfile(ctx, storeID)
}

type ProviderAccountView struct {
	StoreID int64
	Account domain.ProviderAccount

	Profile    domain.SellerTaxProfile
	HasProfile bool

	LastRequestID string
}

func (u *Query) GetSellerProviderAccount(ctx context.Context, storeID int64) (ProviderAccountView, error) {
	issuer, err := u.sellerIssuer(ctx, storeID, bizcode.InvoiceProviderAccountNotFound)
	if err != nil {
		return ProviderAccountView{}, err
	}
	account, err := u.accounts.GetByIssuer(ctx, issuer.ID, providerAMEGO)
	if err != nil {
		return ProviderAccountView{}, err
	}
	view := ProviderAccountView{StoreID: storeID, Account: account}
	if profile, perr := u.profiles.GetByIssuer(ctx, issuer.ID); perr == nil {
		view.Profile, view.HasProfile = profile, true
	} else if !isBizCode(perr, bizcode.SellerTaxProfileNotFound) {
		return ProviderAccountView{}, perr
	}
	if rid, rerr := u.audit.LatestProviderCorrelationID(ctx, issuer.ID); rerr == nil {
		view.LastRequestID = rid
	}
	return view, nil
}

func (u *Query) GetProviderAccountForAdmin(ctx context.Context, storeID int64) (ProviderAccountView, error) {
	return u.GetSellerProviderAccount(ctx, storeID)
}

const providerAMEGO = "AMEGO"

func (u *Query) sellerIssuer(ctx context.Context, storeID int64, notFoundCode int32) (domain.Issuer, error) {
	issuer, err := u.issuers.GetByRef(ctx, codemeta.InvoiceIssuerTypeSeller.Value, storeID)
	if err == nil {
		return issuer, nil
	}
	if isBizCode(err, bizcode.InvoiceProviderAccountNotFound) {
		return domain.Issuer{}, pkgerrors.NewBusiness(notFoundCode, bizcode.Message(notFoundCode))
	}
	return domain.Issuer{}, err
}

type AdminDocumentView struct {
	Document          domain.Document
	Issuer            domain.Issuer
	Lines             []domain.DocumentLine
	Timeline          []domain.StatusHistoryEntry
	Operations        []domain.Operation
	Exchanges         []domain.ProviderAuditLogEntry
	AuditLogs         []domain.AdminAuditLogEntry
	RevealedCarrierID string
	RevealedEmail     string
}

const adminAuditLogLimit = 50

func (u *Query) GetDocumentForAdmin(ctx context.Context, actorAccountID, documentID int64) (AdminDocumentView, error) {
	doc, err := u.documents.GetByID(ctx, documentID)
	if err != nil {
		return AdminDocumentView{}, err
	}
	if err := u.recordPIIReveal(ctx, actorAccountID, auditResourceDocument, doc.ID); err != nil {
		return AdminDocumentView{}, err
	}

	view := AdminDocumentView{Document: doc}
	if view.Issuer, err = u.issuers.GetByID(ctx, doc.IssuerID); err != nil {
		return AdminDocumentView{}, err
	}
	if view.Lines, err = u.documents.ListLines(ctx, doc.ID); err != nil {
		return AdminDocumentView{}, err
	}
	if view.Timeline, err = u.audit.ListStatusHistory(ctx, subjectDocument, doc.ID); err != nil {
		return AdminDocumentView{}, err
	}
	if view.Operations, err = u.operations.ListByDocument(ctx, doc.ID); err != nil {
		return AdminDocumentView{}, err
	}
	for _, op := range view.Operations {
		ex, exErr := u.audit.ListProviderAuditLogsByOperation(ctx, op.ID)
		if exErr != nil {
			return AdminDocumentView{}, exErr
		}
		view.Exchanges = append(view.Exchanges, ex...)
	}
	if view.AuditLogs, err = u.audit.ListAdminAuditLogsByResource(ctx, auditResourceDocument, doc.ID, adminAuditLogLimit); err != nil {
		return AdminDocumentView{}, err
	}

	if doc.CarrierId1Ciphertext != nil || doc.RecipientEmailCiphertext != nil {
		if err := u.documents.WithDecryptedRecipient(ctx, doc.ID, func(s domain.RecipientSecrets) error {
			view.RevealedCarrierID = s.CarrierID1
			view.RevealedEmail = s.Email
			return nil
		}); err != nil {
			return AdminDocumentView{}, err
		}
	}
	return view, nil
}

type AdminJobView struct {
	Operation domain.Operation
	Document  domain.Document
	Issuer    domain.Issuer
	Exchanges []domain.ProviderAuditLogEntry
	AuditLogs []domain.AdminAuditLogEntry

	ManualUnlock *ManualUnlockView
}

func (u *Query) GetJobForAdmin(ctx context.Context, actorAccountID, jobID int64) (AdminJobView, error) {
	op, err := u.operations.GetByID(ctx, jobID)
	if err != nil {
		return AdminJobView{}, err
	}
	doc, err := u.documents.GetByID(ctx, op.DocumentID)
	if err != nil {
		return AdminJobView{}, err
	}
	if err := u.recordPIIReveal(ctx, actorAccountID, auditResourceDocument, doc.ID); err != nil {
		return AdminJobView{}, err
	}
	view := AdminJobView{Operation: op, Document: doc}
	if view.Issuer, err = u.issuers.GetByID(ctx, doc.IssuerID); err != nil {
		return AdminJobView{}, err
	}
	if view.Exchanges, err = u.audit.ListProviderAuditLogsByOperation(ctx, op.ID); err != nil {
		return AdminJobView{}, err
	}
	if view.AuditLogs, err = u.audit.ListAdminAuditLogsByResource(ctx, auditResourceDocument, doc.ID, adminAuditLogLimit); err != nil {
		return AdminJobView{}, err
	}
	unlock, found, err := u.unlocks.GetLatest(ctx, op.ID)
	if err != nil {
		return AdminJobView{}, err
	}
	if found {
		v := toManualUnlockView(unlock, u.now())
		view.ManualUnlock = &v
	}
	return view, nil
}

func (u *Query) logger() *zap.Logger {
	if u.log == nil {
		return zap.NewNop()
	}
	return u.log
}

type RetryPolicyView struct {
	InitialIntervalSeconds int64
	BackoffMultiplier      int64
	MaxIntervalSeconds     int64
	MaxAttempts            int32
}

func (u *Query) RetryPolicy() RetryPolicyView {
	return RetryPolicyView{
		InitialIntervalSeconds: int64(u.cfg.BaseBackoff / time.Second),
		BackoffMultiplier:      2,
		MaxIntervalSeconds:     int64(u.cfg.MaxBackoff / time.Second),
		MaxAttempts:            u.cfg.MaxAttempts,
	}
}

var cancellableOperationStatuses = map[string]struct{}{
	"READY":                  {},
	"RETRY_SCHEDULED":        {},
	"FAILED_PERMANENT":       {},
	"FAILED_RETRY_EXHAUSTED": {},
	"SELLER_ACTION_REQUIRED": {},
}

func CanRetryOperation(status string) bool {
	return adminRetryKindOf(status) != adminRetryNone
}

func CanCancelOperation(status string) bool {
	_, ok := cancellableOperationStatuses[status]
	return ok
}

const (
	FileUnavailableCarrierNotWon = "CARRIER_NOT_WON"
	FileUnavailableExpired       = "EXPIRED"
	FileUnavailableNotApplicable = "NOT_APPLICABLE"
)

const providerFileRetention = 180 * 24 * time.Hour

func (u *Query) FileAvailability(doc domain.Document) (available bool, reason string) {
	if doc.PdfObjectKey != nil && *doc.PdfObjectKey != "" {
		return true, ""
	}
	return false, documentFileUnavailableReason(doc, u.now())
}

func documentFileUnavailableReason(doc domain.Document, now time.Time) string {
	switch {
	case doc.Status == codemeta.InvoiceDocumentStatusNotApplicable.Value:
		return FileUnavailableNotApplicable
	case doc.CarrierType != nil:
		return FileUnavailableCarrierNotWon
	case doc.ProviderIssuedAt != nil && now.Sub(*doc.ProviderIssuedAt) > providerFileRetention:
		return FileUnavailableExpired
	default:
		return FileUnavailableNotApplicable
	}
}
