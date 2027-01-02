//go:build integration

package review_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	goimage "image"
	"image/png"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"

	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/revalidate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

func TestSubmitRejectsOrderItemWithoutProductWithItsOwnReasonAndSentence(t *testing.T) {
	f := setup(t)
	b := f.newBuyer(t)
	storeID := f.exposableStore(t)
	item := f.order(b, storeID, 1)
	f.mu.Lock()
	order := f.orders.byNo[item.orderNo]
	order.Items[0].ProductID = ids.ProductID{}
	f.orders.byNo[item.orderNo] = order
	f.mu.Unlock()
	_, err := f.module.Submit(context.Background(), review.SubmitInput{BuyerID: b.BuyerID, OrderNo: item.orderNo, OrderItemID: item.itemID, Rating: 5, Content: "很好喝"})
	if apperr.KindOf(err) != apperr.KindFailedPrecondition || review.ReasonOf(err) != review.ReasonItemHasNoProduct {
		t.Fatalf("沒有商品的訂單項目要有獨立原因：%v", err)
	}
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.DeveloperMessage() != "the order item has no product" {
		t.Fatalf("沒有商品的訂單項目要是英文開發者訊息，句子由 reason 提供：%v", err)
	}
}

type queue struct {
	mu    sync.Mutex
	args  []river.JobArgs
	trace *trace
}

type trace struct {
	mu     sync.Mutex
	events []string
}

func (t *trace) add(e string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.events = append(t.events, e)
}

func (t *trace) reset() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.events = nil
}

func (t *trace) snapshot() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.Clone(t.events)
}

func (q *queue) Enqueue(ctx context.Context, args river.JobArgs, _ *river.InsertOpts) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("enqueue outside transaction")
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.args = append(q.args, args)
	q.trace.add(args.Kind())
	return nil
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

func (q *queue) count(kind string) int {
	n := 0
	for _, k := range q.kinds() {
		if k == kind {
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
	byNo  map[string]review.OrderForReview
	err   error
	calls int
}

func (o *orders) OrderForReview(_ context.Context, orderNo string) (review.OrderForReview, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.calls++
	if o.err != nil {
		return review.OrderForReview{}, o.err
	}
	v, ok := o.byNo[orderNo]
	if !ok {
		return review.OrderForReview{}, review.ErrOrderNotFound
	}
	return v, nil
}

type ratingCall struct {
	productID ids.ProductID
	average   float64
	count     int32
}

type ratingSink struct {
	mu      sync.Mutex
	calls   []ratingCall
	current map[ids.ProductID]ratingCall
	missing map[ids.ProductID]bool
	err     error
	onSet   func()
	visited []ids.ProductID
	stores  map[ids.ProductID]ids.StoreID
	trace   *trace
}

func (s *ratingSink) visitOrder() []ids.ProductID {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.visited)
}

func (s *ratingSink) setStore(productID ids.ProductID, storeID ids.StoreID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stores[productID] = storeID
}

func (s *ratingSink) SetRating(ctx context.Context, productID ids.ProductID, average float64, count int32) (ids.StoreID, bool, error) {
	if _, ok := db.TxFrom(ctx); !ok {
		return ids.StoreID{}, false, errors.New("SetRating 必須在 transaction 內呼叫")
	}
	s.mu.Lock()
	hook := s.onSet
	s.onSet = nil
	s.visited = append(s.visited, productID)
	s.mu.Unlock()
	if hook != nil {
		hook()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.missing[productID] {
		return ids.StoreID{}, false, catalog.ErrProductNotFound
	}
	if s.err != nil {
		return ids.StoreID{}, false, s.err
	}
	if cur := s.current[productID]; cur.average == average && cur.count == count {
		return s.stores[productID], false, nil
	}
	s.trace.add("set")
	s.calls = append(s.calls, ratingCall{productID: productID, average: average, count: count})
	s.current[productID] = ratingCall{average: average, count: count}
	return s.stores[productID], true, nil
}

func (s *ratingSink) setCurrent(productID ids.ProductID, average float64, count int32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.current[productID] = ratingCall{average: average, count: count}
}

func (s *ratingSink) callCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.calls)
}

func (s *ratingSink) snapshot() []ratingCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.calls)
}

func (s *ratingSink) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = nil
}

type hookedBuyers struct {
	*buyer.Module
	onAccountLookup atomic.Pointer[func()]
}

func (h *hookedBuyers) AccountIDByBuyerID(ctx context.Context, buyerID ids.BuyerID) (ids.AccountID, error) {
	if hook := h.onAccountLookup.Swap(nil); hook != nil {
		(*hook)()
	}
	return h.Module.AccountIDByBuyerID(ctx, buyerID)
}

