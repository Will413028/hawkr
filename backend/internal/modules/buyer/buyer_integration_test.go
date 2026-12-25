//go:build integration

package buyer_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	goimage "image"
	"image/png"
	"io"
	"log/slog"
	"reflect"
	"regexp"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	. "github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/platform/twaddr"
)

var pg *testdb.Server

func TestMain(module *testing.M) { testdb.Main(module, &pg) }

type queue struct {
	mu        sync.Mutex
	args      []river.JobArgs
	opts      []*river.InsertOpts
	fail      bool
	outsideOK bool
}

func (queue *queue) Enqueue(ctx context.Context, first river.JobArgs, opts *river.InsertOpts) error {
	if _, ok := db.TxFrom(ctx); !ok && !queue.outsideOK {
		return errors.New("enqueue outside transaction")
	}
	queue.mu.Lock()
	defer queue.mu.Unlock()
	if queue.fail {
		return errors.New("queue failed")
	}
	queue.args = append(queue.args, first)
	queue.opts = append(queue.opts, opts)
	return nil
}

type markDeletedFailer struct {
	*media.Module
	fail *atomic.Bool
}

func (m *markDeletedFailer) MarkDeleted(ctx context.Context, ids []uuid.UUID) error {
	if err := m.Module.MarkDeleted(ctx, ids); err != nil {
		return err
	}
	if m.fail.Load() {
		return errors.New("mark deleted failed after insert")
	}
	return nil
}

type fixture struct {
	database        *db.DB
	module          *Module
	bus             *events.Bus
	jobs            *queue
	failMarkDeleted atomic.Bool
	media           *media.Module
	now             time.Time
}

