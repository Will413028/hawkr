package app

import (
	"log/slog"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

func TestNewOrderingWiresDependenciesAndPeriodicJob(t *testing.T) {
	t.Parallel()
	d := &db.DB{}
	cal := bizcalendar.New(d, adminaudit.New(d, time.Now))
	m := newOrdering(d, cal, slog.Default())
	if m == nil {
		t.Fatal("newOrdering returned nil")
	}
	if got := len(m.PeriodicJobs()); got != 1 {
		t.Fatalf("PeriodicJobs len = %d, want 1", got)
	}
}
