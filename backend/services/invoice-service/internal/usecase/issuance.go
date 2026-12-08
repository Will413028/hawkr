package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	"github.com/Will413028/hawkr/go-pkg/database"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	pkgmq "github.com/Will413028/hawkr/go-pkg/mq"
	"github.com/Will413028/hawkr/go-pkg/timeutil"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/eventwire"
	"go.uber.org/zap"
)

const (
	sourceTypeOrder   = "ORDER"
	triggerTypeAuto   = "AUTO"
	providerAmego     = "AMEGO"
	actorTypeSystem   = "SYSTEM"
	subjectDocument   = "DOCUMENT"
	subjectOperation  = "OPERATION"
	outboxAggregateD  = "DOCUMENT"
	receiptAuthNoneV1 = ""
)

var ErrUnexpectedIssueOperation = errors.New("invoice: ISSUE operation on a document whose fulfillment_mode is not AMEGO_AUTO")

type IssuanceConfig struct {
	MaxAttempts int32
	BaseBackoff time.Duration
	MaxBackoff  time.Duration

	IssueLease time.Duration

	RecheckBase time.Duration
}

type Issuance struct {
	tx          database.TxManager
	issuers     domain.IssuerRepository
	profiles    domain.SellerTaxProfileRepository
	accounts    domain.ProviderAccountRepository
	docs        domain.DocumentRepository
	ops         domain.OperationRepository
	corrections domain.CorrectionRequestRepository
	outbox      domain.OutboxRepository
	audit       domain.AuditRepository
	provider    ProviderClient

	receipts     ReceiptRenderer
	receiptStore ReceiptUploader

	newID func() int64
	now   func() time.Time
	cfg   IssuanceConfig
	log   *zap.Logger
}

func NewIssuance(
	tx database.TxManager,
	issuers domain.IssuerRepository,
	profiles domain.SellerTaxProfileRepository,
	accounts domain.ProviderAccountRepository,
	docs domain.DocumentRepository,
	ops domain.OperationRepository,
	corrections domain.CorrectionRequestRepository,
	outbox domain.OutboxRepository,
	audit domain.AuditRepository,
	provider ProviderClient,
	receipts ReceiptRenderer,
	receiptStore ReceiptUploader,
	newID func() int64,
	cfg IssuanceConfig,
	log *zap.Logger,
) *Issuance {
	return &Issuance{
		tx: tx, issuers: issuers, profiles: profiles, accounts: accounts,
		docs: docs, ops: ops, corrections: corrections, outbox: outbox, audit: audit, provider: provider,
		receipts: receipts, receiptStore: receiptStore,
		newID: newID, now: func() time.Time { return time.Now().UTC() }, cfg: cfg,
		log: orNop(log),
	}
}

func (u *Issuance) WithClock(now func() time.Time) *Issuance {
	if now != nil {
		u.now = now
	}
	return u
}

type OrderPaidInput struct {
	OrderNo string

	BuyerID int64

	StoreID int64

	SnapshotVersion int32

	PaidAt time.Time

	Snapshot domain.OrderSnapshot

	BuyerTaxID   string
	BuyerTitle   string
	CarrierType  codemeta.InvoiceCarrierType
	CarrierID1   string
	CarrierID2   string
	DonationCode string
	NotifyEmail  string

	HasPlatformFundedDiscount bool
	IsConsolidatedOrder       bool

	PreferenceOwnershipMismatch bool

	CorrelationID string

	IssueAttemptSeq int32

	OriginalDocumentID *int64
}

type PrepareResult struct {
	DocumentID          int64
	OperationID         int64
	DocumentStatus      string
	OperationStatus     string
	FulfillmentMode     string
	DocumentKind        string
	NotApplicableReason string
	ManualReasonCode    string

	AlreadyExisted bool
}

