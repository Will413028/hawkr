//go:build integration

package discovery

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

func setup(t *testing.T) *db.DB {
	t.Helper()
	d := pg.NewDB(t, testdb.Migrations(
		migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()},
		migrate.Module{Name: "discovery", Dir: Migrations()},
	))
	return d
}

var clock = time.Date(2026, 10, 3, 12, 0, 0, 0, time.UTC)

type fakes struct {
	mu sync.Mutex

	public      []ids.StoreID
	exposable   map[ids.StoreID]time.Time
	orders      map[ids.StoreID]OrderStats
	ratings     map[ids.StoreID]RatingStats
	productErr  error
	productAt   []time.Time
	orderErr    error
	sellerErr   error
	ratingErr   map[ids.StoreID]error
	ratingExtra map[ids.StoreID]RatingStats

	onOrders func()
	onSeller func()

	orderDays     []int
	sellerBatch   []int
	ratingBatches []int
	sellerCalled  int
}

func newFakes() *fakes {
	return &fakes{exposable: map[ids.StoreID]time.Time{}, orders: map[ids.StoreID]OrderStats{}, ratings: map[ids.StoreID]RatingStats{}, ratingErr: map[ids.StoreID]error{}, ratingExtra: map[ids.StoreID]RatingStats{}}
}

func (f *fakes) add(id ids.StoreID, opened time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.public = append(f.public, id)
	f.exposable[id] = opened
}

func (f *fakes) StoreOrderStats(_ context.Context, days int) ([]OrderStats, error) {
	f.mu.Lock()
	hook := f.onOrders
	f.onOrders = nil
	f.mu.Unlock()
	if hook != nil {
		hook()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.orderDays = append(f.orderDays, days)
	if f.orderErr != nil {
		return nil, f.orderErr
	}
	out := make([]OrderStats, 0, len(f.orders))
	for _, o := range f.orders {
		out = append(out, o)
	}
	return out, nil
}

func (f *fakes) StoresWithPublicProducts(_ context.Context, at time.Time) ([]ids.StoreID, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.productAt = append(f.productAt, at)
	if f.productErr != nil {
		return nil, f.productErr
	}
	return slices.Clone(f.public), nil
}

func (f *fakes) StoreRatingStats(_ context.Context, matched []ids.StoreID) (map[ids.StoreID]RatingStats, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ratingBatches = append(f.ratingBatches, len(matched))
	out := map[ids.StoreID]RatingStats{}
	for _, id := range matched {
		if err := f.ratingErr[id]; err != nil {
			return nil, err
		}
		if r, ok := f.ratings[id]; ok {
			out[id] = r
		}
	}
	for id, r := range f.ratingExtra {
		out[id] = r
	}
	return out, nil
}

func (f *fakes) ExposableStores(_ context.Context, matched []ids.StoreID) ([]seller.ExposableStore, error) {
	f.mu.Lock()
	hook := f.onSeller
	f.onSeller = nil
	f.mu.Unlock()
	if hook != nil {
		hook()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sellerCalled++
	f.sellerBatch = append(f.sellerBatch, len(matched))
	if f.sellerErr != nil {
		return nil, f.sellerErr
	}
	var out []seller.ExposableStore
	for _, id := range matched {
		if opened, ok := f.exposable[id]; ok {
			out = append(out, seller.ExposableStore{StoreID: id, PublishedAt: opened})
		}
	}
	return out, nil
}

func (f *fakes) suspend(matched ...ids.StoreID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, id := range matched {
		delete(f.exposable, id)
	}
}

type fixture struct {
	d           *db.DB
	module      *Module
	f           *fakes
	collections *collectionReader
	logs        *logCapture

	clockMu sync.Mutex
	now     time.Time
}

type collectionReader struct {
	exists map[ids.CollectionID]bool
}

func (c *collectionReader) CollectionExists(_ context.Context, id ids.CollectionID) (bool, error) {
	return c.exists[id], nil
}

type logCapture struct {
	mu      sync.Mutex
	records []slog.Record
}

func (c *logCapture) Enabled(context.Context, slog.Level) bool { return true }
func (c *logCapture) Handle(_ context.Context, r slog.Record) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.records = append(c.records, r.Clone())
	return nil
}
func (c *logCapture) WithAttrs([]slog.Attr) slog.Handler { return c }
func (c *logCapture) WithGroup(string) slog.Handler      { return c }

func (c *logCapture) attr(level slog.Level, key string) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []string
	for _, r := range c.records {
		if r.Level != level {
			continue
		}
		r.Attrs(func(a slog.Attr) bool {
			if a.Key == key {
				out = append(out, a.Value.String())
			}
			return true
		})
	}
	return out
}

