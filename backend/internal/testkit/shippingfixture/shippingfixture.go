//go:build integration

package shippingfixture

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
)

func Migration() migrate.Module {
	return migrate.Module{Name: "shipping", Dir: shipping.Migrations()}
}

func DefaultOption(d *db.DB, now func() time.Time) func(*events.Bus, *seller.Module) {
	return func(bus *events.Bus, sellers *seller.Module) {
		module := shipping.New(shipping.Deps{DB: d, Events: bus, Stores: sellers, Now: now, NewID: uuid.NewV7})
		events.SubscribeNamed(bus, seller.StoreOpenedShippingSubscriber, module.OnStoreOpened)
	}
}

func DefaultProfile(d *db.DB, now func() time.Time) func(*events.Bus, *seller.Module) {
	return func(bus *events.Bus, sellers *seller.Module) {
		module := shipping.New(shipping.Deps{DB: d, Events: bus, Stores: sellers, Now: now, NewID: uuid.NewV7})
		events.SubscribeNamed(bus, seller.StoreOpenedShippingSubscriber, func(ctx context.Context, e seller.StoreOpened) error {
			if err := module.OnStoreOpened(ctx, e); err != nil {
				return err
			}
			optionID, err := StandardOptionID(ctx, module, e.StoreID)
			if err != nil {
				return err
			}
			_, err = module.CreateShippingProfile(ctx, Profile(e.StoreID, optionID))
			return err
		})
	}
}

type optionLister interface {
	ShippingOptions(ctx context.Context, storeID ids.StoreID) ([]shipping.ShippingOption, error)
}

func StandardOptionID(ctx context.Context, module optionLister, storeID ids.StoreID) (ids.ShippingOptionID, error) {
	options, err := module.ShippingOptions(ctx, storeID)
	if err != nil {
		return ids.ShippingOptionID{}, err
	}
	if len(options) == 0 {
		return ids.ShippingOptionID{}, fmt.Errorf("shippingfixture: store %s has no shipping option", storeID)
	}
	return options[0].ID, nil
}

func Profile(storeID ids.StoreID, optionID ids.ShippingOptionID) shipping.ShippingProfileInput {
	return shipping.ShippingProfileInput{
		StoreID: storeID, Name: "預設", IsDefault: true, HandlingDays: 3,
		Zones: []shipping.Zone{{
			Name:    "台灣",
			Members: []shipping.Member{{RegionCode: "TW"}},
			Rates:   []shipping.Rate{{OptionID: optionID, Kind: shipping.RateFlat, Currency: "TWD", Amount: 60, TransitDaysMin: 1, TransitDaysMax: 3}},
		}},
	}
}
