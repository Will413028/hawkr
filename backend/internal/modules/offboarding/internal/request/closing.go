package request

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/offboarding/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const (
	closingBatchSize   = 100
	cancelledBatchSize = 100
)

var errCancellationWithdrawn = errors.New("offboarding: cancellation is no longer wanted")

func (s *Service) EnqueueClosingStores(ctx context.Context) error {
	var cursor ids.StoreID
	var failures []error
	for {
		stores, err := s.d.Seller.ListClosingStores(ctx, cursor, closingBatchSize)
		if err != nil {
			return errors.Join(append(failures, err)...)
		}
		for _, st := range stores {
			if err := s.enqueueAdvance(ctx, st.StoreID); err != nil {
				failures = append(failures, fmt.Errorf("店家 %s：%w", st.StoreID, err))
			}
			cursor = st.StoreID
		}
		if len(stores) < closingBatchSize {
			return errors.Join(failures...)
		}
	}
}

func (s *Service) enqueueAdvance(ctx context.Context, storeID ids.StoreID) error {
	args := AdvanceStoreArgs{StoreID: storeID}
	opts := args.InsertOpts()
	return s.d.Jobs.Enqueue(ctx, args, &opts)
}

func (s *Service) ReasonAdded(ctx context.Context, storeID ids.StoreID) error {
	return s.enqueueAdvance(ctx, storeID)
}

func (s *Service) StoreProgressed(ctx context.Context, storeID ids.StoreID) error {
	closing, err := s.d.Seller.StoreIsClosing(ctx, storeID)
	if err != nil || !closing {
		return err
	}
	return s.enqueueAdvance(ctx, storeID)
}

func (s *Service) BuyerProgressed(ctx context.Context, buyerID ids.BuyerID) error {
	profile, err := s.d.Buyer.ProfileByBuyerID(ctx, buyerID)
	if apperr.KindOf(err) == apperr.KindNotFound {
		return nil
	}
	if err != nil {
		return err
	}
	return s.enqueueCompletion(ctx, profile.AccountID)
}

func (s *Service) OrderPaid(ctx context.Context, storeID ids.StoreID) error {
	closing, err := s.d.Seller.StoreIsClosing(ctx, storeID)
	if err != nil || !closing {
		return err
	}
	cancel, err := s.d.Seller.CancelsUnshippedOrders(ctx, storeID)
	if err != nil || !cancel {
		return err
	}
	return s.enqueueAdvance(ctx, storeID)
}

func (s *Service) AdvanceClosingStore(ctx context.Context, storeID ids.StoreID) error {
	st, err := s.d.Seller.Store(ctx, storeID)
	if apperr.KindOf(err) == apperr.KindNotFound {
		return nil
	}
	if err != nil || st.Status != seller.Closing {
		return err
	}
	if err := s.cancelUnshipped(ctx, storeID); err != nil {
		return err
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if err := s.lockAccount(ctx, st.AccountID); err != nil {
			return err
		}
		if err := s.d.Seller.LockForDeletion(ctx, storeID); err != nil {
			return err
		}
		open, err := s.d.HasUnsettledOrders(ctx, ids.BuyerID{}, storeID)
		if err != nil || open {
			return err
		}
		closed, err := s.d.Seller.CloseIfClosing(ctx, storeID)
		if err != nil || !closed {
			return err
		}
		return s.enqueueCompletion(ctx, st.AccountID)
	})
}

func (s *Service) enqueueCompletion(ctx context.Context, accountID ids.AccountID) error {
	_, err := store.New(s.d.DB.Conn(ctx)).PendingRequest(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	args := CompleteAccountArgs{AccountID: accountID}
	opts := args.InsertOpts()
	return s.d.Jobs.Enqueue(ctx, args, &opts)
}

func (s *Service) cancelUnshipped(ctx context.Context, storeID ids.StoreID) error {
	cancel, err := s.d.Seller.CancelsUnshippedOrders(ctx, storeID)
	if err != nil || !cancel {
		return err
	}
	var errs []error
	var after ids.OrderID
	for {
		orderIDs, err := s.d.Ordering.ListPaidStoreOrderIDs(ctx, storeID, after, cancelledBatchSize)
		if err != nil {
			return errors.Join(append(errs, err)...)
		}
		for _, id := range orderIDs {
			if err := ctx.Err(); err != nil {
				return errors.Join(append(errs, err)...)
			}
			switch err := s.cancelOne(ctx, storeID, id); {
			case errors.Is(err, errCancellationWithdrawn):
				return errors.Join(errs...)
			case err != nil:
				errs = append(errs, fmt.Errorf("訂單 %s：%w", id, err))
			}
			after = id
		}
		if len(orderIDs) < cancelledBatchSize {
			return errors.Join(errs...)
		}
	}
}

func (s *Service) cancelOne(ctx context.Context, storeID ids.StoreID, orderID ids.OrderID) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if err := s.d.Seller.LockForDeletion(ctx, storeID); err != nil {
			return err
		}
		wanted, err := s.d.Seller.CancelsUnshippedOrders(ctx, storeID)
		if err != nil {
			return err
		}
		if !wanted {
			return errCancellationWithdrawn
		}
		return s.d.Ordering.CancelTerminatedStoreOrder(ctx, storeID, orderID)
	})
}