func setup(t *testing.T) *fixture {
	t.Helper()
	database := pg.NewDB(t, testdb.Migrations(migrate.Module{Name: "media", Dir: media.Migrations()}, migrate.Module{Name: "preservation", Dir: preservation.Migrations()}, migrate.Module{Name: "buyer", Dir: Migrations()}))
	fixture := &fixture{
		database: database,
		bus:      events.NewBus(),
		jobs:     &queue{},
		now:      time.Date(2026, 1, 31, 12, 0, 0, 0, time.UTC),
	}
	fixture.media = media.New(media.Deps{
		DB:      database,
		Jobs:    jobs.NewDiscard(),
		Store:   mediatest.NewMemoryStore().ObjectStore(),
		Keyring: testKeyring(t),
		NewID:   uuid.NewV7,
		Now:     func() time.Time { return fixture.now },
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	fixture.module = NewWithPorts(Ports{
		DB:             database,
		Events:         fixture.bus,
		Media:          &markDeletedFailer{Module: fixture.media, fail: &fixture.failMarkDeleted},
		SKUs:           foundSKUs{},
		Jobs:           fixture.jobs,
		Now:            func() time.Time { return fixture.now },
		NicknameNumber: func() int { return 42 },
		Logger:         slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	return fixture
}

func testKeyring(t *testing.T) *media.Keyring {
	t.Helper()
	ring, err := media.ParseKeyring("k1:" + base64.StdEncoding.EncodeToString(make([]byte, 32)))
	must(t, err)
	return ring
}

func pngBytes(t *testing.T) []byte {
	t.Helper()
	var body bytes.Buffer
	must(t, png.Encode(&body, goimage.NewNRGBA(goimage.Rect(0, 0, 4, 4))))
	return body.Bytes()
}

func stageAvatar(t *testing.T, fixture *fixture, accountID int64) (string, uuid.UUID) {
	t.Helper()
	put, err := fixture.media.PutPublic(context.Background(), media.Uploader{ID: accountID}, bytes.NewReader(pngBytes(t)))
	must(t, err)
	var assetID uuid.UUID
	must(t, fixture.database.Conn(context.Background()).QueryRow(context.Background(),
		"SELECT asset_id FROM media.staged_uploads WHERE token_hash = sha256($1::bytea)", put.Token).Scan(&assetID))
	return put.Token, assetID
}

func assetState(t *testing.T, fixture *fixture, assetID uuid.UUID) string {
	t.Helper()
	st, err := media.AssetStateOf(context.Background(), fixture.database, assetID)
	must(t, err)
	return string(st)
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func profile(t *testing.T, fixture *fixture, id int64) Profile {
	t.Helper()
	must(t, fixture.module.OnAccountCreated(context.Background(), identity.AccountCreated{AccountID: id, Name: "測試買家"}))
	buyer, err := fixture.module.Profile(context.Background(), id)
	must(t, err)
	return buyer
}

func count(t *testing.T, fixture *fixture, query string, args ...any) int64 {
	t.Helper()
	var total int64
	must(t, fixture.database.Conn(context.Background()).QueryRow(context.Background(), query, args...).Scan(&total))
	return total
}

func release(t *testing.T, fixture *fixture, buyer Profile) {
	t.Helper()
	ctx := context.Background()
	must(t, fixture.database.InTx(ctx, func(ctx context.Context) error {
		return fixture.module.OnAccountErasable(ctx, identity.AccountErasable{AccountID: buyer.AccountID, ErasableAt: fixture.now})
	}))
}

func erase(t *testing.T, fixture *fixture, buyer Profile) {
	t.Helper()
	release(t, fixture, buyer)
	must(t, fixture.module.EraseBuyer(context.Background(), buyer.BuyerID))
}

func addressInput(buyerID int64) AddressInput {
	return AddressInput{
		BuyerID:       buyerID,
		ReceiverName:  "測試收件人",
		ReceiverPhone: "+886912345678",
		Postal:        postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"測試路一號"}},
	}
}

func TestAccountCreatedCreatesTheOnlyBuyer(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	must(t, fixture.module.OnAccountCreated(ctx, identity.AccountCreated{AccountID: 101, Name: "最初暱稱"}))
	buyer, err := fixture.module.Profile(ctx, 101)
	must(t, err)
	if buyer.DisplayName != "最初暱稱" || buyer.Status != Active {
		t.Fatalf("buyer=%+v", buyer)
	}
	if buyer.BuyerID == 101 {
		t.Fatalf("buyer_id reused account_id: %+v", buyer)
	}
	if err := fixture.module.OnAccountCreated(ctx, identity.AccountCreated{AccountID: 101, Name: "不可覆寫"}); err == nil {
		t.Fatal("second buyer for the same account was accepted")
	}
	must(t, fixture.module.CloseForDeletion(ctx, buyer.BuyerID))
	if err := fixture.module.OnAccountCreated(ctx, identity.AccountCreated{AccountID: 101, Name: "重新註冊"}); err == nil {
		t.Fatal("closed account got a new buyer")
	}
	if n := count(t, fixture, "SELECT count(*) FROM buyer.buyers WHERE account_id=101"); n != 1 {
		t.Fatalf("buyers for account=%d", n)
	}
	if _, err := fixture.module.CurrentBuyerID(ctx, 101); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("current buyer after close err=%v", err)
	}
	ds, err := fixture.module.BatchDisplay(ctx, []int64{buyer.BuyerID})
	must(t, err)
	if len(ds) != 1 || ds[0].DisplayName != nil || ds[0].Avatar != nil || ds[0].AvatarAssetID != nil || !ds[0].Deleted {
		t.Fatal(ds)
	}
}

func TestIdempotentEvents(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	buyer := profile(t, fixture, 1)
	added, removed, followed := 0, 0, 0
	seen := map[uuid.UUID]bool{}
	check := func(ctx context.Context, id uuid.UUID) error {
		if _, ok := db.TxFrom(ctx); !ok {
			return errors.New("event outside transaction")
		}
		if seen[id] {
			return errors.New("duplicate event ID")
		}
		seen[id] = true
		return nil
	}
	events.Subscribe(fixture.bus, func(ctx context.Context, event FavoriteAdded) error {
		added++
		return check(ctx, event.EventID)
	})
	events.Subscribe(fixture.bus, func(ctx context.Context, event FavoriteRemoved) error {
		removed++
		return check(ctx, event.EventID)
	})
	events.Subscribe(fixture.bus, func(ctx context.Context, event SellerFollowed) error {
		followed++
		return check(ctx, event.EventID)
	})
	for range 2 {
		must(t, fixture.module.AddFavorite(ctx, buyer.BuyerID, pid(11)))
		must(t, fixture.module.Follow(ctx, buyer.BuyerID, 21))
	}
	for range 2 {
		must(t, fixture.module.RemoveFavorite(ctx, buyer.BuyerID, pid(11)))
	}
	if added != 1 || removed != 1 || followed != 1 {
		t.Fatalf("added=%d removed=%d followed=%d; duplicates must not publish", added, removed, followed)
	}
}

func TestDeletionLifecycle(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	buyer := profile(t, fixture, 7)
	_, err := fixture.module.AddAddress(ctx, addressInput(buyer.BuyerID))
	must(t, err)
	for _, id := range []int64{11, 12} {
		must(t, fixture.module.AddFavorite(ctx, buyer.BuyerID, pid(id)))
	}
	must(t, fixture.module.Follow(ctx, buyer.BuyerID, 21))
	must(t, fixture.module.RecordVisit(ctx, buyer.BuyerID, pid(11)))
	must(t, fixture.module.SubscribeRestock(ctx, buyer.BuyerID, pid(11), skuOf(11)))
	removed := map[uuid.UUID]bool{}
	deleted := 0
	events.Subscribe(fixture.bus, func(_ context.Context, event FavoriteRemoved) error {
		removed[event.ProductID] = true
		return nil
	})
	events.Subscribe(fixture.bus, func(_ context.Context, _ BuyerDeleted) error {
		deleted++
		return nil
	})
	must(t, fixture.module.BeginDeletion(ctx, buyer.BuyerID))
	buyer, err = fixture.module.Profile(ctx, 7)
	must(t, err)
	if buyer.Status != PendingDeletion || deleted != 0 {
		t.Fatal("pending closed the stint")
	}
	must(t, fixture.module.BeginDeletion(ctx, buyer.BuyerID))
	for _, fn := range []func() error{func() error { return fixture.module.AddFavorite(ctx, buyer.BuyerID, pid(13)) }, func() error { return fixture.module.Follow(ctx, buyer.BuyerID, 22) }} {
		if err = fn(); apperr.KindOf(err) != apperr.KindFailedPrecondition {
			t.Fatal(err)
		}
	}
	must(t, fixture.module.CloseForDeletion(ctx, buyer.BuyerID))
	must(t, fixture.module.CloseForDeletion(ctx, buyer.BuyerID))
	if deleted != 1 || len(removed) != 2 || !removed[pid(11)] || !removed[pid(12)] {
		t.Fatalf("deleted=%d favorite events=%v", deleted, removed)
	}
	for _, table := range []string{"shipping_addresses", "favorites", "seller_subscriptions", "visit_history"} {
		if count(t, fixture, "SELECT count(*) FROM buyer."+table+" WHERE buyer_id=$1", buyer.BuyerID) == 0 {
			t.Fatal("closing must keep the data until the account is erasable", table)
		}
	}
	erase(t, fixture, buyer)
	if len(removed) != 2 {
		t.Fatal("erasing republished favorite removals", removed)
	}
	for _, table := range []string{"shipping_addresses", "favorites", "seller_subscriptions", "visit_history"} {
		if count(t, fixture, "SELECT count(*) FROM buyer."+table+" WHERE buyer_id=$1", buyer.BuyerID) != 0 {
			t.Fatal("not cleared", table)
		}
	}
	if count(t, fixture, "SELECT count(*) FROM buyer.restock_subscriptions WHERE buyer_id=$1", buyer.BuyerID) != 0 {
		t.Fatal("restock active after close")
	}
	for _, args := range fixture.jobs.args {
		if args.Kind() != "buyer.erase" {
			t.Fatalf("沒有頭像的買家只排清除 job：%v", fixture.jobs.args)
		}
	}
	secondBuyer := profile(t, fixture, 8)
	must(t, fixture.module.CloseForDeletion(ctx, secondBuyer.BuyerID))
	if count(t, fixture, "SELECT count(*) FROM buyer.buyers WHERE buyer_id=$1 AND status='CLOSED'", secondBuyer.BuyerID) != 1 {
		t.Fatal("no-orders did not close")
	}
}

func TestAddressCap(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	buyer := profile(t, fixture, 1)
	var last Address
	for range MaxAddresses {
		address, err := fixture.module.AddAddress(ctx, addressInput(buyer.BuyerID))
		must(t, err)
		last = address
	}
	_, err := fixture.module.AddAddress(ctx, addressInput(buyer.BuyerID))
	if apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("address %d: err=%v, want failed precondition", MaxAddresses+1, err)
	}
	if n := count(t, fixture, "SELECT count(*) FROM buyer.shipping_addresses WHERE buyer_id=$1", buyer.BuyerID); n != MaxAddresses {
		t.Fatalf("addresses=%d", n)
	}
	page, err := fixture.module.PageAddresses(ctx, AddressListInput{BuyerID: buyer.BuyerID})
	must(t, err)
	if len(page.Items) != MaxAddresses || page.Next != nil {
		t.Fatalf("default page: items=%d next=%v", len(page.Items), page.Next)
	}
	must(t, fixture.module.DeleteAddress(ctx, buyer.BuyerID, last.AddressID, last.Version))
	_, err = fixture.module.AddAddress(ctx, addressInput(buyer.BuyerID))
	must(t, err)
}

func TestDefaultAddressFollowsTheDefaultFlag(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	buyer := profile(t, fixture, 1)
	if _, ok, err := fixture.module.DefaultAddress(ctx, buyer.BuyerID); err != nil || ok {
		t.Fatalf("without addresses: ok=%v err=%v; want no default", ok, err)
	}
	first, err := fixture.module.AddAddress(ctx, addressInput(buyer.BuyerID))
	must(t, err)
	got, ok, err := fixture.module.DefaultAddress(ctx, buyer.BuyerID)
	if err != nil || !ok || got.AddressID != first.AddressID {
		t.Fatalf("first address: got=%+v ok=%v err=%v; want it as the default", got, ok, err)
	}
	other := addressInput(buyer.BuyerID)
	other.Postal.Locality = "63000040"
	other.IsDefault = true
	second, err := fixture.module.AddAddress(ctx, other)
	must(t, err)
	got, ok, err = fixture.module.DefaultAddress(ctx, buyer.BuyerID)
	if err != nil || !ok || got.AddressID != second.AddressID || got.Postal.Locality != "63000040" {
		t.Fatalf("after switching: got=%+v ok=%v err=%v; want the second address", got, ok, err)
	}
	if _, ok, err := fixture.module.DefaultAddress(ctx, buyer.BuyerID+1000); err != nil || ok {
		t.Fatalf("other buyer: ok=%v err=%v; want no default", ok, err)
	}
}

func TestAddAddressStoresTheNormalizedPostalAddress(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	buyer := profile(t, fixture, 1)
	input := addressInput(buyer.BuyerID)
	input.Postal.PostalCode = "999"
	input.Postal.Lines = []string{" 測試路一號 ", "五樓"}
	added, err := fixture.module.AddAddress(ctx, input)
	must(t, err)
	town, ok := twaddr.TownByCode("63000050")
	if !ok {
		t.Fatal("fixture town missing")
	}
	want := postaladdr.Address{RegionCode: "TW", PostalCode: town.PostalCode, AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"測試路一號", "五樓"}}
	got, err := fixture.module.GetAddress(ctx, buyer.BuyerID, added.AddressID)
	must(t, err)
	if !reflect.DeepEqual(got.Postal, want) || !reflect.DeepEqual(added.Postal, want) {
		t.Fatalf("stored %+v, returned %+v, want %+v", got.Postal, added.Postal, want)
	}
	var postalCode string
	var line2 *string
	row := fixture.database.Conn(ctx).QueryRow(ctx, "SELECT postal_code, address_line2 FROM buyer.shipping_addresses WHERE address_id=$1", added.AddressID)
	must(t, row.Scan(&postalCode, &line2))
	if postalCode != town.PostalCode || line2 == nil || *line2 != "五樓" {
		t.Fatalf("columns postal_code=%q address_line2=%v", postalCode, line2)
	}
}

