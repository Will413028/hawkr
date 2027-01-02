//go:build integration

package im_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	goimage "image"
	"image/png"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/seal/sealtest"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type queue struct {
	mu   sync.Mutex
	args []river.JobArgs
}

func (q *queue) Enqueue(ctx context.Context, args river.JobArgs, _ *river.InsertOpts) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("enqueue outside transaction")
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.args = append(q.args, args)
	return nil
}

func (q *queue) count(kind string) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	n := 0
	for _, a := range q.args {
		if a.Kind() == kind {
			n++
		}
	}
	return n
}

func (q *queue) reset() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.args = nil
}

type orders struct {
	mu    sync.Mutex
	open  bool
	err   error
	calls int
	inTx  bool

	paid      bool
	paidCalls int
}

func (o *orders) PaidOrderBetween(ctx context.Context, _ ids.BuyerID, _ ids.StoreID) (bool, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.paidCalls++
	if _, ok := db.TxFrom(ctx); ok {
		o.inTx = true
	}
	return o.paid, o.err
}

func (o *orders) OpenOrderBetween(ctx context.Context, _ ids.BuyerID, _ ids.StoreID) (bool, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.calls++
	if _, ok := db.TxFrom(ctx); ok {
		o.inTx = true
	}
	return o.open, o.err
}

type buyers struct {
	mu       sync.Mutex
	accounts map[ids.BuyerID]ids.AccountID
	blocking bool
	blockErr error
	owner    *buyer.Module
}

func seedBuyers(t *testing.T, d *db.DB, buyerIDs []ids.BuyerID) {
	t.Helper()
	ctx := context.Background()
	accountIDs := make([]ids.AccountID, len(buyerIDs))
	for i, id := range buyerIDs {
		accountIDs[i] = idfixture.Account(idfixture.Number(id.UUID()) + 1000)
	}
	if _, err := d.Pool().Exec(ctx, `INSERT INTO buyer.buyers (buyer_id, account_id, display_name, created_at, updated_at)
		SELECT g.buyer_id, g.account_id, 'b', now(), now() FROM unnest($1::uuid[], $2::uuid[]) AS g(buyer_id, account_id)`, buyerIDs, accountIDs); err != nil {
		t.Fatal(err)
	}
}

func (b *buyers) RequireNotClosed(ctx context.Context, id ids.BuyerID) error {
	return b.owner.RequireNotClosed(ctx, id)
}

func (b *buyers) RequireUnrestricted(ctx context.Context, id ids.BuyerID) error {
	return b.owner.RequireUnrestricted(ctx, id)
}

func (b *buyers) AccountIDByBuyerID(_ context.Context, id ids.BuyerID) (ids.AccountID, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if a, ok := b.accounts[id]; ok {
		return a, nil
	}
	return idfixture.Account(idfixture.Number(idfixture.Offset(id.UUID(), int64(1000)))), nil
}

func (b *buyers) ProfileByBuyerID(context.Context, ids.BuyerID) (buyer.Profile, error) {
	return buyer.Profile{}, nil
}

func (b *buyers) IsBlockingStore(context.Context, ids.BuyerID, ids.StoreID) (bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.blocking, b.blockErr
}

type stores struct {
	mu         sync.Mutex
	owner      *seller.Module
	byID       map[ids.StoreID]seller.Store
	err        error
	block      bool
	blockErr   error
	afterCheck func()
}

func (s *stores) Store(ctx context.Context, id ids.StoreID) (seller.Store, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return seller.Store{}, s.err
	}
	if st, ok := s.byID[id]; ok {
		return st, nil
	}
	return s.owner.Store(ctx, id)
}

func (s *stores) RequireNotRetired(ctx context.Context, id ids.StoreID) error {
	err := s.owner.RequireNotRetired(ctx, id)
	if err == nil && s.afterCheck != nil {
		s.afterCheck()
	}
	return err
}

func (s *stores) StoreBlocksBuyer(context.Context, ids.StoreID, ids.BuyerID) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.block, s.blockErr
}

func (s *stores) StoresBlockingBuyer(_ context.Context, _ ids.BuyerID, storeIDs []ids.StoreID) (map[ids.StoreID]bool, error) {
	return s.blockedAll(storeIDs)
}

func (s *stores) BuyersBlockedByStore(_ context.Context, _ ids.StoreID, buyerIDs []ids.BuyerID) (map[ids.BuyerID]bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[ids.BuyerID]bool{}
	if s.block {
		for _, id := range buyerIDs {
			out[id] = true
		}
	}
	return out, s.blockErr
}

