//go:build integration

package app

import (
	"context"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/assembly"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

func TestAccountCreationProvisionsBuyerInSameTransaction(t *testing.T) {
	ctx := context.Background()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(migrate.Module{Name: "identity", Dir: identity.Migrations()}, migrate.Module{Name: "buyer", Dir: buyer.Migrations()}))
	bus := events.NewBus()
	clock := func() time.Time { return time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC) }
	m := assembly.New(clockedResources(t, d, bus, clock))
	accounts, buyers := m.Identity, m.Buyer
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
	profile, err := buyers.Profile(ctx, authenticated.Principal.AccountID)
	if err != nil {
		t.Fatal(err)
	}
	if profile.BuyerID.Compare(ids.BuyerID{}) <= 0 || profile.DisplayName != "新買家" {
		t.Fatalf("profile=%+v", profile)
	}
}
