//go:build integration

package app

import (
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"

	"github.com/Will413028/hawkr/backend/internal/assembly"
	"github.com/Will413028/hawkr/backend/internal/modules/accountsuspension"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
)

func moderationOf(m *assembly.Modules) *moderation.Module {
	return moderation.New(moderation.Deps{
		DB: m.DB, Jobs: m.Jobs, Events: m.Bus, Social: m.Social, Review: m.Review, IM: m.IM, Seller: m.Seller, Buyer: m.Buyer,
		Suspension: accountsuspension.New(accountsuspension.Deps{DB: m.DB, Events: m.Bus, Identity: m.Identity, Seller: m.Seller, Logger: m.Logger}),
		Catalog:    m.Catalog, Identity: m.Identity, Media: m.Media, Payment: m.Payment, Calendar: m.Calendar, ContentMatch: m.ContentMatch, Audit: m.Audit,
		NewID: uuid.NewV7, Now: m.Now, Logger: m.Logger,
	})
}

func moderationAt(t *testing.T, d *db.DB, now func() time.Time) *moderation.Module {
	t.Helper()
	bus := events.NewBus()
	module := moderationOf(assembly.New(clockedResources(t, d, bus, now)))
	subscribeSanctions(bus, module.Sanctions())
	return module
}
