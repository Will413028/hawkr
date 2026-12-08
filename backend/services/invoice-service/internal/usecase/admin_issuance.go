package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	"github.com/Will413028/hawkr/go-pkg/database"
	pkgerrors "github.com/Will413028/hawkr/go-pkg/errors"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"go.uber.org/zap"
)

const (
	manualIssuanceMaxLines   = 50
	manualIssuanceNameMax    = 60
	manualLineDescriptionMax = 200

	issuanceSourceOrderSnapshot = "ORDER_SNAPSHOT"
	issuanceSourceManualLines   = "MANUAL_LINES"

	sourceTypeManual  = "MANUAL"
	triggerTypeManual = "ADM_MANUAL"

	issuanceReasonAdminManual = "ADMIN_MANUAL_ISSUANCE"
	issuanceAuditAction       = "INVOICE_MANUAL_ISSUANCE"
)

var (
	ErrIssuanceConfirmRequired     = errors.New("invoice: this action requires confirmed=true")
	ErrIssuanceReasonRequired      = errors.New("invoice: reason is required")
	ErrIssuanceDocumentKindInvalid = errors.New("invoice: document_kind must be B2C, B2B or RECEIPT")
	ErrIssuanceSourceKindInvalid   = errors.New("invoice: source.kind must be ORDER_SNAPSHOT or MANUAL_LINES")
	ErrIssuanceLinesRequired       = errors.New("invoice: source.lines must contain 1 to 50 rows")
	ErrIssuanceLineInvalid         = errors.New("invoice: line amount must satisfy net_amount = quantity × unit_price")
	ErrIssuanceLineSignInvalid     = errors.New("invoice: DISCOUNT lines must be negative and all other lines non-negative")
	ErrIssuanceLineTypeInvalid     = errors.New("invoice: line_type must be PRODUCT, SHIPPING or DISCOUNT")

	ErrIssuanceLineQuantityInvalid = errors.New("invoice: quantity must be a positive integer")
	ErrIssuanceLineTaxInvalid      = errors.New("invoice: tax_category must be TAXABLE, ZERO_RATED or TAX_EXEMPT")
	ErrIssuanceRecipientTaxID      = errors.New("invoice: B2B recipient_tax_id must be 8 digits")
	ErrIssuanceRecipientNameLong   = errors.New("invoice: recipient name exceeds 60 characters")
	ErrIssuanceTotalNotPositive    = errors.New("invoice: total amount must be greater than zero")

	ErrIssuanceHeaderNegative = errors.New("invoice: 折扣行的稅別必須與被折抵的商品行一致，否則單一稅別的銷售額會是負數")

	ErrIssuanceOrderSnapshotUnavailable = errors.New(
		"invoice: ORDER_SNAPSHOT issuance needs order_no → (store_id, buyer_id) resolution, which OrderInvoiceSnapshotData does not carry")
)

type ManualIssuanceConfig struct {
	PlatformTaxID string
}

type AdminIssuance struct {
	tx       database.TxManager
	issuers  domain.IssuerRepository
	profiles domain.SellerTaxProfileRepository
	docs     domain.DocumentRepository
	ops      domain.OperationRepository
	audit    domain.AuditRepository
	cfg      ManualIssuanceConfig
	issueCfg IssuanceConfig

	newID func() int64
	now   func() time.Time
	log   *zap.Logger
}

func NewAdminIssuance(
	tx database.TxManager,
	issuers domain.IssuerRepository,
	profiles domain.SellerTaxProfileRepository,
	docs domain.DocumentRepository,
	ops domain.OperationRepository,
	audit domain.AuditRepository,
	cfg ManualIssuanceConfig,
	issueCfg IssuanceConfig,
	newID func() int64,
	log *zap.Logger,
) *AdminIssuance {
	return &AdminIssuance{
		tx: tx, issuers: issuers, profiles: profiles, docs: docs, ops: ops, audit: audit,
		cfg: cfg, issueCfg: issueCfg, newID: newID,
		now: func() time.Time { return time.Now().UTC() },
		log: orNop(log),
	}
}

func (u *AdminIssuance) WithClock(now func() time.Time) *AdminIssuance {
	if now != nil {
		u.now = now
	}
	return u
}

type ManualIssuanceIssuer struct {
	Kind    string
	StoreID int64
}

type ManualIssuanceRecipient struct {
	Kind         string
	BuyerID      int64
	StoreID      int64
	Name         string
	TaxID        string
	Email        string
	CarrierType  string
	CarrierValue string
}