func TestAddAddressRejectsInvalidPostalAddressesWithoutWriting(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	buyer := profile(t, fixture, 1)
	for name, mutate := range map[string]func(*postaladdr.Address){
		"no locality":    func(a *postaladdr.Address) { a.Locality = "" },
		"no lines":       func(a *postaladdr.Address) { a.Lines = nil },
		"three lines":    func(a *postaladdr.Address) { a.Lines = []string{"a", "b", "c"} },
		"other region":   func(a *postaladdr.Address) { a.RegionCode = "JP" },
		"county differs": func(a *postaladdr.Address) { a.AdministrativeArea = "65000" },
	} {
		input := addressInput(buyer.BuyerID)
		mutate(&input.Postal)
		if _, err := fixture.module.AddAddress(ctx, input); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s: err=%v", name, err)
		}
	}
	if n := count(t, fixture, "SELECT count(*) FROM buyer.shipping_addresses WHERE buyer_id=$1", buyer.BuyerID); n != 0 {
		t.Fatalf("addresses=%d", n)
	}
}

func TestShippingAddressTableChecksTheTaiwanShape(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	buyer := profile(t, fixture, 1)
	const insert = `INSERT INTO buyer.shipping_addresses (buyer_id, receiver_name, receiver_phone, region_code, postal_code, administrative_area, locality, address_line1, address_line2, is_default, created_at, updated_at)
		VALUES ($1, 'n', '0912345678', $2, $3, $4, $5, $6, $7, false, now(), now())`
	for name, args := range map[string][]any{
		"locality outside the county":  {"TW", "110", "65000", "63000050", "路", nil},
		"postal code not three digits": {"TW", "11", "63000", "63000050", "路", nil},
		"county not five digits":       {"TW", "110", "6300", "63000050", "路", nil},
		"locality not eight digits":    {"TW", "110", "63000", "6300005", "路", nil},
		"lowercase region":             {"tw", "110", "63000", "63000050", "路", nil},
		"empty line":                   {"TW", "110", "63000", "63000050", "", nil},
		"empty second line":            {"TW", "110", "63000", "63000050", "路", ""},
	} {
		_, err := fixture.database.Conn(ctx).Exec(ctx, insert, append([]any{buyer.BuyerID}, args...)...)
		if err == nil {
			t.Errorf("%s: inserted", name)
		}
	}
	_, err := fixture.database.Conn(ctx).Exec(ctx, insert, buyer.BuyerID, "TW", "110", "63000", "63000050", "路", nil)
	must(t, err)
	_, err = fixture.database.Conn(ctx).Exec(ctx, insert, buyer.BuyerID, "JP", "", "Tokyo", "Chiyoda", "1-1", "2F")
	must(t, err)
}

