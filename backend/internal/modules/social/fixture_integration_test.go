//go:build integration

package social_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	goimage "image"
	"image/png"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/post"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/revalidate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/platform/viewerkey"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type autoMedia struct {
	*media.Module
	mu              sync.Mutex
	tokens          map[string]string
	afterSecureCopy func(ids.AssetID) error
}

func (m *autoMedia) Confirm(ctx context.Context, u media.Uploader, token string, want media.Visibility) (media.ConfirmedAsset, error) {
	key := fmt.Sprintf("%s/%s/%s", u.AccountID, u.AdminID, token)
	m.mu.Lock()
	real, ok := m.tokens[key]
	if !ok {
		var body bytes.Buffer
		if err := png.Encode(&body, goimage.NewNRGBA(goimage.Rect(0, 0, 4, 4))); err != nil {
			m.mu.Unlock()
			return media.ConfirmedAsset{}, err
		}
		put, err := m.PutPublic(context.Background(), u, &body)
		if err != nil {
			m.mu.Unlock()
			return media.ConfirmedAsset{}, err
		}
		real = put.Token
		m.tokens[key] = real
	}
	m.mu.Unlock()
	return m.Module.Confirm(ctx, u, real, want)
}

func (m *autoMedia) CopyToSecure(ctx context.Context, uploader media.Uploader, source ids.AssetID) (ids.AssetID, error) {
	copyID, err := m.Module.CopyToSecure(ctx, uploader, source)
	if err != nil {
		return ids.AssetID{}, err
	}
	m.mu.Lock()
	after := m.afterSecureCopy
	m.afterSecureCopy = nil
	m.mu.Unlock()
	if after != nil {
		if err := after(copyID); err != nil {
			return ids.AssetID{}, err
		}
	}
	return copyID, nil
}

func (f *fixture) assetState(t *testing.T, id ids.AssetID) string {
	t.Helper()
	st, err := media.AssetStateOf(context.Background(), f.db, id)
	if err != nil {
		t.Fatal(err)
	}
	return string(st)
}

func (f *fixture) postAsset(t *testing.T, postID uuid.UUID) ids.AssetID {
	t.Helper()
	var id ids.AssetID
	if err := f.db.Conn(context.Background()).QueryRow(context.Background(), "SELECT image_asset_id FROM social.posts WHERE id=$1", postID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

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

func (q *queue) reset() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.args, q.opts = nil, nil
}

func (q *queue) scheduledJobs() map[uuid.UUID]time.Time {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := map[uuid.UUID]time.Time{}
	for i, a := range q.args {
		if j, ok := a.(post.PublishScheduledArgs); ok {
			var at time.Time
			if q.opts[i] != nil {
				at = q.opts[i].ScheduledAt
			}
			out[j.ScheduleID] = at
		}
	}
	return out
}

func (q *queue) revalidations() [][]string {
	q.mu.Lock()
	defer q.mu.Unlock()
	var out [][]string
	for _, a := range q.args {
		if r, ok := a.(revalidate.Args); ok {
			out = append(out, r.Tags)
		}
	}
	return out
}

func (q *queue) kinds() []string {
	q.mu.Lock()
	defer q.mu.Unlock()
	var out []string
	for _, a := range q.args {
		out = append(out, a.Kind())
	}
	return out
}

type products struct {
	mu    sync.Mutex
	owner map[ids.ProductID]ids.StoreID
	err   error
}

func (p *products) VerifyProduct(_ context.Context, productID ids.ProductID, storeID ids.StoreID) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.err != nil {
		return p.err
	}
	owner, ok := p.owner[productID]
	switch {
	case !ok:
		return social.ErrProductNotAvailable
	case owner != storeID:
		return social.ErrProductNotOwned
	}
	return nil
}

type scheduledPublish struct {
	ScheduleID uuid.UUID
	PostID     uuid.UUID
	StoreID    ids.StoreID
	By         social.ScheduledBy
	PublishAt  time.Time
}