func (u *Issuance) Prepare(ctx context.Context, in OrderPaidInput) (PrepareResult, error) {
	now := u.now()

	issuer, err := u.ensureIssuer(ctx, in.StoreID, now)
	if err != nil {
		return PrepareResult{}, err
	}

	profile, err := u.profiles.GetByIssuer(ctx, issuer.ID)
	if err != nil && !isBizCode(err, bizcode.SellerTaxProfileNotFound) {
		return PrepareResult{}, err
	}
	account, err := u.accounts.GetByIssuer(ctx, issuer.ID, providerAmego)
	if err != nil && !isBizCode(err, bizcode.InvoiceProviderAccountNotFound) {
		return PrepareResult{}, err
	}

	invoiceDate := domain.InvoiceDateTaipei(in.PaidAt)

	resolver, err := taxResolverFor(profile)
	if err != nil {
		return PrepareResult{}, err
	}

	buyerHasTaxID := domain.IsBusinessTaxID(in.BuyerTaxID)
	buyerIdentifier := domain.B2CBuyerIdentifier
	if buyerHasTaxID {
		buyerIdentifier = in.BuyerTaxID
	}

	draft, buildErr := domain.NewIssueDraft(in.Snapshot, resolver, buyerIdentifier)
	if buildErr != nil && !errors.Is(buildErr, domain.ErrZeroAmount) {
		return PrepareResult{}, fmt.Errorf("invoice: build issue draft (order_no=%s): %w", in.OrderNo, buildErr)
	}
	if draft != nil {
		amegoCarrier, ok := domain.CarrierTypeToAmego(in.CarrierType)
		if !ok && in.CarrierType.Code != "" {
			return PrepareResult{}, fmt.Errorf("invoice: unknown carrier type %q (order_no=%s)", in.CarrierType.Code, in.OrderNo)
		}
		draft.CarrierType = amegoCarrier
		draft.CarrierValue = in.CarrierID1
		draft.DonationCode = in.DonationCode
	}

	mixedTax := false
	if draft != nil {
		mixedTax = len(domain.TaxCategorySet(draft.Items)) > 1
	}

	decision := domain.ResolveFulfillmentMode(domain.FulfillmentInput{
		TotalActualAmount:         in.Snapshot.TotalActualAmount,
		SellerReviewStatus:        profile.ReviewStatus,
		ProviderStatus:            account.Status,
		AutomationCutoverAt:       account.AutomationCutoverAt,
		InvoiceDate:               in.PaidAt,
		HasPlatformFundedDiscount: in.HasPlatformFundedDiscount,
		IsConsolidatedOrder:       in.IsConsolidatedOrder,
		HasMixedTaxCategory:       mixedTax,
		BuyerHasTaxID:             buyerHasTaxID,
		SellerReceiptAuthorized:   profile.ReceiptAuthorizedAt != nil,
	})

	if in.PreferenceOwnershipMismatch &&
		decision.FulfillmentMode == codemeta.InvoiceFulfillmentModeAmegoAuto.Value &&
		decision.DocumentStatus == codemeta.InvoiceDocumentStatusPending.Value {
		decision.DocumentStatus = codemeta.InvoiceDocumentStatusAwaitingManual.Value
		decision.ManualReasonCode = codemeta.InvoiceManualReasonPreferenceOwnershipMismatch.Value
		u.logf(ctx).Warn("invoice.prepare.preference_ownership_mismatch",
			zap.String("order_no", in.OrderNo),
			zap.Int64("buyer_id", in.BuyerID),
			zap.String("manual_reason_code", decision.ManualReasonCode))
	}

	if decision.FulfillmentMode == codemeta.InvoiceFulfillmentModeAmegoAuto.Value &&
		decision.DocumentStatus == codemeta.InvoiceDocumentStatusPending.Value {
		if verr := draft.Validate(); verr != nil {
			var ie *domain.InvariantError
			if !errors.As(verr, &ie) {
				return PrepareResult{}, verr
			}
			decision.DocumentStatus = codemeta.InvoiceDocumentStatusAwaitingManual.Value
			decision.ManualReasonCode = string(ie.Code)
			u.logf(ctx).Warn("invoice.prepare.invariant_failed",
				zap.String("order_no", in.OrderNo),
				zap.String("manual_reason_code", string(ie.Code)),
				zap.String("detail", ie.Detail))
		}
	}

	plan, err := u.buildPlan(in, issuer, profile, account, decision, draft, invoiceDate, now)
	if err != nil {
		return PrepareResult{}, err
	}

	var out PrepareResult
	err = u.tx.WithTx(ctx, func(ctx context.Context) error {
		var terr error
		out, terr = u.persist(ctx, plan)
		return terr
	})
	return out, err
}

