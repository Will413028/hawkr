package candidate

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type fakeOpen struct {
	open map[ids.StoreID]struct{}
	err  error
	got  []ids.StoreID
}

func (f *fakeOpen) OpenStoreIDs(_ context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]struct{}, error) {
	f.got = storeIDs
	return f.open, f.err
}

func productID(n int64) ids.ProductID {
	return ids.MustParse[ids.ProductID](fmt.Sprintf("00000000-0000-7000-8000-%012d", n))
}

func found(idList ...ids.StoreID) []Hit {
	out := make([]Hit, 0, len(idList))
	for _, id := range idList {
		out = append(out, Hit{ProductID: productID(idfixture.Number(id.UUID()) * 100), StoreID: id})
	}
	return out
}

func hitStores(fs []Hit) []ids.StoreID {
	out := []ids.StoreID{}
	for _, f := range fs {
		out = append(out, f.StoreID)
	}
	return out
}

func TestKeepOpenDropsStoresThatAreNotOpen(t *testing.T) {
	gate := &fakeOpen{open: map[ids.StoreID]struct{}{idfixture.Store(30): {}, idfixture.Store(10): {}}}
	got, err := KeepOpen(context.Background(), gate, found(idfixture.Store(10), idfixture.Store(20), idfixture.Store(30)))
	if err != nil {
		t.Fatal(err)
	}
	if want := []ids.StoreID{idfixture.Store(10), idfixture.Store(30)}; !reflect.DeepEqual(hitStores(got), want) {
		t.Fatalf("候選 = %v，要 %v", hitStores(got), want)
	}
	if want := []ids.StoreID{idfixture.Store(10), idfixture.Store(20), idfixture.Store(30)}; !reflect.DeepEqual(gate.got, want) {
		t.Fatalf("查了 %v，要把全部都問過 %v", gate.got, want)
	}
}

func TestKeepOpenFailsClosed(t *testing.T) {
	boom := errors.New("boom")
	got, err := KeepOpen(context.Background(), &fakeOpen{err: boom}, found(idfixture.Store(1)))
	if !errors.Is(err, boom) || len(got) != 0 {
		t.Fatalf("got=%v err=%v", got, err)
	}
}

func TestKeepOpenWithNothingFoundSkipsTheLookup(t *testing.T) {
	gate := &fakeOpen{err: errors.New("不該被呼叫")}
	got, err := KeepOpen(context.Background(), gate, nil)
	if err != nil || got != nil {
		t.Fatalf("got=%v err=%v", got, err)
	}
}

func TestKeepOpenDeduplicatesStoresKeepingTheFirst(t *testing.T) {
	gate := &fakeOpen{open: map[ids.StoreID]struct{}{idfixture.Store(10): {}, idfixture.Store(20): {}}}
	in := found(idfixture.Store(10), idfixture.Store(20), idfixture.Store(10))
	in[2].ProductID = productID(7)
	got, err := KeepOpen(context.Background(), gate, in)
	if err != nil {
		t.Fatal(err)
	}
	if want := []ids.StoreID{idfixture.Store(10), idfixture.Store(20)}; !reflect.DeepEqual(hitStores(got), want) {
		t.Fatalf("候選 = %v，要 %v", hitStores(got), want)
	}
	if got[0].ProductID == productID(7) {
		t.Fatal("重複時要留第一筆")
	}
	if want := []ids.StoreID{idfixture.Store(10), idfixture.Store(20)}; !reflect.DeepEqual(gate.got, want) {
		t.Fatalf("查了 %v，要 %v", gate.got, want)
	}
}

const endCursor Cursor = "end"

type fakeSearcher struct {
	pages []Page
	err   map[int]error
	calls []Cursor
	query []Query
}

func (f *fakeSearcher) Page(_ context.Context, q Query, after Cursor) (Page, error) {
	f.calls = append(f.calls, after)
	f.query = append(f.query, q)
	i := 0
	if after != "" {
		if _, err := fmt.Sscanf(string(after), "p%d", &i); err != nil {
			return Page{}, fmt.Errorf("游標 %q 不是 fake 產生的", after)
		}
	}
	if err := f.err[i]; err != nil {
		return Page{}, err
	}
	if i >= len(f.pages) {
		return Page{}, nil
	}
	pg := f.pages[i]
	if pg.Next == endCursor {
		pg.Next = ""
	} else {
		pg.Next = Cursor(fmt.Sprintf("p%d", i+1))
	}
	return pg, nil
}

