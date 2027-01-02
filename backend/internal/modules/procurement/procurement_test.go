package procurement_test

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	platformretention "github.com/Will413028/hawkr/backend/internal/platform/retention"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/retention"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/run"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type fakeSellers struct {
	calls        [][]ids.StoreID
	exposable    map[ids.StoreID]bool
	blocking     map[ids.StoreID]bool
	blockCalls   [][]ids.StoreID
	blockErrorOn int
}

func (f *fakeSellers) StoresBlockingBuyer(_ context.Context, _ ids.BuyerID, storeIDs []ids.StoreID) (map[ids.StoreID]bool, error) {
	f.blockCalls = append(f.blockCalls, append([]ids.StoreID(nil), storeIDs...))
	if f.blockErrorOn > 0 && len(f.blockCalls) == f.blockErrorOn {
		return nil, errors.New("boom")
	}
	out := map[ids.StoreID]bool{}
	for _, id := range storeIDs {
		if f.blocking[id] {
			out[id] = true
		}
	}
	return out, nil
}

func (f *fakeSellers) ExposableStores(_ context.Context, storeIDs []ids.StoreID) ([]seller.ExposableStore, error) {
	f.calls = append(f.calls, append([]ids.StoreID(nil), storeIDs...))
	var out []seller.ExposableStore
	for _, id := range storeIDs {
		if f.exposable[id] {
			out = append(out, seller.ExposableStore{StoreID: id})
		}
	}
	return out, nil
}

func TestOpenStoresBatchesBySellerLimit(t *testing.T) {
	fake := &fakeSellers{exposable: map[ids.StoreID]bool{idfixture.Store(1): true, idfixture.Store(int64(seller.MaxBatchSize) + 1): true}}
	idList := make([]ids.StoreID, 0, seller.MaxBatchSize+2)
	for i := range seller.MaxBatchSize + 2 {
		idList = append(idList, idfixture.Store(int64(i+1)))
	}
	got, err := procurement.NewOpenStores(fake).OpenStoreIDs(context.Background(), idList)
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.calls) != 2 {
		t.Fatalf("分了 %d 批，要 2 批", len(fake.calls))
	}
	for _, c := range fake.calls {
		if len(c) > seller.MaxBatchSize {
			t.Fatalf("一批 %d 個，超過上限 %d", len(c), seller.MaxBatchSize)
		}
	}
	if _, ok := got[idfixture.Store(1)]; !ok || len(got) != 2 {
		t.Fatalf("got = %v", got)
	}
}

func TestBlockedStoresBatchesBySellerLimitAndFailsClosed(t *testing.T) {
	last := idfixture.Store(int64(seller.MaxBatchSize) + 1)
	fake := &fakeSellers{blocking: map[ids.StoreID]bool{idfixture.Store(2): true, last: true}}
	idList := make([]ids.StoreID, 0, seller.MaxBatchSize+2)
	for i := range seller.MaxBatchSize + 2 {
		idList = append(idList, idfixture.Store(int64(i+1)))
	}
	got, err := procurement.NewBlockedStores(fake).StoreIDsBlockingBuyer(context.Background(), idfixture.Buyer(5), idList)
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.blockCalls) != 2 || len(fake.blockCalls[0]) > seller.MaxBatchSize {
		t.Fatalf("分批 = %d 批", len(fake.blockCalls))
	}
	if _, ok := got[idfixture.Store(2)]; !ok || len(got) != 2 {
		t.Fatalf("got = %v", got)
	}
	failing := &fakeSellers{blockErrorOn: 2}
	if got, err := procurement.NewBlockedStores(failing).StoreIDsBlockingBuyer(context.Background(), idfixture.Buyer(5), idList); err == nil || got != nil {
		t.Fatalf("第二批失敗要整個失敗：%v %v", got, err)
	}
}

type fakeSearch struct{}

func (fakeSearch) Page(context.Context, procurement.SearchQuery, procurement.SearchCursor) (procurement.SearchPage, error) {
	return procurement.SearchPage{}, nil
}

