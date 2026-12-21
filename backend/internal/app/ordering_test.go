package app

import (
	"log/slog"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func TestNewOrderingWiresDependenciesAndPeriodicJob(t *testing.T) {
	t.Parallel()
	d := &db.DB{}
	cal := bizcalendar.New(d, adminaudit.New(d, time.Now))
	m := newOrdering(d, events.NewBus(), cal, &buyer.Module{}, &seller.Module{}, &catalog.Module{}, &cart.Module{}, &coupon.Module{}, slog.Default())
	if m == nil {
		t.Fatal("newOrdering returned nil")
	}
	if got := len(m.PeriodicJobs()); got != 1 {
		t.Fatalf("PeriodicJobs len = %d, want 1", got)
	}
}
