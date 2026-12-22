package sellerside

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/quote"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

type SubmitInput struct {
	StoreID                    int64
	PublicationID              uuid.UUID
	ClientRequestID            uuid.UUID
	ExpectedPublicationVersion string
	ExpectedSellerFacingHash   string
	ExpectedResponseVersion    string
	Quote                      model.QuoteInput
}

func (s Service) Submit(ctx context.Context, in SubmitInput) (model.SellerResponseVersion, error) {
	if err := s.check(); err != nil {
		return model.SellerResponseVersion{}, err
	}
	switch {
	case in.ClientRequestID == (uuid.UUID{}):
		return model.SellerResponseVersion{}, apperr.InvalidInputOn([]string{"client_request_id"}, "client_request_id 不能是空的")
	case in.ExpectedPublicationVersion == "":
		return model.SellerResponseVersion{}, apperr.InvalidInputOn([]string{"expected_publication_version"}, "expected_publication_version 不能是空的")
	case in.ExpectedSellerFacingHash == "":
		return model.SellerResponseVersion{}, apperr.InvalidInputOn([]string{"expected_seller_facing_payload_hash"}, "expected_seller_facing_payload_hash 不能是空的")
	}
	expectedPublication, err := ParseVersion("expected_publication_version", in.ExpectedPublicationVersion)
	if err != nil {
		return model.SellerResponseVersion{}, err
	}
	expectedResponse, err := ParseVersion("expected_seller_response_version", in.ExpectedResponseVersion)
	if err != nil {
		return model.SellerResponseVersion{}, err
	}
	n, err := normalizeQuote(in.Quote)
	if err != nil {
		return model.SellerResponseVersion{}, err
	}
	hash, err := quote.PayloadHash(n.Quote)
	if err != nil {
		return model.SellerResponseVersion{}, err
	}
	var out model.SellerResponseVersion
	err = s.DB.InTx(ctx, func(ctx context.Context) error {
		if err := s.guardWrite(ctx, in.StoreID); err != nil {
			return err
		}
		if err := s.checkQuoteCurrency(ctx, in.StoreID, n.Quote.Currency); err != nil {
			return err
		}
		q := store.New(s.DB.Conn(ctx))
		v, err := loadView(ctx, q, in.StoreID, in.PublicationID)
		if err != nil {
			return err
		}
		resp, err := s.ensureAndLock(ctx, q, in.StoreID, in.PublicationID)
		if err != nil {
			return err
		}
		first, err := q.GetSellerResponseVersionByKey(ctx, store.GetSellerResponseVersionByKeyParams{SellerResponseID: resp.ID, ClientRequestID: in.ClientRequestID})
		switch {
		case err == nil:
			out, err = replay(first, resp, v, hash, in, expectedPublication, expectedResponse, s.Now())
			return err
		case !errors.Is(err, pgx.ErrNoRows):
			return fmt.Errorf("sellerside：讀取回價的冪等鍵：%w", err)
		}
		if expectedPublication != v.pub.Version || in.ExpectedSellerFacingHash != v.hash {
			return quote.VersionConflict("the request publication was updated", quote.TargetPublication)
		}
		now, err := checkWritable(ctx, q, resp, v, s.Now)
		if err != nil {
			return err
		}
		if err := checkRangeCurrency(ctx, n.Quote.Currency, v.payload); err != nil {
			return err
		}
		if expectedResponse != resp.LatestVersion {
			return quote.VersionConflict("the seller response changed", quote.TargetSellerResponse)
		}
		if !n.Quote.ValidUntil.After(now) {
			return apperr.InvalidInputOn([]string{"ValidUntil"}, "ValidUntil 必須在現在之後")
		}
		if n.Quote.ValidUntil.After(now.Add(MaxQuoteValidity)) {
			return apperr.InvalidInputOn([]string{"ValidUntil"}, "ValidUntil 不得晚於 90 天後")
		}
		next := resp.LatestVersion + 1
		row, err := q.InsertSellerResponseVersion(ctx, store.InsertSellerResponseVersionParams{
			ID: uuid.NewV7(), SellerResponseID: resp.ID, Version: next, ResponseType: n.Quote.ResponseType, SpecNote: n.Quote.SpecNote,
			UnitBasisQuantity: n.UnitBasisNum, UnitBasisUnit: n.Quote.UnitBasisUnit, OfferedQuantity: n.OfferedNum, OfferedQuantityUnit: n.Quote.OfferedQuantityUnit,
			ConversionBasis: n.Quote.ConversionBasis, Currency: n.Quote.Currency, GoodsAmount: n.Quote.GoodsAmount, ShippingAmount: n.Quote.ShippingAmount,
			TaxAmount: n.Quote.TaxAmount, TaxInclusionBasis: n.Quote.TaxInclusionBasis, TotalAmount: n.Quote.TotalAmount, HandlingDays: n.Quote.HandlingDays,
			PromisedDeliveryAt: n.Quote.PromisedDelivery, ValidUntil: n.Quote.ValidUntil, TermsNote: n.Quote.TermsNote, DeviationDisclosure: n.Quote.DeviationDisclosure,
			PublicationVersion: v.pub.Version, ClientRequestID: in.ClientRequestID, Now: now,
		})
		if err != nil {
			return fmt.Errorf("sellerside：寫入回價版本：%w", err)
		}
		bumped, err := q.BumpSellerResponseVersion(ctx, store.BumpSellerResponseVersionParams{ID: resp.ID, Version: next, ExpectedVersion: resp.LatestVersion, Now: now})
		if err != nil {
			return fmt.Errorf("sellerside：推進回價版本：%w", err)
		}
		if bumped != 1 {
			return fmt.Errorf("sellerside：回價 %s 的版本在鎖內被改動", resp.ID)
		}
		resp.LatestVersion = next
		out, err = versionOf(resp, row, v.payload, now)
		return err
	})
	return out, err
}

func replay(first store.ProcurementSellerResponseVersion, resp store.ProcurementSellerResponse, v view, hash string, in SubmitInput, expectedPublication, expectedResponse int32, now time.Time) (model.SellerResponseVersion, error) {
	qt, err := quote.QuoteOf(first)
	if err != nil {
		return model.SellerResponseVersion{}, err
	}
	firstHash, err := quote.PayloadHash(qt)
	if err != nil {
		return model.SellerResponseVersion{}, err
	}
	if firstHash != hash || expectedPublication != first.PublicationVersion || in.ExpectedSellerFacingHash != v.hash || expectedResponse != first.Version-1 {
		return model.SellerResponseVersion{}, quote.IdempotencyMismatch()
	}
	out, err := versionOf(resp, first, v.payload, now)
	out.Replayed = true
	return out, err
}

func FormatVersion(v int32) string { return strconv.FormatInt(int64(v), 10) }