func TestNewWiresTheSearchExecutorWithoutAnLLMAndRejectsEachMissingSearchDependency(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	disabled := llm.New(llm.Procurement, llm.Config{}, log)
	searchOnly := procurement.NewFromWiring(newWiring(func(d *procurement.Wiring) {
		d.Taxonomy, d.Sellers, d.Search = noTaxonomy{}, &fakeSellers{}, fakeSearch{}
	}))
	if got := searchOnly.ExecutorTypes(); !slices.Equal(got, []string{run.RunTypeCandidateSearch, run.RunTypeResume}) {
		t.Errorf("只給搜尋相依：executors = %v，要登記 CANDIDATE_SEARCH 與 CLARIFICATION_RESUME", got)
	}
	turnOnly := procurement.NewFromWiring(newWiring(func(d *procurement.Wiring) { d.LLM, d.Taxonomy = disabled, noTaxonomy{} }))
	if got := turnOnly.ExecutorTypes(); !slices.Equal(got, []string{run.RunTypeResume, run.RunTypeTurn}) {
		t.Errorf("只給 TURN 相依：executors = %v，要登記 CLARIFICATION_RESUME 與 TURN", got)
	}
	for name, c := range map[string]struct {
		fn   func(*procurement.Wiring)
		want string
	}{
		"搜尋缺 Sellers":    {func(d *procurement.Wiring) { d.Taxonomy, d.Search = noTaxonomy{}, fakeSearch{} }, "Deps.Sellers"},
		"搜尋缺 Taxonomy":   {func(d *procurement.Wiring) { d.Sellers, d.Search = &fakeSellers{}, fakeSearch{} }, "Deps.Taxonomy"},
		"LLM 缺 Taxonomy": {func(d *procurement.Wiring) { d.LLM = disabled }, "Deps.Taxonomy"},
	} {
		func() {
			defer func() {
				msg, _ := recover().(string)
				if !strings.Contains(msg, c.want) {
					t.Errorf("%s：panic 訊息 %q 要指名 %s", name, msg, c.want)
				}
			}()
			procurement.NewFromWiring(newWiring(c.fn))
		}()
	}
}

func TestNewRegistersTheSearchExecutorAndRejectsPartialWiring(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	disabled := llm.New(llm.Procurement, llm.Config{}, log)
	full := procurement.NewFromWiring(newWiring(func(d *procurement.Wiring) {
		d.LLM, d.Taxonomy, d.Sellers, d.Search = disabled, noTaxonomy{}, &fakeSellers{}, fakeSearch{}
	}))
	if got := full.ExecutorTypes(); !slices.Equal(got, []string{run.RunTypeCandidateSearch, run.RunTypeResume, run.RunTypeTurn}) {
		t.Errorf("executors = %v，要登記 CANDIDATE_SEARCH、CLARIFICATION_RESUME 與 TURN", got)
	}
	for name, fn := range map[string]func(*procurement.Wiring){
		"沒有 Sellers":  func(d *procurement.Wiring) { d.LLM, d.Taxonomy, d.Search = disabled, noTaxonomy{}, fakeSearch{} },
		"沒有 Taxonomy": func(d *procurement.Wiring) { d.Sellers, d.Search = &fakeSellers{}, fakeSearch{} },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s：要 panic", name)
				}
			}()
			procurement.NewFromWiring(newWiring(fn))
		}()
	}
}

func testDeps() procurement.Deps {
	return procurement.Deps{
		Preservation: preservation.New(preservation.Deps{DB: new(db.DB), Now: time.Now}),
		DB:           new(db.DB), Now: time.Now, Logger: slog.New(slog.DiscardHandler), Events: events.NewBus(), Jobs: jobs.NewDiscard(),
		Sellers: &seller.Module{}, Orders: &ordering.Module{}, Buyers: &buyer.Module{}, Media: &media.Module{},
	}
}

func TestNewRejectsMissingRequiredDeps(t *testing.T) {
	cases := map[string]func(*procurement.Deps){
		"DB":      func(d *procurement.Deps) { d.DB = nil },
		"Now":     func(d *procurement.Deps) { d.Now = nil },
		"Logger":  func(d *procurement.Deps) { d.Logger = nil },
		"Events":  func(d *procurement.Deps) { d.Events = nil },
		"Media":   func(d *procurement.Deps) { d.Media = nil },
		"Jobs":    func(d *procurement.Deps) { d.Jobs = nil },
		"Sellers": func(d *procurement.Deps) { d.Sellers = nil },
		"Orders":  func(d *procurement.Deps) { d.Orders = nil },
		"Buyers":  func(d *procurement.Deps) { d.Buyers = nil },
	}
	for name, clear := range cases {
		d := testDeps()
		clear(&d)
		func() {
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "procurement.New：Deps."+name+" ") {
					t.Errorf("缺 Deps.%s 要在 New panic，訊息 %q", name, msg)
				}
			}()
			procurement.New(d)
		}()
	}
	procurement.New(testDeps())
}