func TestAddressDefaultsAndOwnership(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	buyer := profile(t, fixture, 1)
	other := profile(t, fixture, 2)
	first, err := fixture.module.AddAddress(ctx, addressInput(buyer.BuyerID))
	must(t, err)
	if !first.IsDefault || first.ReceiverPhone != "0912345678" {
		t.Fatal(first)
	}
	fixture.now = fixture.now.Add(time.Minute)
	second, err := fixture.module.AddAddress(ctx, addressInput(buyer.BuyerID))
	must(t, err)
	fixture.now = fixture.now.Add(time.Minute)
	constraint, err := fixture.module.AddAddress(ctx, addressInput(buyer.BuyerID))
	must(t, err)
	input := addressInput(buyer.BuyerID)
	input.AddressID = first.AddressID
	input.ExpectedVersion = first.Version
	input.IsDefault = false
	first, err = fixture.module.UpdateAddress(ctx, input)
	must(t, err)
	if !first.IsDefault {
		t.Fatal("unset sole default")
	}
	_, err = fixture.module.GetAddress(ctx, other.BuyerID, first.AddressID)
	if apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatal(err)
	}
	input.BuyerID = other.BuyerID
	input.ExpectedVersion = first.Version
	_, err = fixture.module.UpdateAddress(ctx, input)
	if apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatal(err)
	}
	if err = fixture.module.DeleteAddress(ctx, other.BuyerID, first.AddressID, 0); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatal(err)
	}
	_, err = fixture.database.Conn(ctx).Exec(ctx, "UPDATE buyer.shipping_addresses SET is_default=true WHERE address_id=$1", second.AddressID)
	if err == nil {
		t.Fatal("DB accepted two default addresses")
	}
	must(t, fixture.module.DeleteAddress(ctx, buyer.BuyerID, first.AddressID, 0))
	constraint, err = fixture.module.GetAddress(ctx, buyer.BuyerID, constraint.AddressID)
	must(t, err)
	if !constraint.IsDefault {
		t.Fatal("newest remaining not promoted")
	}
	must(t, fixture.module.DeleteAddress(ctx, buyer.BuyerID, constraint.AddressID, 0))
	second, err = fixture.module.GetAddress(ctx, buyer.BuyerID, second.AddressID)
	must(t, err)
	if !second.IsDefault {
		t.Fatal("last remaining not promoted")
	}
}

