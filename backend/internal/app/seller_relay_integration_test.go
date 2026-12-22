//go:build integration

package app

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/seal/sealtest"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

type sellerRelayFixture struct {
	d       *db.DB
	sellers *seller.Module
	account int64
	store   seller.Store
	now     *time.Time
}

func newSellerRelayFixture(t *testing.T) *sellerRelayFixture {
	t.Helper()
	ctx := context.Background()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(migrate.Module{Name: "identity", Dir: identity.Migrations()}, migrate.Module{Name: "seller", Dir: seller.Migrations()}))
	queue, err := jobs.NewInsertOnly(d)
	if err != nil {
		t.Fatal(err)
	}
	bus := events.NewBus()
	now := time.Date(2026, 10, 7, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	accounts := identity.New(identity.Deps{DB: d, Events: bus, Now: clock, Logger: logger})
	kycMAC := sealtest.MAC(t)
	sellers := seller.New(seller.Deps{
		DB: d, Events: bus, Jobs: queue, Identity: accounts, Media: noMedia{}, Orders: noOrders{}, ProductStores: &productStoresStub{}, ProfileProducts: &productStoresStub{}, Registry: noRegistry{},
		KYCMAC: kycMAC, Now: clock, Logger: logger,
		Payment: payment.New(payment.Deps{DB: d, Audit: adminaudit.New(d, time.Now), Events: bus, Jobs: queue, Now: clock, Logger: logger}),
	})
	subscribeSellerRelay(bus, queue)
	account, err := sellerfixture.NewAccount(ctx, d, now)
	if err != nil {
		t.Fatal(err)
	}
	store, err := sellers.Apply(ctx, seller.ApplyInput{AcceptedAgreements: seller.CurrentApplyAcceptances(), AccountID: account, StoreName: "範例小農", ContactPhone: "0912345678", Address: &postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"測試路一號"}}})
	if err != nil {
		t.Fatal(err)
	}
	return &sellerRelayFixture{d: d, sellers: sellers, account: account, store: store, now: &now}
}

func (f *sellerRelayFixture) relayJobs(t *testing.T, kind string) []map[string]any {
	t.Helper()
	ctx := context.Background()
	rows, err := f.d.Pool().Query(ctx, "SELECT args FROM river.river_job WHERE kind = $1 ORDER BY id", kind)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var args map[string]any
		if err := rows.Scan(&args); err != nil {
			t.Fatal(err)
		}
		out = append(out, args)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestStoreClosureAndRetirementEnqueueNoLegacyRelayJob(t *testing.T) {
	ctx := context.Background()
	f := newSellerRelayFixture(t)
	if _, err := f.sellers.CloseCurrent(ctx, f.account); err != nil {
		t.Fatal(err)
	}
	*f.now = f.now.Add(retention.Period(retention.StoreClosure) + time.Second)
	if n, err := f.sellers.PurgePII(ctx); err != nil || n != 1 {
		t.Fatalf("保留期滿清理了 %d 家（err=%v）", n, err)
	}
	for _, kind := range []string{"legacy.seller_store_closed", "legacy.seller_store_retired"} {
		if got := f.relayJobs(t, kind); len(got) != 0 {
			t.Fatalf("%s 排入了 %v：店家退場不再發 seller.deleted", kind, got)
		}
	}
}

func TestRejectingAKYCApplicationEnqueuesNoLegacyRelayJob(t *testing.T) {
	ctx := context.Background()
	f := newSellerRelayFixture(t)
	contactName, contactMobile, supportEmail := "王小明", "0912345678", "owner@example.com"
	if _, err := f.sellers.UpdateProfile(ctx, seller.UpdateProfileInput{
		StoreID: f.store.StoreID, ExpectedVersion: f.store.Version, UploaderID: f.account,
		ContactName: &contactName, ContactMobile: &contactMobile, SupportEmail: &supportEmail,
	}, nil); err != nil {
		t.Fatal(err)
	}
	accounts := identity.New(identity.Deps{DB: f.d, Events: events.NewBus(), Now: func() time.Time { return *f.now }})
	if _, err := accounts.SetSelfEnteredEmail(ctx, f.account, "seller@example.com"); err != nil {
		t.Fatal(err)
	}
	individual := seller.KYCIndividual
	str := func(s string) *string { return &s }
	draft, err := f.sellers.SaveKYCDraft(ctx, seller.KYCDraftInput{
		AccountID: f.account, SellerType: &individual, ProductType: str("蔬果"),
	})
	if err != nil {
		t.Fatal(err)
	}
	submitted, err := f.sellers.SubmitKYC(ctx, seller.SubmitKYCInput{AcceptedAgreements: seller.CurrentKYCAcceptances(), AccountID: f.account, ExpectedVersion: draft.Version})
	if err != nil {
		t.Fatal(err)
	}
	kinds := []string{
		"legacy.seller_store_suspended", "legacy.seller_store_unsuspended",
		"legacy.seller_store_exposure_changed",
	}
	before := map[string]int{}
	for _, kind := range kinds {
		before[kind] = len(f.relayJobs(t, kind))
	}
	if _, err := f.sellers.RejectKYC(ctx, seller.RejectKYCInput{
		ApplicationID: submitted.ID, ExpectedVersion: submitted.Version, AdminID: 9, Reason: "請確認商品類型",
		Issues: []seller.KYCIssue{{Field: "product_type", Code: seller.IssueOther, Message: "請確認商品類型"}},
	}); err != nil {
		t.Fatal(err)
	}
	for _, kind := range kinds {
		if got := len(f.relayJobs(t, kind)); got != before[kind] {
			t.Errorf("%s 在退回之後從 %d 變成 %d：平台審核的結果不轉成舊的通知", kind, before[kind], got)
		}
	}
}
