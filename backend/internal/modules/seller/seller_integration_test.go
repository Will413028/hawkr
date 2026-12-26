//go:build integration

package seller_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/paymenttest"
	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/revalidate"
	"github.com/Will413028/hawkr/backend/internal/platform/seal"
	"github.com/Will413028/hawkr/backend/internal/platform/seal/sealtest"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/jobsfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type queue struct {
	mu   sync.Mutex
	args []river.JobArgs
	opts []*river.InsertOpts
}

func (q *queue) Enqueue(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("enqueue outside transaction")
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.args = append(q.args, args)
	q.opts = append(q.opts, opts)
	return nil
}

func (q *queue) EnqueueReport(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (bool, error) {
	return true, q.Enqueue(ctx, args, opts)
}

func (q *queue) kinds() []string {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]string, 0, len(q.args))
	for _, a := range q.args {
		out = append(out, a.Kind())
	}
	return out
}

type logBuf struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *logBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *logBuf) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

type fixture struct {
	logs     logBuf
	db       *db.DB
	identity *identity.Module
	module   *Module
	bus      *events.Bus
	jobs     *queue
	media    *mediaProbe
	payment  *paymenttest.Fake
	payments *payment.Module
	products *fakeProductStores
	registry *fakeRegistry
	calendar *bizcalendar.Store
	matcher  *contentmatch.Module
	audit    *adminaudit.Log
	now      time.Time
	codes    []int64
	nextCode int64
}

func setup(t *testing.T) *fixture {
	t.Helper()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(
		migrate.Module{Name: inbox.Schema, Dir: inbox.Migrations()}, migrate.Module{Name: "identity", Dir: identity.Migrations()},
		migrate.Module{Name: "payment", Dir: payment.Migrations()}, migrate.Module{Name: "media", Dir: media.Migrations()},
		migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()}, migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()},
		migrate.Module{Name: bizcalendar.Schema, Dir: bizcalendar.Migrations()}, migrate.Module{Name: contentmatch.Schema, Dir: contentmatch.Migrations()}, migrate.Module{Name: "buyer", Dir: buyer.Migrations()}, migrate.Module{Name: "seller", Dir: Migrations()},
	))
	f := &fixture{db: d, bus: events.NewBus(), jobs: &queue{}, payment: paymenttest.NewFake(), products: &fakeProductStores{}, registry: &fakeRegistry{t: t}, now: time.Date(2026, 10, 1, 4, 0, 0, 0, time.UTC)}
	events.SubscribeNamed(f.bus, AuthorityOrderCatalogSubscriber, func(context.Context, AuthorityOrderTargetsRecorded) error { return nil })
	events.SubscribeNamed(f.bus, AuthorityOrderCatalogSubscriber, func(context.Context, AuthorityOrderHoldExtended) error { return nil })
	events.SubscribeNamed(f.bus, AuthorityOrderCatalogSubscriber, func(context.Context, AuthorityOrderRevoked) error { return nil })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	clock := func() time.Time { return f.now }
	f.audit = adminaudit.New(d, clock)
	f.calendar = bizcalendar.New(d, f.audit)
	f.matcher = contentmatch.New(d, clock, uuid.NewV7)
	_, err := d.Conn(context.Background()).Exec(context.Background(), `INSERT INTO bizcalendar.days (day, holiday, note)
SELECT d::date, EXTRACT(ISODOW FROM d)::int IN (6, 7), ''
FROM generate_series('2026-01-01'::date, '2026-12-31'::date, '1 day'::interval) AS d`)
	if err != nil {
		t.Fatal(err)
	}
	f.identity = identity.New(identity.Deps{Jobs: jobs.NewDiscard(), DB: d, Events: f.bus, Now: func() time.Time { return f.now }, Logger: log})
	river, err := jobs.NewInsertOnly(d)
	must(t, err)
	f.payments = payment.New(payment.Deps{
		DB: d, Audit: adminaudit.New(d, time.Now), Events: f.bus, Jobs: river, Inbox: inbox.New(inbox.Deps{DB: d, Jobs: river, Now: clock, Logger: log}), Provider: paymenttest.Provider(f.payment),
		Identity: f.identity, Now: clock, Logger: log,
	})
	f.media = f.newMedia(t)
	f.module = f.newModule(t, f.jobs)
	events.Subscribe(f.bus, func(ctx context.Context, e payment.PayoutAccountChanged) error {
		return f.module.OnPayoutAccountChanged(ctx, e)
	})
	return f
}

func (f *fixture) newModule(t *testing.T, jc jobs.ReportingEnqueuer) *Module {
	t.Helper()
	kycMAC := sealtest.MAC(t)
	return f.newModuleWithKeys(t, jc, kycMAC)
}

func (f *fixture) newModuleWithKeys(t *testing.T, jc jobs.ReportingEnqueuer, kycMAC *seal.MAC) *Module {
	t.Helper()
	return f.newModuleClock(t, jc, kycMAC, func() time.Time { return f.now })
}

func (f *fixture) newModuleClock(t *testing.T, jc jobs.ReportingEnqueuer, kycMAC *seal.MAC, now func() time.Time) *Module {
	t.Helper()
	log := slog.New(slog.NewTextHandler(&f.logs, nil))
	return NewForTest(Ports{
		Parties: preservation.PartyAccounts{Buyers: partyfixture.Each(func(_ context.Context, buyerID int64) (int64, error) { return -buyerID, nil }, nil).Buyers, Stores: partyfixture.DB(f.db).Stores},
		DB:      f.db, Events: f.bus, Jobs: jc, Identity: f.identity, Media: f.media, KYCMAC: kycMAC, Payment: f.payments, ProductStores: f.products, Registry: f.registry,
		Now: now, Logger: log, Calendar: f.calendar, ContentMatch: f.matcher, Audit: f.audit,
		StoreCode: func(now time.Time) (int64, error) {
			if len(f.codes) > 0 {
				code := f.codes[0]
				f.codes = f.codes[1:]
				return code, nil
			}
			f.nextCode++
			return int64(now.Year()%100)*100_000_000 + f.nextCode, nil
		},
	})
}