type ManualIssuanceLine struct {
	LineType    string
	Name        string
	Quantity    int32
	UnitPrice   int64
	NetAmount   int64
	TaxCategory string
}

type ManualIssuanceSource struct {
	Kind    string
	OrderNo string
	Lines   []ManualIssuanceLine
}

type ManualIssuanceInput struct {
	ActorAccountID int64
	Issuer         ManualIssuanceIssuer
	Recipient      ManualIssuanceRecipient
	Source         ManualIssuanceSource
	DocumentKind   string
	Reason         string
	Confirmed      bool
	IdempotencyKey string
}

type ManualIssuanceResult struct {
	JobID      int64
	DocumentID int64
	Status     string
	AuditLogID int64
	Duplicate  bool
}

type issuanceCombo struct {
	issuer    string
	recipient string
	source    string
}

var allowedIssuanceCombos = []issuanceCombo{
	{codemeta.InvoiceIssuerTypeSeller.Value, codemeta.InvoiceRecipientTypeBuyer.Value, issuanceSourceOrderSnapshot},
	{codemeta.InvoiceIssuerTypeSeller.Value, codemeta.InvoiceRecipientTypeExternal.Value, issuanceSourceManualLines},
	{codemeta.InvoiceIssuerTypePlatform.Value, codemeta.InvoiceRecipientTypeSeller.Value, issuanceSourceManualLines},
	{codemeta.InvoiceIssuerTypePlatform.Value, codemeta.InvoiceRecipientTypeExternal.Value, issuanceSourceManualLines},
}

func (u *AdminIssuance) Create(ctx context.Context, in ManualIssuanceInput) (ManualIssuanceResult, error) {
	if !in.Confirmed {
		return ManualIssuanceResult{}, ErrIssuanceConfirmRequired
	}
	if isBlank(in.Reason) {
		return ManualIssuanceResult{}, ErrIssuanceReasonRequired
	}
	if utf8.RuneCountInString(in.Reason) > adminReasonMaxRunes {
		return ManualIssuanceResult{}, ErrJobReasonTooLong
	}
	if _, ok := codemeta.InvoiceDocumentKindFromValue(in.DocumentKind); !ok {
		return ManualIssuanceResult{}, ErrIssuanceDocumentKindInvalid
	}
	if in.Source.Kind != issuanceSourceOrderSnapshot && in.Source.Kind != issuanceSourceManualLines {
		return ManualIssuanceResult{}, ErrIssuanceSourceKindInvalid
	}
	if !isAllowedIssuanceCombo(in) {
		return ManualIssuanceResult{}, jobBiz(bizcode.InvoiceIssuanceTargetInvalid)
	}
	if in.Source.Kind == issuanceSourceOrderSnapshot {
		return ManualIssuanceResult{}, ErrIssuanceOrderSnapshotUnavailable
	}

	lines, err := buildManualLines(in.Source.Lines)
	if err != nil {
		return ManualIssuanceResult{}, err
	}

	var out ManualIssuanceResult
	err = u.tx.WithTx(ctx, func(ctx context.Context) error {
		now := u.now()

		issuer, issuerName, issuerTaxID, err := u.resolveIssuer(ctx, in.Issuer)
		if err != nil {
			return err
		}
		recipientName, recipientTaxID, recipientRefID, err := u.resolveRecipient(ctx, in)
		if err != nil {
			return err
		}

		header := domain.BuildHeader(lines, recipientTaxID)
		if header.TotalAmount <= 0 {
			return ErrIssuanceTotalNotPositive
		}
		if header.SalesAmount < 0 || header.FreeTaxSalesAmount < 0 ||
			header.ZeroTaxSalesAmount < 0 || header.TaxAmount < 0 {
			return ErrIssuanceHeaderNegative
		}

		requestNo := manualProviderRequestNo(issuer, in)
		if existing, err := u.docs.GetByProviderRequestNo(ctx, requestNo); err == nil {
			out = ManualIssuanceResult{
				DocumentID: existing.ID, Status: existing.Status, Duplicate: true,
			}
			return nil
		} else if !isBizCode(err, bizcode.InvoiceDocumentNotFound) {
			return err
		}

		doc, err := u.buildDocument(ctx, in, issuer, issuerName, issuerTaxID,
			recipientName, recipientTaxID, recipientRefID, header, requestNo, now)
		if err != nil {
			return err
		}

		created, inserted, err := u.docs.Create(ctx, doc)
		if err != nil {
			return err
		}
		if !inserted {
			existing, err := u.docs.GetByProviderRequestNo(ctx, requestNo)
			if err != nil {
				return errManualIssuanceIndexDrift
			}
			out = ManualIssuanceResult{
				DocumentID: existing.ID, Status: existing.Status, Duplicate: true,
			}
			return nil
		}

		if err := u.docs.InsertLines(ctx, created.ID, toNewLines(lines), now); err != nil {
			return err
		}
		if err := u.appendHistory(ctx, subjectDocument, created.ID, "", created.Status,
			issuanceReasonAdminManual, in.Reason, in.ActorAccountID, now); err != nil {
			return err
		}

		opID, opStatus, err := u.createOperation(ctx, created, now, in)
		if err != nil {
			return err
		}

		auditID, err := u.audit.AppendAdminAuditLog(ctx, domain.NewAdminAuditLogEntry{
			ActorAccountID: in.ActorAccountID,
			Action:         issuanceAuditAction,
			ResourceType:   docResourceType,
			ResourceID:     created.ID,
			AfterState: jobAuditState(created.Status, map[string]string{
				"documentKind":  created.DocumentKind,
				"issuerKind":    in.Issuer.Kind,
				"recipientKind": in.Recipient.Kind,
				"totalAmount":   strconv.FormatInt(created.TotalAmount, 10),
				"jobId":         strconv.FormatInt(opID, 10),
			}),
			ReasonCode:   issuanceReasonAdminManual,
			ReasonDetail: in.Reason,
			RequestID:    nilIfEmpty(in.IdempotencyKey),
			Now:          now,
		})
		if err != nil {
			return err
		}

		u.logger().Info("invoice.admin.issuance.created",
			zap.Int64("document_id", created.ID), zap.Int64("job_id", opID),
			zap.String("issuer_kind", in.Issuer.Kind), zap.String("recipient_kind", in.Recipient.Kind),
			zap.String("document_kind", created.DocumentKind), zap.Int64("actor_account_id", in.ActorAccountID))
		out = ManualIssuanceResult{
			JobID: opID, DocumentID: created.ID, Status: opStatus, AuditLogID: auditID,
		}
		return nil
	})
	if err != nil {
		return ManualIssuanceResult{}, err
	}
	return out, nil
}

