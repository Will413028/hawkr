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
	pkgerrors "github.com/Will413028/hawkr/go-pkg/errors"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	pkgmq "github.com/Will413028/hawkr/go-pkg/mq"
	"github.com/Will413028/hawkr/go-pkg/timeutil"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/eventwire"
	"go.uber.org/zap"
)

const (
	complaintTextMaxRunes = 500

	complaintWithdrawQuota = 2

	complaintCalendarLookahead  = domain.ComplaintSlaHardCapDays + 1
	complaintCalendarLookbehind = 30
)

var (
	ErrComplaintDescriptionTooLong = errors.New("invoice: complaint description exceeds 500 characters")
	ErrComplaintReasonRequired     = errors.New("invoice: rejection reason is required")
	ErrComplaintReasonTooLong      = errors.New("invoice: reason exceeds 500 characters")
	ErrComplaintReasonCodeInvalid  = errors.New("invoice: reason_code is outside the Phase 1 value set")
)

type Complaint struct {
	tx          database.TxManager
	complaints  domain.ComplaintRepository
	documents   domain.DocumentRepository
	issuers     domain.IssuerRepository
	outbox      domain.OutboxRepository
	businessDay domain.BusinessDayRepository
	audit       domain.AuditRepository

	newID func() int64
	now   func() time.Time
	log   *zap.Logger
}

const subjectComplaint = "COMPLAINT"

func NewComplaint(
	tx database.TxManager,
	complaints domain.ComplaintRepository,
	documents domain.DocumentRepository,
	issuers domain.IssuerRepository,
	outbox domain.OutboxRepository,
	businessDay domain.BusinessDayRepository,
	audit domain.AuditRepository,
	newID func() int64,
	log *zap.Logger,
) *Complaint {
	return &Complaint{
		tx:          tx,
		complaints:  complaints,
		documents:   documents,
		issuers:     issuers,
		outbox:      outbox,
		businessDay: businessDay,
		audit:       audit,
		newID:       newID,
		now:         func() time.Time { return time.Now().UTC() },
		log:         log,
	}
}

func (u *Complaint) WithClock(now func() time.Time) *Complaint {
	if now != nil {
		u.now = now
	}
	return u
}

type FileComplaintInput struct {
	BuyerID     int64
	OrderNo     string
	ReasonCode  string
	Description string
}

type ComplaintActionInput struct {
	BuyerID         int64
	OrderNo         string
	ComplaintID     int64
	ExpectedVersion int64
	Reason          string
}

type FileComplaintResult struct {
	View      ComplaintView
	Duplicate bool
}