func (s *stores) blockedAll(storeIDs []ids.StoreID) (map[ids.StoreID]bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[ids.StoreID]bool{}
	if s.block {
		for _, id := range storeIDs {
			out[id] = true
		}
	}
	return out, s.blockErr
}

func activeStore(id ids.StoreID, account ids.AccountID) seller.Store {
	return seller.Store{
		StoreID: id, AccountID: account, Status: seller.Active, Sanctions: seller.NoSanctions(),
		Conditions: seller.Conditions{Derived: true, Active: true, NotClosing: true},
	}
}

func (*queue) EnqueueReport(context.Context, river.JobArgs, *river.InsertOpts) (bool, error) {
	return true, nil
}

type fixture struct {
	db     *db.DB
	m      *im.Module
	bus    *events.Bus
	jobs   *queue
	media  *media.Module
	buyers *buyers
	stores *stores
	orders *orders

	clockMu sync.Mutex
	now     time.Time
	s1      ids.StoreID
	s2      ids.StoreID
	sent    []im.MessageSent
}

func (f *fixture) clock() time.Time {
	f.clockMu.Lock()
	defer f.clockMu.Unlock()
	f.now = f.now.Add(time.Millisecond)
	return f.now
}

func (f *fixture) advance(d time.Duration) {
	f.clockMu.Lock()
	defer f.clockMu.Unlock()
	f.now = f.now.Add(d)
}

func setup(t *testing.T) *fixture {
	t.Helper()
	database := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(
		migrate.Module{Name: "media", Dir: media.Migrations()},
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()},
		sellerfixture.IdentityMigration(),
		migrate.Module{Name: "seller", Dir: seller.Migrations()},
		sellerfixture.PaymentMigration(),
		migrate.Module{Name: "preservation", Dir: preservation.Migrations()},
		migrate.Module{Name: "im", Dir: im.Migrations()},
	))
	f := &fixture{
		db: database, bus: events.NewBus(), jobs: &queue{},
		buyers: &buyers{accounts: map[ids.BuyerID]ids.AccountID{}}, stores: &stores{byID: map[ids.StoreID]seller.Store{}}, orders: &orders{paid: true},
		now: time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC),
	}
	logger := slog.New(slog.NewTextHandler(&strings.Builder{}, nil))
	ring, err := media.ParseKeyring("k1:" + base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	f.media = media.New(media.Deps{DB: database, Jobs: jobs.NewDiscard(), Store: mediatest.NewMemoryStore().ObjectStore(), Keyring: ring, NewID: uuid.NewV7, Now: f.clock, Logger: logger})
	bus := f.bus
	sellerfixture.FillStoreSubscribers(bus)
	identityModule := sellerfixture.NewIdentity(database, bus, jobs.NewDiscard(), f.clock, logger)
	owners := sellerfixture.NewProviders(t, database, f.clock, logger)
	f.stores.owner = seller.New(seller.Deps{NewID: uuid.NewV7, Preservation: preservation.New(preservation.Deps{DB: database, Now: f.clock}), Buyer: buyer.New(buyer.Deps{NewID: uuid.NewV7, Preservation: preservation.New(preservation.Deps{DB: database, Now: f.clock}), DB: database, Events: bus, Now: f.clock, Logger: logger, Jobs: owners.Jobs, Media: f.media}), KYCMAC: sealtest.MAC(t), DB: database, Events: bus, Identity: identityModule, Now: f.clock, Logger: logger, Payment: sellerfixture.NewPayment(database, bus, owners.Jobs, f.clock, logger), Jobs: owners.Jobs, Media: f.media, Registry: owners.Registry})
	seedBuyers(t, database, []ids.BuyerID{b1, b2, idfixture.Buyer(5), idfixture.Buyer(7)})
	for i := range 2 {
		accountID, err := sellerfixture.NewAccount(context.Background(), database, f.clock())
		if err != nil {
			t.Fatal(err)
		}
		store, err := f.stores.owner.Apply(context.Background(), seller.ApplyInput{
			AccountID: accountID, StoreName: fmt.Sprintf("測試店 %d", i+1), ContactPhone: "0912345678", Address: &postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"測試路一號"}},
			AcceptedAgreements: seller.CurrentApplyAcceptances(),
		})
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			f.s1 = store.StoreID
		} else {
			f.s2 = store.StoreID
		}
	}
	f.buyers.owner = buyer.New(buyer.Deps{NewID: uuid.NewV7, Preservation: preservation.New(preservation.Deps{DB: database, Now: f.clock}), DB: database, Events: f.bus, Now: f.clock, Logger: logger, Jobs: owners.Jobs, Media: f.media})
	ports := im.PortsOf(im.Deps{Preservation: preservation.New(preservation.Deps{DB: database, Now: f.clock}), DB: database, Events: f.bus, NewID: uuid.NewV7, Now: f.clock, Logger: logger})
	ports.Jobs, ports.Media, ports.Buyers, ports.Stores, ports.Orders, ports.Parties = f.jobs, f.media, f.buyers, f.stores, f.orders, partyfixture.DB(database)
	f.m = im.NewForTest(ports)
	events.Subscribe(f.bus, f.m.OnBuyerDeleted)
	events.Subscribe(f.bus, f.m.OnStoreRetired)
	events.Subscribe(f.bus, func(_ context.Context, e im.MessageSent) error {
		f.clockMu.Lock()
		defer f.clockMu.Unlock()
		f.sent = append(f.sent, e)
		return nil
	})
	return f
}