func (u *AdminIssuance) resolveIssuer(ctx context.Context, in ManualIssuanceIssuer) (domain.Issuer, string, string, error) {
	switch in.Kind {
	case codemeta.InvoiceIssuerTypeSeller.Value:
		issuer, err := u.issuers.GetByRef(ctx, codemeta.InvoiceIssuerTypeSeller.Value, in.StoreID)
		if err != nil {
			return domain.Issuer{}, "", "", err
		}
		profile, err := u.profiles.GetByIssuer(ctx, issuer.ID)
		if err != nil {
			return domain.Issuer{}, "", "", err
		}
		return issuer, issuerNameSnapshot(issuer, profile), derefString(profile.TaxID), nil

	case codemeta.InvoiceIssuerTypePlatform.Value:
		if u.cfg.PlatformTaxID == "" {
			return domain.Issuer{}, "", "", pkgerrors.NewBusiness(
				bizcode.InvoiceIssuanceTargetInvalid,
				"平台 issuer 未啟用（AMEGO_PLATFORM_INVOICE 未設定），無法以平台名義開立")
		}
		issuer, err := u.issuers.GetByRef(ctx, codemeta.InvoiceIssuerTypePlatform.Value, 0)
		if err != nil {
			return domain.Issuer{}, "", "", err
		}
		return issuer, issuer.DisplayName, u.cfg.PlatformTaxID, nil
	}
	return domain.Issuer{}, "", "", jobBiz(bizcode.InvoiceIssuanceTargetInvalid)
}

