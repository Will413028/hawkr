package catalog

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func TestNewRequiresRestock(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("沒有 Restock：應該 panic")
		}
	}()
	New(Deps{})
}

func TestNewRequiresEvents(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("沒有 Events：應該 panic")
		}
	}()
	New(Deps{Restock: stubNotifier{}})
}

func TestNewRequiresHasActiveMeasure(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("沒有 HasActiveMeasure：應該 panic")
		}
	}()
	New(Deps{Restock: stubNotifier{}, Events: events.NewBus(), Media: media.NewFake()})
}

func TestNewAcceptsRestockAndEvents(t *testing.T) {
	New(withScreenStubs(Deps{DB: &db.DB{}, Now: time.Now, Restock: stubNotifier{}, Events: events.NewBus(), Media: media.NewFake(), Jobs: &recordedJobs{}, HasActiveMeasure: func(context.Context, uuid.UUID) (bool, error) { return false, nil }, HasOpenMatchReview: func(context.Context, uuid.UUID) (bool, error) { return false, nil }, ShippingFeeConfigured: func(context.Context, int64) (bool, error) { return true, nil }}))
}

func TestNewRequiresEveryScreenDependency(t *testing.T) {
	complete := func() Deps {
		return withScreenStubs(Deps{DB: &db.DB{}, Now: time.Now, Restock: stubNotifier{}, Events: events.NewBus(), Media: media.NewFake(), Jobs: &recordedJobs{}, HasActiveMeasure: func(context.Context, uuid.UUID) (bool, error) { return false, nil }, HasOpenMatchReview: func(context.Context, uuid.UUID) (bool, error) { return false, nil }, ShippingFeeConfigured: func(context.Context, int64) (bool, error) { return true, nil }})
	}
	cases := map[string]func(*Deps){
		"Fingerprints":        func(d *Deps) { d.Fingerprints = nil },
		"MatchCandidates":     func(d *Deps) { d.MatchCandidates = nil },
		"StoreAccount":        func(d *Deps) { d.StoreAccount = nil },
		"AssessRepost":        func(d *Deps) { d.AssessRepost = nil },
		"LockStoreNotRetired": func(d *Deps) { d.LockStoreNotRetired = nil },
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
			New(d)
		})
	}
}

type stubNotifier struct{}

func (stubNotifier) NotifyRestocked(context.Context, RestockedSKU) error { return nil }

func (stubNotifier) PurgeSKUSubscriptions(context.Context, []uuid.UUID, func(context.Context, []int64) ([]int64, error)) error {
	return nil
}
func (stubNotifier) SubscribedSKUs(context.Context, uuid.UUID, int) ([]uuid.UUID, error) {
	return nil, nil
}