func TestPIICleanupStintsAndBacklog(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	old := profile(t, fixture, 1)
	phone, city, job := "0912345678", "臺北市", "測試職業"
	gender := Male
	birth := fixture.now.AddDate(-20, 0, 0)
	_, err := fixture.module.UpdateProfile(ctx, UpdateProfileInput{
		BuyerID:         old.BuyerID,
		ExpectedVersion: old.Version,
		DisplayName:     ptr("待清理個資"),
		Phone:           &phone,
		Gender:          &gender,
		BirthDate:       &birth,
		City:            &city,
		Job:             &job,
	})
	must(t, err)
	must(t, fixture.module.CloseForDeletion(ctx, old.BuyerID))
	release(t, fixture, old)
	fresh := profile(t, fixture, 200)
	for index := int64(2); index <= 102; index++ {
		closed := profile(t, fixture, index)
		must(t, fixture.module.CloseForDeletion(ctx, closed.BuyerID))
		release(t, fixture, closed)
	}
	must(t, fixture.module.CleanupPII(ctx))
	if count(t, fixture, "SELECT count(*) FROM buyer.buyers WHERE status='CLOSED' AND pii_cleared_at IS NOT NULL") != 102 {
		t.Fatal("cleanup left backlog beyond first batch")
	}
	if count(t, fixture, "SELECT count(*) FROM buyer.buyers WHERE buyer_id=$1 AND display_name IS NULL AND pii_cleared_at IS NOT NULL", old.BuyerID) != 1 {
		t.Fatal("old stint not cleared")
	}
	if count(t, fixture, "SELECT count(*) FROM buyer.buyers WHERE buyer_id=$1 AND phone IS NULL AND gender IS NULL AND avatar IS NULL AND birth_date IS NULL AND city IS NULL AND job IS NULL", old.BuyerID) != 1 {
		t.Fatal("closed stint PII remains")
	}
	buyer, err := fixture.module.Profile(ctx, 200)
	must(t, err)
	if buyer.BuyerID != fresh.BuyerID || buyer.DisplayName != "測試買家" || buyer.PIIClearedAt != nil {
		t.Fatalf("cleanup crossed stint boundary: %+v", buyer)
	}
	total := len(fixture.jobs.args)
	must(t, fixture.module.CleanupPII(ctx))
	if len(fixture.jobs.args) != total {
		t.Fatal("cleanup repeated completed work")
	}
}