type issuancePlan struct {
	doc           domain.NewDocument
	lines         []domain.NewDocumentLine
	makeOp        bool
	op            domain.NewOperation
	opNextState   string
	opNextAt      time.Time
	manualReason  string
	correlationID string
	now           time.Time

	bumpIntakeProfileID int64
	bumpIntakeAmount    int64

	issuer domain.Issuer
}

func (u *Issuance) buildPlan(
	in OrderPaidInput,
	issuer domain.Issuer,
	profile domain.SellerTaxProfile,
	account domain.ProviderAccount,
	decision domain.FulfillmentDecision,
	draft *domain.IssueDraft,
	invoiceDate time.Time,
	now time.Time,
) (issuancePlan, error) {
	documentID := u.newID()

	var deadline *time.Time
	if d, ok := domain.StatutoryDeadline(invoiceDate, decision.DocumentKind); ok {
		deadline = &d
	}

	header := domain.Header{TaxType: domain.TaxCategoryTaxable}
	if draft != nil {
		header = draft.Header
	}

	carrierType, carrierID1, carrierID2, donation := normalizeBuyerIdentity(
		decision.DocumentKind, draft, in.DonationCode)

	receiptNo := ""
	if decision.DocumentKind == codemeta.InvoiceDocumentKindReceipt.Value {
		receiptNo = ""
	}

	provider := ""
	if decision.FulfillmentMode == codemeta.InvoiceFulfillmentModeAmegoAuto.Value {
		provider = providerAmego
	}

	snapshotJSON, err := marshalSourceSnapshot(in, decision, profile, account)
	if err != nil {
		return issuancePlan{}, err
	}

	buyerID := in.BuyerID
	plan := issuancePlan{
		issuer:        issuer,
		now:           now,
		correlationID: in.CorrelationID,
		doc: domain.NewDocument{
			ID:                          documentID,
			IssuerID:                    issuer.ID,
			IssuerNameSnapshot:          issuerNameSnapshot(issuer, profile),
			IssuerTaxIDSnapshot:         derefString(profile.TaxID),
			SourceType:                  sourceTypeOrder,
			SourceRef:                   in.OrderNo,
			TriggerType:                 triggerTypeAuto,
			RecipientType:               codemeta.InvoiceRecipientTypeBuyer.Value,
			RecipientRefID:              &buyerID,
			RecipientName:               recipientName(decision.DocumentKind, in.BuyerTitle),
			RecipientTaxID:              recipientTaxID(decision.DocumentKind, in.BuyerTaxID),
			RecipientEmail:              in.NotifyEmail,
			CarrierType:                 carrierType,
			CarrierID1:                  carrierID1,
			CarrierID2:                  carrierID2,
			DonationCode:                donation,
			DocumentKind:                decision.DocumentKind,
			FulfillmentMode:             decision.FulfillmentMode,
			Status:                      creationStatus(decision),
			NotApplicableReason:         decision.NotApplicableReason,
			SnapshotVersion:             in.SnapshotVersion,
			IssueAttemptSeq:             issueAttemptSeqOf(in),
			OriginalDocumentID:          in.OriginalDocumentID,
			ProviderAccountVersion:      providerAccountVersion(account),
			SalesAmount:                 header.SalesAmount,
			FreeTaxSalesAmount:          header.FreeTaxSalesAmount,
			ZeroTaxSalesAmount:          header.ZeroTaxSalesAmount,
			TaxAmount:                   header.TaxAmount,
			TotalAmount:                 header.TotalAmount,
			TaxType:                     int16(headerTaxType(header)),
			TaxRateBps:                  domain.TaxRateBps,
			Provider:                    provider,
			ProviderRequestNo:           domain.ProviderRequestNoForOrder(in.OrderNo, in.SnapshotVersion, issueAttemptSeqOf(in)),
			ReceiptNo:                   receiptNo,
			ReceiptAuthorizationVersion: receiptAuthNoneV1,
			InvoiceDateTaipei:           &invoiceDate,
			TaxPeriodCode:               taxPeriodFor(decision.DocumentKind, invoiceDate),
			IssueNotBefore:              in.PaidAt,
			PaidAt:                      &in.PaidAt,
			StatutoryDeadlineAt:         deadline,
			SourceSnapshot:              snapshotJSON,
			Now:                         now,
		},
		manualReason: decision.ManualReasonCode,
	}

	if draft != nil {
		plan.lines = toNewLines(draft.Lines)
	}

	switch plan.doc.Status {
	case codemeta.InvoiceDocumentStatusNotApplicable.Value:
		plan.makeOp = true
		plan.opNextState = codemeta.InvoiceOperationStatusNotApplicable.Value
		plan.opNextAt = now
	case codemeta.InvoiceDocumentStatusPending.Value:
		if plan.manualReason != "" {
			plan.makeOp = false
			break
		}
		plan.makeOp = true
		plan.opNextState = codemeta.InvoiceOperationStatusReady.Value
		plan.opNextAt = now
	}

	if intakeLimitOf(profile).Applicable {
		plan.bumpIntakeProfileID = profile.ID
		plan.bumpIntakeAmount = plan.doc.TotalAmount
	}

	if plan.makeOp {
		op, err := newIssueOperation(issueOperationSpec{
			OperationID:         u.newID(),
			DocumentID:          documentID,
			OriginalDocumentID:  in.OriginalDocumentID,
			IssueAttemptSeq:     issueAttemptSeqOf(in),
			ProviderRequestNo:   plan.doc.ProviderRequestNo,
			RequestSnapshotHash: domain.RequestSnapshotHash(draft),
			MaxAttempts:         u.cfg.MaxAttempts,
			NextAttemptAt:       plan.opNextAt,
			StatutoryDeadlineAt: deadline,
			Now:                 now,
		})
		if err != nil {
			return issuancePlan{}, err
		}
		plan.op = op
	}
	return plan, nil
}

