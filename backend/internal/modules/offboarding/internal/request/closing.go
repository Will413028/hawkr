package request

import (
	"context"
	"errors"
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

const closingBatchSize = 100

func (s *Service) AdvanceClosingStores(ctx context.Context) error {
	var cursor int64
	var failures []error
	for {
		stores, err := s.d.Seller.ListClosingStores(ctx, cursor, closingBatchSize)
		if err != nil {
			return errors.Join(append(failures, err)...)
		}
		for _, st := range stores {
			if err := s.advanceStore(ctx, st); err != nil {
				failures = append(failures, fmt.Errorf("店家 %d：%w", st.StoreID, err))
			}
			cursor = st.StoreID
		}
		if len(stores) < closingBatchSize {
			return errors.Join(failures...)
		}
	}
}

func (s *Service) advanceStore(ctx context.Context, st seller.StoreAccount) error {
	cancel, err := s.d.Seller.CancelsUnshippedOrders(ctx, st.StoreID)
	if err != nil {
		return err
	}
	if cancel {
		err := s.d.CancelTerminatedStoreOrders(ctx, st.StoreID, func(ctx context.Context) (bool, error) {
			if err := s.d.Seller.LockForDeletion(ctx, st.StoreID); err != nil {
				return false, err
			}
			return s.d.Seller.CancelsUnshippedOrders(ctx, st.StoreID)
		})
		if err != nil {
			return err
		}
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if err := s.lockAccount(ctx, st.AccountID); err != nil {
			return err
		}
		if err := s.d.Seller.LockForDeletion(ctx, st.StoreID); err != nil {
			return err
		}
		open, err := s.d.HasUnsettledOrders(ctx, 0, st.StoreID)
		if err != nil || open {
			return err
		}
		_, err = s.d.Seller.CloseIfClosing(ctx, st.StoreID)
		return err
	})
}