func TestRestockFanOutNotifiesOnce(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	first := profile(t, fixture, 1)
	second := profile(t, fixture, 2)
	targeted := map[int64]int{}
	events.Subscribe(fixture.bus, func(_ context.Context, event RestockTargeted) error {
		targeted[event.BuyerID]++
		return nil
	})
	for _, id := range []int64{first.BuyerID, first.BuyerID, second.BuyerID} {
		must(t, fixture.module.SubscribeRestock(ctx, id, pid(11), skuOf(11)))
	}
	{
		_, _, err := fixture.module.FanOut(ctx, FanOutInput{ProductID: pid(11), SKUID: skuOf(11), Limit: 100, OccurredAt: fixture.now})
		must(t, err)
	}
	{
		_, _, err := fixture.module.FanOut(ctx, FanOutInput{ProductID: pid(11), SKUID: skuOf(11), Limit: 100, OccurredAt: fixture.now})
		must(t, err)
	}
	if targeted[first.BuyerID] != 1 || targeted[second.BuyerID] != 1 {
		t.Fatal(targeted)
	}
	checks, err := fixture.module.BatchCheckRestock(ctx, first.BuyerID, []uuid.UUID{pid(11)})
	must(t, err)
	if checks[pid(11)] {
		t.Fatal("notified still active")
	}
}

func TestEntitlementIsFreePlanWithRollingPeriod(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	buyer := profile(t, fixture, 1)
	first, err := fixture.module.Entitlement(ctx, buyer.BuyerID)
	must(t, err)
	if first.PlanCode != "free" || !first.PeriodStart.Equal(buyer.CreatedAt) {
		t.Fatal(first)
	}
	fixture.now = fixture.now.AddDate(0, 0, 31)
	ent, err := fixture.module.Entitlement(ctx, buyer.BuyerID)
	must(t, err)
	if ent.PlanCode != "free" || ent.PeriodStart.Day() != 28 {
		t.Fatal(ent)
	}
}

func TestEventFailuresRollBack(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	buyer := profile(t, fixture, 1)
	events.Subscribe(fixture.bus, func(context.Context, FavoriteAdded) error { return errors.New("reject event") })
	if err := fixture.module.AddFavorite(ctx, buyer.BuyerID, pid(1)); err == nil {
		t.Fatal("event rejection lost")
	}
	if count(t, fixture, "SELECT count(*) FROM buyer.favorites") != 0 {
		t.Fatal("favorite survived event failure")
	}
	events.Subscribe(fixture.bus, func(context.Context, BuyerDeleted) error { return errors.New("reject close event") })
	if err := fixture.module.CloseForDeletion(ctx, buyer.BuyerID); err == nil {
		t.Fatal("close event rejection lost")
	}
	buyer, err := fixture.module.Profile(ctx, 1)
	must(t, err)
	if buyer.Status != Active {
		t.Fatal("close survived event failure")
	}
}

func TestRestockFanOutIsPerSKU(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	first := profile(t, fixture, 1)
	second := profile(t, fixture, 2)
	var got []RestockTargeted
	events.Subscribe(fixture.bus, func(_ context.Context, event RestockTargeted) error {
		got = append(got, event)
		return nil
	})
	must(t, fixture.module.SubscribeRestock(ctx, first.BuyerID, pid(11), skuOf(1)))
	must(t, fixture.module.SubscribeRestock(ctx, second.BuyerID, pid(11), skuOf(2)))
	must(t, fixture.module.SubscribeRestock(ctx, first.BuyerID, pid(11), skuOf(2)))
	must(t, fixture.module.SubscribeRestock(ctx, first.BuyerID, pid(11), skuOf(1)))
	if n := count(t, fixture, "SELECT count(*) FROM buyer.restock_subscriptions"); n != 3 {
		t.Fatalf("subscriptions=%d, want 3 (一個買家一個 SKU 一列)", n)
	}
	_, more, err := fixture.module.FanOut(ctx, FanOutInput{ProductID: pid(11), SKUID: skuOf(1), Limit: 100, ProductName: "蘋果", ImageKey: "public/apple", OccurredAt: fixture.now})
	must(t, err)
	if more || len(got) != 1 || got[0].BuyerID != first.BuyerID || got[0].SKUID != skuOf(1) || got[0].ProductID != pid(11) || got[0].ProductName != "蘋果" {
		t.Fatalf("more=%v events=%+v, want only the first buyer for SKU 1", more, got)
	}
	if n := count(t, fixture, "SELECT count(*) FROM buyer.restock_subscriptions WHERE sku_id=$1", skuOf(2)); n != 2 {
		t.Fatalf("other SKU subscriptions=%d, want 2 untouched", n)
	}
	if n := count(t, fixture, "SELECT count(*) FROM buyer.restock_subscriptions WHERE sku_id=$1", skuOf(1)); n != 0 {
		t.Fatalf("notified SKU subscriptions=%d, want 0 (一次性)", n)
	}
	checks, err := fixture.module.BatchCheckRestock(ctx, first.BuyerID, []uuid.UUID{pid(11), pid(12)})
	must(t, err)
	if !checks[pid(11)] || checks[pid(12)] {
		t.Fatalf("product-level check=%v, want product 11 still subscribed via SKU 2", checks)
	}
}

