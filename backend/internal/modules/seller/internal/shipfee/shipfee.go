package shipfee

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	sellertext "github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Deps struct {
	DB  *db.DB
	Now func() time.Time
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

const primaryKey = "shipping_fee_settings_pkey"

func toSettings(r store.SellerShippingFeeSetting) model.ShippingFeeSettings {
	return model.ShippingFeeSettings{
		StoreID: r.StoreID,
		Rule: model.ShippingFeeRule{
			FlatFee: r.FlatFee, FreeShippingThreshold: r.FreeShippingThreshold, HandlingDays: r.HandlingDays,
		},
		Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func Validate(ctx context.Context, rule model.ShippingFeeRule) error {
	l := uitext.LocaleFrom(ctx)
	var violations []apperr.FieldViolation
	var summary uitext.Message
	addViolation := func(field string, message uitext.Message) {
		violations = append(violations, apperr.FieldViolation{Field: field, Message: message.Text})
		if summary.Text == "" {
			summary = message
		}
	}
	if rule.FlatFee < 0 {
		addViolation("FlatFee", sellertext.ShippingFeeFlatFeeNegative(l))
	}
	if t := rule.FreeShippingThreshold; t != nil && *t <= 0 {
		addViolation("FreeShippingThreshold", sellertext.ShippingFeeThresholdNotPositive(l))
	}
	if rule.FreeShippingThreshold != nil && *rule.FreeShippingThreshold > 0 && rule.FlatFee == 0 {
		addViolation("FreeShippingThreshold", sellertext.ShippingFeeThresholdRequiresPositiveFlatFee(l))
	}
	if rule.HandlingDays < model.MinHandlingDays || rule.HandlingDays > model.MaxHandlingDays {
		addViolation("HandlingDays", sellertext.ShippingFeeHandlingDaysRange(l))
	}
	if len(violations) == 0 {
		return nil
	}
	return apperr.InvalidInputFields(violations, "%s", summary)
}

func (s *Service) Get(ctx context.Context, storeID int64) (*model.ShippingFeeSettings, error) {
	if err := model.Positive(storeID); err != nil {
		return nil, err
	}
	row, err := store.New(s.d.DB.Conn(ctx)).ShippingFeeSettings(ctx, storeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	settings := toSettings(row)
	return &settings, nil
}

func (s *Service) Configured(ctx context.Context, storeID int64) (bool, error) {
	if err := model.Positive(storeID); err != nil {
		return false, err
	}
	return store.New(s.d.DB.Conn(ctx)).ShippingFeeConfigured(ctx, storeID)
}

func (s *Service) Quote(ctx context.Context, storeID, subtotal int64) (model.ShippingFeeQuote, error) {
	settings, err := s.Get(ctx, storeID)
	if err != nil {
		return model.ShippingFeeQuote{}, err
	}
	if settings == nil {
		return model.ShippingFeeQuote{}, apperr.FailedPrecondition("%s", sellertext.ShippingFeeNotConfigured(uitext.LocaleFrom(ctx)))
	}
	return model.QuoteShippingFee(uitext.LocaleFrom(ctx), settings.Rule, subtotal)
}

func (s *Service) Save(ctx context.Context, in model.SaveShippingFeeInput) (model.ShippingFeeSettings, error) {
	if err := model.Positive(in.StoreID); err != nil {
		return model.ShippingFeeSettings{}, err
	}
	if in.ExpectedVersion < 0 {
		return model.ShippingFeeSettings{}, apperr.InvalidInputOn([]string{"ExpectedVersion"}, "%s", sellertext.ShippingFeeVersionInvalid(uitext.LocaleFrom(ctx)))
	}
	if err := Validate(ctx, in.Rule); err != nil {
		return model.ShippingFeeSettings{}, err
	}
	var saved model.ShippingFeeSettings
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		locked, err := stint.Lock(ctx, q, in.StoreID)
		if err != nil {
			return err
		}
		now := s.d.Now().UTC()
		current, err := stint.Load(ctx, q, locked, now)
		if err != nil {
			return err
		}
		if err := model.Authorize(current, model.CapStorefrontWrite); err != nil {
			return err
		}
		existing, err := q.ShippingFeeSettings(ctx, in.StoreID)
		if errors.Is(err, pgx.ErrNoRows) {
			if in.ExpectedVersion != 0 {
				return errVersionConflict(ctx)
			}
			row, err := q.InsertShippingFeeSettings(ctx, store.InsertShippingFeeSettingsParams{
				StoreID: in.StoreID, FlatFee: in.Rule.FlatFee, FreeShippingThreshold: in.Rule.FreeShippingThreshold,
				HandlingDays: in.Rule.HandlingDays, Now: now,
			})
			if err != nil {
				return mapInsertError(ctx, err)
			}
			saved = toSettings(row)
			return nil
		}
		if err != nil {
			return err
		}
		if in.ExpectedVersion == 0 {
			return errAlreadyExists(ctx)
		}
		if existing.Version != in.ExpectedVersion {
			return errVersionConflict(ctx)
		}
		if sameRule(toSettings(existing).Rule, in.Rule) {
			saved = toSettings(existing)
			return nil
		}
		row, err := q.UpdateShippingFeeSettings(ctx, store.UpdateShippingFeeSettingsParams{
			StoreID: in.StoreID, ExpectedVersion: in.ExpectedVersion, FlatFee: in.Rule.FlatFee,
			FreeShippingThreshold: in.Rule.FreeShippingThreshold, HandlingDays: in.Rule.HandlingDays, Now: now,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return errVersionConflict(ctx)
		}
		if err != nil {
			return err
		}
		saved = toSettings(row)
		return nil
	})
	return saved, err
}

func sameRule(a, b model.ShippingFeeRule) bool {
	if a.FlatFee != b.FlatFee || a.HandlingDays != b.HandlingDays {
		return false
	}
	if (a.FreeShippingThreshold == nil) != (b.FreeShippingThreshold == nil) {
		return false
	}
	return a.FreeShippingThreshold == nil || *a.FreeShippingThreshold == *b.FreeShippingThreshold
}

func errVersionConflict(ctx context.Context) error {
	return apperr.VersionConflict("%s", sellertext.ShippingFeeVersionConflict(uitext.LocaleFrom(ctx)))
}

func errAlreadyExists(ctx context.Context) error {
	return apperr.AlreadyExists("%s", sellertext.ShippingFeeAlreadyExists(uitext.LocaleFrom(ctx))).WithReason(apperr.ReasonVersionConflict)
}

func mapInsertError(ctx context.Context, err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == primaryKey {
		return errAlreadyExists(ctx)
	}
	return err
}