func (u *Complaint) File(ctx context.Context, in FileComplaintInput) (FileComplaintResult, error) {
	reasonCode, err := normalizeComplaintReasonCode(in.ReasonCode)
	if err != nil {
		return FileComplaintResult{}, err
	}
	if utf8.RuneCountInString(in.Description) > complaintTextMaxRunes {
		return FileComplaintResult{}, ErrComplaintDescriptionTooLong
	}

	var out FileComplaintResult
	err = u.tx.WithTx(ctx, func(ctx context.Context) error {
		docs, err := u.documents.ListOrderDocumentsForBuyer(ctx, in.OrderNo, in.BuyerID)
		if err != nil {
			return err
		}
		if len(docs) == 0 {
			return documentNotFound()
		}

		now := u.now()
		if now.Before(complaintOpensAt(docs)) {
			return complaintBiz(bizcode.InvoiceComplaintNotOpenYet)
		}

		cal, err := u.calendarAround(ctx, now)
		if err != nil {
			return err
		}

		target := docs[0]

		if existing, found, err := findOpenComplaint(ctx, u.complaints, in.BuyerID, in.OrderNo); err != nil {
			return err
		} else if found {
			view, err := u.viewOf(ctx, existing, cal, now)
			if err != nil {
				return err
			}
			out = FileComplaintResult{View: view, Duplicate: true}
			return nil
		}

		withdrawn, err := u.complaints.CountWithdrawnByDocument(ctx, target.ID)
		if err != nil {
			return err
		}
		if withdrawn >= complaintWithdrawQuota {
			return complaintBiz(bizcode.InvoiceComplaintActionNotAllowed)
		}

		slaDueAt := u.slaDueAt(cal, now)

		id := u.newID()
		row, inserted, err := u.complaints.Create(ctx, domain.NewComplaint{
			ID:                 id,
			DocumentID:         target.ID,
			IssuerID:           target.IssuerID,
			OrderNo:            in.OrderNo,
			ComplainantBuyerID: in.BuyerID,
			ReasonCode:         reasonCode,
			Description:        in.Description,
			SlaDueAt:           slaDueAt,
			Now:                now,
		})
		if err != nil {
			return err
		}
		if !inserted {
			existing, found, err := findOpenComplaint(ctx, u.complaints, in.BuyerID, in.OrderNo)
			if err != nil {
				return err
			}
			if !found {
				return errComplaintIndexDrift
			}
			view, err := u.viewOf(ctx, existing, cal, now)
			if err != nil {
				return err
			}
			out = FileComplaintResult{View: view, Duplicate: true}
			return nil
		}

		event, err := u.complaints.AppendEvent(ctx, domain.NewComplaintEvent{
			ComplaintID:    row.ID,
			EventType:      codemeta.InvoiceComplaintEventTypeCreated.Value,
			ActorType:      complaintActorBuyer,
			ActorAccountID: in.BuyerID,
			Message:        in.Description,
			Now:            now,
		})
		if err != nil {
			return err
		}

		issuer, err := u.issuers.GetByID(ctx, row.IssuerID)
		if err != nil {
			return err
		}
		payload, err := complaintCreatedPayload(issuer, row, target, now)
		if err != nil {
			return err
		}
		if _, err := u.outbox.Insert(ctx, domain.NewOutboxEvent{
			AggregateType: outboxAggregateComplaint,
			AggregateID:   row.ID,
			EventType:     string(pkgmq.EventTypeInvoiceComplaintCreated),
			Exchange:      pkgmq.ExchangeInvoice,
			RoutingKey:    pkgmq.RoutingKeyInvoiceComplaintCreated,
			Payload:       payload,
			NextAttemptAt: now,
			Now:           now,
		}); err != nil {
			return err
		}

		out = FileComplaintResult{View: viewWith(row, []domain.ComplaintEvent{event}, cal, now)}
		return nil
	})
	if err != nil {
		return FileComplaintResult{}, err
	}
	return out, nil
}

func (u *Complaint) Reject(ctx context.Context, in ComplaintActionInput) (ComplaintView, error) {
	if in.Reason == "" {
		return ComplaintView{}, ErrComplaintReasonRequired
	}
	if utf8.RuneCountInString(in.Reason) > complaintTextMaxRunes {
		return ComplaintView{}, ErrComplaintReasonTooLong
	}
	return u.transition(ctx, in, complaintTransition{
		eventType: codemeta.InvoiceComplaintEventTypeEscalated.Value,
		apply: func(ctx context.Context, _ domain.BusinessCalendar, now time.Time) (bool, error) {
			return u.complaints.EscalateByBuyer(ctx, in.ComplaintID, in.BuyerID, in.ExpectedVersion, now)
		},
	})
}

func (u *Complaint) Withdraw(ctx context.Context, in ComplaintActionInput) (ComplaintView, error) {
	return u.transition(ctx, in, complaintTransition{
		eventType: codemeta.InvoiceComplaintEventTypeWithdrawn.Value,
		apply: func(ctx context.Context, _ domain.BusinessCalendar, now time.Time) (bool, error) {
			return u.complaints.Withdraw(ctx, in.ComplaintID, in.BuyerID, in.ExpectedVersion, now)
		},
	})
}

func (u *Complaint) Reopen(ctx context.Context, in ComplaintActionInput) (ComplaintView, error) {
	if utf8.RuneCountInString(in.Reason) > complaintTextMaxRunes {
		return ComplaintView{}, ErrComplaintReasonTooLong
	}
	return u.transition(ctx, in, complaintTransition{
		eventType: codemeta.InvoiceComplaintEventTypeReopened.Value,
		apply: func(ctx context.Context, cal domain.BusinessCalendar, now time.Time) (bool, error) {
			return u.complaints.Reopen(ctx, in.ComplaintID, in.BuyerID, in.ExpectedVersion,
				u.slaDueAt(cal, now), now)
		},
	})
}

