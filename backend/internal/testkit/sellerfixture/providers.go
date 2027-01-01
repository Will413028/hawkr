//go:build integration

package sellerfixture

import (
	"log/slog"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type Providers struct {
	Jobs     *jobs.Client
	Media    *Media
	Registry *seller.Registry
}

func NewProviders(t testing.TB, d *db.DB, now func() time.Time, logger *slog.Logger) Providers {
	t.Helper()
	queue, err := jobs.NewInsertOnly(d, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	media, err := NewMedia(d, queue, NewMemoryStore(), now, logger)
	if err != nil {
		t.Fatal(err)
	}
	registry, err := NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	return Providers{Jobs: queue, Media: media, Registry: registry}
}
