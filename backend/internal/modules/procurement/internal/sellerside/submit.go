package sellerside

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/quote"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type SubmitInput struct {
	StoreID                    ids.StoreID
	PublicationID              ids.RfqPublicationID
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
		return model.SellerResponseVersion{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "client_request_id is required").On("client_request_id")
	case in.ExpectedPublicationVersion == "":
		return model.SellerResponseVersion{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "expected_publication_version is required").On("expected_publication_version")
	case in.ExpectedSellerFacingHash == "":
		return model.SellerResponseVersion{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "expected_seller_facing_payload_hash is required").On("expected_seller_facing_payload_hash")
	}
	expectedPublication, err := ParseVersion("expected_publication_version", in.ExpectedPublicationVersion)
	if err != nil {
		return model.SellerResponseVersion{}, err
	}
	expectedResponse, err := ParseVersion("expected_seller_response_version", in.ExpectedResponseVersion)
	if err != nil {
		return model.SellerResponseVersion{}, err
	}
	n, err := normalizeQuote(uitext.LocaleFrom(ctx), in.Quote)
	if err != nil {
		return model.SellerResponseVersion{}, err
	}
	var out model.SellerResponseVersion
	err = s.DB.InTx(ctx, func(ctx context.Context) error {
		if err := s.guardWrite(ctx, in.StoreID); err != nil {
			return err
		}
		if err := s.checkQuoteCurrency(ctx, in.StoreID, n.Currency); err != nil {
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
			out, err = replay(first, resp, v, n, in.ExpectedSellerFacingHash, expectedPublication, expectedResponse, s.Now())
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
		now = now.UTC().Truncate(time.Microsecond)
		if err := checkRangeCurrency(ctx, n.Currency, v.payload); err != nil {
			return err
		}
		if expectedResponse != resp.LatestVersion {
			return quote.VersionConflict("the seller response changed", quote.TargetSellerResponse)
		}
		next := resp.LatestVersion + 1
		qt := quoteOf(n, validUntil(now, n.ValidDays))
		row, err := q.InsertSellerResponseVersion(ctx, store.InsertSellerResponseVersionParams{
			ID: ids.New[ids.SellerResponseVersionID](uuid.NewV7), SellerResponseID: resp.ID, Version: next, ResponseType: qt.ResponseType, SpecNote: qt.SpecNote,
			OfferedQuantity: qt.OfferedQuantity, Currency: qt.Currency, GoodsAmount: qt.GoodsAmount, ShippingAmount: qt.ShippingAmount,
			TotalAmount: qt.TotalAmount, HandlingDays: qt.HandlingDays,
			PromisedDeliveryDate: qt.PromisedDeliveryDate, ValidUntil: qt.ValidUntil, TermsNote: qt.TermsNote, DeviationDisclosure: qt.DeviationDisclosure,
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

func replay(first store.ProcurementSellerResponseVersion, resp store.ProcurementSellerResponse, v view, in model.QuoteInput, expectedHash string, expectedPublication, expectedResponse int32, now time.Time) (model.SellerResponseVersion, error) {
	firstHash, err := quote.PayloadHash(quote.QuoteOf(first))
	if err != nil {
		return model.SellerResponseVersion{}, err
	}
	hash, err := quote.PayloadHash(quoteOf(in, validUntil(first.SubmittedAt, in.ValidDays)))
	if err != nil {
		return model.SellerResponseVersion{}, err
	}
	if firstHash != hash || expectedPublication != first.PublicationVersion || expectedHash != v.hash || expectedResponse != first.Version-1 {
		return model.SellerResponseVersion{}, quote.IdempotencyMismatch()
	}
	out, err := versionOf(resp, first, v.payload, now)
	out.Replayed = true
	return out, err
}

func FormatVersion(v int32) string { return strconv.FormatInt(int64(v), 10) }