func TestNewWorkerRejectsMissingRequiredDeps(t *testing.T) {
	full := func() procurement.WorkerDeps {
		d := testDeps()
		return procurement.WorkerDeps{
			Preservation: preservation.New(preservation.Deps{DB: d.DB, Now: d.Now}),
			DB:           d.DB, Now: d.Now, Logger: d.Logger, Events: d.Events, Jobs: d.Jobs, Sellers: d.Sellers, Orders: d.Orders,
			Entitlements: d.Buyers, Media: d.Media, Catalog: &catalog.Module{}, LLM: llm.NewFakeModel(llm.NewFake()),
		}
	}
	got := procurement.NewWorker(full()).ExecutorTypes()
	if !slices.Equal(got, []string{run.RunTypeCandidateSearch, run.RunTypeResume, run.RunTypeTurn}) {
		t.Errorf("worker 的 executors = %v", got)
	}
	for name, clear := range map[string]func(*procurement.WorkerDeps){
		"DB":           func(d *procurement.WorkerDeps) { d.DB = nil },
		"Now":          func(d *procurement.WorkerDeps) { d.Now = nil },
		"Logger":       func(d *procurement.WorkerDeps) { d.Logger = nil },
		"Events":       func(d *procurement.WorkerDeps) { d.Events = nil },
		"Jobs":         func(d *procurement.WorkerDeps) { d.Jobs = nil },
		"Sellers":      func(d *procurement.WorkerDeps) { d.Sellers = nil },
		"Orders":       func(d *procurement.WorkerDeps) { d.Orders = nil },
		"Entitlements": func(d *procurement.WorkerDeps) { d.Entitlements = nil },
		"Media":        func(d *procurement.WorkerDeps) { d.Media = nil },
		"Catalog":      func(d *procurement.WorkerDeps) { d.Catalog = nil },
		"LLM":          func(d *procurement.WorkerDeps) { d.LLM = llm.Model{} },
	} {
		d := full()
		clear(&d)
		func() {
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "procurement.NewWorker：Deps."+name+" ") {
					t.Errorf("缺 %s 要在 NewWorker panic，訊息 %q", name, msg)
				}
			}()
			procurement.NewWorker(d)
		}()
	}
}

func TestNewSubscriberRejectsMissingRequiredDeps(t *testing.T) {
	full := func() procurement.SubscriberDeps {
		d := testDeps()
		return procurement.SubscriberDeps{Preservation: preservation.New(preservation.Deps{DB: d.DB, Now: d.Now}), DB: d.DB, Now: d.Now, Logger: d.Logger, Events: d.Events, Jobs: d.Jobs, Media: d.Media}
	}
	if procurement.NewSubscriber(full()).RfqStorePortsWired() {
		t.Error("事件訂閱的組裝不接店家")
	}
	for name, clear := range map[string]func(*procurement.SubscriberDeps){
		"DB":     func(d *procurement.SubscriberDeps) { d.DB = nil },
		"Now":    func(d *procurement.SubscriberDeps) { d.Now = nil },
		"Logger": func(d *procurement.SubscriberDeps) { d.Logger = nil },
		"Events": func(d *procurement.SubscriberDeps) { d.Events = nil },
		"Jobs":   func(d *procurement.SubscriberDeps) { d.Jobs = nil },
		"Media":  func(d *procurement.SubscriberDeps) { d.Media = nil },
	} {
		d := full()
		clear(&d)
		func() {
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "procurement.NewSubscriber：Deps."+name+" ") {
					t.Errorf("缺 %s 要在 NewSubscriber panic，訊息 %q", name, msg)
				}
			}()
			procurement.NewSubscriber(d)
		}()
	}
}

func registered[T river.JobArgs](w *river.Workers) bool {
	return river.AddWorkerSafely(w, river.WorkFunc(func(context.Context, *river.Job[T]) error { return nil })) != nil
}

func TestAddWorkersRegistersTheRunReconcilerAndPurgeWorkers(t *testing.T) {
	m := procurement.New(testDeps())
	w := river.NewWorkers()
	m.AddWorkers(w)
	if !registered[run.RunArgs](w) {
		t.Error("沒有登記執行 run 的 worker（procurement.run）")
	}
	if !registered[run.ReconcileArgs](w) {
		t.Error("沒有登記 reconciler")
	}
	if !registered[run.PurgeArgs](w) {
		t.Error("沒有登記事件清除")
	}
	if !registered[retention.ClearAcceptanceDataArgs](w) {
		t.Error("沒有登記接受單資料清除")
	}
	if !registered[retention.ClearAcceptanceSweepArgs](w) {
		t.Error("沒有登記接受單資料補掃")
	}
}