func TestRestockSubscribedSKUsPagesDistinctSKUsInOrder(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	first := profile(t, fixture, 1)
	second := profile(t, fixture, 2)
	for _, buyer := range []int64{first.BuyerID, second.BuyerID} {
		must(t, fixture.module.SubscribeRestock(ctx, buyer, pid(11), skuOf(1)))
		must(t, fixture.module.SubscribeRestock(ctx, buyer, pid(11), skuOf(2)))
	}
	want := []uuid.UUID{skuOf(1), skuOf(2)}
	slices.SortFunc(want, uuid.UUID.Compare)
	page, err := fixture.module.RestockSubscribedSKUs(ctx, uuid.Nil(), 1)
	must(t, err)
	next, err := fixture.module.RestockSubscribedSKUs(ctx, want[0], 100)
	must(t, err)
	if !slices.Equal(page, want[:1]) || !slices.Equal(next, want[1:]) {
		t.Fatalf("pages=%v %v, want %v", page, next, want)
	}
}

func TestPurgeRestockSKUs(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	first := profile(t, fixture, 1)
	second := profile(t, fixture, 2)
	for _, buyer := range []int64{first.BuyerID, second.BuyerID} {
		must(t, fixture.module.SubscribeRestock(ctx, buyer, pid(11), skuOf(1)))
		must(t, fixture.module.SubscribeRestock(ctx, buyer, pid(11), skuOf(2)))
		must(t, fixture.module.SubscribeRestock(ctx, buyer, pid(12), skuOf(3)))
	}
	for range 2 {
		must(t, fixture.module.PurgeRestockSKUs(ctx, []uuid.UUID{skuOf(1), skuOf(3), skuOf(99)}))
	}
	must(t, fixture.module.PurgeRestockSKUs(ctx, nil))
	if n := count(t, fixture, "SELECT count(*) FROM buyer.restock_subscriptions"); n != 2 {
		t.Fatalf("subscriptions=%d, want only SKU 2 of the two buyers", n)
	}
	if n := count(t, fixture, "SELECT count(*) FROM buyer.restock_subscriptions WHERE sku_id=$1", skuOf(2)); n != 2 {
		t.Fatalf("SKU 2 subscriptions=%d, want 2", n)
	}
}

func TestVisitsRoundTripUUIDProductIDs(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	buyer := profile(t, fixture, 1)
	products := []uuid.UUID{uuid.NewV7(), uuid.NewV7()}
	for _, id := range []uuid.UUID{products[0], products[1], products[0]} {
		must(t, fixture.module.RecordVisit(ctx, buyer.BuyerID, id))
	}
	page, err := fixture.module.ListVisits(ctx, ProductListInput{BuyerID: buyer.BuyerID})
	must(t, err)
	seen := map[uuid.UUID]bool{}
	for _, item := range page.Items {
		seen[item.ID] = true
	}
	if len(page.Items) != 2 || !seen[products[0]] || !seen[products[1]] {
		t.Fatalf("visits=%+v, want both products once", page.Items)
	}
}

func TestSchemaConstraints(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	buyer := profile(t, fixture, 1)
	_, err := fixture.module.AddAddress(ctx, addressInput(buyer.BuyerID))
	must(t, err)
	for _, sql := range []string{"UPDATE buyer.buyers SET gender='invalid' WHERE buyer_id=$1", "UPDATE buyer.buyers SET status='invalid' WHERE buyer_id=$1", "UPDATE buyer.buyers SET display_name='' WHERE buyer_id=$1", "UPDATE buyer.buyers SET display_name=repeat('名',101) WHERE buyer_id=$1", "UPDATE buyer.buyers SET display_name=NULL WHERE buyer_id=$1", "UPDATE buyer.buyers SET pii_cleared_at=now() WHERE buyer_id=$1"} {
		if _, err = fixture.database.Conn(ctx).Exec(ctx, sql, buyer.BuyerID); err == nil {
			t.Fatal("DB accepted invalid enum/invariant", sql)
		}
	}
	must(t, fixture.module.SubscribeRestock(ctx, buyer.BuyerID, pid(11), skuOf(11)))
	if _, err = fixture.database.Conn(ctx).Exec(ctx, "UPDATE buyer.restock_subscriptions SET status='bad' WHERE buyer_id=$1", buyer.BuyerID); err == nil {
		t.Fatal("invalid restock status")
	}
}