func (u *Issuance) ensureIssuer(ctx context.Context, storeID int64, now time.Time) (domain.Issuer, error) {
	issuer, err := u.issuers.GetByRef(ctx, codemeta.InvoiceIssuerTypeSeller.Value, storeID)
	switch {
	case err == nil:
		return issuer, nil
	case !isBizCode(err, bizcode.InvoiceProviderAccountNotFound):
		return domain.Issuer{}, err
	}

	created, inserted, cerr := u.issuers.Create(ctx, domain.NewIssuer{
		ID:          u.newID(),
		IssuerType:  codemeta.InvoiceIssuerTypeSeller.Value,
		IssuerRefID: storeID,
		DisplayName: taxIssuerPlaceholderPrefix + strconv.FormatInt(storeID, 10),
		Now:         now,
	})
	if cerr != nil {
		return domain.Issuer{}, cerr
	}
	if !inserted {
		return u.issuers.GetByRef(ctx, codemeta.InvoiceIssuerTypeSeller.Value, storeID)
	}
	u.log.Info("invoice.issuance.issuer_created_on_demand",
		zap.Int64("store_id", storeID), zap.Int64("issuer_id", created.ID),
		zap.String("reason", "賣家從未進過發票稅務設定流程；本單走 LEGACY_MANUAL 留檔"))
	return created, nil
}