type noTaxonomy struct{}

func (noTaxonomy) CategoryTree(context.Context) ([]procurement.TaxonomyNode, error) { return nil, nil }

func newWiring(extra func(*procurement.Wiring)) procurement.Wiring {
	log := slog.New(slog.DiscardHandler)
	d := procurement.Wiring{Preservation: preservation.New(preservation.Deps{DB: new(db.DB), Now: time.Now}), Parties: unitParties(), DB: new(db.DB), Now: time.Now, Logger: log, Events: events.NewBus(), Media: mediatest.NewFake()}
	extra(&d)
	return d
}

func TestNewRegistersTheTurnExecutorOnlyWithLLMAndTaxonomy(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	disabled := llm.New(llm.Procurement, llm.Config{}, log)
	with := procurement.NewFromWiring(newWiring(func(d *procurement.Wiring) { d.LLM, d.Taxonomy = disabled, noTaxonomy{} }))
	if got := with.ExecutorTypes(); !slices.Equal(got, []string{run.RunTypeResume, run.RunTypeTurn}) {
		t.Errorf("executors = %v，要登記 CLARIFICATION_RESUME 與 TURN", got)
	}
	without := procurement.NewFromWiring(newWiring(func(*procurement.Wiring) {}))
	if got := without.ExecutorTypes(); len(got) != 0 {
		t.Errorf("沒有 LLM 與分類樹不該登記：%v", got)
	}
	custom := procurement.NewFromWiring(newWiring(func(d *procurement.Wiring) {
		d.LLM, d.Taxonomy = disabled, noTaxonomy{}
		d.Executors = map[string]run.Executor{run.RunTypeTurn: nil}
	}))
	if got := custom.ExecutorTypes(); !slices.Equal(got, []string{run.RunTypeResume, run.RunTypeTurn}) {
		t.Errorf("呼叫端給的 TURN 項目要保留：%v", got)
	}
}

func TestNewRegistersTheResumeExecutorWithTaxonomyAlone(t *testing.T) {
	only := procurement.NewFromWiring(newWiring(func(d *procurement.Wiring) { d.Taxonomy = noTaxonomy{} }))
	if got := only.ExecutorTypes(); !slices.Equal(got, []string{run.RunTypeResume}) {
		t.Errorf("只給 Taxonomy：executors = %v，要只登記 CLARIFICATION_RESUME", got)
	}
	custom := procurement.NewFromWiring(newWiring(func(d *procurement.Wiring) {
		d.Taxonomy = noTaxonomy{}
		d.Executors = map[string]run.Executor{run.RunTypeResume: nil}
	}))
	if got := custom.ExecutorTypes(); !slices.Equal(got, []string{run.RunTypeResume}) {
		t.Errorf("呼叫端給的 CLARIFICATION_RESUME 項目要保留：%v", got)
	}
}

func TestNewPanicsWhenLLMIsGivenWithoutTaxonomy(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	for name, fn := range map[string]func(*procurement.Wiring){
		"只有 LLM": func(d *procurement.Wiring) { d.LLM = llm.New(llm.Procurement, llm.Config{}, log) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s：要 panic", name)
				}
			}()
			procurement.NewFromWiring(newWiring(fn))
		}()
	}
}

func TestNewTreatsATypedNilSellersAsMissing(t *testing.T) {
	var typedNil *seller.Module
	if !procurement.NewFromWiring(procurement.WiringOf(testDeps())).RfqStorePortsWired() {
		t.Error("給了 Sellers 要接上發布的店家檢查")
	}
	for name, build := range map[string]func(){
		"New": func() {
			d := testDeps()
			d.Sellers = typedNil
			procurement.New(d)
		},
		"搜尋沒有 Sellers 的接線": func() {
			w := procurement.WiringOf(testDeps())
			w.Sellers, w.Stores, w.Taxonomy, w.Search = nil, nil, noTaxonomy{}, fakeSearch{}
			procurement.NewFromWiring(w)
		},
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "Deps.Sellers") {
					t.Errorf("typed-nil Sellers：panic 訊息 %q 要指名 Deps.Sellers", msg)
				}
			}()
			build()
		})
	}
}

func unitParties() platformretention.PartyAccounts {
	none := func(context.Context, []ids.StoreID) (map[ids.StoreID]ids.AccountID, error) { return nil, nil }
	buyers := func(context.Context, []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error) { return nil, nil }
	return platformretention.PartyAccounts{Buyers: buyers, Stores: none}
}
