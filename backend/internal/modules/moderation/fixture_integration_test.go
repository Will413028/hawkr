//go:build integration

package moderation

import (
	"bytes"
	"context"
	"fmt"
	stdimage "image"
	"image/png"
	"log/slog"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/testkit/jobsfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/moderationfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/paymenttest"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/seal/sealtest"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type fixture struct {
	catalog     *catalog.Module
	review      *review.Module
	im          *im.Module
	db          *db.DB
	identity    *sellerfixture.Identity
	buyer       *buyer.Module
	seller      *seller.Module
	sellerRd    *seller.Reader
	social      *social.Module
	module      *Module
	media       *sellerfixture.Media
	probe       *sellerfixture.MediaProbe
	content     *contentRecorder
	matcher     *contentmatch.Module
	payments    *payment.Module
	paymentFake *paymenttest.Fake
	chatAsset   ids.AssetID
	objects     *sellerfixture.MemoryStore
	bus         *events.Bus
	mu          sync.Mutex
	now         time.Time
}

func (f *fixture) clock() time.Time {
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
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(
		migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()},
		sellerfixture.IdentityMigration(),
		sellerfixture.MediaMigration(),
		migrate.Module{Name: bizcalendar.Schema, Dir: bizcalendar.Migrations()},
		migrate.Module{Name: contentmatch.Schema, Dir: contentmatch.Migrations()},
		moderationfixture.CatalogMigration(),
		moderationfixture.ShippingMigration(),
		moderationfixture.OrderingMigration(),
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()},
		migrate.Module{Name: "seller", Dir: seller.Migrations()}, sellerfixture.PaymentMigration(),
		migrate.Module{Name: "social", Dir: social.Migrations()},
		migrate.Module{Name: "review", Dir: review.Migrations()},
		migrate.Module{Name: "im", Dir: im.Migrations()},
		migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()},
		migrate.Module{Name: "moderation", Dir: Migrations()},
	))
	f := &fixture{db: d, now: time.Date(2026, 11, 2, 4, 0, 0, 0, time.UTC)}
	bus := events.NewBus()
	f.bus = bus
	log := slog.New(slog.DiscardHandler)
	jc := mustV[*jobs.Client](t)(jobs.NewInsertOnly(d, slog.New(slog.DiscardHandler)))
	f.objects = sellerfixture.NewMemoryStore()
	f.media = mustV[*sellerfixture.Media](t)(sellerfixture.NewMedia(d, jc, f.objects, f.clock, log))
	f.identity = sellerfixture.NewIdentity(d, bus, jc, f.clock, log)
	kit := mustV[moderationfixture.Modules](t)(moderationfixture.New(moderationfixture.Config{
		DB: d, Events: bus, Jobs: jc, Objects: f.objects, KYCMAC: sealtest.MAC(t), Now: f.clock, Logger: log,
	}))
	f.buyer, f.seller, f.sellerRd, f.social = kit.Buyer, kit.Seller, kit.SellerReader, kit.Social
	f.review, f.im, f.catalog = kit.Review, kit.IM, kit.Catalog
	audit := adminaudit.New(d, f.clock)
	f.module = newModule(ports{
		Preservation: preservation.New(preservation.Deps{DB: d, Now: f.clock}),
		Parties:      partyfixture.DB(d), DB: d, Jobs: jobsfixture.Transactional{Queue: jc}, Events: bus, Social: f.social, Review: f.review, IM: f.im, Seller: f.seller, Buyer: f.buyer, NewID: uuid.NewV7, Now: f.clock, Logger: log,
		Catalog: f.catalog, Identity: f.identity, Media: f.media, Payment: sellerfixture.NewPayment(d, bus, jc, f.clock, log), Calendar: bizcalendar.New(d, audit), ContentMatch: contentmatch.New(contentmatch.Deps{DB: d, Now: f.clock, NewID: uuid.NewV7}), Audit: audit, Orders: ordering.NewReader(d, f.clock),
	}, contentOwners{catalog: kit.Catalog, review: f.review, im: f.im, social: f.social}, orderEvidence{catalog: kit.Catalog})
	events.SubscribeNamed(bus, StoreOpenedMeasureSubscriber, f.module.Sanctions().OnStoreOpened)
	events.SubscribeNamed(bus, StoreClosedMeasureSubscriber, f.module.Sanctions().OnStoreClosed)
	events.Subscribe(bus, f.buyer.OnAccountCreated)
	events.Subscribe(bus, f.social.OnBuyerDeletionRequested)
	events.Subscribe(bus, f.social.OnBuyerDeleted)
	events.Subscribe(bus, kit.Catalog.OnStoreRetired)
	events.Subscribe(bus, f.social.OnStoreRetired)
	events.SubscribeNamed(bus, StoreRetiredMeasureSubscriber, f.module.Sanctions().OnStoreRetired)
	events.Subscribe(bus, f.module.Retention().OnBuyerErasable)
	return f
}

