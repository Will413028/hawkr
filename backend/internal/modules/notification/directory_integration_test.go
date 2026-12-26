//go:build integration

package notification

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/announce"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/seal/sealtest"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

type dirNoProducts struct{}

func (dirNoProducts) StoreIDs(context.Context, []uuid.UUID) (map[uuid.UUID]int64, error) {
	return nil, nil
}

func TestNewDirectoryListsBuyersAndStoresWithTheirOwnCursors(t *testing.T) {
	t.Parallel()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(
		sellerfixture.MediaMigration(),
		migrate.Module{Name: "identity", Dir: identity.Migrations()},
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()},
		migrate.Module{Name: "seller", Dir: seller.Migrations()},
		sellerfixture.PaymentMigration(),
		migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()},
	))
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	bus := events.NewBus()
	id := identity.New(identity.Deps{Jobs: jobs.NewDiscard(), DB: d, Events: bus, Now: time.Now, Logger: log})
	owners := sellerfixture.NewProviders(t, d, time.Now, log)
	b := buyer.New(buyer.Deps{SKUs: partyfixture.SKUs{}, DB: d, Events: bus, Now: time.Now, Logger: log, Media: owners.Media, Jobs: owners.Jobs})
	if _, err := id.DevNewAccount(context.Background()); err != nil {
		t.Fatal(err)
	}
	events.Subscribe(bus, b.OnAccountCreated)
	sl := seller.New(seller.Deps{Calendar: bizcalendar.New(d, adminaudit.New(d, time.Now)), ContentMatch: contentmatch.New(d, time.Now, uuid.NewV7), KYCMAC: sealtest.MAC(t), DB: d, Events: bus, Identity: id, ProductStores: dirNoProducts{}, Now: time.Now, Logger: log, Payment: payment.New(payment.Deps{Inbox: inbox.New(inbox.Deps{DB: d, Jobs: jobs.NewDiscard(), Now: time.Now, Logger: slog.Default()}), Identity: &identity.Module{}, DB: d, Audit: adminaudit.New(d, time.Now), Events: bus, Now: time.Now, Logger: log, Jobs: owners.Jobs}), Media: owners.Media, Jobs: owners.Jobs, Registry: owners.Registry})
	dir := newDirectory(b, sl)
	ctx := context.Background()

	var accounts []int64
	for range 3 {
		a, err := id.DevNewAccount(ctx)
		if err != nil {
			t.Fatal(err)
		}
		accounts = append(accounts, a)
	}
	var wantBuyers []announce.Recipient
	for _, a := range accounts {
		bid, err := b.CurrentBuyerID(ctx, a)
		if err != nil {
			t.Fatal(err)
		}
		wantBuyers = append(wantBuyers, announce.Recipient{AccountID: a, Cursor: bid})
	}
	slices.SortFunc(wantBuyers, func(x, y announce.Recipient) int { return int(x.Cursor - y.Cursor) })

	first, err := dir.Buyers(ctx, 0, 2)
	if err != nil || !slices.Equal(first, wantBuyers[:2]) {
		t.Fatalf("第一頁買家 = %+v（%v），預期 %+v", first, err, wantBuyers[:2])
	}
	rest, err := dir.Buyers(ctx, first[1].Cursor, 2)
	if err != nil || !slices.Equal(rest, wantBuyers[2:]) {
		t.Fatalf("第二頁買家 = %+v（%v），預期 %+v", rest, err, wantBuyers[2:])
	}

	var wantStores []announce.Recipient
	for _, a := range accounts[:2] {
		s, err := sl.Apply(ctx, seller.ApplyInput{AcceptedAgreements: seller.CurrentApplyAcceptances(), AccountID: a, StoreName: "測試小店"})
		if err != nil {
			t.Fatal(err)
		}
		wantStores = append(wantStores, announce.Recipient{AccountID: a, StoreID: s.StoreID, Cursor: s.StoreID})
	}
	slices.SortFunc(wantStores, func(x, y announce.Recipient) int { return int(x.Cursor - y.Cursor) })
	stores, err := dir.Stores(ctx, 0, 5)
	if err != nil || !slices.Equal(stores, wantStores) {
		t.Fatalf("店家 = %+v（%v），預期 %+v", stores, err, wantStores)
	}
	if after, err := dir.Stores(ctx, wantStores[0].Cursor, 5); err != nil || !slices.Equal(after, wantStores[1:]) {
		t.Fatalf("第一間之後的店家 = %+v（%v），預期 %+v", after, err, wantStores[1:])
	}
}