var errScheduleDenied = errors.New("排程發布的授權已失效")

type scheduleAuth struct {
	mu    sync.Mutex
	err   error
	calls []scheduledPublish
}

func (a *scheduleAuth) ask(p scheduledPublish) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.calls = append(a.calls, p)
	return a.err
}

func (a *scheduleAuth) set(err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.err = err
}

func (a *scheduleAuth) asked() []scheduledPublish {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]scheduledPublish(nil), a.calls...)
}

type eventLog struct {
	mu        sync.Mutex
	published []social.PostPublished
	canceled  []social.PostScheduleCanceled
	changed   []uuid.UUID
}

func (e *eventLog) publishedEvents() []social.PostPublished {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]social.PostPublished(nil), e.published...)
}

func (e *eventLog) canceledEvents() []social.PostScheduleCanceled {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]social.PostScheduleCanceled(nil), e.canceled...)
}

type fixture struct {
	db               *db.DB
	module           *social.Module
	accounts         *sellerfixture.Identity
	sellerMod        *seller.Module
	takedownEvidence map[ids.MeasureID]map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef
	buyers           *buyer.Module
	sellers          *seller.Reader
	bus              *events.Bus
	jobs             *queue
	media            *media.Module
	posts            *autoMedia
	contentmatch     *contentmatch.Module
	products         *products
	deleg            *scheduleAuth
	events           *eventLog

	mu      sync.Mutex
	now     time.Time
	onClock func()
	ids     atomic.Int64
	logs    syncBuffer
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func (f *fixture) clock() time.Time {
	f.mu.Lock()
	hook := f.onClock
	f.mu.Unlock()
	if hook != nil {
		hook()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

func (f *fixture) advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = f.now.Add(d)
}

func setup(t *testing.T) *fixture {
	t.Helper()
	database := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(
		sellerfixture.IdentityMigration(),
		migrate.Module{Name: "media", Dir: media.Migrations()},
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()},
		migrate.Module{Name: "seller", Dir: seller.Migrations()},
		sellerfixture.PaymentMigration(),
		migrate.Module{Name: "preservation", Dir: preservation.Migrations()},
		migrate.Module{Name: "social", Dir: social.Migrations()},
		migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()},
		migrate.Module{Name: bizcalendar.Schema, Dir: bizcalendar.Migrations()},
		migrate.Module{Name: contentmatch.Schema, Dir: contentmatch.Migrations()},
		migrate.Module{Name: viewerkey.Schema, Dir: viewerkey.Migrations()},
	))
	f := &fixture{
		takedownEvidence: map[ids.MeasureID]map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef{},
		db:               database, bus: events.NewBus(), jobs: &queue{},
		products: &products{owner: map[ids.ProductID]ids.StoreID{}}, deleg: &scheduleAuth{}, events: &eventLog{},
		now: time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC),
	}
	logger := slog.New(slog.NewTextHandler(&f.logs, nil))
	ring, err := media.ParseKeyring("k1:" + base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	f.media = media.New(media.Deps{DB: database, Jobs: jobs.NewDiscard(), Store: mediatest.NewMemoryStore().ObjectStore(), Keyring: ring, NewID: uuid.NewV7, Now: f.clock, Logger: logger})
	f.posts = &autoMedia{Module: f.media, tokens: map[string]string{}}
	owners := sellerfixture.NewProviders(t, database, f.clock, logger)
	f.buyers = buyer.New(buyer.Deps{NewID: uuid.NewV7, Preservation: preservation.New(preservation.Deps{DB: database, Now: f.clock}), DB: database, Events: f.bus, Now: f.clock, Logger: logger, Jobs: owners.Jobs, Media: f.media})
	f.sellers = seller.NewReader(database, f.clock, slog.New(slog.DiscardHandler))
	f.sellerMod, err = sellerfixture.NewModuleWithEvents(database, f.bus, f.clock)
	if err != nil {
		t.Fatal(err)
	}
	f.contentmatch = contentmatch.New(contentmatch.Deps{DB: database, Now: f.clock, NewID: uuid.NewV7})
	socialPorts := social.PortsOf(social.Deps{Preservation: preservation.New(preservation.Deps{DB: database, Now: f.clock}), DB: database, Events: f.bus, NewID: uuid.NewV7, Now: f.clock, Logger: logger})
	socialPorts.Parties = partyfixture.DB(database)
	socialPorts.Media = f.posts
	socialPorts.Fingerprints = f.media
	socialPorts.ContentMatch = f.contentmatch
	socialPorts.MeasureLinkedAccountIDs = f.sellerMod.MeasureLinkedAccountIDs
	socialPorts.Jobs = f.jobs
	socialPorts.Buyers = f.buyers
	socialPorts.Stores = f.sellers
	socialPorts.StoreBlocks = storeBlocksFromTable{database}
	socialPorts.Products = f.products
	socialPorts.StoreIDsByAccount = f.sellerMod.StoreIDsByAccount
	socialPorts.StoreAccount = func(ctx context.Context, storeID ids.StoreID) (ids.AccountID, error) {
		st, err := f.sellerMod.Store(ctx, storeID)
		return st.AccountID, err
	}
	f.module = social.NewForTest(socialPorts)
	events.Subscribe(f.bus, func(_ context.Context, e social.PostPublished) error {
		f.events.mu.Lock()
		defer f.events.mu.Unlock()
		f.events.published = append(f.events.published, e)
		return nil
	})
	f.accounts = sellerfixture.NewIdentity(database, f.bus, jobs.NewDiscard(), f.clock, slog.New(slog.DiscardHandler))
	events.Subscribe(f.bus, func(_ context.Context, e social.PostScheduleCanceled) error {
		f.events.mu.Lock()
		defer f.events.mu.Unlock()
		f.events.canceled = append(f.events.canceled, e)
		return nil
	})
	events.Subscribe(f.bus, f.module.OnBuyerDeletionRequested)
	events.Subscribe(f.bus, f.module.OnBuyerDeleted)
	events.Subscribe(f.bus, f.module.OnStoreRetired)
	events.SubscribeNamed(f.bus, social.ContentSubscriber, func(_ context.Context, e social.PostContentChanged) error {
		f.events.mu.Lock()
		defer f.events.mu.Unlock()
		f.events.changed = append(f.events.changed, e.PostID)
		return nil
	})
	events.SubscribeNamed(f.bus, delegatedactor.AuditHandler, func(context.Context, social.PostScheduled) error { return nil })
	return f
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

func (f *fixture) next() int64 { return f.ids.Add(1) + 100 }

func (f *fixture) exposableStore(t *testing.T) (storeID ids.StoreID, accountID ids.AccountID) {
	t.Helper()
	ctx := context.Background()
	var err error
	if accountID, err = sellerfixture.NewAccount(ctx, f.db, f.clock()); err != nil {
		t.Fatal(err)
	}
	if storeID, err = sellerfixture.ExposableStore(ctx, f.db, accountID, f.clock()); err != nil {
		t.Fatal(err)
	}
	return storeID, accountID
}

func (f *fixture) setExposable(t *testing.T, storeID ids.StoreID, ok bool) {
	t.Helper()
	if err := sellerfixture.SetPayoutCapability(context.Background(), f.db, storeID, f.clock(), ok); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) beginAccountDeletion(t *testing.T, accountID ids.AccountID) {
	t.Helper()
	ctx := context.Background()
	must(t, sellerfixture.RequestDeletion(ctx, f.db, f.accounts, f.buyers, f.sellerMod, accountID, true))
}

func (f *fixture) store(t *testing.T, storeID ids.StoreID) seller.Store {
	t.Helper()
	s, err := f.sellers.Store(context.Background(), storeID)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (f *fixture) asStore(t *testing.T, storeID ids.StoreID) social.Caller {
	t.Helper()
	s := f.store(t, storeID)
	return social.Caller{Store: &s}
}

func (f *fixture) newBuyer(t *testing.T) buyer.Profile {
	t.Helper()
	n := f.next()
	id := idfixture.Account(n)
	if err := f.buyers.OnAccountCreated(context.Background(), sellerfixture.AccountCreated(id, fmt.Sprintf("買家%d", n))); err != nil {
		t.Fatal(err)
	}
	p, err := f.buyers.Profile(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func (f *fixture) asBuyer(p buyer.Profile) social.Caller { return social.Caller{BuyerID: p.BuyerID} }

func (f *fixture) publishedPost(t *testing.T, storeID ids.StoreID, body string, tags ...string) social.Post {
	t.Helper()
	p, err := f.module.CreatePost(context.Background(), f.store(t, storeID), social.CreatePostInput{
		Body: body, ImageToken: fmt.Sprintf("tok-%d", f.next()), Hashtags: tags, Publish: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func mustV[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func kindOf(err error) apperr.Kind { return apperr.KindOf(err) }

type (
	uuidT  = uuid.UUID
	buyerP = buyer.Profile
)

func uuidNew() uuid.UUID { return uuid.NewV7() }

type storeBlocksFromTable struct{ db *db.DB }

func (s storeBlocksFromTable) StoreBlocksBuyer(ctx context.Context, storeID ids.StoreID, buyerID ids.BuyerID) (bool, error) {
	var blocked bool
	err := s.db.Conn(ctx).QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM seller.store_blocks WHERE store_id = $1 AND buyer_id = $2)", storeID, buyerID).Scan(&blocked)
	return blocked, err
}

func ptr[T any](v T) *T { return &v }

func (f *fixture) takedown(ctx context.Context, measure ids.MeasureID, target social.Target) error {
	table := "comments"
	if target.Kind == social.TargetForumEntry {
		table = "forum_entries"
	}
	var kind string
	var actor uuid.UUID
	if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT actor_kind, actor_id FROM social."+table+" WHERE id = $1", target.ID).Scan(&kind, &actor); err != nil {
		return err
	}
	in := contentaction.Takedown{MeasureID: measure, BuyerID: ids.From[ids.BuyerID](actor), OccurredAt: f.clock(), Contents: []contentkind.ContentRef{{Kind: contentkind.Kind(target.Kind), ID: target.ID}}}
	if social.ActorKind(kind) == social.ActorStore {
		in.BuyerID, in.StoreID = ids.BuyerID{}, ids.From[ids.StoreID](actor)
	}
	return f.db.InTx(ctx, func(ctx context.Context) error {
		_, err := f.module.ApplyTakedown(ctx, in)
		return err
	})
}

func (f *fixture) hide(ctx context.Context, target social.Target) error {
	return f.takedown(ctx, ids.New[ids.MeasureID](uuid.NewV7), target)
}

func (f *fixture) release(ctx context.Context, measure ids.MeasureID, target social.Target) error {
	return f.db.InTx(ctx, func(ctx context.Context) error {
		return f.module.ReleaseTakedown(ctx, contentaction.Release{MeasureID: measure, Contents: []contentkind.ContentRef{{Kind: contentkind.Kind(target.Kind), ID: target.ID}}})
	})
}

func (f *fixture) unhide(ctx context.Context, target social.Target) error {
	var measure ids.MeasureID
	err := f.db.Conn(ctx).QueryRow(ctx, "SELECT measure_id FROM social.content_takedowns WHERE comment_id = $1 OR forum_entry_id = $1", target.ID).Scan(&measure)
	if errors.Is(err, pgx.ErrNoRows) {
		measure = ids.New[ids.MeasureID](uuid.NewV7)
	} else if err != nil {
		return err
	}
	return f.release(ctx, measure, target)
}
