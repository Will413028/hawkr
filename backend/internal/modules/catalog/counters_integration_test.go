//go:build integration

package catalog

import (
	"errors"
	"math"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (f *productFixture) counters(id ids.ProductID) Product {
	f.t.Helper()
	p, err := f.m.AdminProduct(f.ct, id)
	if err != nil {
		f.t.Fatal(err)
	}
	return p
}

func setRating(f *productFixture, id ids.ProductID, average float64, count int32) error {
	_, _, err := f.m.SetRating(f.ct, id, average, count)
	return err
}

func TestSetRatingReportsTheStoreAndSkipsAnUnchangedRating(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	p := f.create(storeID, acct, f.input("不變的評分"))
	updatedAt := func() time.Time {
		var at time.Time
		if err := f.d.Pool().QueryRow(f.ct, "SELECT updated_at FROM catalog.products WHERE id = $1", p.ID).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}

	if store, changed, err := f.m.SetRating(f.ct, p.ID, 4.5, 10); err != nil || !changed || store != storeID {
		t.Fatalf("第一次寫入：store=%s changed=%v err=%v", store, changed, err)
	}
	written := updatedAt()
	if store, changed, err := f.m.SetRating(f.ct, p.ID, 4.5, 10); err != nil || changed || store != storeID {
		t.Fatalf("值相同不改：store=%s changed=%v err=%v", store, changed, err)
	}
	if got := updatedAt(); !got.Equal(written) {
		t.Fatalf("值相同不能動 updated_at：%v -> %v", written, got)
	}
	for _, c := range []struct {
		average float64
		count   int32
	}{{4.5, 11}, {4, 11}} {
		if _, changed, err := f.m.SetRating(f.ct, p.ID, c.average, c.count); err != nil || !changed {
			t.Fatalf("只有一個欄位不同也要寫入 %+v：changed=%v err=%v", c, changed, err)
		}
	}
}

func TestSetRatingWritesAbsoluteValuesNotASum(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	p := f.create(storeID, acct, f.input("評分"))

	if err := setRating(f, p.ID, 4.5, 10); err != nil {
		t.Fatal(err)
	}
	if err := setRating(f, p.ID, 3.25, 4); err != nil {
		t.Fatal(err)
	}
	got := f.counters(p.ID)
	if got.RatingAverage != 3.25 || got.ReviewCount != 4 {
		t.Fatalf("the second absolute value replaces the first: average %v count %d, want 3.25 / 4", got.RatingAverage, got.ReviewCount)
	}
	if got.Version != p.Version {
		t.Fatalf("counters do not change the etag: %d vs %d", got.Version, p.Version)
	}

	if err := setRating(f, p.ID, 0, 0); err != nil {
		t.Fatal(err)
	}
	if got := f.counters(p.ID); got.RatingAverage != 0 || got.ReviewCount != 0 {
		t.Fatalf("reset: %v / %d", got.RatingAverage, got.ReviewCount)
	}
}

func TestSetRatingRejectsInvalidInputAndMissingProducts(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	p := f.create(storeID, acct, f.input("評分驗證"))
	if err := setRating(f, p.ID, 4, 2); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name    string
		id      ids.ProductID
		average float64
		count   int32
	}{
		{"nil product", ids.ProductID{}, 4, 1},
		{"above 5", p.ID, 5.01, 1},
		{"negative average", p.ID, -0.1, 1},
		{"NaN", p.ID, math.NaN(), 1},
		{"infinite", p.ID, math.Inf(1), 1},
		{"negative count", p.ID, 4, -1},
		{"average without reviews", p.ID, 3, 0},
	} {
		if err := setRating(f, c.id, c.average, c.count); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("%s: err = %v, want ErrInvalidInput", c.name, err)
		}
	}
	if got := f.counters(p.ID); got.RatingAverage != 4 || got.ReviewCount != 2 {
		t.Fatalf("rejected input must not write: %v / %d", got.RatingAverage, got.ReviewCount)
	}
	if err := setRating(f, ids.New[ids.ProductID](uuid.NewV7), 4, 1); !errors.Is(err, ErrProductNotFound) {
		t.Fatalf("unknown product = %v, want ErrProductNotFound", err)
	}
}

func TestRecordSalesCountsAnOrderOnce(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	a := f.create(storeID, acct, f.input("銷量甲"))
	b := f.create(storeID, acct, f.input("銷量乙"))

	items := []SalesItem{{ProductID: a.ID, Quantity: 2}, {ProductID: b.ID, Quantity: 1}, {ProductID: a.ID, Quantity: 3}}
	if err := f.m.RecordSales(f.ct, "ORD-1", items); err != nil {
		t.Fatal(err)
	}
	if got := f.counters(a.ID).SalesCount; got != 5 {
		t.Fatalf("two lines of the same product are summed: %d, want 5", got)
	}
	if err := f.m.RecordSales(f.ct, "ORD-1", items); err != nil {
		t.Fatal(err)
	}
	if err := f.m.RecordSales(f.ct, "ORD-1", []SalesItem{{ProductID: a.ID, Quantity: 9}}); err != nil {
		t.Fatal(err)
	}
	if a2, b2 := f.counters(a.ID).SalesCount, f.counters(b.ID).SalesCount; a2 != 5 || b2 != 1 {
		t.Fatalf("a resend of the same order_no counts once: %d / %d, want 5 / 1", a2, b2)
	}
	if err := f.m.RecordSales(f.ct, "ORD-2", []SalesItem{{ProductID: a.ID, Quantity: 4}}); err != nil {
		t.Fatal(err)
	}
	if got := f.counters(a.ID).SalesCount; got != 9 {
		t.Fatalf("a different order counts: %d, want 9", got)
	}
	if f.counters(a.ID).Version != a.Version {
		t.Fatal("sales do not change the etag")
	}
}

func TestRecordSalesRejectsBadInputAndRollsBackOnAMissingProduct(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	a := f.create(storeID, acct, f.input("銷量回滾"))
	ok := []SalesItem{{ProductID: a.ID, Quantity: 1}}

	for _, c := range []struct {
		name    string
		orderNo string
		items   []SalesItem
	}{
		{"empty order_no", "", ok},
		{"padded order_no", " ORD ", ok},
		{"no items", "ORD-BAD", nil},
		{"zero quantity", "ORD-BAD", []SalesItem{{ProductID: a.ID}}},
		{"nil product", "ORD-BAD", []SalesItem{{Quantity: 1}}},
	} {
		if err := f.m.RecordSales(f.ct, c.orderNo, c.items); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("%s: err = %v, want ErrInvalidInput", c.name, err)
		}
	}

	if err := f.m.RecordSales(f.ct, "ORD-MISSING", append([]SalesItem{{ProductID: ids.New[ids.ProductID](uuid.NewV7), Quantity: 1}}, ok...)); !errors.Is(err, ErrProductNotFound) {
		t.Fatalf("missing product = %v, want ErrProductNotFound", err)
	}
	if got := f.counters(a.ID).SalesCount; got != 0 {
		t.Fatalf("nothing counted after the rollback: %d", got)
	}
	if err := f.m.RecordSales(f.ct, "ORD-MISSING", ok); err != nil {
		t.Fatal(err)
	}
	if got := f.counters(a.ID).SalesCount; got != 1 {
		t.Fatalf("the order_no is not claimed by the failed attempt: %d, want 1", got)
	}
}
