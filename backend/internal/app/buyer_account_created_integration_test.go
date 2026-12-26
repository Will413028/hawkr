//go:build integration

package app

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

func TestAccountCreationProvisionsBuyerInSameTransaction(t *testing.T) {
	ctx := context.Background()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(migrate.Module{Name: "identity", Dir: identity.Migrations()}, migrate.Module{Name: "buyer", Dir: buyer.Migrations()}))
	bus := events.NewBus()
	clock := func() time.Time { return time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC) }
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	accounts := identity.New(identity.Deps{Jobs: jobs.NewDiscard(), DB: d, Events: bus, Now: clock, Logger: logger})
	buyers := buyer.New(buyer.Deps{Media: &media.Module{}, SKUs: catalogSKUGuard{catalog.NewReader(d, time.Now)}, Jobs: jobs.NewDiscard(), DB: d, Events: bus, Now: clock, Logger: logger})
	subscribeBuyerLifecycle(bus, buyers)
	login, err := accounts.Login(ctx, identity.LoginInput{
		Identity: identity.ProviderIdentity{Provider: identity.ProviderGoogle, Subject: "google-created", Name: "新買家"},
		Client:   identity.ClientApp,
	})
	if err != nil {
		t.Fatal(err)
	}
	authenticated, err := accounts.Authenticate(ctx, login.Token)
	if err != nil {
		t.Fatal(err)
	}
	if len(authenticated.Principal.Roles) != 0 {
		t.Fatalf("created roles=%v", authenticated.Principal.Roles)
	}
	profile, err := buyers.Profile(ctx, authenticated.Principal.ID)
	if err != nil {
		t.Fatal(err)
	}
	if profile.BuyerID <= 0 || profile.DisplayName != "新買家" {
		t.Fatalf("profile=%+v", profile)
	}
}