func (x *fixture) clock() time.Time {
	x.clockMu.Lock()
	defer x.clockMu.Unlock()
	return x.now
}

func (x *fixture) advance(d time.Duration) {
	x.clockMu.Lock()
	defer x.clockMu.Unlock()
	x.now = x.now.Add(d)
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	d := setup(t)
	f := newFakes()
	collections := &collectionReader{exists: map[ids.CollectionID]bool{}}
	x := &fixture{d: d, f: f, collections: collections, logs: &logCapture{}, now: clock}
	x.module = newModule(ports{
		DB: d, Orders: f, Products: f, Reviews: f, Stores: f,
		Collections: collections, Audit: adminaudit.New(d, x.clock),
		Now: x.clock, Logger: slog.New(x.logs),
	})
	return x
}

func (x *fixture) recompute(t *testing.T) int {
	t.Helper()
	x.advance(time.Minute)
	r, err := x.module.RecomputeSellerScores(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !r.Written {
		t.Fatal("the run was discarded")
	}
	return r.Candidates
}

func (x *fixture) recommended(t *testing.T, limit int) []ids.StoreID {
	t.Helper()
	got, err := x.module.RecommendedSellers(context.Background(), limit)
	if err != nil {
		t.Fatal(err)
	}
	return storeIDs(got.Sellers)
}

func storeIDs(rows []RankedSeller) []ids.StoreID {
	matched := make([]ids.StoreID, len(rows))
	for i, r := range rows {
		matched[i] = r.StoreID
	}
	return matched
}

func (x *fixture) count(t *testing.T, query string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := x.d.Pool().QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func days(n int) time.Time { return clock.AddDate(0, 0, -n) }

func TestRecomputeWritesTheSnapshotAndReadFollowsScoreOrder(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	x.f.add(idfixture.Store(1), days(200))
	x.f.add(idfixture.Store(2), days(200))
	x.f.add(idfixture.Store(3), days(1))
	x.f.add(idfixture.Store(4), days(200))
	x.f.orders[idfixture.Store(1)] = OrderStats{StoreID: idfixture.Store(1), DistinctBuyers: 40, QualifyingOrders: 60}
	x.f.orders[idfixture.Store(4)] = OrderStats{StoreID: idfixture.Store(4), DistinctBuyers: 3, QualifyingOrders: 3, SellerCancelledOrders: 30}
	x.f.orders[idfixture.Store(99)] = OrderStats{StoreID: idfixture.Store(99), DistinctBuyers: 500, QualifyingOrders: 500}
	x.f.ratings[idfixture.Store(1)] = RatingStats{Count: 50, Average: 4.8}

	if n := x.recompute(t); n != 4 {
		t.Fatalf("candidates = %d", n)
	}
	if len(x.f.productAt) != 1 || !x.f.productAt[0].Equal(x.clock()) {
		t.Fatalf("product port 要用重算開始時的模組時鐘 %v 詢問：%v", x.clock(), x.f.productAt)
	}
	if !slices.Equal(x.f.orderDays, []int{30}) {
		t.Fatalf("order stats must be asked once for 30 days: %v", x.f.orderDays)
	}
	if got := x.count(t, "SELECT count(*) FROM discovery.seller_scores WHERE formula_version = 1 AND computed_at = $1", x.clock()); got != 4 {
		t.Fatalf("rows with version and computed_at = %d", got)
	}
	if x.count(t, "SELECT count(*) FROM discovery.seller_scores WHERE rating_average IS NULL AND rating_count = 0") != 3 ||
		x.count(t, "SELECT count(*) FROM discovery.seller_scores WHERE store_id = '00000000-0000-7000-800c-000000000001' AND rating_count = 50 AND rating_average = 4.8 AND distinct_buyers = 40 AND qualifying_orders = 60") != 1 {
		t.Fatal("stored inputs do not match")
	}
	if x.count(t, "SELECT count(*) FROM discovery.seller_scores WHERE store_id = '00000000-0000-7000-800c-000000000063'") != 0 {
		t.Fatal("store without public products must not be stored")
	}
	rec, err := x.module.RecommendedSellers(context.Background(), 10)
	if err != nil {
		t.Fatal(err)
	}
	got := rec.Sellers
	if idList := storeIDs(got); !slices.Equal(idList, []ids.StoreID{idfixture.Store(1), idfixture.Store(3), idfixture.Store(2), idfixture.Store(4)}) {
		t.Fatalf("order = %v", idList)
	}
	if got[0].RecentOrders != 60 || got[1].RecentOrders != 0 {
		t.Fatalf("recent orders: %+v", got)
	}
	if rec.ComputedAt == nil || !rec.ComputedAt.Equal(x.clock()) {
		t.Fatalf("ComputedAt = %v, want the run's start %v", rec.ComputedAt, x.clock())
	}
	if x.count(t, "SELECT count(*) FROM discovery.seller_scores WHERE store_id = '00000000-0000-7000-800c-000000000004' AND reliability_penalty > 0.5") != 1 {
		t.Fatal("penalty not stored")
	}
}

func TestStoresWithoutPublicProductsOrExposureAreNotCandidates(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	x.f.add(idfixture.Store(1), days(5))
	x.f.add(idfixture.Store(2), days(5))
	x.f.exposable[idfixture.Store(3)] = days(5)
	x.f.public = append(x.f.public, idfixture.Store(4))
	if n := x.recompute(t); n != 2 {
		t.Fatalf("candidates = %d", n)
	}
	if got := x.recommended(t, 10); !slices.Equal(got, []ids.StoreID{idfixture.Store(2), idfixture.Store(1)}) {
		t.Fatalf("got %v", got)
	}
}

func TestReplaceDropsStoresThatAreNoLongerCandidatesAndEmptyClears(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	x.f.add(idfixture.Store(1), days(5))
	x.f.add(idfixture.Store(2), days(5))
	x.recompute(t)
	x.f.public = []ids.StoreID{idfixture.Store(2)}
	x.recompute(t)
	if got := x.recommended(t, 10); !slices.Equal(got, []ids.StoreID{idfixture.Store(2)}) {
		t.Fatalf("got %v", got)
	}
	x.f.public = nil
	if n := x.recompute(t); n != 0 {
		t.Fatalf("candidates = %d", n)
	}
	if got := x.recommended(t, 10); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestUpstreamFailureKeepsThePreviousSnapshot(t *testing.T) {
	t.Parallel()
	boom := errors.New("upstream down")
	cases := map[string]func(*fakes){
		"product": func(f *fakes) { f.productErr = boom },
		"order":   func(f *fakes) { f.orderErr = boom },
		"seller":  func(f *fakes) { f.sellerErr = boom },
		"review":  func(f *fakes) { f.ratingErr[idfixture.Store(2)] = boom },
	}
	for name, breakIt := range cases {
		t.Run(name, func(t *testing.T) {
			x := newFixture(t)
			x.f.add(idfixture.Store(1), days(5))
			x.f.add(idfixture.Store(2), days(3))
			x.f.orders[idfixture.Store(1)] = OrderStats{StoreID: idfixture.Store(1), DistinctBuyers: 5, QualifyingOrders: 5}
			x.recompute(t)
			before := x.recommended(t, 10)

			x.f.add(idfixture.Store(3), days(1))
			breakIt(x.f)
			if _, err := x.module.RecomputeSellerScores(context.Background()); !errors.Is(err, boom) {
				t.Fatalf("err = %v", err)
			}
			x.f.sellerErr = nil
			if got := x.recommended(t, 10); !slices.Equal(got, before) {
				t.Fatalf("snapshot changed: %v -> %v", before, got)
			}
			if x.count(t, "SELECT count(*) FROM discovery.seller_scores") != 2 {
				t.Fatal("row count changed")
			}
		})
	}
}

func TestFailedRatingIsNeverTurnedIntoZero(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	for n := int64(1); n <= int64(30); n++ {
		id := idfixture.Store(n)
		x.f.add(id, days(5))
	}
	x.f.ratingErr[idfixture.Store(17)] = errors.New("review down")
	if _, err := x.module.RecomputeSellerScores(context.Background()); err == nil {
		t.Fatal("a failed rating fetch must fail the run")
	}
	if x.count(t, "SELECT count(*) FROM discovery.seller_scores") != 0 {
		t.Fatal("nothing may be written when a rating fetch failed")
	}
}

func TestRatingsAreFetchedInBatchesOfAtMostOneHundredAndEveryCandidateIsAskedOnce(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	for n := int64(1); n <= int64(250); n++ {
		id := idfixture.Store(n)
		x.f.add(id, days(5))
	}
	x.f.ratings[idfixture.Store(7)] = RatingStats{Count: 3, Average: 4}
	x.f.ratings[idfixture.Store(250)] = RatingStats{Count: 12, Average: 5}
	if n := x.recompute(t); n != 250 {
		t.Fatalf("candidates = %d", n)
	}
	if !slices.Equal(x.f.ratingBatches, []int{100, 100, 50}) {
		t.Fatalf("rating batches = %v", x.f.ratingBatches)
	}
	if x.count(t, "SELECT count(*) FROM discovery.seller_scores WHERE rating_count > 0") != 2 ||
		x.count(t, "SELECT count(*) FROM discovery.seller_scores WHERE store_id = '00000000-0000-7000-800c-0000000000fa' AND rating_count = 12 AND rating_average = 5") != 1 {
		t.Fatal("ratings not stored as returned")
	}
}

func TestReviewReturningAnUnaskedStoreFailsTheRun(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	x.f.add(idfixture.Store(1), days(5))
	x.recompute(t)
	x.f.ratingExtra[idfixture.Store(999)] = RatingStats{Count: 1, Average: 5}
	x.advance(time.Minute)
	if _, err := x.module.RecomputeSellerScores(context.Background()); err == nil || !strings.Contains(err.Error(), "review") {
		t.Fatalf("a contract violation must fail the run and name the upstream: %v", err)
	}
	if x.count(t, "SELECT count(*) FROM discovery.seller_scores") != 1 {
		t.Fatal("the previous snapshot must be kept")
	}
}

func TestEligibilityIsAskedInBatchesOfAtMostMaxBatchSize(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	for n := int64(1); n <= int64(250); n++ {
		id := idfixture.Store(n)
		x.f.add(id, days(5))
	}
	if n := x.recompute(t); n != 250 {
		t.Fatalf("candidates = %d", n)
	}
	if !slices.Equal(x.f.sellerBatch, []int{100, 100, 50}) {
		t.Fatalf("batches = %v", x.f.sellerBatch)
	}
}

func TestStoreSuspendedAfterTheRunIsFilteredAtReadTime(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	x.f.add(idfixture.Store(1), days(1))
	x.f.add(idfixture.Store(2), days(2))
	x.f.add(idfixture.Store(3), days(3))
	x.recompute(t)
	if got := x.recommended(t, 10); !slices.Equal(got, []ids.StoreID{idfixture.Store(1), idfixture.Store(2), idfixture.Store(3)}) {
		t.Fatalf("before: %v", got)
	}
	x.f.suspend(idfixture.Store(1))
	if got := x.recommended(t, 10); !slices.Equal(got, []ids.StoreID{idfixture.Store(2), idfixture.Store(3)}) {
		t.Fatalf("after suspension: %v", got)
	}
	if x.count(t, "SELECT count(*) FROM discovery.seller_scores") != 3 {
		t.Fatal("the snapshot itself is untouched by a read")
	}
}

func TestLimitMustBeBetweenOneAndFifty(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	for _, limit := range []int{-1, 0, 51, 1000} {
		_, err := x.module.RecommendedSellers(context.Background(), limit)
		if apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("limit %d: err = %v", limit, err)
		}
	}
	for _, limit := range []int{1, 50} {
		if _, err := x.module.RecommendedSellers(context.Background(), limit); err != nil {
			t.Errorf("limit %d: %v", limit, err)
		}
	}
}

func TestReadPagesPastManyFilteredTopRows(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	const total = int64(260)
	for n := int64(1); n <= total; n++ {
		i := idfixture.Store(n)
		x.f.add(i, clock.Add(-time.Duration(n)*time.Hour))
	}
	x.recompute(t)
	for n := int64(1); n <= int64(150); n++ {
		i := idfixture.Store(n)
		x.f.suspend(i)
	}
	x.f.sellerBatch = nil
	got := x.recommended(t, 50)
	want := make([]ids.StoreID, 50)
	for i := range want {
		want[i] = idfixture.Store(int64(151 + i))
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v", got)
	}
	if len(x.f.sellerBatch) != 2 || slices.Max(x.f.sellerBatch) > seller.MaxBatchSize {
		t.Fatalf("eligibility batches = %v", x.f.sellerBatch)
	}

	for n := int64(151); n <= total; n++ {
		i := idfixture.Store(n)
		x.f.suspend(i)
	}
	x.f.sellerBatch = nil
	if got := x.recommended(t, 50); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
	if len(x.f.sellerBatch) != 3 {
		t.Fatalf("pages = %v", x.f.sellerBatch)
	}
}

func TestEqualScoresOrderByPublishedAtThenStoreIDDescending(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	x.f.add(idfixture.Store(5), days(100))
	x.f.add(idfixture.Store(9), days(100))
	x.f.add(idfixture.Store(2), days(50))
	x.f.add(idfixture.Store(7), days(100))
	x.recompute(t)
	if got := x.recommended(t, 10); !slices.Equal(got, []ids.StoreID{idfixture.Store(2), idfixture.Store(9), idfixture.Store(7), idfixture.Store(5)}) {
		t.Fatalf("got %v", got)
	}
}

func TestEmptySnapshotReadsAsEmpty(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	if got := x.recommended(t, 10); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestEligibilityErrorAtReadTimeFailsTheRead(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	x.f.add(idfixture.Store(1), days(1))
	x.recompute(t)
	x.f.sellerErr = fmt.Errorf("seller down")
	if _, err := x.module.RecommendedSellers(context.Background(), 5); err == nil {
		t.Fatal("exposure must fail closed")
	}
}

func (x *fixture) insertScore(id ids.StoreID, score, demand string, ratingCount int, ratingAverage string) error {
	_, err := x.d.Pool().Exec(context.Background(), fmt.Sprintf(`INSERT INTO discovery.seller_scores
		(store_id, score, demand, quality, reliability_penalty, newness, distinct_buyers, qualifying_orders, seller_cancelled_orders, rating_count, rating_average, published_at, formula_version, computed_at)
		VALUES ('%s', %s, %s, 0, 0, 0, 0, 0, 0, %d, %s, now(), 1, now())`, id, score, demand, ratingCount, ratingAverage))
	return err
}

func TestSchemaChecksComponentsAndFiniteScoreButNotTheFormulaWeights(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	if err := x.insertScore(idfixture.Store(1), "0", "1.5", 0, "NULL"); err == nil {
		t.Fatal("component above 1 accepted")
	}
	if err := x.insertScore(idfixture.Store(2), "0", "0", 0, "4"); err == nil {
		t.Fatal("rating average without reviews accepted")
	}
	for _, bad := range []string{"'NaN'", "'Infinity'", "'-Infinity'"} {
		if err := x.insertScore(idfixture.Store(3), bad, "0", 0, "NULL"); err == nil {
			t.Fatalf("score %s accepted", bad)
		}
	}
	for i, ok := range []string{"-3", "0", "7.5"} {
		if err := x.insertScore(idfixture.Store(int64(10+i)), ok, "0", 0, "NULL"); err != nil {
			t.Fatalf("finite score %s rejected: %v", ok, err)
		}
	}
}

func TestSchemaUsesExplicitRangeComparisons(t *testing.T) {
	schema, err := os.ReadFile("db/schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToUpper(string(schema)), " BETWEEN ") {
		t.Fatal("range checks must use explicit lower and upper comparisons")
	}
}

func TestSchemaBoundsTheRecordedError(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	exec := func(sql string) error {
		_, err := x.d.Pool().Exec(context.Background(), sql)
		return err
	}
	if err := exec(`INSERT INTO discovery.recompute_state (job, last_attempt_started_at, last_failed_at, last_error) VALUES ('seller_scores', now(), now(), '')`); err == nil {
		t.Fatal("empty error accepted")
	}
	if err := exec(`INSERT INTO discovery.recompute_state (job, last_attempt_started_at, last_failed_at, last_error) VALUES ('seller_scores', now(), now(), repeat('x', 501))`); err == nil {
		t.Fatal("error over 500 characters accepted")
	}
	if err := exec(`INSERT INTO discovery.recompute_state (job, last_attempt_started_at, last_failed_at) VALUES ('seller_scores', now(), now())`); err == nil {
		t.Fatal("a failure time without an error accepted")
	}
}

func TestNewnessCountsFromTheFirstExposableDay(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	runAt := x.clock().Add(time.Minute)
	x.f.add(idfixture.Store(1), runAt)
	x.f.add(idfixture.Store(2), runAt.AddDate(0, 0, -29))
	x.f.add(idfixture.Store(3), runAt.AddDate(0, 0, -400))
	x.f.add(idfixture.Store(4), runAt.AddDate(0, 0, -200))
	x.recompute(t)
	if x.count(t, "SELECT count(*) FROM discovery.seller_scores WHERE store_id = '00000000-0000-7000-800c-000000000001' AND newness = 1") != 1 {
		t.Fatal("a store on its first exposable day must get the full newness")
	}
	if x.count(t, "SELECT count(*) FROM discovery.seller_scores WHERE store_id = '00000000-0000-7000-800c-000000000002' AND newness > 0 AND newness < 0.1") != 1 {
		t.Fatal("a store 29 days into its exposure must have almost none left")
	}
	if got := x.recommended(t, 10); !slices.Equal(got, []ids.StoreID{idfixture.Store(1), idfixture.Store(2), idfixture.Store(4), idfixture.Store(3)}) {
		t.Fatalf("got %v", got)
	}
	if x.count(t, "SELECT count(*) FROM discovery.seller_scores WHERE store_id = '00000000-0000-7000-800c-000000000001' AND published_at = $1", runAt) != 1 {
		t.Fatal("published_at not stored as returned by seller")
	}
}

func TestRankedSellersCarryTheFactsUsedForRanking(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	x.f.add(idfixture.Store(1), days(100))
	x.f.add(idfixture.Store(2), days(100))
	x.f.orders[idfixture.Store(1)] = OrderStats{StoreID: idfixture.Store(1), DistinctBuyers: 4, QualifyingOrders: 9}
	x.f.ratings[idfixture.Store(1)] = RatingStats{Count: 50, Average: 4.8}
	x.recompute(t)
	rec, err := x.module.RecommendedSellers(context.Background(), 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.Sellers) != 2 {
		t.Fatalf("sellers = %+v", rec.Sellers)
	}
	a, b := rec.Sellers[0], rec.Sellers[1]
	if a.StoreID != idfixture.Store(1) || a.RecentOrders != 9 {
		t.Fatalf("first = %+v", a)
	}
	if b.StoreID != idfixture.Store(2) || b.RecentOrders != 0 {
		t.Fatalf("second = %+v", b)
	}
}

func TestFreshnessDistinguishesNeverComputedFromNoEligibleStores(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	ctx := context.Background()
	rec, err := x.module.RecommendedSellers(ctx, 10)
	if err != nil || rec.ComputedAt != nil || len(rec.Sellers) != 0 || rec.Sellers == nil {
		t.Fatalf("never attempted: %+v err=%v", rec, err)
	}

	x.f.productErr = errors.New("catalog is down")
	x.advance(time.Minute)
	if _, err := x.module.RecomputeSellerScores(ctx); err == nil || !strings.Contains(err.Error(), "product") {
		t.Fatalf("the failure must name the upstream: %v", err)
	}
	rec, err = x.module.RecommendedSellers(ctx, 10)
	if err != nil || rec.ComputedAt != nil {
		t.Fatalf("only failures: %+v err=%v", rec, err)
	}
	var failedAt time.Time
	var lastErr string
	if err := x.d.Pool().QueryRow(ctx, "SELECT last_failed_at, last_error FROM discovery.recompute_state WHERE job = 'seller_scores' AND last_succeeded_at IS NULL").Scan(&failedAt, &lastErr); err != nil {
		t.Fatal(err)
	}
	if !failedAt.Equal(x.clock()) || !strings.Contains(lastErr, "product") || !strings.Contains(lastErr, "catalog is down") {
		t.Fatalf("failure state: %v %q", failedAt, lastErr)
	}

	x.f.productErr = nil
	x.recompute(t)
	succeededAt := x.clock()
	rec, err = x.module.RecommendedSellers(ctx, 10)
	if err != nil || rec.ComputedAt == nil || !rec.ComputedAt.Equal(succeededAt) || len(rec.Sellers) != 0 {
		t.Fatalf("computed with no stores: %+v err=%v", rec, err)
	}

	x.f.orderErr = errors.New(strings.Repeat("訂單服務壞了", 400))
	x.advance(time.Minute)
	if _, err := x.module.RecomputeSellerScores(ctx); err == nil {
		t.Fatal("expected failure")
	}
	rec, err = x.module.RecommendedSellers(ctx, 10)
	if err != nil || rec.ComputedAt == nil || !rec.ComputedAt.Equal(succeededAt) {
		t.Fatalf("after a later failure: %+v err=%v", rec, err)
	}
	var n int
	var started, finished, attempt, failed time.Time
	if err := x.d.Pool().QueryRow(ctx, `SELECT char_length(last_error), last_succeeded_started_at, last_succeeded_at, last_attempt_started_at, last_failed_at
		FROM discovery.recompute_state WHERE job = 'seller_scores'`).Scan(&n, &started, &finished, &attempt, &failed); err != nil {
		t.Fatal(err)
	}
	if n != 500 || !started.Equal(succeededAt) || !finished.Equal(succeededAt) || !attempt.Equal(x.clock()) || !failed.Equal(x.clock()) {
		t.Fatalf("state: len=%d started=%v finished=%v attempt=%v failed=%v", n, started, finished, attempt, failed)
	}
}

func TestAnOlderRunFinishingLaterDoesNotOverwriteANewerSnapshot(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	ctx := context.Background()
	for n := int64(1); n <= int64(3); n++ {
		id := idfixture.Store(n)
		x.f.add(id, days(100))
	}
	x.f.ratings[idfixture.Store(1)] = RatingStats{Count: 10, Average: 5}

	entered, release := make(chan struct{}), make(chan struct{})
	x.f.onOrders = func() {
		close(entered)
		<-release
	}
	x.advance(time.Minute)
	startedA := x.clock()
	type outcome struct {
		r   RecomputeResult
		err error
	}
	doneA := make(chan outcome, 1)
	go func() {
		r, err := x.module.RecomputeSellerScores(ctx)
		doneA <- outcome{r, err}
	}()
	<-entered

	x.f.mu.Lock()
	delete(x.f.ratings, idfixture.Store(1))
	x.f.ratings[idfixture.Store(3)] = RatingStats{Count: 10, Average: 5}
	x.f.mu.Unlock()
	x.advance(time.Minute)
	startedB := x.clock()
	rb, err := x.module.RecomputeSellerScores(ctx)
	if err != nil || !rb.Written {
		t.Fatalf("B: %+v err=%v", rb, err)
	}
	close(release)
	oa := <-doneA
	if oa.err != nil {
		t.Fatalf("A: %v", oa.err)
	}
	if oa.r.Written {
		t.Fatal("the older run must discard its result")
	}
	if got := x.logs.attr(slog.LevelInfo, "started_at"); len(got) != 1 {
		t.Fatalf("discard must be logged once: %v", got)
	}
	rec, err := x.module.RecommendedSellers(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Sellers[0].StoreID != idfixture.Store(3) {
		t.Fatalf("B's snapshot was overwritten by A: %+v", rec.Sellers)
	}
	if rec.ComputedAt == nil || !rec.ComputedAt.Equal(startedB) || startedB.Equal(startedA) {
		t.Fatalf("ComputedAt=%v, want B's start %v (A started %v)", rec.ComputedAt, startedB, startedA)
	}
	if x.count(t, "SELECT count(*) FROM discovery.seller_scores WHERE computed_at <> $1", startedB) != 0 {
		t.Fatal("rows from two runs mixed")
	}

	x.f.mu.Lock()
	x.f.ratings = map[ids.StoreID]RatingStats{idfixture.Store(1): {Count: 10, Average: 1}, idfixture.Store(2): {Count: 10, Average: 5}}
	x.f.mu.Unlock()
	x.recompute(t)
	if got := x.recommended(t, 1); !slices.Equal(got, []ids.StoreID{idfixture.Store(2)}) {
		t.Fatalf("got %v", got)
	}
}

func TestReadSeesOneSnapshotEvenWhenARecomputeCommitsBetweenPages(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	ctx := context.Background()
	const total = int64(150)
	for n := int64(1); n <= total; n++ {
		i := idfixture.Store(n)
		x.f.add(i, x.clock().Add(-time.Duration(n)*time.Hour))
	}
	x.recompute(t)
	snapshotA := *mustComputedAt(t, x, ctx)
	for n := int64(1); n <= int64(100); n++ {
		i := idfixture.Store(n)
		x.f.suspend(i)
	}
	x.f.onSeller = func() {
		x.f.mu.Lock()
		x.f.orders[idfixture.Store(120)] = OrderStats{StoreID: idfixture.Store(120), DistinctBuyers: 500, QualifyingOrders: 500}
		x.f.mu.Unlock()
		x.advance(time.Minute)
		r, err := x.module.RecomputeSellerScores(context.Background())
		if err != nil || !r.Written {
			t.Errorf("concurrent recompute: %+v err=%v", r, err)
		}
	}
	rec, err := x.module.RecommendedSellers(ctx, 50)
	if err != nil {
		t.Fatal(err)
	}
	want := make([]ids.StoreID, 50)
	for i := range want {
		want[i] = idfixture.Store(int64(101 + i))
	}
	if got := storeIDs(rec.Sellers); !slices.Equal(got, want) {
		t.Fatalf("read mixed two snapshots: %v", got)
	}
	if rec.ComputedAt == nil || !rec.ComputedAt.Equal(snapshotA) {
		t.Fatalf("ComputedAt=%v belongs to a different snapshot than the rows (want %v)", rec.ComputedAt, snapshotA)
	}
	next, err := x.module.RecommendedSellers(ctx, 5)
	if err != nil {
		t.Fatal(err)
	}
	if next.Sellers[0].StoreID != idfixture.Store(120) || next.ComputedAt == nil || !next.ComputedAt.After(snapshotA) {
		t.Fatalf("next read: %+v computedAt=%v", next.Sellers, next.ComputedAt)
	}
}

func mustComputedAt(t *testing.T, x *fixture, ctx context.Context) *time.Time {
	t.Helper()
	rec, err := x.module.RecommendedSellers(ctx, 1)
	if err != nil || rec.ComputedAt == nil {
		t.Fatalf("no snapshot: %+v err=%v", rec, err)
	}
	return rec.ComputedAt
}
