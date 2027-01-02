package shipprofile

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/modules/shipping/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping/internal/store"
	shippingtext "github.com/Will413028/hawkr/backend/internal/modules/shipping/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const optionNameKey = "store_shipping_options_store_name_key"

func (s *Service) Options(ctx context.Context, storeID ids.StoreID) ([]model.ShippingOption, error) {
	if err := model.Positive(storeID); err != nil {
		return nil, err
	}
	rows, err := store.New(s.d.DB.Conn(ctx)).StoreShippingOptions(ctx, storeID)
	if err != nil {
		return nil, err
	}
	out := make([]model.ShippingOption, len(rows))
	for i, r := range rows {
		out[i] = model.ShippingOption{ID: r.OptionID, StoreID: r.StoreID, Name: r.Name, Version: r.Version, ZoneCount: r.ZoneCount, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
	}
	return out, nil
}

func (s *Service) optionAfterWrite(ctx context.Context, storeID ids.StoreID, optionID ids.ShippingOptionID) (model.ShippingOption, error) {
	all, err := s.Options(ctx, storeID)
	if err != nil {
		return model.ShippingOption{}, err
	}
	for _, o := range all {
		if o.ID == optionID {
			return o, nil
		}
	}
	return model.ShippingOption{}, errOptionNotFound(ctx)
}

func validOptionName(name string) bool { return validName(name) }

func (s *Service) CreateDefaultOption(ctx context.Context, storeID ids.StoreID) error {
	if err := model.Positive(storeID); err != nil {
		return err
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		if err := q.LockStoreShipping(ctx, storeID.UUID()); err != nil {
			return err
		}
		_, err := q.InsertStoreShippingOption(ctx, store.InsertStoreShippingOptionParams{
			OptionID: ids.New[ids.ShippingOptionID](s.d.NewID), StoreID: storeID, Name: model.DefaultShippingOptionName(uitext.LocaleFrom(ctx)), Now: s.d.Now().UTC(),
		})
		return err
	})
}

func (s *Service) CreateOption(ctx context.Context, in model.ShippingOptionInput) (model.ShippingOption, error) {
	if err := model.Positive(in.StoreID); err != nil {
		return model.ShippingOption{}, err
	}
	l := uitext.LocaleFrom(ctx)
	var saved ids.ShippingOptionID
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		if _, err := s.lockForWrite(ctx, q, in.StoreID); err != nil {
			return err
		}
		if !validOptionName(in.Name) {
			return apperr.ForUser(apperr.KindInvalidInput, shippingtext.ShippingFeeOptionNameInvalid(l)).On("Name")
		}
		count, err := q.CountStoreShippingOptions(ctx, in.StoreID)
		if err != nil {
			return err
		}
		if count >= model.MaxOptionsPerStore {
			return apperr.ForUser(apperr.KindFailedPrecondition, shippingtext.ShippingFeeOptionLimit(l))
		}
		row, err := q.InsertStoreShippingOption(ctx, store.InsertStoreShippingOptionParams{OptionID: ids.New[ids.ShippingOptionID](s.d.NewID), StoreID: in.StoreID, Name: in.Name, Now: s.d.Now().UTC()})
		if err != nil {
			return mapOptionWriteError(ctx, err)
		}
		saved = row.OptionID
		return nil
	})
	if err != nil {
		return model.ShippingOption{}, err
	}
	return s.optionAfterWrite(ctx, in.StoreID, saved)
}

func (s *Service) UpdateOption(ctx context.Context, in model.ShippingOptionInput) (model.ShippingOption, error) {
	if err := errors.Join(model.Positive(in.StoreID), model.Present(in.OptionID.UUID())); err != nil {
		return model.ShippingOption{}, err
	}
	l := uitext.LocaleFrom(ctx)
	if in.ExpectedVersion <= 0 {
		return model.ShippingOption{}, apperr.ForUser(apperr.KindInvalidInput, shippingtext.ShippingFeeVersionInvalid(l)).On("ExpectedVersion")
	}
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		if _, err := s.lockForWrite(ctx, q, in.StoreID); err != nil {
			return err
		}
		if !validOptionName(in.Name) {
			return apperr.ForUser(apperr.KindInvalidInput, shippingtext.ShippingFeeOptionNameInvalid(l)).On("Name")
		}
		existing, err := q.StoreShippingOption(ctx, store.StoreShippingOptionParams{StoreID: in.StoreID, OptionID: in.OptionID})
		if errors.Is(err, pgx.ErrNoRows) {
			return errOptionNotFound(ctx)
		}
		if err != nil {
			return err
		}
		if existing.Version != in.ExpectedVersion {
			return errOptionVersionConflict()
		}
		if existing.Name == in.Name {
			return nil
		}
		if _, err := q.UpdateStoreShippingOption(ctx, store.UpdateStoreShippingOptionParams{
			StoreID: in.StoreID, OptionID: in.OptionID, ExpectedVersion: in.ExpectedVersion, Name: in.Name, Now: s.d.Now().UTC(),
		}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errOptionVersionConflict()
			}
			return mapOptionWriteError(ctx, err)
		}
		return nil
	})
	if err != nil {
		return model.ShippingOption{}, err
	}
	return s.optionAfterWrite(ctx, in.StoreID, in.OptionID)
}

func (s *Service) DeleteOption(ctx context.Context, storeID ids.StoreID, optionID ids.ShippingOptionID, expectedVersion int64) error {
	if err := errors.Join(model.Positive(storeID), model.Present(optionID.UUID())); err != nil {
		return err
	}
	l := uitext.LocaleFrom(ctx)
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		if _, err := s.lockForWrite(ctx, q, storeID); err != nil {
			return err
		}
		existing, err := q.StoreShippingOption(ctx, store.StoreShippingOptionParams{StoreID: storeID, OptionID: optionID})
		if errors.Is(err, pgx.ErrNoRows) {
			return errOptionNotFound(ctx)
		}
		if err != nil {
			return err
		}
		if existing.Version != expectedVersion {
			return errOptionVersionConflict()
		}
		count, err := q.CountStoreShippingOptions(ctx, storeID)
		if err != nil {
			return err
		}
		if count <= 1 {
			return apperr.ForUser(apperr.KindFailedPrecondition, shippingtext.ShippingFeeOptionLast(l))
		}
		emptied, err := q.ZonesLeftWithoutRateByOption(ctx, optionID)
		if err != nil {
			return err
		}
		if emptied > 0 {
			return apperr.ForUser(apperr.KindFailedPrecondition, shippingtext.ShippingFeeOptionWouldEmptyZone(l))
		}
		if _, err := q.BumpProfilesUsingOption(ctx, store.BumpProfilesUsingOptionParams{StoreID: storeID, OptionID: optionID, Now: s.d.Now().UTC()}); err != nil {
			return err
		}
		return q.DeleteStoreShippingOption(ctx, store.DeleteStoreShippingOptionParams{StoreID: storeID, OptionID: optionID})
	})
}

func errOptionNotFound(ctx context.Context) error {
	return apperr.ForUser(apperr.KindNotFound, shippingtext.ShippingFeeOptionNotFound(uitext.LocaleFrom(ctx)))
}

func errOptionVersionConflict() error {
	return apperr.DeveloperOnly(apperr.KindVersionConflict, "shipping option was changed")
}

func mapOptionWriteError(ctx context.Context, err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == optionNameKey {
		return apperr.ForUser(apperr.KindAlreadyExists, shippingtext.ShippingFeeOptionNameTaken(uitext.LocaleFrom(ctx)))
	}
	return err
}
