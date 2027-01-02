//go:build integration

package discovery

import (
	"context"
	"log/slog"
	"strconv"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	httpcatalog "github.com/Will413028/hawkr/backend/internal/httpapi/catalog"
	catalogpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1"
	discoverypb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/discovery/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/httpapitest"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	discoverymod "github.com/Will413028/hawkr/backend/internal/modules/discovery"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var discoveryHTTPTestDB *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &discoveryHTTPTestDB) }

func homeHTTPFixture(t *testing.T) (*httpapitest.CatalogWorld, *discoverymod.Module, *httpcatalog.Public) {
	t.Helper()
	d := discoveryHTTPTestDB.NewDB(t, httpapitest.Migrations()...)
	w := httpapitest.NewCatalogWorld(t, d)
	cards := &fakeCards{}
	followers := fakeFollowers{counts: map[ids.StoreID]int64{}}
	ratings := &fakeRatings{stats: map[ids.StoreID]httpseller.RatingStats{}}
	log := slog.New(slog.DiscardHandler)
	stats, err := httpseller.NewStatsSource(followers, ratings, log)
	if err != nil {
		t.Fatal(err)
	}
	images, err := rpc.NewImages("https://media.example.test")
	if err != nil {
		t.Fatal(err)
	}
	presenter, err := httpcatalog.NewPresenter(cards, stats, images)
	if err != nil {
		t.Fatal(err)
	}
	catalogPublic, err := httpcatalog.NewPublic(w.Module, presenter, w.Now)
	if err != nil {
		t.Fatal(err)
	}
	homeModule := w.Stack.Discovery
	return w, homeModule, catalogPublic
}

func TestListHomeBlocksCollectionProductsMatchCatalogCollectionFirstPage(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w, homeModule, catalogPublic := homeHTTPFixture(t)
	storeID, accountID := w.Store()
	for i := range 21 {
		w.Active(storeID, accountID, w.Input(accountID, "商品"+strconv.Itoa(i), 3))
	}
	collectionID := ids.MustParse[ids.CollectionID]("01a21100-0000-7000-8000-000000000002")
	if _, err := homeModule.ReplaceHomeLayout(ctx, adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "replace"}, 1, []discoverymod.HomeBlockInput{{
		Kind: discoverymod.HomeBlockCollection, CollectionID: &collectionID, TitleZhTW: "新上架", TitleEn: "New arrivals",
	}}); err != nil {
		t.Fatal(err)
	}
	images, err := rpc.NewImages("https://media.example.test")
	if err != nil {
		t.Fatal(err)
	}
	followers := fakeFollowers{counts: map[ids.StoreID]int64{}}
	ratings := &fakeRatings{stats: map[ids.StoreID]httpseller.RatingStats{}}
	stats, err := httpseller.NewStatsSource(followers, ratings, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	homePublic, err := NewPublic(homeModule, homeModule, catalogPublic, &fakeCards{}, followers, stats, images, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	pageRequest := connect.NewRequest(&catalogpb.ListCollectionProductsRequest{CollectionId: collectionID.String(), PageSize: 20})
	want, err := catalogPublic.ListCollectionProducts(ctx, pageRequest)
	if err != nil {
		t.Fatal(err)
	}
	got, err := homePublic.ListHomeBlocks(ctx, connect.NewRequest(&discoverypb.ListHomeBlocksRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if len(want.Msg.GetProducts()) != 20 || len(got.Msg.GetBlocks()) != 1 || len(got.Msg.GetBlocks()[0].GetProducts()) != len(want.Msg.GetProducts()) {
		t.Fatalf("catalog first page=%d home blocks=%v", len(want.Msg.GetProducts()), got.Msg.GetBlocks())
	}
	block := got.Msg.GetBlocks()[0]
	for i := range want.Msg.GetProducts() {
		if !proto.Equal(block.GetProducts()[i], want.Msg.GetProducts()[i]) {
			t.Fatalf("home product %d = %v, catalog first page = %v", i, block.GetProducts()[i], want.Msg.GetProducts()[i])
		}
	}
	if block.GetNextPageToken() == "" || block.GetNextPageToken() != want.Msg.GetNextPageToken() {
		t.Fatalf("home token=%q catalog token=%q", block.GetNextPageToken(), want.Msg.GetNextPageToken())
	}
	next, err := catalogPublic.ListCollectionProducts(ctx, connect.NewRequest(&catalogpb.ListCollectionProductsRequest{
		CollectionId: collectionID.String(), PageToken: block.GetNextPageToken(), PageSize: 20,
	}))
	if err != nil || len(next.Msg.GetProducts()) != 1 {
		t.Fatalf("home token is not accepted by ListCollectionProducts: products=%v err=%v", next.Msg.GetProducts(), err)
	}
}

func TestListHomeBlocksPreservePositionAndOmitMissingOrEmptyCollections(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w, homeModule, catalogPublic := homeHTTPFixture(t)
	emptyID := ids.MustParse[ids.CollectionID]("01a21100-0000-7000-8000-000000000001")
	missingID := ids.MustParse[ids.CollectionID]("01a21100-0000-7000-8000-000000000002")
	blocks := []discoverymod.HomeBlockInput{
		{Kind: discoverymod.HomeBlockPosts, TitleZhTW: "動態", TitleEn: "Posts"},
		{Kind: discoverymod.HomeBlockCollection, CollectionID: &emptyID, TitleZhTW: "空集合", TitleEn: "Empty"},
		{Kind: discoverymod.HomeBlockCollection, CollectionID: &missingID, TitleZhTW: "已刪除", TitleEn: "Removed"},
		{Kind: discoverymod.HomeBlockRecommendedSellers, TitleZhTW: "推薦店家", TitleEn: "Sellers"},
	}
	if _, err := homeModule.ReplaceHomeLayout(ctx, adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "replace"}, 1, blocks); err != nil {
		t.Fatal(err)
	}
	w.Exec(`DELETE FROM catalog.product_collections WHERE id = $1`, missingID)
	images, err := rpc.NewImages("https://media.example.test")
	if err != nil {
		t.Fatal(err)
	}
	followers := fakeFollowers{counts: map[ids.StoreID]int64{}}
	ratings := &fakeRatings{stats: map[ids.StoreID]httpseller.RatingStats{}}
	stats, err := httpseller.NewStatsSource(followers, ratings, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	homePublic, err := NewPublic(homeModule, homeModule, catalogPublic, &fakeCards{}, followers, stats, images, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	got, err := homePublic.ListHomeBlocks(ctx, connect.NewRequest(&discoverypb.ListHomeBlocksRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Msg.GetBlocks()) != 2 {
		t.Fatalf("blocks=%v", got.Msg.GetBlocks())
	}
	if got.Msg.GetBlocks()[0].GetPosition() != 1 || got.Msg.GetBlocks()[0].GetKind() != discoverypb.HomeBlockKind_HOME_BLOCK_KIND_POSTS ||
		got.Msg.GetBlocks()[1].GetPosition() != 4 || got.Msg.GetBlocks()[1].GetKind() != discoverypb.HomeBlockKind_HOME_BLOCK_KIND_RECOMMENDED_SELLERS {
		t.Fatalf("kept blocks are not in position order or include omitted collections: %v", got.Msg.GetBlocks())
	}
}