func (f *fixture) resetJobs(t *testing.T) {
	t.Helper()
	f.jobs.args = nil
	must(t, jobsfixture.Clear(context.Background(), f.db))
}

func (f *fixture) riverJobs(t *testing.T) int {
	t.Helper()
	n, err := jobsfixture.Count(context.Background(), f.db)
	must(t, err)
	return n
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func ptr[T any](v T) *T { return &v }

func (f *fixture) account(t *testing.T) int64 {
	t.Helper()
	ctx := context.Background()
	var id int64
	for range 3 {
		must(t, f.db.Conn(ctx).QueryRow(ctx, "INSERT INTO identity.accounts (self_entered_email) VALUES ('seller@example.com') RETURNING id").Scan(&id))
	}
	return id
}

func (f *fixture) count(t *testing.T, query string, args ...any) int64 {
	t.Helper()
	var n int64
	must(t, f.db.Conn(context.Background()).QueryRow(context.Background(), query, args...).Scan(&n))
	return n
}

func (f *fixture) isSeller(t *testing.T, accountID int64) bool {
	t.Helper()
	a, err := f.identity.Account(context.Background(), accountID)
	must(t, err)
	return slices.Contains(a.Roles, identity.RoleSeller)
}

func validApply(accountID int64) ApplyInput {
	return ApplyInput{
		AccountID: accountID, StoreName: " 範例小農 ", ContactPhone: "+886 912-345-678",
		Address: &postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"測試路一號"}}, AcceptedAgreements: CurrentApplyAcceptances(),
	}
}

func withAddress(in *ApplyInput, edit func(*postaladdr.Address)) *postaladdr.Address {
	a := *in.Address
	a.Lines = slices.Clone(a.Lines)
	edit(&a)
	return &a
}

func (f *fixture) open(t *testing.T) (int64, Store) {
	t.Helper()
	accountID := f.account(t)
	s, err := f.module.Apply(context.Background(), validApply(accountID))
	must(t, err)
	f.setContact(t, s.StoreID)
	s, err = f.module.Store(context.Background(), s.StoreID)
	must(t, err)
	return accountID, s
}

func (f *fixture) setContact(t *testing.T, storeID int64) {
	t.Helper()
	_, err := f.db.Conn(context.Background()).Exec(context.Background(),
		"UPDATE seller.stores SET contact_name = '王小明', contact_mobile = '0912345678', support_email = 'owner@example.com' WHERE store_id = $1", storeID)
	must(t, err)
}

func TestReaderReadsTheSameStoreAsTheModuleWithOnlyTheDatabase(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, s := f.open(t)
	r := NewReader(f.db, func() time.Time { return f.now })
	got, err := r.Store(context.Background(), s.StoreID)
	must(t, err)
	want, err := f.module.Store(context.Background(), s.StoreID)
	must(t, err)
	if got.StoreID != want.StoreID || got.AccountID != want.AccountID || got.Status != want.Status || got.Suspended() != want.Suspended() {
		t.Fatalf("Reader.Store = %+v，want %+v", got, want)
	}
	if _, err := r.Store(context.Background(), s.StoreID+1000); err == nil {
		t.Fatal("不存在的店家應回錯誤")
	}
}

func TestApplyCreatesStoreGrantsSellerAndPublishes(t *testing.T) {
	t.Parallel()
	f := setup(t)
	var opened []StoreOpened
	events.Subscribe(f.bus, func(_ context.Context, e StoreOpened) error {
		opened = append(opened, e)
		return nil
	})
	accountID, s := f.open(t)
	if s.StoreName != "範例小農" || *s.ContactPhone != "0912345678" || s.Address == nil || s.Address.RegionCode != "TW" || s.Address.PostalCode != "100" || s.Address.Locality != "63000050" ||
		!slices.Equal(s.Address.Lines, []string{"測試路一號"}) || s.Version != 1 || s.Status != Active || s.Suspended() {
		t.Fatalf("store=%+v", s)
	}
	if s.StoreID == accountID {
		t.Fatal("fixture must keep store_id and account_id apart")
	}
	if !f.isSeller(t, accountID) {
		t.Fatal("SELLER not granted")
	}
	if len(opened) != 1 || opened[0].StoreID != s.StoreID || opened[0].AccountID != accountID || opened[0].OccurredAt != f.now {
		t.Fatalf("events=%+v", opened)
	}
	if !slices.Contains(f.jobs.kinds(), revalidate.Args{}.Kind()) {
		t.Fatalf("jobs=%v", f.jobs.kinds())
	}
	current, err := f.module.CurrentStore(context.Background(), accountID)
	must(t, err)
	if current.StoreID != s.StoreID {
		t.Fatalf("current=%+v", current)
	}
}

