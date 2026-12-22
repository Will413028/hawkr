package quote

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/rfqhash"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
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
	LockActive(ctx context.Context, buyerID int64) error
}

type Stores interface {
	LockOpen(ctx context.Context, storeID int64) error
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
	return apperr.VersionConflict("%s", msg).WithMetadata("conflictTarget", target)
}

func IdempotencyMismatch() error {
	return apperr.InvalidInputOn([]string{"client_request_id"}, "同一個 client_request_id 的內容不同")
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

func Acceptability(status string, requestChanged, writeClosed, requestHasLiveAcceptance bool) string {
	switch status {
	case model.ResponseWithdrawn:
		return model.AcceptabilityWithdrawn
	case model.ResponseSuperseded:
		return model.AcceptabilitySuperseded
	case model.ResponseExpired:
		return model.AcceptabilityExpired
	}
	if writeClosed || requestHasLiveAcceptance {
		return model.AcceptabilityIneligible
	}
	if requestChanged {
		return model.AcceptabilityRequestChanged
	}
	return model.AcceptabilityAcceptable
}

func OutsideRange(lower, upper int64, basisQuantity int32, basisUnit string, v store.ProcurementSellerResponseVersion) bool {
	offered, ok := milli(v.OfferedQuantity)
	if !ok || basisQuantity <= 0 || offered <= 0 || v.OfferedQuantityUnit != basisUnit {
		return false
	}
	basis := big.NewInt(int64(basisQuantity) * 1000)
	goods := big.NewInt(v.GoodsAmount)
	return goods.Cmp(scaleBound(lower, offered, basis)) < 0 || goods.Cmp(scaleBound(upper, offered, basis)) > 0
}

func scaleBound(bound, offered int64, basis *big.Int) *big.Int {
	product := new(big.Int).Mul(big.NewInt(bound), big.NewInt(offered))
	product.Add(product, new(big.Int).Div(basis, big.NewInt(2)))
	return product.Quo(product, basis)
}

func milli(n pgtype.Numeric) (int64, bool) {
	if !n.Valid || n.NaN || n.InfinityModifier != pgtype.Finite || n.Int == nil {
		return 0, false
	}
	v := new(big.Int).Set(n.Int)
	if e := n.Exp + 3; e >= 0 {
		v.Mul(v, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(e)), nil))
	} else {
		q, r := new(big.Int).QuoRem(v, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(-e)), nil), new(big.Int))
		if r.Sign() != 0 {
			return 0, false
		}
		v = q
	}
	if !v.IsInt64() {
		return 0, false
	}
	return v.Int64(), true
}

func decimal3(n pgtype.Numeric) (string, error) {
	m, ok := milli(n)
	if !ok || m < 0 {
		return "", fmt.Errorf("quote：數量不是三位小數內的非負數")
	}
	return fmt.Sprintf("%d.%03d", m/1000, m%1000), nil
}

func QuoteOf(v store.ProcurementSellerResponseVersion) (model.SellerQuote, error) {
	unitBasis, err := decimal3(v.UnitBasisQuantity)
	if err != nil {
		return model.SellerQuote{}, fmt.Errorf("quote：版本 %s 的計價基準數量：%w", v.ID, err)
	}
	offered, err := decimal3(v.OfferedQuantity)
	if err != nil {
		return model.SellerQuote{}, fmt.Errorf("quote：版本 %s 的報價數量：%w", v.ID, err)
	}
	return model.SellerQuote{
		ResponseType: v.ResponseType, SpecNote: v.SpecNote,
		UnitBasisQuantity: unitBasis, UnitBasisUnit: v.UnitBasisUnit, OfferedQuantity: offered, OfferedQuantityUnit: v.OfferedQuantityUnit,
		ConversionBasis: v.ConversionBasis, Currency: v.Currency, GoodsAmount: v.GoodsAmount, ShippingAmount: v.ShippingAmount, TaxAmount: v.TaxAmount,
		TaxInclusionBasis: v.TaxInclusionBasis, TotalAmount: v.TotalAmount, HandlingDays: v.HandlingDays, PromisedDelivery: v.PromisedDeliveryAt,
		ValidUntil: v.ValidUntil, TermsNote: v.TermsNote, DeviationDisclosure: v.DeviationDisclosure,
	}, nil
}

func PayloadHash(q model.SellerQuote) (string, error) {
	return rfqhash.SellerResponse(rfqhash.SellerResponseInput{
		SchemaVersion: rfqhash.SchemaV2, ResponseType: q.ResponseType, SpecNote: q.SpecNote,
		UnitBasisQuantity: q.UnitBasisQuantity, UnitBasisUnit: q.UnitBasisUnit, OfferedQuantity: q.OfferedQuantity, OfferedQuantityUnit: q.OfferedQuantityUnit,
		ConversionBasis: q.ConversionBasis, Currency: q.Currency, GoodsAmount: q.GoodsAmount, ShippingAmount: q.ShippingAmount, TaxAmount: q.TaxAmount,
		TaxInclusionBasis: q.TaxInclusionBasis, TotalAmount: q.TotalAmount, HandlingDays: q.HandlingDays, PromisedDelivery: q.PromisedDelivery,
		ValidUntil: q.ValidUntil, TermsNote: q.TermsNote, DeviationDisclosure: q.DeviationDisclosure,
	})
}

func owned(err error, what string) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.NotFound("找不到這%s", what)
	}
	return err
}