func (u *AdminIssuance) resolveRecipient(ctx context.Context, in ManualIssuanceInput) (string, string, *int64, error) {
	name := in.Recipient.Name
	taxID := in.Recipient.TaxID
	var refID *int64

	switch in.Recipient.Kind {
	case codemeta.InvoiceRecipientTypeSeller.Value:
		issuer, err := u.issuers.GetByRef(ctx, codemeta.InvoiceIssuerTypeSeller.Value, in.Recipient.StoreID)
		if err != nil {
			return "", "", nil, err
		}
		profile, err := u.profiles.GetByIssuer(ctx, issuer.ID)
		if err != nil {
			return "", "", nil, err
		}
		name = firstNonEmpty(name, derefString(profile.LegalName))
		taxID = firstNonEmpty(taxID, derefString(profile.TaxID))
		storeID := in.Recipient.StoreID
		refID = &storeID

	case codemeta.InvoiceRecipientTypeBuyer.Value:
		buyerID := in.Recipient.BuyerID
		refID = &buyerID

	case codemeta.InvoiceRecipientTypeExternal.Value:
	}

	if utf8.RuneCountInString(name) > manualIssuanceNameMax {
		return "", "", nil, ErrIssuanceRecipientNameLong
	}
	if in.DocumentKind == codemeta.InvoiceDocumentKindB2b.Value {
		if !isEightDigits(taxID) {
			return "", "", nil, ErrIssuanceRecipientTaxID
		}
	} else {
		taxID = domain.B2CBuyerIdentifier
	}
	return recipientName(in.DocumentKind, name), taxID, refID, nil
}

func (u *AdminIssuance) buildDocument(
	ctx context.Context, in ManualIssuanceInput,
	issuer domain.Issuer, issuerName, issuerTaxID string,
	recipientName, recipientTaxID string, recipientRefID *int64,
	header domain.Header, requestNo string, now time.Time,
) (domain.NewDocument, error) {
	isReceipt := in.DocumentKind == codemeta.InvoiceDocumentKindReceipt.Value

	mode := codemeta.InvoiceFulfillmentModeAmegoAuto.Value
	provider := providerAmego
	receiptNo := ""
	if isReceipt {
		mode = codemeta.InvoiceFulfillmentModePlatformReceipt.Value
		provider = ""
		no, err := u.docs.NextReceiptNo(ctx)
		if err != nil {
			return domain.NewDocument{}, err
		}
		receiptNo = no
	}

	invoiceDate := domain.InvoiceDateTaipei(now)
	var deadline *time.Time
	if d, ok := domain.StatutoryDeadline(invoiceDate, in.DocumentKind); ok {
		deadline = &d
	}

	snapshot, err := json.Marshal(map[string]string{
		"issuerKind":    in.Issuer.Kind,
		"recipientKind": in.Recipient.Kind,
		"sourceKind":    in.Source.Kind,
		"trigger":       triggerTypeManual,
		"reason":        truncateRunes(in.Reason, adminReasonMaxRunes),
	})
	if err != nil {
		return domain.NewDocument{}, err
	}

	return domain.NewDocument{
		ID:                  u.newID(),
		IssuerID:            issuer.ID,
		IssuerNameSnapshot:  issuerName,
		IssuerTaxIDSnapshot: issuerTaxID,
		SourceType:          sourceTypeManual,
		TriggerType:         triggerTypeManual,
		RecipientType:       in.Recipient.Kind,
		RecipientRefID:      recipientRefID,
		RecipientName:       recipientName,
		RecipientTaxID:      recipientTaxID,
		RecipientEmail:      in.Recipient.Email,
		DocumentKind:        in.DocumentKind,
		FulfillmentMode:     mode,
		Status:              codemeta.InvoiceDocumentStatusPending.Value,
		SnapshotVersion:     1,
		IssueAttemptSeq:     1,

		SalesAmount:        header.SalesAmount,
		FreeTaxSalesAmount: header.FreeTaxSalesAmount,
		ZeroTaxSalesAmount: header.ZeroTaxSalesAmount,
		TaxAmount:          header.TaxAmount,
		TotalAmount:        header.TotalAmount,
		TaxType:            int16(headerTaxType(header)),
		TaxRateBps:         domain.TaxRateBps,

		Provider:                    provider,
		ProviderRequestNo:           requestNo,
		ReceiptNo:                   receiptNo,
		ReceiptAuthorizationVersion: receiptAuthNoneV1,

		InvoiceDateTaipei:   &invoiceDate,
		TaxPeriodCode:       taxPeriodFor(in.DocumentKind, invoiceDate),
		IssueNotBefore:      now,
		StatutoryDeadlineAt: deadline,
		SourceSnapshot:      snapshot,
		Now:                 now,
	}, nil
}