func TestApplyValidatesEverythingBeforeWriting(t *testing.T) {
	t.Parallel()
	f := setup(t)
	accountID := f.account(t)
	for name, mutate := range map[string]func(*ApplyInput){
		"bad locality": func(in *ApplyInput) {
			in.Address = withAddress(in, func(a *postaladdr.Address) { a.Locality = "99999999" })
		},
		"county code as locality": func(in *ApplyInput) {
			in.Address = withAddress(in, func(a *postaladdr.Address) { a.Locality = "63000" })
		},
		"lines without locality": func(in *ApplyInput) { in.Address = withAddress(in, func(a *postaladdr.Address) { a.Locality = "" }) },
		"locality outside county": func(in *ApplyInput) {
			in.Address = withAddress(in, func(a *postaladdr.Address) { a.AdministrativeArea = "65000" })
		},
		"lines without region": func(in *ApplyInput) { in.Address = &postaladdr.Address{Lines: []string{"路"}} },
		"foreign seller": func(in *ApplyInput) {
			in.Address = &postaladdr.Address{RegionCode: "JP", AdministrativeArea: "Tokyo", Locality: "Chiyoda", Lines: []string{"1-1"}}
		},
		"three lines": func(in *ApplyInput) {
			in.Address = withAddress(in, func(a *postaladdr.Address) { a.Lines = []string{"a", "b", "c"} })
		},
		"bad phone":                 func(in *ApplyInput) { in.ContactPhone = "12345" },
		"blank store name":          func(in *ApplyInput) { in.StoreName = "  " },
		"store name over 100 runes": func(in *ApplyInput) { in.StoreName = string(make([]rune, 101)) },
	} {
		in := validApply(accountID)
		mutate(&in)
		_, err := f.module.Apply(context.Background(), in)
		if apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Fatalf("%s: err=%v", name, err)
		}
	}
	if n := f.count(t, "SELECT count(*) FROM seller.stores"); n != 0 {
		t.Fatalf("stores written: %d", n)
	}
	if f.isSeller(t, accountID) {
		t.Fatal("SELLER granted although the input was invalid")
	}
	if len(f.jobs.kinds()) != 0 || f.riverJobs(t) != 0 {
		t.Fatalf("jobs=%v river=%d", f.jobs.kinds(), f.riverJobs(t))
	}
}

func TestApplyKeepsDistrictAndAddressWithoutOtherFields(t *testing.T) {
	t.Parallel()
	f := setup(t)
	accountID := f.account(t)
	s, err := f.module.Apply(context.Background(), ApplyInput{AcceptedAgreements: CurrentApplyAcceptances(), AccountID: accountID, StoreName: "小店", Address: &postaladdr.Address{RegionCode: "TW", AdministrativeArea: "64000", Locality: "64000120", Lines: []string{"光復路"}}})
	must(t, err)
	if s.Address == nil || s.Address.Locality != "64000120" || !slices.Equal(s.Address.Lines, []string{"光復路"}) || s.ContactPhone != nil || s.Description != nil {
		t.Fatalf("store=%+v", s)
	}
}

func TestApplyEventFailureRollsBackStoreAndRole(t *testing.T) {
	t.Parallel()
	f := setup(t)
	events.Subscribe(f.bus, func(context.Context, StoreOpened) error { return errors.New("reject") })
	accountID := f.account(t)
	if _, err := f.module.Apply(context.Background(), validApply(accountID)); err == nil {
		t.Fatal("event failure lost")
	}
	if f.count(t, "SELECT count(*) FROM seller.stores") != 0 || f.isSeller(t, accountID) {
		t.Fatal("store or role survived the rollback")
	}
}

func TestApplyRejectsSecondStoreAndReonboardsWithNewStint(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, first := f.open(t)
	if _, err := f.module.Apply(ctx, validApply(accountID)); apperr.KindOf(err) != apperr.KindAlreadyExists {
		t.Fatalf("second apply: %v", err)
	}
	closed, err := sellerfixture.Close(ctx, f.db, f.module, accountID)
	must(t, err)
	if closed.Status != Closed || closed.Closure == nil || f.isSeller(t, accountID) {
		t.Fatalf("closed=%+v seller=%v", closed, f.isSeller(t, accountID))
	}
	second, err := f.module.Apply(ctx, validApply(accountID))
	must(t, err)
	if second.StoreID == first.StoreID || second.StoreCode == first.StoreCode || !f.isSeller(t, accountID) {
		t.Fatalf("first=%+v second=%+v", first, second)
	}
	old, err := f.module.Store(ctx, first.StoreID)
	must(t, err)
	if old.Status != Closed {
		t.Fatalf("old stint=%+v", old)
	}
}

func TestApplyRetriesStoreCodeCollision(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.codes = []int64{2612345678}
	_, first := f.open(t)
	f.codes = []int64{2612345678, 2612345679}
	_, second := f.open(t)
	if first.StoreCode != 2612345678 || second.StoreCode != 2612345679 {
		t.Fatalf("codes=%d %d", first.StoreCode, second.StoreCode)
	}
}

func TestUpdateProfileKeepsOmittedFieldsAndClearsExplicitEmpty(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.open(t)
	updated, err := f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: s.Version, Description: ptr("新鮮蔬果")}, nil)
	must(t, err)
	if updated.ContactPhone == nil || *updated.ContactPhone != "0912345678" || updated.Address == nil || updated.Address.Locality != "63000050" || *updated.Description != "新鮮蔬果" || updated.Version != s.Version+1 {
		t.Fatalf("updated=%+v", updated)
	}
	updated, err = f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: updated.Version, ContactPhone: ptr("")}, nil)
	must(t, err)
	if updated.ContactPhone != nil {
		t.Fatalf("explicit empty phone must clear: %+v", updated)
	}
	_, err = f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: updated.Version, Address: &postaladdr.Address{Lines: []string{"路"}}}, nil)
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("address left without a town: %v", err)
	}
	updated, err = f.module.UpdateProfile(ctx, UpdateProfileInput{
		StoreID: s.StoreID, ExpectedVersion: updated.Version, Address: &postaladdr.Address{RegionCode: "TW", AdministrativeArea: "67000", Locality: "67000320"},
		WebsiteURL: ptr("HTTPS://Example.COM/Shop"),
	}, nil)
	must(t, err)
	if *updated.WebsiteURL != "https://example.com/Shop" {
		t.Fatalf("website url not normalized: %s", *updated.WebsiteURL)
	}
	if updated.Address == nil || updated.Address.Locality != "67000320" || len(updated.Address.Lines) != 0 {
		t.Fatalf("updated=%+v", updated)
	}
	for name, in := range map[string]UpdateProfileInput{
		"website scheme": {WebsiteURL: ptr("ftp://example.com")},
	} {
		in.StoreID, in.ExpectedVersion = s.StoreID, updated.Version
		if _, err := f.module.UpdateProfile(ctx, in, nil); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestRejectedProfileUpdateDoesNotConsumeTheStagedToken(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	token, asset := f.stagePublic(t, media.Uploader{ID: accountID})
	_, err := f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: s.Version, ContactPhone: ptr("not-a-phone"), LogoToken: token, UploaderID: accountID}, nil)
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("err=%v", err)
	}
	f.wantAsset(t, asset, "STAGED")
	updated, err := f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: s.Version, ContactPhone: ptr("0912345678"), LogoToken: token, UploaderID: accountID}, nil)
	must(t, err)
	f.wantAsset(t, asset, "ACTIVE")
	if updated.LogoKey == nil {
		t.Fatalf("retry: store=%+v", updated)
	}
}