func (f *fixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.db.Conn(context.Background()).Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%v\n%s", err, sql)
	}
}

func (f *fixture) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := f.db.Conn(context.Background()).QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%v\n%s", err, sql)
	}
	return n
}

func (f *fixture) newBuyer(t *testing.T) (buyerID ids.BuyerID, accountID ids.AccountID) {
	t.Helper()
	ctx := context.Background()
	if err := f.db.Conn(ctx).QueryRow(ctx, "INSERT INTO identity.accounts (id) VALUES ($1) RETURNING id", uuid.NewV7()).Scan(&accountID); err != nil {
		t.Fatal(err)
	}
	if err := f.buyer.OnAccountCreated(ctx, sellerfixture.AccountCreated(accountID, fmt.Sprintf("買家%s", accountID))); err != nil {
		t.Fatal(err)
	}
	p, err := f.buyer.Profile(ctx, accountID)
	if err != nil {
		t.Fatal(err)
	}
	return p.BuyerID, accountID
}

func (f *fixture) exposableStore(t *testing.T) (storeID ids.StoreID, accountID ids.AccountID) {
	t.Helper()
	return f.exposableStoreWithNewAccount(t)
}

func (f *fixture) exposableStoreOnIdentityAccount(t *testing.T) (storeID ids.StoreID, accountID ids.AccountID) {
	t.Helper()
	return f.exposableStoreWithNewAccount(t)
}

func (f *fixture) exposableStoreWithNewAccount(t *testing.T) (storeID ids.StoreID, accountID ids.AccountID) {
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

func (f *fixture) post(t *testing.T, storeID ids.StoreID, body string) social.Post {
	t.Helper()
	st, err := f.sellerRd.Store(context.Background(), storeID)
	if err != nil {
		t.Fatal(err)
	}
	p, err := f.social.CreatePost(context.Background(), st, social.CreatePostInput{
		Body: body, ImageToken: f.stageAs(t, st.AccountID), Publish: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func (f *fixture) comment(t *testing.T, postID uuid.UUID, buyerID ids.BuyerID, body string) social.Comment {
	t.Helper()
	c, err := f.social.CreateComment(context.Background(), social.Caller{BuyerID: buyerID}, social.CommentInput{PostID: postID, Body: body})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func (f *fixture) readable(t *testing.T, kind social.TargetKind, id uuid.UUID) bool {
	t.Helper()
	o, err := f.social.ContentOwner(context.Background(), social.Target{Kind: kind, ID: id})
	if err != nil {
		t.Fatal(err)
	}
	return o.Exists && o.Readable
}

func commentTarget(c social.Comment) Target { return Target{Kind: TargetComment, ContentID: c.ID} }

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

var stagedUploader = sellerfixture.Uploader{AccountID: idfixture.Account(1)}

func tinyPNG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, stdimage.NewRGBA(stdimage.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func (f *fixture) stage(t *testing.T) string {
	t.Helper()
	return f.stageAs(t, stagedUploader.AccountID)
}

func (f *fixture) stageAs(t *testing.T, accountID ids.AccountID) string {
	t.Helper()
	res, err := f.media.PutPublic(context.Background(), sellerfixture.Uploader{AccountID: accountID}, bytes.NewReader(tinyPNG(t)))
	if err != nil {
		t.Fatal(err)
	}
	return res.Token
}

func (f *fixture) assetState(t *testing.T, id ids.AssetID) string {
	t.Helper()
	st, err := sellerfixture.AssetStateOf(context.Background(), f.db, id)
	if err != nil {
		t.Fatal(err)
	}
	return string(st)
}

func (f *fixture) stagedAssets(t *testing.T) int {
	t.Helper()
	n, err := sellerfixture.CountAssetsInState(context.Background(), f.db, sellerfixture.AssetStaged)
	if err != nil {
		t.Fatal(err)
	}
	return n
}