func (u *Issuance) persist(ctx context.Context, plan issuancePlan) (PrepareResult, error) {
	if plan.doc.DocumentKind == codemeta.InvoiceDocumentKindReceipt.Value {
		no, err := u.docs.NextReceiptNo(ctx)
		if err != nil {
			return PrepareResult{}, err
		}
		plan.doc.ReceiptNo = no
	}

	doc, inserted, err := u.docs.Create(ctx, plan.doc)
	if err != nil {
		return PrepareResult{}, err
	}
	if !inserted {
		return PrepareResult{AlreadyExisted: true}, nil
	}

	if err := u.bumpIntakeIfPending(ctx, plan); err != nil {
		return PrepareResult{}, err
	}

	if err := u.docs.InsertLines(ctx, doc.ID, plan.lines, plan.now); err != nil {
		return PrepareResult{}, err
	}

	if err := u.appendHistory(ctx, subjectDocument, doc.ID, "", doc.Status,
		firstNonEmpty(plan.doc.NotApplicableReason, plan.manualReason), plan.correlationID, plan.now); err != nil {
		return PrepareResult{}, err
	}

	out := PrepareResult{
		DocumentID:          doc.ID,
		DocumentStatus:      doc.Status,
		FulfillmentMode:     doc.FulfillmentMode,
		DocumentKind:        doc.DocumentKind,
		NotApplicableReason: derefString(doc.NotApplicableReason),
	}

	if plan.manualReason != "" {
		ok, err := u.docs.MarkAwaitingManual(ctx, doc.ID, plan.manualReason, plan.now)
		if err != nil {
			return PrepareResult{}, err
		}
		if !ok {
			return PrepareResult{}, fmt.Errorf("invoice: document %d could not enter AWAITING_MANUAL (rows=0)", doc.ID)
		}
		if err := u.appendHistory(ctx, subjectDocument, doc.ID,
			codemeta.InvoiceDocumentStatusPending.Value,
			codemeta.InvoiceDocumentStatusAwaitingManual.Value,
			plan.manualReason, plan.correlationID, plan.now); err != nil {
			return PrepareResult{}, err
		}
		out.DocumentStatus = codemeta.InvoiceDocumentStatusAwaitingManual.Value
		out.ManualReasonCode = plan.manualReason
		if err := u.emitReviewRequired(ctx, plan.issuer, doc, plan.manualReason, plan.now); err != nil {
			return PrepareResult{}, err
		}
	}

	if !plan.makeOp {
		return out, nil
	}

	op, opInserted, err := u.ops.Create(ctx, plan.op)
	if err != nil {
		return PrepareResult{}, err
	}
	if !opInserted {
		op, err = u.ops.GetByKey(ctx, plan.op.OperationKey)
		if err != nil {
			return PrepareResult{}, err
		}
		out.OperationID = op.ID
		out.OperationStatus = op.Status
		return out, nil
	}

	promoted, err := u.ops.Promote(ctx, op.ID, plan.opNextState, plan.opNextAt, plan.now)
	if err != nil {
		return PrepareResult{}, err
	}
	if !promoted {
		return PrepareResult{}, fmt.Errorf("invoice: operation %d could not leave CREATED (rows=0)", op.ID)
	}
	if err := u.appendHistory(ctx, subjectOperation, op.ID,
		codemeta.InvoiceOperationStatusCreated.Value, plan.opNextState,
		plan.doc.NotApplicableReason, plan.correlationID, plan.now); err != nil {
		return PrepareResult{}, err
	}

	out.OperationID = op.ID
	out.OperationStatus = plan.opNextState
	return out, nil
}

func (u *Issuance) bumpIntakeIfPending(ctx context.Context, plan issuancePlan) error {
	if plan.bumpIntakeProfileID == 0 {
		return nil
	}
	return u.profiles.BumpPendingOrderCounters(ctx,
		plan.bumpIntakeProfileID, plan.bumpIntakeAmount, plan.now)
}

func issueAttemptSeqOf(in OrderPaidInput) int32 {
	if in.IssueAttemptSeq < 1 {
		return 1
	}
	return in.IssueAttemptSeq
}

type reviewRequiredEvent struct {
	NotificationRefID string            `json:"notification_ref_id"`
	InvoiceDocumentID string            `json:"invoice_document_id"`
	OrderNo           string            `json:"order_no"`
	BuyerID           eventwire.BuyerID `json:"buyer_id"`
	StoreID           eventwire.StoreID `json:"store_id"`
	ReviewReasonCode  string            `json:"review_reason_code"`
	OccurredAt        string            `json:"occurred_at"`
}

func (u *Issuance) emitReviewRequired(
	ctx context.Context, issuer domain.Issuer, doc domain.Document, reasonCode string, now time.Time,
) error {
	payload, err := json.Marshal(reviewRequiredEvent{
		NotificationRefID: "INV:" + strconv.FormatInt(doc.ID, 10),
		InvoiceDocumentID: strconv.FormatInt(doc.ID, 10),
		OrderNo:           derefString(doc.SourceRef),
		BuyerID:           eventwire.BuyerIDOfDocument(doc),
		StoreID:           eventwire.StoreIDOf(issuer),
		ReviewReasonCode:  reasonCode,
		OccurredAt:        timeutil.FormatISO8601(now),
	})
	if err != nil {
		return err
	}
	_, err = u.outbox.Insert(ctx, domain.NewOutboxEvent{
		AggregateType: outboxAggregateD,
		AggregateID:   doc.ID,
		EventType:     string(pkgmq.EventTypeInvoiceOperationReviewRequired),
		Exchange:      pkgmq.ExchangeInvoice,
		RoutingKey:    pkgmq.RoutingKeyInvoiceOperationReviewRequired,
		Payload:       payload,
		NextAttemptAt: now,
		Now:           now,
	})
	return err
}