func TestStaleVersionAndSuspensionRejectBeforeConfirm(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	token, asset := f.stagePublic(t, media.Uploader{ID: accountID})
	if _, err := f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: s.Version + 5, LogoToken: token, UploaderID: accountID}, nil); apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("err=%v", err)
	}
	f.suspend(t, s.StoreID)
	if _, err := f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: s.Version, LogoToken: token, UploaderID: accountID}, nil); err == nil {
		t.Fatal("suspended store accepted a logo")
	}
	f.wantAsset(t, asset, "STAGED")
}

func TestCompleteOnboardingDoesNotRevalidateStoredFields(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.open(t)
	_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE seller.stores SET administrative_area = '99999', locality = '99999999', version = version + 1 WHERE store_id = $1", s.StoreID)
	must(t, err)
	cur, err := f.module.Store(ctx, s.StoreID)
	must(t, err)
	if _, err := f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: cur.Version, Prize: ptr("金牌")}, nil); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("precondition: a stored retired town must fail validation, err=%v", err)
	}
	if _, err := f.module.CompleteOnboarding(ctx, s.StoreID, cur.Version-1); apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("stale version err=%v", err)
	}
	done, err := f.module.CompleteOnboarding(ctx, s.StoreID, cur.Version)
	must(t, err)
	if !done.OnboardingCompleted || done.Version != cur.Version+1 || done.Address == nil || done.Address.Locality != "99999999" || done.StoreName != cur.StoreName {
		t.Fatalf("done=%+v", done)
	}
	again, err := f.module.CompleteOnboarding(ctx, s.StoreID, done.Version)
	must(t, err)
	if again.Version != done.Version {
		t.Fatalf("idempotent call bumped the version: %d -> %d", done.Version, again.Version)
	}
}

func TestUpdateProfileVersionCAS(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.open(t)
	base := f.jobs.count(revalidate.Args{}.Kind())
	if _, err := f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, Prize: ptr("金牌")}, nil); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("missing version: %v", err)
	}
	_, err := f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: s.Version, Prize: ptr("金牌")}, nil)
	must(t, err)
	_, err = f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: s.Version, Prize: ptr("銀牌")}, nil)
	if apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("stale version: %v", err)
	}
	current, err := f.module.Store(ctx, s.StoreID)
	must(t, err)
	if *current.Prize != "金牌" || current.Version != s.Version+1 || f.jobs.count(revalidate.Args{}.Kind())-base != 1 {
		t.Fatalf("store=%+v revalidations=%d", current, f.jobs.count(revalidate.Args{}.Kind())-base)
	}
}

func TestImagesAreConfirmedWithTheStoreRowAndUseVersion(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	logoToken, logo := f.stagePublic(t, media.Uploader{ID: accountID})
	coverToken, cover := f.stagePublic(t, media.Uploader{ID: accountID})
	withLogo, err := f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: s.Version, LogoToken: logoToken, UploaderID: accountID}, nil)
	must(t, err)
	if withLogo.LogoKey == nil || *withLogo.LogoKey != f.objectKey(t, logo) || withLogo.Version != s.Version+1 {
		t.Fatalf("store=%+v", withLogo)
	}
	f.wantAsset(t, logo, "ACTIVE")
	if got := f.storeAssets(t, s.StoreID); got.logo == nil || *got.logo != logo || got.cover != nil {
		t.Fatalf("assets=%+v", got)
	}
	_, err = f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: s.Version, CoverToken: coverToken, UploaderID: accountID}, nil)
	if apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("stale cover: %v", err)
	}
	f.wantAsset(t, cover, "STAGED")
	withCover, err := f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: withLogo.Version, CoverToken: coverToken, UploaderID: accountID}, nil)
	must(t, err)
	if withCover.CoverKey == nil || *withCover.LogoKey != *withLogo.LogoKey {
		t.Fatalf("store=%+v", withCover)
	}
	f.wantAsset(t, cover, "ACTIVE")
	f.wantAsset(t, logo, "ACTIVE")
}

func TestProfileAndImagesAreWrittenInOneVersionedTransaction(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	up := media.Uploader{ID: accountID}
	logo1Token, logo1 := f.stagePublic(t, up)
	coverToken, cover := f.stagePublic(t, up)
	updated, err := f.module.UpdateProfile(ctx, UpdateProfileInput{
		StoreID: s.StoreID, ExpectedVersion: s.Version, Prize: ptr("金牌"), LogoToken: logo1Token, CoverToken: coverToken, UploaderID: accountID,
	}, nil)
	must(t, err)
	if *updated.Prize != "金牌" || updated.LogoKey == nil || updated.CoverKey == nil || updated.Version <= s.Version {
		t.Fatalf("store=%+v", updated)
	}
	f.wantAsset(t, logo1, "ACTIVE")
	f.wantAsset(t, cover, "ACTIVE")
	logo2Token, logo2 := f.stagePublic(t, up)
	only, err := f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: updated.Version, LogoToken: logo2Token, UploaderID: accountID}, nil)
	must(t, err)
	if *only.LogoKey != f.objectKey(t, logo2) || *only.CoverKey != *updated.CoverKey {
		t.Fatalf("store=%+v", only)
	}
	f.wantAsset(t, logo2, "ACTIVE")
	f.wantAsset(t, logo1, "DELETING")
	f.wantAsset(t, cover, "ACTIVE")

	bumped, err := f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: only.Version, Prize: ptr("銅牌")}, nil)
	must(t, err)
	logo3Token, logo3 := f.stagePublic(t, up)
	_, err = f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: only.Version, Prize: ptr("銀牌"), LogoToken: logo3Token, UploaderID: accountID}, nil)
	if apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("err=%v", err)
	}
	current, err := f.module.Store(ctx, s.StoreID)
	must(t, err)
	if *current.Prize != "銅牌" || *current.LogoKey != *only.LogoKey || current.Version != bumped.Version {
		t.Fatalf("conflicting update left a partial write: %+v", current)
	}
	f.wantAsset(t, logo3, "STAGED")
	f.wantAsset(t, logo2, "ACTIVE")
}