type complaintTransition struct {
	eventType string
	apply     func(ctx context.Context, cal domain.BusinessCalendar, now time.Time) (bool, error)
}

func (u *Complaint) transition(ctx context.Context, in ComplaintActionInput, t complaintTransition) (ComplaintView, error) {
	var out ComplaintView
	err := u.tx.WithTx(ctx, func(ctx context.Context) error {
		c, err := u.complaints.GetForBuyer(ctx, in.ComplaintID, in.BuyerID)
		if err != nil {
			return err
		}
		if in.OrderNo != "" && derefString(c.OrderNo) != in.OrderNo {
			return complaintNotFound()
		}
		if c.Version != in.ExpectedVersion {
			return complaintVersionConflict()
		}

		now := u.now()
		cal, err := u.calendarAround(ctx, now)
		if err != nil {
			return err
		}
		ok, err := t.apply(ctx, cal, now)
		if err != nil {
			return err
		}
		if !ok {
			return complaintBiz(bizcode.InvoiceComplaintActionNotAllowed)
		}

		if _, err := u.complaints.AppendEvent(ctx, domain.NewComplaintEvent{
			ComplaintID:    c.ID,
			EventType:      t.eventType,
			ActorType:      complaintActorBuyer,
			ActorAccountID: in.BuyerID,
			Message:        in.Reason,
			Now:            now,
		}); err != nil {
			return err
		}

		updated, err := u.complaints.GetForBuyer(ctx, in.ComplaintID, in.BuyerID)
		if err != nil {
			return err
		}

		if u.audit != nil && updated.Status != c.Status {
			buyerID := in.BuyerID
			if err := appendStatusHistoryActor(ctx, u.audit, subjectComplaint, c.ID,
				c.Status, updated.Status, t.eventType, in.Reason,
				complaintActorBuyer, &buyerID, now); err != nil {
				return err
			}
		}
		out, err = u.viewOf(ctx, updated, cal, now)
		return err
	})
	if err != nil {
		return ComplaintView{}, err
	}
	return out, nil
}

func (u *Complaint) calendarAround(ctx context.Context, now time.Time) (domain.BusinessCalendar, error) {
	return loadBusinessCalendar(ctx, u.businessDay,
		now.AddDate(0, 0, -complaintCalendarLookbehind),
		now.AddDate(0, 0, complaintCalendarLookahead))
}

func (u *Complaint) slaDueAt(cal domain.BusinessCalendar, now time.Time) time.Time {
	if !cal.Covers(now, now.AddDate(0, 0, domain.ComplaintSlaHardCapDays)) {
		u.logger().Warn("invoice.complaint.business_calendar_stale")
	}
	return cal.ComplaintSlaDueAt(now)
}

func loadBusinessCalendar(ctx context.Context, repo domain.BusinessDayRepository, from, to time.Time) (domain.BusinessCalendar, error) {
	if from.After(to) {
		from, to = to, from
	}
	holidays, coverage, err := repo.Snapshot(ctx, from.AddDate(0, 0, -1), to.AddDate(0, 0, 1))
	if err != nil {
		return domain.BusinessCalendar{}, err
	}
	return domain.NewBusinessCalendar(holidays, coverage), nil
}

func (u *Complaint) viewOf(ctx context.Context, c domain.Complaint, cal domain.BusinessCalendar, now time.Time) (ComplaintView, error) {
	events, err := u.complaints.ListEvents(ctx, c.ID)
	if err != nil {
		return ComplaintView{}, err
	}
	return viewWith(c, events, cal, now), nil
}

func viewWith(c domain.Complaint, events []domain.ComplaintEvent, cal domain.BusinessCalendar, now time.Time) ComplaintView {
	view := ComplaintView{Complaint: c, Events: events}
	applyComplaintCountdown(&view, cal, now)
	return view
}