type fakeBlocks struct {
	blocked map[ids.StoreID]struct{}
	err     error
	batches [][]ids.StoreID
}

func (f *fakeBlocks) StoreIDsBlockingBuyer(_ context.Context, _ ids.BuyerID, storeIDs []ids.StoreID) (map[ids.StoreID]struct{}, error) {
	f.batches = append(f.batches, storeIDs)
	return f.blocked, f.err
}

type allOpen struct{}

func (allOpen) OpenStoreIDs(_ context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]struct{}, error) {
	out := map[ids.StoreID]struct{}{}
	for _, id := range storeIDs {
		out[id] = struct{}{}
	}
	return out, nil
}

func seq(from ids.StoreID, to ids.StoreID) []Hit {
	var out []Hit
	for n := idfixture.Number(from.UUID()); n <= idfixture.Number(to.UUID()); n++ {
		out = append(out, Hit{ProductID: productID(n * 100), StoreID: idfixture.Store(n)})
	}
	return out
}

func search(t *testing.T, s Searcher, open OpenStores, b BlockedStores) ([]Hit, error) {
	t.Helper()
	return Search(context.Background(), s, open, b, idfixture.Buyer(5), Query{CategoryID: ids.From[ids.CategoryID](productID(9).UUID())})
}

func TestSearchStopsOnceTwentyStoresAreKept(t *testing.T) {
	s := &fakeSearcher{pages: []Page{{Hits: seq(idfixture.Store(1), idfixture.Store(15))}, {Hits: seq(idfixture.Store(16), idfixture.Store(30))}, {Hits: seq(idfixture.Store(31), idfixture.Store(45))}}}
	got, err := search(t, s, allOpen{}, &fakeBlocks{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != MaxStores || got[0].StoreID != idfixture.Store(1) || got[MaxStores-1].StoreID != idfixture.Store(20) {
		t.Fatalf("stores = %v", hitStores(got))
	}
	if !reflect.DeepEqual(s.calls, []Cursor{"", "p1"}) {
		t.Fatalf("pages = %v，滿 20 家就不再翻頁", s.calls)
	}
}

func TestSearchStopsAtAShortLastPage(t *testing.T) {
	s := &fakeSearcher{pages: []Page{{Hits: seq(idfixture.Store(1), idfixture.Store(3)), Next: endCursor}, {Hits: seq(idfixture.Store(4), idfixture.Store(6))}}}
	got, err := search(t, s, allOpen{}, &fakeBlocks{})
	if err != nil || len(got) != 3 || !reflect.DeepEqual(s.calls, []Cursor{""}) {
		t.Fatalf("got=%v err=%v pages=%v", hitStores(got), err, s.calls)
	}
}

func TestSearchStopsAfterMaxPages(t *testing.T) {
	var pages []Page
	for p := range int64(8) {
		pages = append(pages, Page{Hits: seq(idfixture.Store(p*2+1), idfixture.Store(p*2+2))})
	}
	s := &fakeSearcher{pages: pages}
	got, err := search(t, s, allOpen{}, &fakeBlocks{})
	if err != nil || len(got) != 2*MaxPages || !reflect.DeepEqual(s.calls, []Cursor{"", "p1", "p2", "p3", "p4"}) {
		t.Fatalf("got=%d err=%v pages=%v", len(got), err, s.calls)
	}
}

func TestSearchKeepsTheFirstProductOfEachStore(t *testing.T) {
	s := &fakeSearcher{pages: []Page{
		{Hits: []Hit{{ProductID: productID(1), StoreID: idfixture.Store(10)}, {ProductID: productID(2), StoreID: idfixture.Store(10)}, {ProductID: productID(3), StoreID: idfixture.Store(20)}}},
		{Hits: []Hit{{ProductID: productID(4), StoreID: idfixture.Store(20)}, {ProductID: productID(5), StoreID: idfixture.Store(30)}}, Next: endCursor},
	}}
	got, err := search(t, s, allOpen{}, &fakeBlocks{})
	if err != nil {
		t.Fatal(err)
	}
	want := []Hit{{ProductID: productID(1), StoreID: idfixture.Store(10)}, {ProductID: productID(3), StoreID: idfixture.Store(20)}, {ProductID: productID(5), StoreID: idfixture.Store(30)}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got = %v，要 %v", got, want)
	}
}

func TestSearchDropsClosedAndBlockingStoresBeforeCounting(t *testing.T) {
	s := &fakeSearcher{pages: []Page{{Hits: seq(idfixture.Store(1), idfixture.Store(6)), Next: endCursor}}}
	open := &fakeOpen{open: map[ids.StoreID]struct{}{idfixture.Store(1): {}, idfixture.Store(2): {}, idfixture.Store(3): {}, idfixture.Store(4): {}, idfixture.Store(5): {}}}
	blocks := &fakeBlocks{blocked: map[ids.StoreID]struct{}{idfixture.Store(2): {}}}
	got, err := search(t, s, open, blocks)
	if err != nil {
		t.Fatal(err)
	}
	if want := []ids.StoreID{idfixture.Store(1), idfixture.Store(3), idfixture.Store(4), idfixture.Store(5)}; !reflect.DeepEqual(hitStores(got), want) {
		t.Fatalf("stores = %v，要 %v", hitStores(got), want)
	}
	if want := []ids.StoreID{idfixture.Store(1), idfixture.Store(2), idfixture.Store(3), idfixture.Store(4), idfixture.Store(5)}; len(blocks.batches) != 1 || !reflect.DeepEqual(blocks.batches[0], want) {
		t.Fatalf("封鎖只查通過 KeepOpen 的店：%v", blocks.batches)
	}
}

func TestSearchCountsOnlyFilteredStoresTowardTheCap(t *testing.T) {
	blocked := map[ids.StoreID]struct{}{}
	for n := int64(1); n <= int64(10); n++ {
		i := idfixture.Store(n)
		blocked[i] = struct{}{}
	}
	s := &fakeSearcher{pages: []Page{{Hits: seq(idfixture.Store(1), idfixture.Store(15))}, {Hits: seq(idfixture.Store(16), idfixture.Store(40))}}}
	got, err := search(t, s, allOpen{}, &fakeBlocks{blocked: blocked})
	if err != nil || len(got) != MaxStores || got[0].StoreID != idfixture.Store(11) || !reflect.DeepEqual(s.calls, []Cursor{"", "p1"}) {
		t.Fatalf("got=%v err=%v pages=%v", hitStores(got), err, s.calls)
	}
}

func TestSearchFailsWhenAFilterOrAPageFails(t *testing.T) {
	boom := errors.New("boom")
	pages := []Page{{Hits: seq(idfixture.Store(1), idfixture.Store(2))}, {Hits: seq(idfixture.Store(3), idfixture.Store(4)), Next: endCursor}}
	for name, c := range map[string]struct {
		s *fakeSearcher
		o OpenStores
		b BlockedStores
	}{
		"blocks":     {&fakeSearcher{pages: pages}, allOpen{}, &fakeBlocks{err: boom}},
		"open":       {&fakeSearcher{pages: pages}, &fakeOpen{err: boom}, &fakeBlocks{}},
		"first page": {&fakeSearcher{pages: pages, err: map[int]error{0: boom}}, allOpen{}, &fakeBlocks{}},
		"later page": {&fakeSearcher{pages: pages, err: map[int]error{1: boom}}, allOpen{}, &fakeBlocks{}},
	} {
		got, err := search(t, c.s, c.o, c.b)
		if !errors.Is(err, boom) || got != nil {
			t.Errorf("%s：got=%v err=%v，任一失敗整次搜尋失敗", name, got, err)
		}
	}
}

func TestSearchPassesTheQueryThrough(t *testing.T) {
	s := &fakeSearcher{pages: []Page{{Next: endCursor}}}
	if _, err := Search(context.Background(), s, allOpen{}, &fakeBlocks{}, idfixture.Buyer(5), Query{Keyword: "高麗菜"}); err != nil {
		t.Fatal(err)
	}
	if len(s.query) != 1 || s.query[0] != (Query{Keyword: "高麗菜"}) {
		t.Fatalf("query = %v", s.query)
	}
}
