package discovery

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"

	httpcatalog "github.com/Will413028/hawkr/backend/internal/httpapi/catalog"
	catalogpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/discovery/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	modcatalog "github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/discovery"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var fixedNow = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

type fakeRanking struct {
	rec    discovery.Recommendation
	limits []int
}

type fakeHome struct {
	layout discovery.HomeLayout
	err    error
}

func (f *fakeHome) HomeLayout(context.Context) (discovery.HomeLayout, error) {
	return f.layout, f.err
}

type fakeCatalogModule struct {
	httpcatalog.PublicModule
	mu    sync.Mutex
	pages map[ids.CollectionID]modcatalog.ProductPage
	err   error
	errs  map[ids.CollectionID]error
	sizes []int32
	ids   []ids.CollectionID
}

func (f *fakeCatalogModule) ListCollectionProducts(_ context.Context, _ time.Time, id ids.CollectionID, _ *modcatalog.CollectionCursor, size int32) (modcatalog.ProductPage, int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sizes = append(f.sizes, size)
	f.ids = append(f.ids, id)
	if err := f.errs[id]; err != nil {
		return modcatalog.ProductPage{}, 0, err
	}
	if f.err != nil {
		return modcatalog.ProductPage{}, 0, f.err
	}
	page := f.pages[id]
	if len(page.Items) > int(size) {
		page.Items = page.Items[:size]
	}
	return page, 7, nil
}

type emptyCatalogProducts struct{}

func (emptyCatalogProducts) CollectionFirstPage(context.Context, ids.CollectionID, int32) ([]*catalogpb.ProductSummary, string, error) {
	return nil, "", nil
}

type cappedCards struct {
	mu    sync.Mutex
	calls [][]ids.StoreID
}

func (f *cappedCards) StoreCards(_ context.Context, storeIDs []ids.StoreID) ([]seller.StoreCard, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(storeIDs) > 100 {
		return nil, fmt.Errorf("too many store IDs: %d", len(storeIDs))
	}
	f.calls = append(f.calls, append([]ids.StoreID(nil), storeIDs...))
	name := "測試店"
	out := make([]seller.StoreCard, len(storeIDs))
	for i, id := range storeIDs {
		out[i] = seller.StoreCard{StoreID: id, StoreCode: idfixture.Number(id.UUID()), Name: &name, Status: seller.CardOpen}
	}
	return out, nil
}

func (f *fakeRanking) RecommendedSellers(_ context.Context, limit int) (discovery.Recommendation, error) {
	f.limits = append(f.limits, limit)
	return f.rec, nil
}

type fakeCards struct {
	cards []seller.StoreCard
	calls int
}

func (f *fakeCards) StoreCards(context.Context, []ids.StoreID) ([]seller.StoreCard, error) {
	f.calls++
	return f.cards, nil
}

type fakeFollowers struct {
	counts map[ids.StoreID]int64
	err    error
}

func (f fakeFollowers) SubscriberCounts(context.Context, []ids.StoreID) (map[ids.StoreID]int64, error) {
	return f.counts, f.err
}

type fakeRatings struct {
	mu    sync.Mutex
	stats map[ids.StoreID]httpseller.RatingStats
	err   error
	calls [][]ids.StoreID
}

func (f *fakeRatings) StoreRatingStats(_ context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]httpseller.RatingStats, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, storeIDs)
	if f.err != nil {
		return nil, f.err
	}
	out := map[ids.StoreID]httpseller.RatingStats{}
	for _, id := range storeIDs {
		if s, ok := f.stats[id]; ok {
			out[id] = s
		}
	}
	return out, nil
}

func rankedFixture() (*fakeRanking, *fakeCards) {
	computed := time.Date(2026, 10, 3, 0, 0, 0, 0, time.UTC)
	name, logo, region, area, town := "範例小農", "stores/logo", "TW", "63000", "63000010"
	return &fakeRanking{rec: discovery.Recommendation{ComputedAt: &computed, Sellers: []discovery.RankedSeller{
		{StoreID: idfixture.Store(5), RecentOrders: 9},
		{StoreID: idfixture.Store(3)},
	}}}, &fakeCards{cards: []seller.StoreCard{
		{StoreID: idfixture.Store(3), StoreCode: 2600000003, Name: &name, RegionCode: &region, AdministrativeArea: &area, Locality: &town, Status: seller.CardOpen},
		{StoreID: idfixture.Store(5), StoreCode: 2600000005, Name: &name, LogoKey: &logo, RegionCode: &region, AdministrativeArea: &area, Locality: &town, Status: seller.CardOpen},
	}}
}

