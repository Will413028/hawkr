package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"
	"unicode/utf8"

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
	complaintActorSeller = "SELLER"

	complaintBuyerReviewWindow = 72 * time.Hour
)

var ErrComplaintActionInvalid = errors.New(
	"invoice: action must be one of RESENT / REISSUED / NEED_PLATFORM_HELP")

type SellerComplaint struct {
	tx          database.TxManager
	complaints  domain.ComplaintRepository
	issuers     domain.IssuerRepository
	outbox      domain.OutboxRepository
	audit       domain.AuditRepository
	businessDay domain.BusinessDayRepository

	now func() time.Time
	log *zap.Logger
}

func NewSellerComplaint(
	tx database.TxManager,
	complaints domain.ComplaintRepository,
	issuers domain.IssuerRepository,
	outbox domain.OutboxRepository,
	businessDay domain.BusinessDayRepository,
	audit domain.AuditRepository,
	log *zap.Logger,
) *SellerComplaint {
	return &SellerComplaint{
		tx: tx, complaints: complaints, issuers: issuers, outbox: outbox, businessDay: businessDay,
		audit: audit,
		now:   func() time.Time { return time.Now().UTC() },
		log:   orNop(log),
	}
}

func (u *SellerComplaint) WithClock(now func() time.Time) *SellerComplaint {
	if now != nil {
		u.now = now
	}
	return u
}

type RespondComplaintInput struct {
	StoreID         int64
	ComplaintID     int64
	Action          string
	Note            string
	ExpectedVersion int64
	IdempotencyKey  string
}

func (u *SellerComplaint) Respond(ctx context.Context, in RespondComplaintInput) (ComplaintView, error) {
	action, err := normalizeSellerComplaintAction(in.Action)
	if err != nil {
		return ComplaintView{}, err
	}
	if utf8.RuneCountInString(in.Note) > complaintTextMaxRunes {
		return ComplaintView{}, ErrComplaintReasonTooLong
	}
	escalate := action == codemeta.InvoiceComplaintActionNeedPlatformHelp.Value
	if escalate && isBlank(in.Note) {
		return ComplaintView{}, ErrComplaintReasonRequired
	}

	var out ComplaintView
	err = u.tx.WithTx(ctx, func(ctx context.Context) error {
		c, err := u.complaints.GetForSeller(ctx, in.ComplaintID, in.StoreID)
		if err != nil {
			return err
		}
		if c.Version != in.ExpectedVersion {
			return complaintVersionConflict()
		}

		now := u.now()
		var (
			ok         bool
			nextStatus string
		)
		if escalate {
			ok, err = u.complaints.EscalateBySeller(ctx, c.ID, in.StoreID, in.ExpectedVersion, now)
			nextStatus = codemeta.InvoiceComplaintStatusEscalatedToAdm.Value
		} else {
			ok, err = u.complaints.MarkSellerResponded(ctx, c.ID, in.StoreID, in.ExpectedVersion,
				now.Add(complaintBuyerReviewWindow), now)
			nextStatus = codemeta.InvoiceComplaintStatusSellerResponded.Value
		}
		if err != nil {
			return err
		}
		if !ok {
			return complaintBiz(bizcode.InvoiceComplaintActionNotAllowed)
		}

		if u.audit != nil && nextStatus != c.Status {
			storeID := in.StoreID
			if err := appendStatusHistoryActor(ctx, u.audit, subjectComplaint, c.ID,
				c.Status, nextStatus, action, in.Note,
				complaintActorSeller, &storeID, now); err != nil {
				return err
			}
		}

		eventType := codemeta.InvoiceComplaintEventTypeSellerReply.Value
		if escalate {
			eventType = codemeta.InvoiceComplaintEventTypeEscalated.Value
		}
		if _, aerr := u.complaints.AppendEvent(ctx, domain.NewComplaintEvent{
			ComplaintID:    c.ID,
			EventType:      eventType,
			Action:         action,
			ActorType:      complaintActorSeller,
			ActorAccountID: in.StoreID,
			Message:        in.Note,
			Now:            now,
		}); aerr != nil {
			return aerr
		}

		issuer, ierr := u.issuers.GetByID(ctx, c.IssuerID)
		if ierr != nil {
			return ierr
		}
		payload, perr := sellerComplaintRespondedPayload(issuer, c, action, nextStatus, now)
		if perr != nil {
			return perr
		}
		if _, oerr := u.outbox.Insert(ctx, domain.NewOutboxEvent{
			AggregateType: outboxAggregateComplaint,
			AggregateID:   c.ID,
			EventType:     string(pkgmq.EventTypeInvoiceComplaintResponded),
			Exchange:      pkgmq.ExchangeInvoice,
			RoutingKey:    pkgmq.RoutingKeyInvoiceComplaintResponded,
			Payload:       payload,
			NextAttemptAt: now,
			Now:           now,
		}); oerr != nil {
			return oerr
		}

		updated, err := u.complaints.GetForSeller(ctx, in.ComplaintID, in.StoreID)
		if err != nil {
			return err
		}
		cal, err := u.calendarAround(ctx, now)
		if err != nil {
			return err
		}
		events, err := u.complaints.ListEvents(ctx, updated.ID)
		if err != nil {
			return err
		}
		out = viewWith(updated, events, cal, now)
		return nil
	})
	if err != nil {
		return ComplaintView{}, err
	}
	return out, nil
}

func (u *SellerComplaint) calendarAround(ctx context.Context, now time.Time) (domain.BusinessCalendar, error) {
	return loadBusinessCalendar(ctx, u.businessDay,
		now.AddDate(0, 0, -complaintCalendarLookbehind),
		now.AddDate(0, 0, complaintCalendarLookahead))
}

func normalizeSellerComplaintAction(action string) (string, error) {
	switch action {
	case codemeta.InvoiceComplaintActionResent.Value,
		codemeta.InvoiceComplaintActionReissued.Value,
		codemeta.InvoiceComplaintActionNeedPlatformHelp.Value:
		return action, nil
	default:
		return "", ErrComplaintActionInvalid
	}
}

type complaintRespondedEvent struct {
	NotificationRefID string            `json:"notification_ref_id"`
	ComplaintID       string            `json:"complaint_id"`
	InvoiceDocumentID string            `json:"invoice_document_id"`
	OrderNo           string            `json:"order_no"`
	BuyerID           eventwire.BuyerID `json:"buyer_id"`
	StoreID           eventwire.StoreID `json:"store_id"`
	Action            string            `json:"action"`
	Status            string            `json:"status"`
	OccurredAt        string            `json:"occurred_at"`
}

func sellerComplaintRespondedPayload(issuer domain.Issuer, c domain.Complaint, action, status string, now time.Time) (json.RawMessage, error) {
	return json.Marshal(complaintRespondedEvent{
		NotificationRefID: "INVCPL:" + strconv.FormatInt(c.ID, 10) + ":responded",
		ComplaintID:       strconv.FormatInt(c.ID, 10),
		InvoiceDocumentID: strconv.FormatInt(c.DocumentID, 10),
		OrderNo:           derefString(c.OrderNo),
		BuyerID:           eventwire.BuyerIDOfComplaint(c),
		StoreID:           eventwire.StoreIDOf(issuer),
		Action:            action,
		Status:            status,
		OccurredAt:        timeutil.FormatISO8601(now),
	})
}
