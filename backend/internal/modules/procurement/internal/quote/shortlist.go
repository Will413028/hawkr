package quote

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func (s Service) PutShortlist(ctx context.Context, buyerID int64, requestID, sellerResponseID uuid.UUID, version int32) (model.ShortlistEntry, error) {
	if version <= 0 {
		return model.ShortlistEntry{}, apperr.InvalidInputOn([]string{"seller_response_version"}, "seller_response_version 必須是正整數")
	}
	var out model.ShortlistEntry
	err := s.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.DB.Conn(ctx))
		if _, err := q.GetSellerResponseForBuyer(ctx, store.GetSellerResponseForBuyerParams{ID: sellerResponseID, RequestID: requestID, BuyerID: &buyerID}); err != nil {
			return owned(err, "則回價")
		}
		if _, err := q.GetSellerResponseVersion(ctx, store.GetSellerResponseVersionParams{SellerResponseID: sellerResponseID, Version: version}); err != nil {
			return owned(err, "個回價版本")
		}
		e, err := q.PutShortlistEntry(ctx, store.PutShortlistEntryParams{
			ID: uuid.NewV7(), RequestID: requestID, SellerResponseID: sellerResponseID, SellerResponseVersion: version, Now: s.Now(),
		})
		if err != nil {
			return fmt.Errorf("quote：寫入入圍清單：%w", err)
		}
		out = model.ShortlistEntry{SellerResponseID: e.SellerResponseID, Version: e.SellerResponseVersion, Present: true}
		return nil
	})
	return out, err
}

func (s Service) DeleteShortlist(ctx context.Context, buyerID int64, requestID, sellerResponseID uuid.UUID, version int32) (model.ShortlistEntry, error) {
	if version <= 0 {
		return model.ShortlistEntry{}, apperr.InvalidInputOn([]string{"seller_response_version"}, "seller_response_version 必須是正整數")
	}
	out := model.ShortlistEntry{SellerResponseID: sellerResponseID, Version: version, Present: false}
	err := s.DB.InTx(ctx, func(ctx context.Context) error {
		out.Version = version
		q := store.New(s.DB.Conn(ctx))
		if _, err := q.GetRequestForBuyer(ctx, store.GetRequestForBuyerParams{ID: requestID, BuyerID: &buyerID}); err != nil {
			return owned(err, "張需求")
		}
		removed, err := q.DeleteShortlistEntry(ctx, store.DeleteShortlistEntryParams{RequestID: requestID, SellerResponseID: sellerResponseID})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return nil
		case err != nil:
			return fmt.Errorf("quote：移出入圍清單：%w", err)
		}
		out.Version = removed
		return nil
	})
	if err != nil {
		return model.ShortlistEntry{}, err
	}
	return out, nil
}