func TestKeysetPaginationAndVisits(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	buyer := profile(t, fixture, 1)
	views := 0
	events.Subscribe(fixture.bus, func(context.Context, ProductViewed) error {
		views++
		return nil
	})
	for _, id := range []int64{1, 2, 3} {
		must(t, fixture.module.AddFavorite(ctx, buyer.BuyerID, pid(id)))
		must(t, fixture.module.RecordVisit(ctx, buyer.BuyerID, pid(id)))
	}
	must(t, fixture.module.RecordVisit(ctx, buyer.BuyerID, pid(1)))
	if views != 4 {
		t.Fatal(views)
	}
	page, err := fixture.module.ListFavorites(ctx, ProductListInput{BuyerID: buyer.BuyerID, PageSize: 2})
	must(t, err)
	if len(page.Items) != 2 || page.Items[0].ID != pid(3) || page.Next == nil {
		t.Fatal(page)
	}
	page, err = fixture.module.ListFavorites(ctx, ProductListInput{BuyerID: buyer.BuyerID, PageSize: 2, After: page.Next})
	must(t, err)
	if len(page.Items) != 1 || page.Items[0].ID != pid(1) || page.Next != nil {
		t.Fatal(page)
	}
	must(t, fixture.module.ClearVisits(ctx, buyer.BuyerID))
	visits, err := fixture.module.ListVisits(ctx, ProductListInput{BuyerID: buyer.BuyerID})
	must(t, err)
	if len(visits.Items) != 0 {
		t.Fatal(visits)
	}
}

func pid(n int64) uuid.UUID {
	var id uuid.UUID
	binary.BigEndian.PutUint64(id[8:], uint64(n))
	id[0] = 0x01
	return id
}

func skuOf(n int64) uuid.UUID { return pid(1000 + n) }

func stringsOf[T ~string](values []T) []string {
	out := make([]string, len(values))
	for index, value := range values {
		out[index] = string(value)
	}
	return out
}

func TestEnumChecksMatchGo(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	for _, tt := range []struct {
		table, name string
		values      []string
	}{
		{"buyers", "buyers_status_check", stringsOf(StatusValues())},
		{"buyers", "buyers_gender_check", stringsOf(GenderValues())},
	} {
		for _, value := range tt.values {
			if !regexp.MustCompile(`^[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)*$`).MatchString(value) {
				t.Fatalf("%s: stored code %q is not UPPER_SNAKE", tt.name, value)
			}
		}
		var def string
		must(t, fixture.database.Conn(ctx).QueryRow(ctx, "SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid=$1::regclass AND conname=$2", "buyer."+tt.table, tt.name).Scan(&def))
		matches := regexp.MustCompile(`'([^']+)'`).FindAllStringSubmatch(def, -1)
		actual := make([]string, 0, len(matches))
		for _, module := range matches {
			actual = append(actual, module[1])
		}
		slices.Sort(actual)
		slices.Sort(tt.values)
		if !slices.Equal(actual, tt.values) {
			t.Fatalf("%s: DB=%v Go=%v", tt.name, actual, tt.values)
		}
	}
}

func ptr[T any](value T) *T { return &value }

type foundSKUs struct{}

func (foundSKUs) LockForSubscription(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return true, nil
}

func TestPurgeRestockSKUsKeepsSubscriptionsOfHeldBuyers(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	held, free := profile(t, fixture, 1), profile(t, fixture, 2)
	for _, p := range []Profile{held, free} {
		must(t, fixture.module.SubscribeRestock(ctx, p.BuyerID, pid(10), skuOf(10)))
	}
	lift := holdAccount(t, fixture, held.AccountID)

	must(t, fixture.module.PurgeRestockSKUs(ctx, []uuid.UUID{skuOf(10)}))

	const subscriptions = "SELECT count(*) FROM buyer.restock_subscriptions WHERE buyer_id=$1"
	if count(t, fixture, subscriptions, held.BuyerID) != 1 || count(t, fixture, subscriptions, free.BuyerID) != 0 {
		t.Fatal("只能刪沒有依法保留的買家的訂閱")
	}
	lift()
	must(t, fixture.module.PurgeRestockSKUs(ctx, []uuid.UUID{skuOf(10)}))
	if count(t, fixture, subscriptions, held.BuyerID) != 0 {
		t.Fatal("保留解除後重跑要刪掉")
	}
}