func TestWhitespaceStagedTokenIsInvalidInput(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	for field, in := range map[string]UpdateProfileInput{
		"LogoToken":  {LogoToken: "  ", CoverToken: "cover1"},
		"CoverToken": {CoverToken: "\t"},
	} {
		in.StoreID, in.ExpectedVersion, in.UploaderID = s.StoreID, s.Version, accountID
		_, err := f.module.UpdateProfile(ctx, in, nil)
		var ae *apperr.Error
		if !errors.As(err, &ae) || ae.Kind() != apperr.KindInvalidInput || len(ae.FieldViolations()) != 1 || ae.FieldViolations()[0].Field != field {
			t.Fatalf("%s: err=%v", field, err)
		}
	}
}

func TestCloseKeepsTheImagesUntilThePurgeReleasesThem(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	up := media.Uploader{ID: accountID}
	logoToken, logo := f.stagePublic(t, up)
	coverToken, cover := f.stagePublic(t, up)
	withLogo, err := f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: s.Version, LogoToken: logoToken, UploaderID: accountID}, nil)
	must(t, err)
	_, err = f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: withLogo.Version, CoverToken: coverToken, UploaderID: accountID}, nil)
	must(t, err)
	closed, err := sellerfixture.Close(ctx, f.db, f.module, accountID)
	must(t, err)
	if closed.LogoKey == nil || closed.CoverKey == nil {
		t.Fatalf("closed=%+v", closed)
	}
	f.wantAsset(t, logo, "ACTIVE")
	f.wantAsset(t, cover, "ACTIVE")
	f.now = f.now.Add(retention.Period(retention.StoreClosure) + time.Second)
	n, err := f.module.PurgePII(ctx)
	must(t, err)
	if n != 1 {
		t.Fatalf("n=%d", n)
	}
	purged := f.storeRow(t, s.StoreID)
	if purged.LogoKey != nil || purged.CoverKey != nil {
		t.Fatalf("清理釋放 logo 與封面：%+v", purged)
	}
	f.wantAsset(t, logo, "DELETING")
	f.wantAsset(t, cover, "DELETING")
}

func TestRiskSuspensionAndEnd(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	suspended := record[StoreSuspended](f)
	unsuspended := record[StoreUnsuspended](f)
	accountID, s := f.open(t)
	review := f.now.Add(7 * 24 * time.Hour)
	if _, err := f.module.CreateMeasure(ctx, CreateMeasureInput{AdminID: 7, StoreID: s.StoreID, Kind: MeasureSuspension, StatementToSeller: "x", Note: "n", ReviewBy: &review, Risk: &RiskBasis{Ground: "FOOD"}}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("unknown ground: %v", err)
	}
	first := f.riskSuspend(t, s.StoreID)
	if got := suspended.all(); len(got) != 1 || got[0].SuspensionID == (uuid.UUID{}) || got[0].AccountID != accountID {
		t.Fatalf("suspended events=%+v", got)
	}
	current, err := f.module.Store(ctx, s.StoreID)
	must(t, err)
	if !current.Suspended() || current.Version != s.Version {
		t.Fatalf("store=%+v", current)
	}
	_, other := f.open(t)
	_ = other
	f.afterCreation(first)
	ended, err := f.module.EndMeasure(ctx, EndMeasureInput{MeasureID: first.ID, AdminID: 9, ExpectedVersion: first.Version})
	must(t, err)
	if ended.State != StateEnded || ended.CurrentRevision != first.CurrentRevision+1 || ended.EndsAt == nil || !ended.EndsAt.Equal(f.now) {
		t.Fatalf("ended=%+v", ended)
	}
	if _, err := f.module.EndMeasure(ctx, EndMeasureInput{MeasureID: first.ID, AdminID: 9, ExpectedVersion: first.Version}); apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("end with the old version: %v", err)
	}
	if _, err := f.module.EndMeasure(ctx, EndMeasureInput{MeasureID: first.ID, AdminID: 9, ExpectedVersion: ended.Version}); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("end twice: %v", err)
	}
	if got := unsuspended.all(); len(got) != 1 || got[0].SuspensionID != suspended.all()[0].SuspensionID || got[0].StoreID != s.StoreID {
		t.Fatalf("one suspension period must carry one id: suspended=%+v unsuspended=%+v", suspended.all(), got)
	}
	if f.isSuspended(t, s.StoreID) {
		t.Fatal("ended measure still suspends")
	}
}

func TestActingStoreFailsClosed(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	acting, err := f.module.ActingStore(ctx, accountID, CapProductManage)
	must(t, err)
	if acting.StoreID != s.StoreID {
		t.Fatalf("acting=%+v", acting)
	}
	f.suspend(t, s.StoreID)
	if _, err := f.module.ActingStore(ctx, accountID, CapProductManage); apperr.KindOf(err) != apperr.KindPermissionDenied {
		t.Fatalf("suspended: %v", err)
	}
	if _, err := f.module.ActingStore(ctx, f.account(t), CapProductManage); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("no store: %v", err)
	}
	broken, cancel := context.WithCancel(ctx)
	cancel()
	for _, id := range []int64{accountID, f.account(t)} {
		if acting, err := f.module.ActingStore(broken, id, CapAccountSelfRead); err == nil {
			t.Fatalf("database failure must deny: acting=%+v", acting)
		}
	}
	other := f.account(t)
	_, err = f.module.Apply(ctx, validApply(other))
	must(t, err)
	if _, err := f.module.ActingStore(broken, other, CapAccountSelfRead); err == nil {
		t.Fatal("database failure must deny an unsuspended store too")
	}
}