func (u *Complaint) logger() *zap.Logger {
	if u.log == nil {
		return zap.NewNop()
	}
	return u.log
}

const complaintActorBuyer = "BUYER"

const outboxAggregateComplaint = "COMPLAINT"

const complaintReasonNotReceived = "NOT_RECEIVED"

func normalizeComplaintReasonCode(code string) (string, error) {
	if code == "" || code == complaintReasonNotReceived {
		return complaintReasonNotReceived, nil
	}
	return "", ErrComplaintReasonCodeInvalid
}

var errComplaintIndexDrift = errors.New("invoice: complaint insert was rejected by the open-per-document index but no open case was found")

func complaintOpensAt(docs []domain.Document) time.Time {
	return docs[len(docs)-1].CreatedAt.Add(complaintOpenDelay)
}

func findOpenComplaint(ctx context.Context, repo domain.ComplaintRepository, buyerID int64, orderNo string) (domain.Complaint, bool, error) {
	rows, err := repo.ListForBuyerOrder(ctx, domain.BuyerComplaintQuery{
		BuyerID: buyerID,
		OrderNo: orderNo,
		Page:    domain.Page{Limit: orderComplaintScanLimit},
	})
	if err != nil {
		return domain.Complaint{}, false, err
	}
	for _, c := range rows {
		if containsString(openComplaintStatuses, c.Status) {
			return c, true, nil
		}
	}
	return domain.Complaint{}, false, nil
}

func applyComplaintCountdown(v *ComplaintView, cal domain.BusinessCalendar, now time.Time) {
	remaining, ok := cal.RemainingBusinessDays(now, v.Complaint.SlaDueAt)
	if !ok {
		return
	}
	r := remaining
	v.RemainingBusinessDays = &r
	overdue := int32(0)
	if remaining < 0 {
		overdue = -remaining
	}
	v.OverdueBusinessDays = &overdue
}

func complaintBiz(code int32) error {
	return pkgerrors.NewBusiness(code, bizcode.Message(code))
}

func complaintVersionConflict() error {
	return pkgerrors.NewBusiness(bizcode.SellerTaxProfileVersionConflict,
		bizcode.Message(bizcode.SellerTaxProfileVersionConflict))
}

type complaintCreatedEvent struct {
	NotificationRefID string            `json:"notification_ref_id"`
	ComplaintID       string            `json:"complaint_id"`
	InvoiceDocumentID string            `json:"invoice_document_id"`
	OrderNo           string            `json:"order_no"`
	BuyerID           eventwire.BuyerID `json:"buyer_id"`
	StoreID           eventwire.StoreID `json:"store_id"`
	ReasonCode        string            `json:"reason_code"`
	SlaDueAt          string            `json:"sla_due_at"`
	OccurredAt        string            `json:"occurred_at"`
}

func complaintCreatedPayload(issuer domain.Issuer, c domain.Complaint, doc domain.Document, now time.Time) (json.RawMessage, error) {
	return json.Marshal(complaintCreatedEvent{
		NotificationRefID: "INVCPL:" + strconv.FormatInt(c.ID, 10) + ":created",
		ComplaintID:       strconv.FormatInt(c.ID, 10),
		InvoiceDocumentID: strconv.FormatInt(doc.ID, 10),
		OrderNo:           derefString(c.OrderNo),
		BuyerID:           eventwire.BuyerIDOfComplaint(c),
		StoreID:           eventwire.StoreIDOf(issuer),
		ReasonCode:        c.ReasonCode,
		SlaDueAt:          timeutil.FormatISO8601(c.SlaDueAt),
		OccurredAt:        timeutil.FormatISO8601(now),
	})
}

type complaintOverdueEvent struct {
	NotificationRefID string            `json:"notification_ref_id"`
	ComplaintID       string            `json:"complaint_id"`
	InvoiceDocumentID string            `json:"invoice_document_id"`
	OrderNo           string            `json:"order_no"`
	BuyerID           eventwire.BuyerID `json:"buyer_id"`
	StoreID           eventwire.StoreID `json:"store_id"`
	SlaDueAt          string            `json:"sla_due_at"`
	OccurredAt        string            `json:"occurred_at"`
}

func complaintOverduePayload(issuer domain.Issuer, c domain.Complaint, now time.Time) (json.RawMessage, error) {
	return json.Marshal(complaintOverdueEvent{
		NotificationRefID: "INVCPL:" + strconv.FormatInt(c.ID, 10) + ":overdue",
		ComplaintID:       strconv.FormatInt(c.ID, 10),
		InvoiceDocumentID: strconv.FormatInt(c.DocumentID, 10),
		OrderNo:           derefString(c.OrderNo),
		BuyerID:           eventwire.BuyerIDOfComplaint(c),
		StoreID:           eventwire.StoreIDOf(issuer),
		SlaDueAt:          timeutil.FormatISO8601(c.SlaDueAt),
		OccurredAt:        timeutil.FormatISO8601(now),
	})
}

func (u *Complaint) SweepOverdueComplaints(ctx context.Context, now time.Time) (int, error) {
	swept := 0
	err := u.tx.WithTx(ctx, func(ctx context.Context) error {
		rows, err := u.complaints.MarkOverdue(ctx, now, overdueSweepBatch)
		if err != nil {
			return err
		}
		for _, c := range rows {
			if u.audit != nil {
				if err := appendStatusHistory(ctx, u.audit, subjectComplaint, c.ID,
					codemeta.InvoiceComplaintStatusOpen.Value, c.Status,
					codemeta.InvoiceComplaintEventTypeSlaOverdue.Value, "", now); err != nil {
					return err
				}
			}
			issuer, ierr := u.issuers.GetByID(ctx, c.IssuerID)
			if ierr != nil {
				return ierr
			}
			payload, perr := complaintOverduePayload(issuer, c, now)
			if perr != nil {
				return perr
			}
			if _, oerr := u.outbox.Insert(ctx, domain.NewOutboxEvent{
				AggregateType: outboxAggregateComplaint,
				AggregateID:   c.ID,
				EventType:     string(pkgmq.EventTypeInvoiceComplaintOverdue),
				Exchange:      pkgmq.ExchangeInvoice,
				RoutingKey:    pkgmq.RoutingKeyInvoiceComplaintOverdue,
				Payload:       payload,
				NextAttemptAt: now,
				Now:           now,
			}); oerr != nil {
				return oerr
			}
			swept++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return swept, nil
}

func (u *Complaint) EscalateOverdueComplaints(ctx context.Context, now time.Time) (int, error) {
	escalated := 0
	err := u.tx.WithTx(ctx, func(ctx context.Context) error {
		rows, err := u.complaints.EscalateOverdue(ctx, now, now.Add(-escalateOverdueWindow), overdueSweepBatch)
		if err != nil {
			return err
		}
		for _, c := range rows {
			if u.audit != nil {
				if err := appendStatusHistory(ctx, u.audit, subjectComplaint, c.ID,
					codemeta.InvoiceComplaintStatusOverdue.Value, c.Status,
					codemeta.InvoiceComplaintEventTypeEscalated.Value, "", now); err != nil {
					return err
				}
			}
			escalated++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return escalated, nil
}

func (u *Complaint) ResolveExpiredBuyerReviews(ctx context.Context, now time.Time) (int, error) {
	resolved := 0
	err := u.tx.WithTx(ctx, func(ctx context.Context) error {
		rows, err := u.complaints.ResolveExpiredBuyerReviews(ctx, now,
			now.Add(reopenCooldownWindow), complaintResolutionNoViolation, overdueSweepBatch)
		if err != nil {
			return err
		}
		for _, c := range rows {
			if u.audit != nil {
				if err := appendStatusHistory(ctx, u.audit, subjectComplaint, c.ID,
					codemeta.InvoiceComplaintStatusSellerResponded.Value, c.Status,
					reasonBuyerReviewExpired, "", now); err != nil {
					return err
				}
			}
			resolved++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return resolved, nil
}

const reopenCooldownWindow = 24 * time.Hour

const reasonBuyerReviewExpired = "BUYER_REVIEW_EXPIRED"

const escalateOverdueWindow = 24 * time.Hour

const overdueSweepBatch int32 = 100
