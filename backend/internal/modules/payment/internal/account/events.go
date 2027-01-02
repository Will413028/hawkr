package account

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
)

func (s *Service) pollable(ctx context.Context, after ids.StoreID) ([]ids.StoreID, error) {
	return store.New(s.d.DB.Conn(ctx)).PollablePaymentAccountStoreIDs(ctx, store.PollablePaymentAccountStoreIDsParams{AfterStoreID: after, Batch: sweepBatch})
}

func (s *Service) purgePending(ctx context.Context, after ids.StoreID) ([]ids.StoreID, error) {
	return store.New(s.d.DB.Conn(ctx)).PurgePendingPaymentAccountStoreIDs(ctx, store.PurgePendingPaymentAccountStoreIDsParams{AfterStoreID: after, Batch: sweepBatch})
}

func (s *Service) unresolved(ctx context.Context, after ids.StoreID) ([]ids.StoreID, error) {
	now := s.d.Now().UTC()
	return store.New(s.d.DB.Conn(ctx)).UnresolvedPaymentAccountStoreIDs(ctx, store.UnresolvedPaymentAccountStoreIDsParams{
		CalledBefore: now.Add(-createIdle), ExpiredBefore: now.Add(-UnresolvedDeadline), AfterStoreID: after, Batch: sweepBatch,
	})
}

func (s *Service) stale(ctx context.Context, after ids.StoreID) ([]ids.StoreID, error) {
	return store.New(s.d.DB.Conn(ctx)).StalePaymentAccountCreateStoreIDs(ctx, store.StalePaymentAccountCreateStoreIDsParams{
		IdleBefore: s.d.Now().UTC().Add(-createIdle), AfterStoreID: after, Batch: sweepBatch,
	})
}

func (s *Service) ReceiveEvent(ctx context.Context, header http.Header, body []byte) error {
	p := s.d.Provider
	if p == nil {
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "payout onboarding is not configured")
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
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		_, err := s.d.Inbox.Record(ctx, inbox.Event{Provider: p.Name(), EventID: ev.ID, RouteKey: ev.ExternalAccountID, Payload: body})
		return err
	})
}

func (s *Service) handleEvent(ctx context.Context, e inbox.Event) error {
	acct, err := store.New(s.d.DB.Conn(ctx)).PaymentAccountByExternal(ctx, store.PaymentAccountByExternalParams{Provider: e.Provider, ExternalAccountID: &e.RouteKey})
	if errors.Is(err, pgx.ErrNoRows) {
		return s.d.Inbox.MarkProcessed(ctx, e.Provider, e.EventID, eventProcessor)
	}
	if err != nil {
		return err
	}
	if acct.CreateCompletedAt == nil {
		return s.d.Inbox.MarkProcessed(ctx, e.Provider, e.EventID, eventProcessor)
	}
	return enqueueSync(ctx, s.d.Jobs, acct.StoreID)
}

func (s *Service) staleEventStores(ctx context.Context, provider, after string) (ids []ids.StoreID, next string, err error) {
	routes, err := s.d.Inbox.StaleRoutes(ctx, provider, s.d.Now().UTC().Add(-eventGrace), after, sweepBatch)
	if err != nil || len(routes) == 0 {
		return nil, "", err
	}
	ids, err = store.New(s.d.DB.Conn(ctx)).PaymentAccountStoreIDsByExternal(ctx, store.PaymentAccountStoreIDsByExternalParams{Provider: provider, ExternalAccountIds: routes})
	if err != nil {
		return nil, "", err
	}
	if len(routes) == sweepBatch {
		next = routes[len(routes)-1]
	}
	return ids, next, nil
}