func TestSuspendedSellerCanCloseStore(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	var closedEvents []StoreClosed
	events.Subscribe(f.bus, func(_ context.Context, e StoreClosed) error {
		closedEvents = append(closedEvents, e)
		return nil
	})
	accountID, s := f.open(t)
	f.suspend(t, s.StoreID)
	closed, err := sellerfixture.Close(ctx, f.db, f.module, accountID)
	must(t, err)
	if closed.Status != Closed || f.isSeller(t, accountID) || len(closedEvents) != 1 || closedEvents[0].StoreID != s.StoreID {
		t.Fatalf("closed=%+v events=%+v", closed, closedEvents)
	}
	if _, err := sellerfixture.Close(ctx, f.db, f.module, accountID); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("close again: %v", err)
	}
	review := f.now.Add(7 * 24 * time.Hour)
	if _, err := f.module.CreateMeasure(ctx, CreateMeasureInput{AdminID: 7, StoreID: s.StoreID, Kind: MeasureSuspension, StatementToSeller: "x", Note: "n", ReviewBy: &review, Risk: &RiskBasis{Ground: RiskFraud}}); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("suspend closed store: %v", err)
	}
}

func TestDeletionParticipantIdempotency(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	var pendingEvents []StoreClosing
	events.Subscribe(f.bus, func(_ context.Context, e StoreClosing) error {
		pendingEvents = append(pendingEvents, e)
		return nil
	})
	accountID, s := f.open(t)
	f.jobs.args = nil
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		if _, err := f.identity.LockAccount(ctx, accountID); err != nil {
			return err
		}
		if err := f.module.BeginDeletion(ctx, s.StoreID); err != nil {
			return err
		}
		return f.module.BeginDeletion(ctx, s.StoreID)
	}))
	pending, err := f.module.CurrentStore(ctx, accountID)
	must(t, err)
	if pending.Status != Closing || pending.Version != s.Version {
		t.Fatalf("pending=%+v", pending)
	}
	if len(pendingEvents) != 1 || pendingEvents[0].StoreID != s.StoreID || pendingEvents[0].AccountID != accountID ||
		!slices.Contains(f.jobs.kinds(), "revalidate") {
		t.Fatalf("pending transition must publish once and invalidate: events=%+v jobs=%v", pendingEvents, f.jobs.kinds())
	}
	for range 2 {
		must(t, f.db.InTx(ctx, func(ctx context.Context) error {
			if _, err := f.identity.LockAccount(ctx, accountID); err != nil {
				return err
			}
			return f.module.CloseForDeletion(ctx, s.StoreID)
		}))
	}
	if _, err := f.module.CurrentStore(ctx, accountID); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("current after close: %v", err)
	}
	if f.isSeller(t, accountID) || f.count(t, "SELECT count(*) FROM seller.stores WHERE status='CLOSED'") != 1 {
		t.Fatal("close not applied once")
	}
	must(t, f.db.InTx(ctx, func(ctx context.Context) error { return f.module.BeginDeletion(ctx, s.StoreID) }))
}

func TestSchemaConstraints(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.open(t)
	for _, sql := range []string{
		"UPDATE seller.stores SET locality='6300005' WHERE store_id=$1",
		"UPDATE seller.stores SET locality=NULL WHERE store_id=$1",
		"UPDATE seller.stores SET region_code='JP' WHERE store_id=$1",
		"UPDATE seller.stores SET region_code=NULL, postal_code=NULL, administrative_area=NULL, locality=NULL WHERE store_id=$1",
		"UPDATE seller.stores SET administrative_area='65000' WHERE store_id=$1",
		"UPDATE seller.stores SET postal_code='10' WHERE store_id=$1",
		"UPDATE seller.stores SET address_line1='' WHERE store_id=$1",
		"UPDATE seller.stores SET address_line1=NULL, address_line2='二樓' WHERE store_id=$1",
		"UPDATE seller.stores SET logo_key='k' WHERE store_id=$1",
		"UPDATE seller.stores SET store_name=' 空白 ' WHERE store_id=$1",
		"UPDATE seller.stores SET contact_phone='' WHERE store_id=$1",
		"UPDATE seller.stores SET website_url='javascript:alert(1)' WHERE store_id=$1",
		"INSERT INTO seller.stores (store_code, account_id, store_name, currency, created_at, updated_at) SELECT 2699999999, account_id, 'x', 'TWD', now(), now() FROM seller.stores WHERE store_id=$1",
	} {
		if _, err := f.db.Conn(ctx).Exec(ctx, sql, s.StoreID); err == nil {
			t.Fatalf("DB accepted: %s", sql)
		}
	}
}

func stringsOf[T ~string](values []T) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = string(v)
	}
	return out
}

