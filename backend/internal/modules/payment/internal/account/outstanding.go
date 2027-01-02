package account

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

var errMoneyOutstanding = apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentMoneyOutstanding())

func (s *Service) HasUnsettledPayouts(ctx context.Context, storeID ids.StoreID) (bool, error) {
	row, err := store.New(s.d.DB.Conn(ctx)).StoreOutstandingMoney(ctx, storeID.UUID())
	if err != nil {
		return false, err
	}
	return row.Owed, nil
}

func (s *Service) served(ctx context.Context, storeID ids.StoreID) (bool, error) {
	closed, err := store.New(s.d.DB.Conn(ctx)).StoreMarkedClosed(ctx, storeID.UUID())
	if err != nil || !closed {
		return err == nil, err
	}
	return s.HasUnsettledPayouts(ctx, storeID)
}

func moneyOutstanding(ctx context.Context, q *store.Queries, storeID ids.StoreID) (bool, error) {
	row, err := q.StoreOutstandingMoney(ctx, storeID.UUID())
	if err != nil {
		return false, err
	}
	return row.Refunds || row.Owed || row.Receivable || row.Disputes, nil
}

func (s *Service) lockMoneyOutstanding(ctx context.Context, q *store.Queries, storeID ids.StoreID) (bool, error) {
	outstanding, err := moneyOutstanding(ctx, q, storeID)
	if err != nil || outstanding {
		return outstanding, err
	}
	if _, err := q.LockStorePayments(ctx, storeID.UUID()); err != nil {
		return false, err
	}
	return moneyOutstanding(ctx, q, storeID)
}

func (s *Service) markPurgePendingIfSettled(ctx context.Context, storeID ids.StoreID) (bool, error) {
	wctx, cancel := detachedWrite(ctx)
	defer cancel()
	var marked bool
	err := s.d.DB.InTx(wctx, func(ctx context.Context) error {
		marked = false
		q := store.New(s.d.DB.Conn(ctx))
		outstanding, err := s.lockMoneyOutstanding(ctx, q, storeID)
		if err != nil {
			return err
		}
		locked, err := q.LockPaymentAccount(ctx, storeID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if locked.PurgeBlockedAt != nil {
			return nil
		}
		now := s.d.Now().UTC()
		if outstanding {
			_, err = q.DeferPaymentAccountPurge(ctx, store.DeferPaymentAccountPurgeParams{StoreID: storeID, Now: now})
			return err
		}
		if held, err := s.deferIfHeld(ctx, q, storeID); err != nil || held {
			return err
		}
		if _, err := q.MarkPaymentAccountPurgePending(ctx, store.MarkPaymentAccountPurgePendingParams{StoreID: storeID, Now: now}); err != nil {
			return err
		}
		marked = true
		return nil
	})
	return marked, err
}
