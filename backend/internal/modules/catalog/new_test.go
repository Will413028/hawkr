package catalog

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func TestNewRequiresBuyerAccounts(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("沒有 BuyerAccounts：應該 panic")
		}
	}()
	newModule(ports{})
}

func TestNewRequiresBuyerNotClosed(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("沒有 BuyerNotClosed：應該 panic")
		}
	}()
	newModule(ports{BuyerAccounts: noBuyerAccounts})
}

func TestNewRequiresEvents(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("沒有 Events：應該 panic")
		}
	}()
	newModule(ports{BuyerAccounts: noBuyerAccounts, BuyerNotClosed: anyBuyerNotClosed})
}

func TestNewRequiresHasActiveMeasure(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("沒有 HasActiveMeasure：應該 panic")
		}
	}()
	newModule(ports{BuyerAccounts: noBuyerAccounts, BuyerNotClosed: anyBuyerNotClosed, Events: events.NewBus(), Media: mediatest.NewFake()})
}

func TestNewAcceptsBuyerLookupsAndEvents(t *testing.T) {
	newModule(withScreenStubs(ports{DB: &db.DB{}, Now: time.Now, BuyerAccounts: noBuyerAccounts, BuyerNotClosed: anyBuyerNotClosed, Events: events.NewBus(), Media: mediatest.NewFake(), Jobs: &recordedJobs{}, HasActiveMeasure: func(context.Context, uuid.UUID) (bool, error) { return false, nil }, HasOpenMatchReview: func(context.Context, uuid.UUID) (bool, error) { return false, nil }, ShippingFeeConfigured: func(context.Context, int64) (bool, error) { return true, nil }}))
}

func TestNewRequiresEveryScreenDependency(t *testing.T) {
	complete := func() ports {
		return withScreenStubs(ports{DB: &db.DB{}, Now: time.Now, BuyerAccounts: noBuyerAccounts, BuyerNotClosed: anyBuyerNotClosed, Events: events.NewBus(), Media: mediatest.NewFake(), Jobs: &recordedJobs{}, HasActiveMeasure: func(context.Context, uuid.UUID) (bool, error) { return false, nil }, HasOpenMatchReview: func(context.Context, uuid.UUID) (bool, error) { return false, nil }, ShippingFeeConfigured: func(context.Context, int64) (bool, error) { return true, nil }})
	}
	cases := map[string]func(*ports){
		"Fingerprints":        func(d *ports) { d.Fingerprints = nil },
		"MatchCandidates":     func(d *ports) { d.MatchCandidates = nil },
		"StoreAccount":        func(d *ports) { d.StoreAccount = nil },
		"AssessRepost":        func(d *ports) { d.AssessRepost = nil },
		"LockStoreNotRetired": func(d *ports) { d.LockStoreNotRetired = nil },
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

func noBuyerAccounts(context.Context, []int64) (map[int64]int64, error) { return nil, nil }

func anyBuyerNotClosed(context.Context, int64) error { return nil }