type fixture struct {
	db      *db.DB
	module  *review.Module
	buyers  *buyer.Module
	hooked  *hookedBuyers
	sellers *seller.Reader
	bus     *events.Bus
	jobs    *queue
	media   *media.Module
	orders  *orders
	ratings *ratingSink
	trace   *trace

	mu      sync.Mutex
	now     time.Time
	ids     atomic.Int64
	created []review.ReviewCreated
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
	database := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(
		sellerfixture.IdentityMigration(),
		migrate.Module{Name: "media", Dir: media.Migrations()},
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()},
		migrate.Module{Name: "seller", Dir: seller.Migrations()},
		migrate.Module{Name: "preservation", Dir: preservation.Migrations()},
		migrate.Module{Name: "review", Dir: review.Migrations()},
	))
	f := &fixture{
		db: database, bus: events.NewBus(), jobs: &queue{}, orders: &orders{byNo: map[string]review.OrderForReview{}},
		now: time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC),
	}
	logger := slog.New(slog.NewTextHandler(&strings.Builder{}, nil))
	ring, err := media.ParseKeyring("k1:" + base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	f.media = media.New(media.Deps{DB: database, Jobs: jobs.NewDiscard(), Store: mediatest.NewMemoryStore().ObjectStore(), Keyring: ring, NewID: uuid.NewV7, Now: f.clock, Logger: logger})
	owners := sellerfixture.NewProviders(t, database, f.clock, logger)
	f.buyers = buyer.New(buyer.Deps{NewID: uuid.NewV7, Preservation: preservation.New(preservation.Deps{DB: database, Now: f.clock}), DB: database, Events: f.bus, Now: f.clock, Logger: logger, Jobs: owners.Jobs, Media: f.media})
	f.sellers = seller.NewReader(database, f.clock, slog.New(slog.DiscardHandler))
	f.trace = &trace{}
	f.jobs.trace = f.trace
	f.ratings = &ratingSink{current: map[ids.ProductID]ratingCall{}, stores: map[ids.ProductID]ids.StoreID{}, missing: map[ids.ProductID]bool{}, trace: f.trace}
	f.hooked = &hookedBuyers{Module: f.buyers}
	ports := review.PortsOf(review.Deps{Preservation: preservation.New(preservation.Deps{DB: database, Now: f.clock}), DB: database, Events: f.bus, Buyers: f.buyers, NewID: uuid.NewV7, Now: f.clock, Logger: logger})
	ports.Buyers = f.hooked
	ports.Media, ports.Jobs, ports.Stores, ports.Orders, ports.Catalog, ports.Parties = f.media, f.jobs, f.sellers, f.orders, f.ratings, partyfixture.DB(database)
	f.module = review.NewForTest(ports)
	events.Subscribe(f.bus, func(_ context.Context, e review.ReviewCreated) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.created = append(f.created, e)
		return nil
	})
	return f
}

func (f *fixture) stage(t *testing.T, b buyer.Profile, n int) ([]string, []ids.AssetID) {
	t.Helper()
	var body bytes.Buffer
	if err := png.Encode(&body, goimage.NewNRGBA(goimage.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	tokens, assets := make([]string, n), make([]ids.AssetID, n)
	for i := range n {
		put, err := f.media.PutPublic(context.Background(), media.Uploader{AccountID: b.AccountID}, bytes.NewReader(body.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		tokens[i] = put.Token
		if err := f.db.Conn(context.Background()).QueryRow(context.Background(),
			"SELECT asset_id FROM media.staged_uploads WHERE token_hash = sha256($1::bytea)", put.Token).Scan(&assets[i]); err != nil {
			t.Fatal(err)
		}
	}
	return tokens, assets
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

func (f *fixture) next() int64 { return f.ids.Add(1) + 100 }

func (f *fixture) exposableStore(t *testing.T) ids.StoreID {
	t.Helper()
	ctx := context.Background()
	accountID, err := sellerfixture.NewAccount(ctx, f.db, f.clock())
	if err != nil {
		t.Fatal(err)
	}
	storeID, err := sellerfixture.ExposableStore(ctx, f.db, accountID, f.clock())
	if err != nil {
		t.Fatal(err)
	}
	return storeID
}

func (f *fixture) store(t *testing.T, storeID ids.StoreID) seller.Store {
	t.Helper()
	s, err := f.sellers.Store(context.Background(), storeID)
	if err != nil {
		t.Fatal(err)
	}
	return s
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

type item struct {
	orderNo string
	itemID  ids.OrderItemID
}

func (f *fixture) order(b buyer.Profile, storeID ids.StoreID, productID int) item {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := f.ids.Add(1) + 1000
	no := fmt.Sprintf("N%d", n)
	itemID := ids.New[ids.OrderItemID](uuid.NewV7)
	f.orders.byNo[no] = review.OrderForReview{
		OrderNo: no, BuyerID: b.BuyerID, StoreID: storeID, Status: review.OrderStatusCompleted, CompletedAt: f.now.Add(-24 * time.Hour),
		Items: []review.OrderItem{{OrderItemID: itemID, ProductID: pid(productID), SkuName: "紅茶 100g", Price: 120}},
	}
	return item{no, itemID}
}

func (f *fixture) submit(t *testing.T, b buyer.Profile, storeID ids.StoreID, productID int, rating int, content string) review.Review {
	t.Helper()
	it := f.order(b, storeID, productID)
	f.ratings.setStore(pid(productID), storeID)
	r, err := f.module.Submit(context.Background(), review.SubmitInput{BuyerID: b.BuyerID, OrderNo: it.orderNo, OrderItemID: it.itemID, Rating: rating, Content: content})
	if err != nil {
		t.Fatal(err)
	}
	f.advance(time.Minute)
	return r
}

func reviewIDsOf(p review.Page) []uuid.UUID {
	out := make([]uuid.UUID, len(p.Reviews))
	for i, r := range p.Reviews {
		out[i] = r.ID
	}
	return out
}

func sameIDs(got []uuid.UUID, want ...uuid.UUID) bool { return slices.Equal(got, want) }

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func kindOf(err error) apperr.Kind { return apperr.KindOf(err) }

func revalidations(q *queue) [][]string {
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

func pid(n int) ids.ProductID {
	return ids.From[ids.ProductID](uuid.UUID{14: byte(n >> 8), 15: byte(n)})
}