func TestChecksMatchGo(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	for _, tt := range []struct {
		table, name string
		values      []string
		upperSnake  bool
	}{
		{"stores", "stores_status_check", stringsOf(StatusValues()), true},
		{"restrictions", "restrictions_kind_check", stringsOf(model.RestrictionKindValues()), true},
		{"restrictions", "restrictions_source_kind_check", stringsOf(model.RestrictionSourceValues()), true},
		{"measures", "measures_kind_check", stringsOf(MeasureKindValues()), true},
		{"measures", "measures_basis_value_check", stringsOf(BasisValues()), true},
		{"measures", "measures_risk_ground_check", stringsOf(RiskGroundValues()), true},
		{"measures", "measures_status_check", stringsOf(model.MeasureStatusValues()), true},
		{"measures", "measures_revoked_reason_check", stringsOf(RevokeReasonValues()), true},
		{"measures", "measures_termination_ground_check", stringsOf(TerminationGroundValues()), true},
		{"measures", "measures_system_cause_check", stringsOf(MeasureCreatorSystemCauseValues()), true},
		{"measure_revisions", "measure_revisions_system_cause_check", stringsOf(MeasureRevisionSystemCauseValues()), true},
		{"store_closure_reasons", "store_closure_reasons_kind_check", stringsOf(ClosedByValues()), true},
		{"store_closing_reasons", "store_closing_reasons_kind_check", stringsOf(ClosedByValues()), true},
		{"measure_requests", "measure_requests_kind_check", stringsOf(model.RequestKindValues()), true},
		{"measure_requests", "measure_requests_state_check", stringsOf(RequestStateValues()), true},
		{"measure_requests", "measure_requests_close_cause_check", stringsOf(RequestCloseCauseValues()), true},
		{"match_reviews", "match_reviews_status_check", stringsOf(MatchReviewStatusValues()), true},
		{"match_reviews", "match_reviews_admin_check", stringsOf(MeasureSystemCauseValues()), true},
		{"reports", "reports_category_check", stringsOf(policy.ReporterSelectable()), true},
		{"reports", "reports_outcome_check", stringsOf(OutcomeValues()), true},
		{"cases", "cases_category_check", stringsOf(policy.Assessable()), true},
		{"cases", "cases_severity_check", stringsOf(SeverityValues()), true},
		{"cases", "cases_close_check", append(stringsOf(CaseCloseReasonValues()), stringsOf(DecisionValues())...), true},
		{"case_inquiries", "case_inquiries_kind_check", stringsOf(InquiryKindValues()), true},
		{"case_inquiries", "case_inquiries_reply_check", stringsOf(InquiryReplyChannelValues()), true},
		{"case_inquiries", "case_inquiries_withdraw_check", stringsOf(InquiryWithdrawCauseValues()), true},
		{"authority_orders", "authority_orders_kind_check", stringsOf(AuthorityOrderKindValues()), true},
		{"authority_order_targets", "authority_order_targets_notice_check", stringsOf(AuthorityNoticeKindValues()), true},
		{"authority_order_hold_extensions", "authority_order_hold_extensions_cause_check", stringsOf(HoldExtensionCauseValues()), true},
		{"violations", "violations_category_check", stringsOf(policy.Assessable()), true},
		{"violations", "violations_severity_check", stringsOf(SeverityValues()), true},
		{"violations", "violations_status_check", stringsOf(ViolationStatusValues()), true},
		{"violations", "violations_revoked_reason_check", stringsOf(RevokeReasonValues()), true},
		{"prospects", "prospects_status_check", stringsOf(ProspectStatusValues()), true},
		{"prospects", "prospects_vendor_type_check", stringsOf(VendorTypeValues()), true},
		{"prospects", "prospects_outreach_check", stringsOf(OutreachStatusValues()), true},
		{"prospect_contacts", "prospect_contacts_kind_check", stringsOf(ContactKindValues()), true},
		{"kyc_registration_checks", "kyc_registration_checks_outcome_check", stringsOf(RegistrationOutcomeValues()), true},
	} {
		for _, v := range tt.values {
			if tt.upperSnake && !regexp.MustCompile(`^[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)*$`).MatchString(v) {
				t.Fatalf("%s: %q is not UPPER_SNAKE", tt.name, v)
			}
		}
		var def string
		must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid=$1::regclass AND conname=$2", "seller."+tt.table, tt.name).Scan(&def))
		var actual []string
		for _, m := range regexp.MustCompile(`'([^']+)'`).FindAllStringSubmatch(def, -1) {
			actual = append(actual, m[1])
		}
		slices.Sort(actual)
		values := slices.Clone(tt.values)
		slices.Sort(values)
		if !slices.Equal(actual, values) {
			t.Fatalf("%s: DB=%v Go=%v", tt.name, actual, values)
		}
	}
	for _, tt := range []struct {
		table, name, column string
		lower, upper        int
	}{
		{"report_evidence", "report_evidence_position_check", "position", 0, model.MaxEvidence - 1},
		{"report_evidence", "report_evidence_submission_check", "submission_seq", 0, model.MaxSupplements},
		{"report_supplements", "report_supplements_seq_check", "seq", 1, model.MaxSupplements},
		{"case_inquiry_reply_evidence", "case_inquiry_reply_evidence_position_check", "position", 0, model.MaxEvidence - 1},
	} {
		var def string
		must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid=$1::regclass AND conname=$2", "seller."+tt.table, tt.name).Scan(&def))
		bound := func(op string) int {
			m := regexp.MustCompile(`"?` + tt.column + `"? ` + op + ` (\d+)\b`).FindStringSubmatch(def)
			if m == nil {
				t.Fatalf("%s：%s 沒有 %s %s 的界限：%s", tt.table, tt.name, tt.column, op, def)
			}
			n, err := strconv.Atoi(m[1])
			must(t, err)
			return n
		}
		if lower, upper := bound(">="), bound("<="); lower != tt.lower || upper != tt.upper {
			t.Errorf("%s：DB 的界限是 [%d, %d]，Go 是 [%d, %d]：%s", tt.name, lower, upper, tt.lower, tt.upper, def)
		}
	}
}

func TestRegistrationFieldsCheckMatchesGo(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	var def string
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid=$1::regclass AND conname=$2", "seller.kyc_registration_checks", "kyc_registration_checks_fields_check").Scan(&def))
	want := slices.Clone(model.RegistrationComparedFields())
	slices.Sort(want)
	arrays := regexp.MustCompile(`ARRAY\[([^\]]*)\]`).FindAllStringSubmatch(def, -1)
	if len(arrays) != 2 {
		t.Fatalf("預期 mismatched_fields 與 unverifiable_fields 各一份 ARRAY，實際 %d 份：%s", len(arrays), def)
	}
	for _, a := range arrays {
		var got []string
		for _, m := range regexp.MustCompile(`'([^']+)'`).FindAllStringSubmatch(a[1], -1) {
			got = append(got, m[1])
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Fatalf("DB=%v Go=%v：%s", got, want, def)
		}
	}
}