func newHandler(t *testing.T, r Ranking, c Cards, f FollowerCounts) *Public {
	t.Helper()
	return newHandlerWithRatings(t, r, c, f, &fakeRatings{stats: map[ids.StoreID]httpseller.RatingStats{idfixture.Store(5): {Count: 12, Average: 4.5}}})
}

func newHandlerWithRatings(t *testing.T, r Ranking, c Cards, f FollowerCounts, ratings httpseller.Ratings) *Public {
	t.Helper()
	images, err := rpc.NewImages("https://media.example.test")
	if err != nil {
		t.Fatal(err)
	}
	stats, err := httpseller.NewStatsSource(f, ratings, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewPublic(r, &fakeHome{}, emptyCatalogProducts{}, c, f, stats, images, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func suggest(h *Public, max int32) (*pb.SuggestRecommendedSellersResponse, error) {
	resp, err := h.SuggestRecommendedSellers(context.Background(), connect.NewRequest(&pb.SuggestRecommendedSellersRequest{MaxResults: max}))
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func TestMaxResultsDefaultsToTenAndIsBounded(t *testing.T) {
	ranking, cards := rankedFixture()
	h := newHandler(t, ranking, cards, fakeFollowers{counts: map[ids.StoreID]int64{}})
	for _, c := range []struct{ asked, want int32 }{{0, 10}, {1, 1}, {7, 7}, {50, 50}, {51, 50}, {1000, 50}} {
		if _, err := suggest(h, c.asked); err != nil {
			t.Fatal(err)
		}
		if got := ranking.limits[len(ranking.limits)-1]; got != int(c.want) {
			t.Errorf("max_results=%d 問排行 %d 家，預期 %d", c.asked, got, c.want)
		}
	}
	calls := len(ranking.limits)
	for _, bad := range []int32{-1, -50} {
		if _, err := suggest(h, bad); err == nil {
			t.Errorf("max_results=%d 應被拒絕", bad)
		}
	}
	if len(ranking.limits) != calls {
		t.Fatal("負數的請求不該送到排行")
	}
}

func TestCardsCarryTownAndRatingsFromOneBatchRead(t *testing.T) {
	ranking, cards := rankedFixture()
	ratings := &fakeRatings{stats: map[ids.StoreID]httpseller.RatingStats{idfixture.Store(5): {Count: 12, Average: 4.5}}}
	h := newHandlerWithRatings(t, ranking, cards, fakeFollowers{counts: map[ids.StoreID]int64{idfixture.Store(5): 40, idfixture.Store(3): 0}}, ratings)
	got, err := suggest(h, 0)
	if err != nil {
		t.Fatal(err)
	}
	if cards.calls != 1 {
		t.Fatalf("店家資料讀了 %d 次，預期一次批次讀取", cards.calls)
	}
	if len(got.GetSellers()) != 2 || got.GetSellers()[0].GetStore().GetId() != idfixture.Store(5).String() || got.GetSellers()[1].GetStore().GetId() != idfixture.Store(3).String() {
		t.Fatalf("順序要照排行：%v", got.GetSellers())
	}
	if len(ratings.calls) != 1 || len(ratings.calls[0]) != 2 {
		t.Fatalf("評價讀了 %v，預期一次批次讀取兩家", ratings.calls)
	}
	first, second := got.GetSellers()[0], got.GetSellers()[1]
	if first.GetStore().GetLocality() != "63000010" || second.GetStore().GetLocality() != "63000010" ||
		first.GetStore().GetRegionCode() != "TW" || second.GetStore().GetAdministrativeArea() != "63000" {
		t.Fatalf("卡片要帶 region_code、administrative_area、locality：%v %v", first, second)
	}
	if first.GetStore().GetReviewCount() != 12 || first.GetStore().RatingAverage == nil || *first.GetStore().RatingAverage != 4.5 || first.GetStore().GetName() != "範例小農" ||
		first.GetStore().GetStoreCode() != "2600000005" || first.GetStore().GetLogo().GetUriTemplate() != "https://media.example.test/i/{preset}/stores/logo" ||
		first.FollowerCount == nil || *first.FollowerCount != 40 {
		t.Fatalf("first=%v", first)
	}
	if second.GetStore().ReviewCount == nil || *second.GetStore().ReviewCount != 0 || second.GetStore().RatingAverage != nil || second.FollowerCount == nil || *second.FollowerCount != 0 || second.GetStore().GetLogo() != nil {
		t.Fatalf("second=%v", second)
	}
}

func TestAFailedFollowerReadIsNotZero(t *testing.T) {
	ranking, cards := rankedFixture()
	h := newHandler(t, ranking, cards, fakeFollowers{err: errors.New("buyer unavailable")})
	got, err := suggest(h, 0)
	if err != nil || len(got.GetSellers()) != 2 {
		t.Fatalf("sellers=%v err=%v", got.GetSellers(), err)
	}
	for _, s := range got.GetSellers() {
		if s.FollowerCount != nil {
			t.Fatalf("粉絲數讀取失敗時不設：%v", s)
		}
	}
}

func TestSellersWithoutAnOpenCardAreSkipped(t *testing.T) {
	for name, mutate := range map[string]func(c *fakeCards){
		"missing card": func(c *fakeCards) { c.cards = c.cards[:1] },
		"not open":     func(c *fakeCards) { c.cards[1].Status = seller.CardPaused },
	} {
		t.Run(name, func(t *testing.T) {
			ranking, cards := rankedFixture()
			mutate(cards)
			h := newHandler(t, ranking, cards, fakeFollowers{})
			got, err := suggest(h, 0)
			if err != nil {
				t.Fatalf("不該整個請求失敗：%v", err)
			}
			if len(got.GetSellers()) != 1 || got.GetSellers()[0].GetStore().GetId() != idfixture.Store(3).String() {
				t.Fatalf("sellers=%v, want only store 3", got.GetSellers())
			}
			if got.GetSellers()[0].GetStore().GetStatus() != commonpb.StoreCardStatus_STORE_CARD_STATUS_OPEN {
				t.Fatalf("清單上的卡片都是 OPEN：%v", got.GetSellers()[0])
			}
		})
	}
}

func TestAFailedRatingReadLeavesTheCardsWithoutRatings(t *testing.T) {
	ranking, cards := rankedFixture()
	ratings := &fakeRatings{err: errors.New("review unavailable")}
	h := newHandlerWithRatings(t, ranking, cards, fakeFollowers{}, ratings)
	got, err := suggest(h, 0)
	if err != nil || len(got.GetSellers()) != 2 {
		t.Fatalf("sellers=%v err=%v", got.GetSellers(), err)
	}
	for _, s := range got.GetSellers() {
		if s.GetStore().ReviewCount != nil || s.GetStore().RatingAverage != nil || s.GetStore().GetName() == "" {
			t.Fatalf("評價讀取失敗時評分不設、卡片照常：%v", s)
		}
	}
	if len(ratings.calls) != 1 {
		t.Fatalf("評價讀了 %d 次，預期一次", len(ratings.calls))
	}
}

func TestAnOverflowingReviewCountIsUnset(t *testing.T) {
	ranking, cards := rankedFixture()
	ratings := &fakeRatings{stats: map[ids.StoreID]httpseller.RatingStats{idfixture.Store(5): {Count: 1 << 40, Average: 4.5}}}
	h := newHandlerWithRatings(t, ranking, cards, fakeFollowers{}, ratings)
	got, err := suggest(h, 0)
	if err != nil || got.GetSellers()[0].GetStore().ReviewCount != nil {
		t.Fatalf("sellers=%v err=%v", got.GetSellers(), err)
	}
}

func TestNoQualifiedStoresIsAnEmptyList(t *testing.T) {
	computed := time.Now()
	for name, rec := range map[string]discovery.Recommendation{"computed, none qualify": {ComputedAt: &computed}, "never computed": {}} {
		cards := &fakeCards{}
		h := newHandler(t, &fakeRanking{rec: rec}, cards, fakeFollowers{})
		got, err := suggest(h, 0)
		if err != nil || len(got.GetSellers()) != 0 || cards.calls != 0 {
			t.Errorf("%s: sellers=%v err=%v cardCalls=%d", name, got.GetSellers(), err, cards.calls)
		}
	}
}

func TestNewPublicRejectsANilStatsSource(t *testing.T) {
	if _, err := NewPublic(nil, nil, nil, nil, nil, nil, rpc.Images{}, slog.New(slog.DiscardHandler)); err == nil {
		t.Fatal("NewPublic 收下了 nil 的 StatsSource")
	}
}

func TestListHomeBlocksLocalizesTextAndRequestsTwentyProducts(t *testing.T) {
	collectionID := ids.MustParse[ids.CollectionID]("01a21100-0000-7000-8000-000000000905")
	module := &fakeCatalogModule{pages: map[ids.CollectionID]modcatalog.ProductPage{collectionID: {Items: []modcatalog.ProductSummary{{
		ID: ids.MustParse[ids.ProductID]("01a21100-0000-7000-8000-000000000902"), StoreID: idfixture.Store(5),
		CategoryID: ids.MustParse[ids.CategoryID]("01a21100-0000-7000-8000-000000000903"), Title: "商品", Status: modcatalog.StatusActive,
		CreatedAt: fixedNow, CoverKey: "products/cover", MinPrice: 100, MaxPrice: 100, Currency: "TWD",
	}}}}}
	h, home, cards := homeHandler(t, module, []discovery.HomeBlock{{
		Position: 3, Kind: discovery.HomeBlockCollection, CollectionID: &collectionID,
		TitleZhTW: "編輯推薦", TitleEn: "Editor's picks", IntroZhTW: "本週選物", IntroEn: "Handpicked this week",
	}})
	ctx := uitext.WithLocale(context.Background(), uitext.EN)
	resp, err := h.ListHomeBlocks(ctx, connect.NewRequest(&pb.ListHomeBlocksRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Msg.GetBlocks()) != 1 {
		t.Fatalf("blocks = %v", resp.Msg.GetBlocks())
	}
	block := resp.Msg.GetBlocks()[0]
	if block.GetPosition() != 3 || block.GetKind() != pb.HomeBlockKind_HOME_BLOCK_KIND_COLLECTION || block.GetTitle() != "Editor's picks" || block.GetIntro() != "Handpicked this week" {
		t.Fatalf("localized block = %v", block)
	}
	if len(block.GetProducts()) != 1 || block.GetProducts()[0].GetTitle() != "商品" || block.GetProducts()[0].GetStore().GetId() != idfixture.Store(5).String() {
		t.Fatalf("product summaries = %v", block.GetProducts())
	}
	if len(module.sizes) != 1 || module.sizes[0] != 20 || len(home.layout.Blocks) != 1 || len(cards.calls) != 1 {
		t.Fatalf("requested sizes=%v layout=%v", module.sizes, home.layout.Blocks)
	}
}

func TestListHomeBlocksSummarizesEachCollectionWithinStoreCardLimit(t *testing.T) {
	module := &fakeCatalogModule{pages: map[ids.CollectionID]modcatalog.ProductPage{}}
	blocks := make([]discovery.HomeBlock, 6)
	for i := range blocks {
		id := ids.MustParse[ids.CollectionID](fmt.Sprintf("01a21100-0000-7000-8000-%012x", 906+i))
		module.pages[id] = modcatalog.ProductPage{Items: homeProductSummaries(1+i*20, 30)}
		blocks[i] = discovery.HomeBlock{Position: int32(i + 1), Kind: discovery.HomeBlockCollection, CollectionID: &id, TitleZhTW: "區塊", TitleEn: "Block"}
	}
	cards := &cappedCards{}
	h, _, _ := homeHandler(t, module, blocks, cards)
	resp, err := h.ListHomeBlocks(context.Background(), connect.NewRequest(&pb.ListHomeBlocksRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Msg.GetBlocks()) != 6 || len(module.sizes) != 6 {
		t.Fatalf("blocks=%d sizes=%v", len(resp.Msg.GetBlocks()), module.sizes)
	}
	for i, size := range module.sizes {
		if size != 20 {
			t.Errorf("collection %d requested %d products, want 20", i, size)
		}
	}
	if len(cards.calls) != 6 {
		t.Fatalf("StoreCards calls=%v", cards.calls)
	}
	expected := make(map[ids.CollectionID]struct{}, len(blocks))
	for _, block := range blocks {
		expected[*block.CollectionID] = struct{}{}
	}
	for i, id := range module.ids {
		if module.sizes[i] != 20 {
			t.Errorf("collection %s requested %d products, want 20", id, module.sizes[i])
		}
		if _, ok := expected[id]; !ok {
			t.Errorf("collection read used unexpected or duplicate ID %s", id)
		}
		delete(expected, id)
	}
	if len(expected) != 0 {
		t.Errorf("collections not read independently: %v", expected)
	}
	total := 0
	for i, call := range cards.calls {
		if len(call) != 20 {
			t.Errorf("StoreCards call %d had %d IDs, want 20", i, len(call))
		}
		total += len(call)
	}
	if total <= 100 {
		t.Fatalf("StoreCards calls=%v", cards.calls)
	}
}

func TestListHomeBlocksMapsCatalogCollectionFailures(t *testing.T) {
	collectionID := ids.MustParse[ids.CollectionID]("01a21100-0000-7000-8000-000000000908")
	successID := ids.MustParse[ids.CollectionID]("01a21100-0000-7000-8000-000000000909")
	module := &fakeCatalogModule{
		errs:  map[ids.CollectionID]error{collectionID: modcatalog.ErrCollectionCursorStale},
		pages: map[ids.CollectionID]modcatalog.ProductPage{successID: {Items: homeProductSummaries(1, 1)}},
	}
	h, _, _ := homeHandler(t, module, []discovery.HomeBlock{
		{Position: 1, Kind: discovery.HomeBlockCollection, CollectionID: &collectionID, TitleZhTW: "一", TitleEn: "One"},
		{Position: 2, Kind: discovery.HomeBlockCollection, CollectionID: &successID, TitleZhTW: "二", TitleEn: "Two"},
	})
	resp, err := h.ListHomeBlocks(context.Background(), connect.NewRequest(&pb.ListHomeBlocksRequest{}))
	if err != nil || !resp.Msg.GetPartial() || len(resp.Msg.GetBlocks()) != 1 || resp.Msg.GetBlocks()[0].GetPosition() != 2 {
		t.Fatalf("response=%v err=%v", resp, err)
	}
}

func homeProductSummaries(start, count int) []modcatalog.ProductSummary {
	out := make([]modcatalog.ProductSummary, count)
	categoryID := ids.MustParse[ids.CategoryID]("01a21100-0000-7000-8000-000000000903")
	for i := range count {
		id := ids.MustParse[ids.ProductID](fmt.Sprintf("01a21100-0000-7000-8000-%012x", start+i))
		out[i] = modcatalog.ProductSummary{ID: id, StoreID: idfixture.Store(int64(start + i)), CategoryID: categoryID,
			Title: "商品", Status: modcatalog.StatusActive, CreatedAt: fixedNow, CoverKey: "products/cover", MinPrice: 100, MaxPrice: 100, Currency: "TWD"}
	}
	return out
}

func homeHandler(t *testing.T, module *fakeCatalogModule, blocks []discovery.HomeBlock, cardSource ...*cappedCards) (*Public, *fakeHome, *cappedCards) {
	t.Helper()
	followers := fakeFollowers{counts: map[ids.StoreID]int64{}}
	ratings := &fakeRatings{stats: map[ids.StoreID]httpseller.RatingStats{}}
	images, err := rpc.NewImages("https://media.example.test")
	if err != nil {
		t.Fatal(err)
	}
	cards := &cappedCards{}
	if len(cardSource) > 0 {
		cards = cardSource[0]
	}
	stats, err := httpseller.NewStatsSource(followers, ratings, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	presenter, err := httpcatalog.NewPresenter(cards, stats, images)
	if err != nil {
		t.Fatal(err)
	}
	catalogPublic, err := httpcatalog.NewPublic(module, presenter, func() time.Time { return fixedNow })
	if err != nil {
		t.Fatal(err)
	}
	home := &fakeHome{layout: discovery.HomeLayout{Version: 1, Blocks: blocks}}
	h, err := NewPublic(nil, home, catalogPublic, cards, followers, stats, images, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return h, home, cards
}