func (u *AdminIssuance) createOperation(
	ctx context.Context, doc domain.Document, now time.Time, in ManualIssuanceInput,
) (int64, string, error) {
	opID, status, _, err := createAndPromoteIssueOperation(ctx, u.ops, issueOperationSpec{
		OperationID:         u.newID(),
		DocumentID:          doc.ID,
		IssueAttemptSeq:     1,
		ProviderRequestNo:   derefString(doc.ProviderRequestNo),
		RequestSnapshotHash: "manual:" + strconv.FormatInt(doc.ID, 10),
		MaxAttempts:         u.issueCfg.MaxAttempts,
		NextAttemptAt:       now,
		StatutoryDeadlineAt: doc.StatutoryDeadlineAt,
		Now:                 now,
	}, func(ctx context.Context, operationID int64, from, to string) error {
		return u.appendHistory(ctx, subjectOperation, operationID, from, to,
			issuanceReasonAdminManual, in.Reason, in.ActorAccountID, now)
	})
	if err != nil {
		return 0, "", err
	}
	return opID, status, nil
}

func (u *AdminIssuance) appendHistory(
	ctx context.Context, subjectType string, subjectID int64,
	from, to, reasonCode, reasonDetail string, actorAccountID int64, now time.Time,
) error {
	return u.audit.AppendStatusHistory(ctx, domain.NewStatusHistoryEntry{
		SubjectType:    subjectType,
		SubjectID:      subjectID,
		FromStatus:     nilIfEmpty(from),
		ToStatus:       to,
		ReasonCode:     nilIfEmpty(reasonCode),
		ReasonDetail:   nilIfEmpty(reasonDetail),
		ActorType:      jobActorAdmin,
		ActorAccountID: &actorAccountID,
		Now:            now,
	})
}

func isAllowedIssuanceCombo(in ManualIssuanceInput) bool {
	for _, c := range allowedIssuanceCombos {
		if c.issuer == in.Issuer.Kind && c.recipient == in.Recipient.Kind && c.source == in.Source.Kind {
			return true
		}
	}
	return false
}

func buildManualLines(in []ManualIssuanceLine) ([]domain.Line, error) {
	if len(in) == 0 || len(in) > manualIssuanceMaxLines {
		return nil, ErrIssuanceLinesRequired
	}
	out := make([]domain.Line, 0, len(in))
	for i, l := range in {
		if _, ok := codemeta.InvoiceLineTypeFromValue(l.LineType); !ok {
			return nil, ErrIssuanceLineTypeInvalid
		}
		cat, ok := codemeta.InvoiceTaxCategoryFromCode(l.TaxCategory)
		if !ok {
			return nil, ErrIssuanceLineTaxInvalid
		}
		catValue, err := strconv.Atoi(cat.Value)
		if err != nil {
			return nil, ErrIssuanceLineTaxInvalid
		}
		if l.Quantity <= 0 {
			return nil, ErrIssuanceLineQuantityInvalid
		}
		if l.NetAmount != int64(l.Quantity)*l.UnitPrice {
			return nil, ErrIssuanceLineInvalid
		}
		isDiscount := l.LineType == codemeta.InvoiceLineTypeDiscount.Value
		if isDiscount != (l.NetAmount < 0) {
			return nil, ErrIssuanceLineSignInvalid
		}
		line := domain.Line{
			LineSeq:     int32(i + 1),
			LineType:    l.LineType,
			Description: truncateRunes(l.Name, manualLineDescriptionMax),
			Quantity:    l.Quantity,
			UnitPrice:   l.UnitPrice,
			NetAmount:   l.NetAmount,
			TaxCategory: domain.TaxCategory(catValue), //nolint:gosec // 值域由 CodeMeta 守
		}
		if !isDiscount {
			line.AllowanceableBase = line.NetAmount
		}
		out = append(out, line)
	}
	return out, nil
}

func manualProviderRequestNo(issuer domain.Issuer, in ManualIssuanceInput) string {
	canonical, _ := json.Marshal(struct {
		DocumentKind string                  `json:"documentKind"`
		Recipient    ManualIssuanceRecipient `json:"recipient"`
		Source       ManualIssuanceSource    `json:"source"`
	}{in.DocumentKind, in.Recipient, in.Source})
	sum := sha256.Sum256(canonical)
	return "MAN-" + strconv.FormatInt(issuer.ID, 10) + "-" + hex.EncodeToString(sum[:])[:16]
}

func isEightDigits(s string) bool {
	if len(s) != 8 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

var errManualIssuanceIndexDrift = errors.New(
	"invoice: manual issuance insert was rejected by a unique index but no document was found for the same request_no")

func (u *AdminIssuance) logger() *zap.Logger {
	if u.log == nil {
		return zap.NewNop()
	}
	return u.log
}
