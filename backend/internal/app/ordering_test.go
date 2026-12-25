package app

import (
	"log/slog"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func TestNewOrderingWiresDependenciesAndPeriodicJob(t *testing.T) {
	t.Parallel()
	d := &db.DB{}
	cal := bizcalendar.New(d, adminaudit.New(d, time.Now))
	m := newOrdering(d, events.NewBus(), &jobs.Client{}, cal, &buyer.Module{}, &seller.Module{}, &catalog.Module{}, &cart.Module{}, &coupon.Module{}, &payment.Module{}, &media.Module{}, slog.Default())
	if m == nil {
		t.Fatal("newOrdering returned nil")
	}
	if got := len(m.PeriodicJobs()); got != 12 {
		t.Fatalf("PeriodicJobs len = %d, want 12", got)
	}
}

func TestNewOrderingRefusesAMissingEventsBus(t *testing.T) {
	t.Parallel()
	d := &db.DB{}
	cal := bizcalendar.New(d, adminaudit.New(d, time.Now))
	defer func() {
		if recover() == nil {
			t.Fatal("newOrdering without an events bus must panic instead of silently dropping events")
		}
	}()
	newOrdering(d, nil, &jobs.Client{}, cal, &buyer.Module{}, &seller.Module{}, &catalog.Module{}, &cart.Module{}, &coupon.Module{}, &payment.Module{}, &media.Module{}, slog.Default())
}
