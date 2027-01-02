package quote

import (
	"context"
	"errors"
	"fmt"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	proctext "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func (s Service) PutShortlist(ctx context.Context, buyerID ids.BuyerID, requestID ids.ProcurementRequestID, sellerResponseID ids.SellerResponseID, version int32) (model.ShortlistEntry, error) {
	if version <= 0 {
		return model.ShortlistEntry{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "seller_response_version must be a positive integer").On("seller_response_version")
	}
	var out model.ShortlistEntry
	err := s.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.DB.Conn(ctx))
		if _, err := q.GetSellerResponseForBuyer(ctx, store.GetSellerResponseForBuyerParams{ID: sellerResponseID, RequestID: requestID, BuyerID: &buyerID}); err != nil {
			return owned(err, proctext.ErrorQuoteNotFound(uitext.LocaleFrom(ctx)))
		}
		if _, err := q.GetSellerResponseVersion(ctx, store.GetSellerResponseVersionParams{SellerResponseID: sellerResponseID, Version: version}); err != nil {
			return owned(err, proctext.ErrorQuoteVersionNotFound(uitext.LocaleFrom(ctx)))
		}
		e, err := q.PutShortlistEntry(ctx, store.PutShortlistEntryParams{
			ID: ids.New[ids.ShortlistEntryID](uuid.NewV7), RequestID: requestID, SellerResponseID: sellerResponseID, SellerResponseVersion: version, Now: s.Now(),
		})
		if err != nil {
			return fmt.Errorf("quote：寫入入圍清單：%w", err)
		}
		out = model.ShortlistEntry{SellerResponseID: e.SellerResponseID, Version: e.SellerResponseVersion, Present: true}
		return nil
	})
	return out, err
}

func (s Service) DeleteShortlist(ctx context.Context, buyerID ids.BuyerID, requestID ids.ProcurementRequestID, sellerResponseID ids.SellerResponseID, version int32) (model.ShortlistEntry, error) {
	if version <= 0 {
		return model.ShortlistEntry{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "seller_response_version must be a positive integer").On("seller_response_version")
	}
	out := model.ShortlistEntry{SellerResponseID: sellerResponseID, Version: version, Present: false}
	err := s.DB.InTx(ctx, func(ctx context.Context) error {
		out.Version = version
		q := store.New(s.DB.Conn(ctx))
		if _, err := q.GetRequestForBuyer(ctx, store.GetRequestForBuyerParams{ID: requestID, BuyerID: &buyerID}); err != nil {
			return owned(err, proctext.ErrorRequestNotFound(uitext.LocaleFrom(ctx)))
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
