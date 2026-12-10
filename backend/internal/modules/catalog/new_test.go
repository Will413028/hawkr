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
	New(Deps{DB: &db.DB{}, Now: time.Now, Restock: stubNotifier{}, Events: events.NewBus(), Media: media.NewFake(), Jobs: &recordedJobs{}, HasActiveMeasure: func(context.Context, uuid.UUID) (bool, error) { return false, nil }, HasOpenMatchReview: func(context.Context, uuid.UUID) (bool, error) { return false, nil }, ShippingFeeConfigured: func(context.Context, int64) (bool, error) { return true, nil }})
}

type stubNotifier struct{}

func (stubNotifier) NotifyRestocked(context.Context, RestockedSKU) error { return nil }

func (stubNotifier) PurgeSKUSubscriptions(context.Context, []uuid.UUID) error { return nil }
