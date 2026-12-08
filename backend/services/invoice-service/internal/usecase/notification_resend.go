package usecase

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	"github.com/Will413028/hawkr/go-pkg/database"
	pkgerrors "github.com/Will413028/hawkr/go-pkg/errors"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	pkgmq "github.com/Will413028/hawkr/go-pkg/mq"
	"github.com/Will413028/hawkr/go-pkg/timeutil"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/eventwire"
	"go.uber.org/zap"
)

const resendWindow = 10 * time.Minute

type NotificationResend struct {
	tx      database.TxManager
	docs    domain.DocumentRepository
	issuers domain.IssuerRepository
	outbox  domain.OutboxRepository

	now func() time.Time
	log *zap.Logger
}

func NewNotificationResend(
	tx database.TxManager,
	docs domain.DocumentRepository,
	issuers domain.IssuerRepository,
	outbox domain.OutboxRepository,
	log *zap.Logger,
) *NotificationResend {
	return &NotificationResend{
		tx: tx, docs: docs, issuers: issuers, outbox: outbox,
		now: func() time.Time { return time.Now().UTC() },
		log: orNop(log),
	}
}

func (u *NotificationResend) WithClock(now func() time.Time) *NotificationResend {
	if now != nil {
		u.now = now
	}
	return u
}

type ResendResult struct {
	Resent   bool
	SentAt   time.Time
	ToMasked string
}

func (u *NotificationResend) ResendForSeller(ctx context.Context, storeID, documentID int64) (ResendResult, error) {
	return u.resend(ctx, func(ctx context.Context) (domain.Document, error) {
		item, err := u.docs.GetForSeller(ctx, documentID, storeID)
		if err != nil {
			return domain.Document{}, err
		}
		return item.Document, nil
	})
}

func (u *NotificationResend) ResendForBuyer(ctx context.Context, buyerID, documentID int64) (ResendResult, error) {
	return u.resend(ctx, func(ctx context.Context) (domain.Document, error) {
		return u.docs.GetForBuyerByID(ctx, documentID, buyerID)
	})
}

func (u *NotificationResend) ResendForAdmin(ctx context.Context, documentID int64) (ResendResult, error) {
	return u.resend(ctx, func(ctx context.Context) (domain.Document, error) {
		return u.docs.GetByID(ctx, documentID)
	})
}

func (u *NotificationResend) resend(
	ctx context.Context, load func(context.Context) (domain.Document, error),
) (ResendResult, error) {
	var out ResendResult
	err := u.tx.WithTx(ctx, func(ctx context.Context) error {
		doc, err := load(ctx)
		if err != nil {
			return err
		}
		now := u.now()

		if !resendableStatus(doc.Status) {
			return pkgerrors.NewBusiness(bizcode.InvoiceDocumentNotFound,
				"這份文件尚未開立完成，沒有可重新寄送的通知")
		}

		seq, claimed, err := u.docs.ClaimNotificationResend(ctx, doc.ID, now.Add(-resendWindow), now)
		if err != nil {
			return err
		}
		if !claimed {
			return pkgerrors.NewBusiness(bizcode.InvoiceNotificationResendTooFrequent,
				bizcode.Message(bizcode.InvoiceNotificationResendTooFrequent))
		}

		if err := u.emitResend(ctx, doc, seq, now); err != nil {
			return err
		}
		masked, err := u.maskedRecipient(ctx, doc)
		if err != nil {
			return err
		}
		out = ResendResult{Resent: true, SentAt: now, ToMasked: masked}
		return nil
	})
	if err != nil {
		return ResendResult{}, err
	}
	return out, nil
}

func (u *NotificationResend) maskedRecipient(ctx context.Context, doc domain.Document) (string, error) {
	if doc.RecipientEmailCiphertext == nil {
		return "", nil
	}
	masked := ""
	if err := u.docs.WithDecryptedRecipient(ctx, doc.ID, func(s domain.RecipientSecrets) error {
		masked = MaskEmail(s.Email)
		return nil
	}); err != nil {
		return "", err
	}
	return masked, nil
}

func resendableStatus(status string) bool {
	switch status {
	case codemeta.InvoiceDocumentStatusIssued.Value,
		codemeta.InvoiceDocumentStatusResolvedExternally.Value,
		codemeta.InvoiceDocumentStatusVoided.Value:
		return true
	}
	return false
}

func (u *NotificationResend) emitResend(ctx context.Context, doc domain.Document, seq int32, now time.Time) error {
	issuer, err := u.issuers.GetByID(ctx, doc.IssuerID)
	if err != nil {
		return err
	}
	invoiceDate := ""
	if doc.InvoiceDateTaipei != nil {
		invoiceDate = doc.InvoiceDateTaipei.Format(time.DateOnly)
	}
	payload, err := json.Marshal(issuedEvent{
		NotificationRefID: "INVRS:" + strconv.FormatInt(doc.ID, 10) + ":" + strconv.FormatInt(int64(seq), 10),
		InvoiceDocumentID: strconv.FormatInt(doc.ID, 10),
		OrderNo:           derefString(doc.SourceRef),
		BuyerID:           eventwire.BuyerIDOfDocument(doc),
		StoreID:           eventwire.StoreIDOf(issuer),
		DocumentKind:      doc.DocumentKind,
		InvoiceNo:         resendInvoiceNo(doc),
		InvoiceDate:       invoiceDate,
		TotalAmount:       strconv.FormatInt(doc.TotalAmount, 10),
		HasCarrier:        doc.CarrierType != nil && *doc.CarrierType != "",
		HasBuyerTaxID:     doc.RecipientTaxID != domain.B2CBuyerIdentifier,
		OccurredAt:        timeutil.FormatISO8601(now),
	})
	if err != nil {
		return err
	}
	_, err = u.outbox.Insert(ctx, domain.NewOutboxEvent{
		AggregateType: outboxAggregateDocument,
		AggregateID:   doc.ID,
		EventType:     string(issuedEventType(doc.DocumentKind)),
		Exchange:      pkgmq.ExchangeInvoice,
		RoutingKey:    issuedRoutingKey(doc.DocumentKind),
		Payload:       payload,
		NextAttemptAt: now,
		Now:           now,
	})
	return err
}

func resendInvoiceNo(doc domain.Document) string {
	if doc.DocumentKind == codemeta.InvoiceDocumentKindReceipt.Value {
		return derefString(doc.ReceiptNo)
	}
	if doc.Status == codemeta.InvoiceDocumentStatusResolvedExternally.Value {
		return derefString(doc.ExternalInvoiceNo)
	}
	return derefString(doc.ProviderInvoiceNo)
}

func NextResendAvailableAt(doc domain.Document, now time.Time) *time.Time {
	if doc.NotificationResentAt == nil {
		return nil
	}
	next := doc.NotificationResentAt.Add(resendWindow)
	if !next.After(now) {
		return nil
	}
	return &next
}