func TestSuspensionFollowsTheAccountAcrossStints(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	var suspended []StoreSuspended
	var unsuspended []StoreUnsuspended
	events.Subscribe(f.bus, func(_ context.Context, e StoreSuspended) error {
		suspended = append(suspended, e)
		return nil
	})
	events.Subscribe(f.bus, func(_ context.Context, e StoreUnsuspended) error {
		unsuspended = append(unsuspended, e)
		return nil
	})
	accountID, s := f.open(t)
	result := f.suspend(t, s.StoreID)
	_, err := sellerfixture.Close(ctx, f.db, f.module, accountID)
	must(t, err)
	if _, err := f.module.Apply(ctx, validApply(accountID)); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("apply with an unlifted suspension on a closed stint: %v", err)
	}
	if f.isSeller(t, accountID) || f.count(t, "SELECT count(*) FROM seller.stores WHERE account_id=$1", accountID) != 1 {
		t.Fatal("apply wrote although the account is suspended")
	}
	_, err = f.lift(ctx, result)
	must(t, err)
	if len(suspended) != 1 || len(unsuspended) != 1 || suspended[0].SuspensionID != unsuspended[0].SuspensionID || unsuspended[0].StoreID != s.StoreID {
		t.Fatalf("suspended=%+v unsuspended=%+v", suspended, unsuspended)
	}
	second, err := f.module.Apply(ctx, validApply(accountID))
	must(t, err)
	if second.Suspended() {
		t.Fatalf("second=%+v", second)
	}
}

func TestCapabilitiesGateStoreWrites(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	f.suspend(t, s.StoreID)
	if _, err := f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: s.Version, Prize: ptr("金牌")}, nil); apperr.KindOf(err) != apperr.KindPermissionDenied {
		t.Fatalf("suspended profile write: %v", err)
	}
	token, asset := f.stagePublic(t, media.Uploader{ID: accountID})
	if _, err := f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: s.Version, LogoToken: token, UploaderID: accountID}, nil); apperr.KindOf(err) != apperr.KindPermissionDenied {
		t.Fatalf("suspended logo write: %v", err)
	}
	f.wantAsset(t, asset, "STAGED")
	if _, err := f.module.ActingStore(ctx, accountID, CapOrderFulfill); err != nil {
		t.Fatalf("suspended seller must still fulfil: %v", err)
	}

	pendingAccount, pending := f.open(t)
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		if _, err := f.identity.LockAccount(ctx, pendingAccount); err != nil {
			return err
		}
		return f.module.BeginDeletion(ctx, pending.StoreID)
	}))
	if _, err := f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: pending.StoreID, ExpectedVersion: pending.Version, Prize: ptr("金牌")}, nil); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("pending profile write: %v", err)
	}
	for _, c := range []Capability{CapProductManage, CapStorefrontWrite, CapMarketing, CapAccountClose} {
		if _, err := f.module.ActingStore(ctx, pendingAccount, c); apperr.KindOf(err) != apperr.KindFailedPrecondition {
			t.Fatalf("pending store got %s: %v", c, err)
		}
	}
	for _, c := range []Capability{CapOrderFulfill, CapOrderContract, CapAccountSelfRead, CapChatSend} {
		if _, err := f.module.ActingStore(ctx, pendingAccount, c); err != nil {
			t.Fatalf("pending store lost %s: %v", c, err)
		}
	}
	if _, err := sellerfixture.Close(ctx, f.db, f.module, pendingAccount); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("owner closes a pending store: %v", err)
	}
}

func TestUpdateProfileWithoutChangesIsANoOp(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.open(t)
	base := f.jobs.count(revalidate.Args{}.Kind())
	for _, in := range []UpdateProfileInput{{}, {StoreName: ptr(s.StoreName), Address: &postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"測試路一號"}}}} {
		in.StoreID, in.ExpectedVersion = s.StoreID, s.Version
		same, err := f.module.UpdateProfile(ctx, in, nil)
		must(t, err)
		if same.Version != s.Version {
			t.Fatalf("no-op bumped the version: %+v", same)
		}
	}
	if n := f.jobs.count(revalidate.Args{}.Kind()) - base; n != 0 {
		t.Fatalf("no-op enqueued %d revalidations", n)
	}
	if _, err := f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: s.Version + 1}, nil); apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("stale version: %v", err)
	}
}

func TestStoreImagesMustBePublicAssets(t *testing.T) {
	t.Parallel()
	f := setup(t)
	accountID, s := f.open(t)
	token, asset := f.stageSecure(t, media.Uploader{ID: accountID}, evidencePDF("logo"))
	_, err := f.module.UpdateProfile(context.Background(), UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: s.Version, LogoToken: token, UploaderID: accountID}, nil)
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindInvalidInput || len(ae.FieldViolations()) != 1 || ae.FieldViolations()[0].Field != "LogoToken" {
		t.Fatalf("機敏檔當 logo：%v", err)
	}
	f.wantAsset(t, asset, "STAGED")
	if got := f.storeAssets(t, s.StoreID); got.logo != nil {
		t.Fatalf("logo 寫入了：%+v", got)
	}
}

func TestImageFailureAfterConfirmRollsBackTheConfirm(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	token, asset := f.stagePublic(t, media.Uploader{ID: accountID})
	if _, err := f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: s.Version, Prize: ptr("金牌")}, nil); err != nil {
		t.Fatal(err)
	}
	f.resetJobs(t)
	if _, err := f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: s.Version, LogoToken: token, UploaderID: accountID}, nil); apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("err=%v", err)
	}
	if kinds := f.jobs.kinds(); len(kinds) != 0 || f.riverJobs(t) != 0 {
		t.Fatalf("失敗的寫入不該排入 job：%v river=%d", kinds, f.riverJobs(t))
	}
	f.wantAsset(t, asset, "STAGED")
	current, err := f.module.Store(ctx, s.StoreID)
	must(t, err)
	if current.LogoKey != nil {
		t.Fatalf("logo written: %+v", current)
	}
}

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }
