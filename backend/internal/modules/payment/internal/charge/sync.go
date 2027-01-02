package charge

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
)

func (s *Service) Sync(ctx context.Context, paymentID ids.PaymentID) (again bool, err error) {
	if s.d.Provider == nil {
		return false, nil
	}
	if _, ok := db.TxFrom(ctx); ok {
		return false, errInTransaction
	}
	p := s.d.Provider
	attempts, err := store.New(s.d.DB.Conn(ctx)).AttemptsOfPayment(ctx, store.AttemptsOfPaymentParams{PaymentID: paymentID, Provider: p.Name()})
	if err != nil {
		return false, err
	}
	var errs []error
	for _, att := range attempts {
		if att.SupersededAt != nil && attemptClosed(att.State) {
			pending, err := s.d.Inbox.RoutePending(ctx, p.Name(), *att.ExternalPaymentID)
			if err != nil {
				return false, err
			}
			if !pending {
				continue
			}
		}
		more, err := s.syncAttempt(ctx, p, paymentID, att)
		again = again || more
		if err != nil {
			errs = append(errs, err)
		}
	}
	return again, errors.Join(errs...)
}

func (s *Service) syncAttempt(ctx context.Context, p Provider, paymentID ids.PaymentID, att store.PaymentPaymentAttempt) (again bool, err error) {
	external := *att.ExternalPaymentID
	startedAt := s.d.Now().UTC()
	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	snap, err := p.GetPayment(callCtx, external)
	if err != nil {
		return false, err
	}
	wctx, cancelWrite := detachedWrite(ctx)
	defer cancelWrite()
	err = s.d.DB.InTx(wctx, func(ctx context.Context) error {
		res, err := s.applySnapshot(ctx, paymentID, att.ID, p.Name(), snap, startedAt)
		if err != nil {
			return err
		}
		if res.judged {
			if _, err := s.d.Inbox.MarkRouteProcessed(ctx, p.Name(), external, startedAt, syncProcessor); err != nil {
				return err
			}
		}
		again, err = s.d.Inbox.RoutePending(ctx, p.Name(), external)
		return err
	})
	if errors.Is(err, ErrAnomaly) {
		s.d.Logger.ErrorContext(ctx, "payment.sync_snapshot_inconsistent", "payment_id", paymentID.String(), "external_payment_id", external, "error", err)
		if merr := s.markEventsProcessed(ctx, p.Name(), external, startedAt); merr != nil {
			return false, errors.Join(err, merr)
		}
	}
	if errors.Is(err, errIncompleteSuccess) {
		s.d.Logger.WarnContext(ctx, "payment.sync_snapshot_incomplete", "payment_id", paymentID.String(), "external_payment_id", external)
	}
	return again, err
}

func (s *Service) markEventsProcessed(ctx context.Context, provider, external string, startedAt time.Time) error {
	wctx, cancel := detachedWrite(ctx)
	defer cancel()
	return s.d.DB.InTx(wctx, func(ctx context.Context) error {
		_, err := s.d.Inbox.MarkRouteProcessed(ctx, provider, external, startedAt, syncProcessor)
		return err
	})
}

func (s *Service) ReceiveEvent(ctx context.Context, header http.Header, body []byte) error {
	p := s.d.Provider
	if p == nil {
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "payments are not configured")
	}
	ev, err := p.ParseEvent(header, body)
	if errors.Is(err, ErrIgnoredEvent) {
		return nil
	}
	if errors.Is(err, ErrInvalidEvent) {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "the event signature or format is invalid")
	}
	if err != nil {
		return err
	}
	if ev.Kind != EventPayment && ev.Kind != EventRefund && ev.Kind != EventDispute {
		return nil
	}
	route := ev.ObjectID
	switch ev.Kind {
	case EventDispute:
		route = disputeRouteKey(ev.ObjectID)
	case EventRefund:
		route = refundRouteKey(ev.ObjectID)
	case EventPayment:
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		_, err := s.d.Inbox.Record(ctx, inbox.Event{Provider: p.Name(), EventID: ev.ID, RouteKey: route, Payload: []byte(route)})
		return err
	})
}
