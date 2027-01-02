package catalog

import (
	"context"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestNewRequiresBuyerAccounts(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("沒有 BuyerAccounts：應該 panic")
		}
	}()
	newModule(ports{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}})
}

func TestNewRequiresBuyerNotClosed(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("沒有 BuyerNotClosed：應該 panic")
		}
	}()
	newModule(ports{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, BuyerAccounts: noBuyerAccounts})
}

func TestNewRequiresEvents(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("沒有 Events：應該 panic")
		}
	}()
	newModule(ports{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, BuyerAccounts: noBuyerAccounts, BuyerNotClosed: anyBuyerNotClosed})
}

func TestNewAcceptsBuyerLookupsAndEvents(t *testing.T) {
	newModule(withMatchStubs(ports{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, DB: &db.DB{}, Now: time.Now, BuyerAccounts: noBuyerAccounts, BuyerNotClosed: anyBuyerNotClosed, Events: events.NewBus(), Media: mediatest.NewFake(), Jobs: &recordedJobs{}, ShippingFeeConfigured: func(context.Context, uuid.UUID) (bool, error) { return true, nil }}))
}

func TestNewRequiresEveryMatchDependency(t *testing.T) {
	complete := func() ports {
		return withMatchStubs(ports{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, DB: &db.DB{}, Now: time.Now, BuyerAccounts: noBuyerAccounts, BuyerNotClosed: anyBuyerNotClosed, Events: events.NewBus(), Media: mediatest.NewFake(), Jobs: &recordedJobs{}, ShippingFeeConfigured: func(context.Context, uuid.UUID) (bool, error) { return true, nil }})
	}
	cases := map[string]func(*ports){
		"Fingerprints":           func(d *ports) { d.Fingerprints = nil },
		"ContentMatch":           func(d *ports) { d.ContentMatch = nil },
		"StoreIDsByAccount":      func(d *ports) { d.StoreIDsByAccount = nil },
		"StoreAccount":           func(d *ports) { d.StoreAccount = nil },
		"RequireStoreNotRetired": func(d *ports) { d.RequireStoreNotRetired = nil },
	}
	for name, clear := range cases {
		t.Run(name, func(t *testing.T) {
			d := complete()
			clear(&d)
			defer func() {
				if recover() == nil {
					t.Errorf("without %s: should panic", name)
				}
			}()
			newModule(d)
		})
	}
}

func noBuyerAccounts(context.Context, []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error) {
	return nil, nil
}

func anyBuyerNotClosed(context.Context, ids.BuyerID) error { return nil }