func (f *fixture) stage(t *testing.T, accountID ids.AccountID) (string, ids.AssetID) {
	t.Helper()
	var body bytes.Buffer
	if err := png.Encode(&body, goimage.NewNRGBA(goimage.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	put, err := f.media.PutPublic(context.Background(), media.Uploader{AccountID: accountID}, &body)
	if err != nil {
		t.Fatal(err)
	}
	var id ids.AssetID
	if err := f.db.Conn(context.Background()).QueryRow(context.Background(),
		"SELECT asset_id FROM media.staged_uploads WHERE token_hash = sha256($1::bytea)", put.Token).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return put.Token, id
}

func (f *fixture) assetState(t *testing.T, id ids.AssetID) string {
	t.Helper()
	st, err := media.AssetStateOf(context.Background(), f.db, id)
	if err != nil {
		t.Fatal(err)
	}
	return string(st)
}

func (f *fixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.db.Conn(context.Background()).Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%v\n%s", err, sql)
	}
}

func (f *fixture) scalar(t *testing.T, sql string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := f.db.Conn(context.Background()).QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%v\n%s", err, sql)
	}
	return n
}

func (f *fixture) buyerParty(id ids.BuyerID) im.Party {
	return im.Party{Kind: im.PartyBuyer, BuyerID: id}
}

func (f *fixture) storeParty(t *testing.T, id ids.StoreID) im.Party {
	t.Helper()
	st, err := f.stores.Store(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return im.Party{Kind: im.PartyStore, Store: &st}
}

func (f *fixture) say(t *testing.T, from im.Party, counterpart interface{ UUID() uuid.UUID }, text string) im.Message {
	t.Helper()
	m, err := f.m.Send(context.Background(), im.SendInput{RequestID: uuid.NewV4(), Sender: from, Counterpart: partyRef(counterpart), Type: im.TypeText, Text: text})
	if err != nil {
		t.Fatalf("send %q: %v", text, err)
	}
	return m
}

func kindOf(err error) apperr.Kind { return apperr.KindOf(err) }

func (f *fixture) conversation(t *testing.T, buyerID ids.BuyerID, storeID ids.StoreID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := f.db.Conn(context.Background()).QueryRow(context.Background(), "SELECT id FROM im.conversations WHERE buyer_id = $1 AND store_id = $2", buyerID, storeID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (f *fixture) takedown(ctx context.Context, measure ids.MeasureID, id uuid.UUID) error {
	var buyerID ids.BuyerID
	if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT c.buyer_id FROM im.messages AS m JOIN im.conversations AS c ON c.id = m.conversation_id WHERE m.id = $1", id).Scan(&buyerID); err != nil {
		return err
	}
	return f.db.InTx(ctx, func(ctx context.Context) error {
		_, err := f.m.ApplyTakedown(ctx, contentaction.Takedown{
			MeasureID: measure, BuyerID: buyerID, OccurredAt: time.Now(), Contents: []contentkind.ContentRef{{Kind: contentkind.ChatMessage, ID: id}},
		})
		return err
	})
}

func (f *fixture) hide(ctx context.Context, id uuid.UUID) (ids.MeasureID, error) {
	measure := ids.New[ids.MeasureID](uuid.NewV7)
	return measure, f.takedown(ctx, measure, id)
}

func (f *fixture) release(ctx context.Context, measure ids.MeasureID, id uuid.UUID) error {
	return f.db.InTx(ctx, func(ctx context.Context) error {
		return f.m.ReleaseTakedown(ctx, contentaction.Release{MeasureID: measure, Contents: []contentkind.ContentRef{{Kind: contentkind.ChatMessage, ID: id}}})
	})
}

func partyRef(party interface{ UUID() uuid.UUID }) im.PartyRef {
	switch id := party.(type) {
	case ids.BuyerID:
		return im.BuyerRef(id)
	case ids.StoreID:
		return im.StoreRef(id)
	}
	return im.PartyRef{}
}
