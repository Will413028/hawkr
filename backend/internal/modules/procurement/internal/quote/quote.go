package quote

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/rfqhash"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const (
	DefaultPageSize = 50
	MaxPageSize     = 100
)

const (
	TargetSellerResponse = "seller_response"
	TargetPublication    = "publication"
)

type Buyers interface {
	RequireActive(ctx context.Context, buyerID ids.BuyerID) error
	LockActive(ctx context.Context, buyerID ids.BuyerID) error
	RequireUnrestricted(ctx context.Context, buyerID ids.BuyerID) error
}

type Stores interface {
	RequireOpen(ctx context.Context, storeIDs []uuid.UUID) error
	LockOpen(ctx context.Context, storeIDs []uuid.UUID) error
}

type Orders interface {
	CreateFromAcceptance(ctx context.Context, in ordering.AcceptanceOrderInput) (ordering.AcceptanceOrderResult, error)
}

type Service struct {
	DB     *db.DB
	Now    func() time.Time
	Buyers Buyers
	Stores Stores
	Orders Orders
}

func VersionConflict(msg, target string) error {
	return apperr.DeveloperOnly(apperr.KindVersionConflict, msg).WithMetadata("conflictTarget", target)
}

func IdempotencyMismatch() error {
	return apperr.DeveloperOnly(apperr.KindInvalidInput, "client_request_id was already used with different content").On("client_request_id")
}

func VersionStatus(version, latest int32, withdrawn *int32, validUntil, now time.Time) string {
	switch {
	case withdrawn != nil && *withdrawn == version:
		return model.ResponseWithdrawn
	case version < latest:
		return model.ResponseSuperseded
	case now.After(validUntil):
		return model.ResponseExpired
	default:
		return model.ResponseActive
	}
}

type Standing int

const (
	Stands Standing = iota
	Replaced
	Declined
	Expired
)

func StandingOf(r store.ProcurementSellerResponse, version int32, validUntil, now time.Time) Standing {
	switch {
	case r.LatestVersion != version || (r.WithdrawnVersion != nil && *r.WithdrawnVersion == version):
		return Replaced
	case r.WriteClosedAt != nil:
		return Declined
	case now.After(validUntil):
		return Expired
	}
	return Stands
}

func Acceptability(standing Standing, withdrawn, requestChanged, requestHasLiveAcceptance bool) string {
	switch {
	case standing == Replaced && withdrawn:
		return model.AcceptabilityWithdrawn
	case standing == Replaced:
		return model.AcceptabilitySuperseded
	case standing == Declined:
		return model.AcceptabilityIneligible
	case standing == Expired:
		return model.AcceptabilityExpired
	case requestHasLiveAcceptance:
		return model.AcceptabilityIneligible
	case requestChanged:
		return model.AcceptabilityRequestChanged
	}
	return model.AcceptabilityAcceptable
}

func OutsideRange(lower, upper int64, v store.ProcurementSellerResponseVersion) bool {
	q := int64(v.OfferedQuantity)
	if q <= 0 {
		return false
	}
	return v.GoodsAmount/q < lower || v.GoodsAmount > 0 && (v.GoodsAmount-1)/q+1 > upper
}

func QuoteOf(v store.ProcurementSellerResponseVersion) model.SellerQuote {
	return model.SellerQuote{
		ResponseType: v.ResponseType, SpecNote: v.SpecNote, OfferedQuantity: v.OfferedQuantity,
		Currency: v.Currency, GoodsAmount: v.GoodsAmount, ShippingAmount: v.ShippingAmount,
		TotalAmount: v.TotalAmount, HandlingDays: v.HandlingDays, PromisedDeliveryDate: v.PromisedDeliveryDate,
		ValidUntil: v.ValidUntil, TermsNote: v.TermsNote, DeviationDisclosure: v.DeviationDisclosure,
	}
}

func PayloadHash(q model.SellerQuote) (string, error) {
	return rfqhash.SellerResponse(rfqhash.SellerResponseInput{
		SchemaVersion: rfqhash.ResponseSchemaV4, ResponseType: q.ResponseType, SpecNote: q.SpecNote,
		OfferedQuantity: q.OfferedQuantity, Currency: q.Currency, GoodsAmount: q.GoodsAmount, ShippingAmount: q.ShippingAmount,
		TotalAmount: q.TotalAmount, HandlingDays: q.HandlingDays, PromisedDeliveryDate: q.PromisedDeliveryDate,
		ValidUntil: q.ValidUntil, TermsNote: q.TermsNote, DeviationDisclosure: q.DeviationDisclosure,
	})
}

func owned(err error, notFound uitext.Message) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.ForUser(apperr.KindNotFound, notFound)
	}
	return err
}
