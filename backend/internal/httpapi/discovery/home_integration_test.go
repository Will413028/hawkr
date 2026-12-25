//go:build integration

package discovery

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strconv"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	httpcatalog "github.com/Will413028/hawkr/backend/internal/httpapi/catalog"
	"github.com/Will413028/hawkr/backend/internal/httpapi/catalog/catalogtest"
	catalogpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1alpha1"
	discoverypb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/discovery/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	modcatalog "github.com/Will413028/hawkr/backend/internal/modules/catalog"
	discoverymod "github.com/Will413028/hawkr/backend/internal/modules/discovery"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

var discoveryHTTPTestDB *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &discoveryHTTPTestDB) }

type emptyDiscoveryOrders struct{}

func (emptyDiscoveryOrders) StoreOrderStats(context.Context, int) ([]discoverymod.OrderStats, error) {
	return nil, nil
}

type emptyDiscoveryProducts struct{}

func (emptyDiscoveryProducts) StoresWithPublicProducts(context.Context, time.Time) ([]int64, error) {
	return nil, nil
}

type emptyDiscoveryReviews struct{}

func (emptyDiscoveryReviews) StoreRatingStats(context.Context, []int64) (map[int64]discoverymod.RatingStats, error) {
	return nil, nil
}

type emptyDiscoveryStores struct{}

func (emptyDiscoveryStores) ExposableStores(context.Context, []int64) ([]seller.ExposableStore, error) {
	return nil, nil
}

type homeCatalogCollections struct{ module *modcatalog.Module }

func (c homeCatalogCollections) CollectionExists(ctx context.Context, id uuid.UUID) (bool, error) {
	_, err := c.module.AdminGetCollection(ctx, id)
	if errors.Is(err, modcatalog.ErrCollectionNotFound) {
		return false, nil
	}
	return err == nil, err
}

func homeHTTPFixture(t *testing.T) (*catalogtest.World, *discoverymod.Module, *httpcatalog.Public) {
	t.Helper()
	d := discoveryHTTPTestDB.NewDB(t, testdb.Migrations(
		migrate.Module{Name: "identity", Dir: identity.Migrations()},
		migrate.Module{Name: "media", Dir: media.Migrations()},
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()},
		migrate.Module{Name: "seller", Dir: seller.Migrations()},
		migrate.Module{Name: "catalog", Dir: modcatalog.Migrations()},
		migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()},
		migrate.Module{Name: "discovery", Dir: discoverymod.Migrations()},
		migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()},
	))
	w := catalogtest.NewWithDB(t, d)
	cards := &fakeCards{}
	followers := fakeFollowers{counts: map[int64]int64{}}
	ratings := &fakeRatings{stats: map[int64]httpseller.RatingStats{}}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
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
	homeModule := discoverymod.NewWithPorts(discoverymod.Ports{
		DB: d, Orders: emptyDiscoveryOrders{}, Products: emptyDiscoveryProducts{}, Reviews: emptyDiscoveryReviews{}, Stores: emptyDiscoveryStores{},
		Collections: homeCatalogCollections{module: w.Module}, Audit: adminaudit.New(d, w.Now), Now: w.Now,
	})
	return w, homeModule, catalogPublic
}

func TestListHomeBlocksCollectionProductsMatchCatalogCollectionFirstPage(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w, homeModule, catalogPublic := homeHTTPFixture(t)
	storeID, accountID := w.Store()
	for i := range 21 {
		w.Active(storeID, accountID, w.Input("商品"+strconv.Itoa(i), 3))
	}
	collectionID := uuid.MustParse("01a21100-0000-7000-8000-000000000002")
	if _, err := homeModule.ReplaceHomeLayout(ctx, adminaudit.Actor{AdminID: 7, Action: "replace"}, 1, []discoverymod.HomeBlockInput{{
		Kind: discoverymod.HomeBlockCollection, CollectionID: &collectionID, TitleZhTW: "新上架", TitleEn: "New arrivals",
	}}); err != nil {
		t.Fatal(err)
	}
	images, err := rpc.NewImages("https://media.example.test")
	if err != nil {
		t.Fatal(err)
	}
	followers := fakeFollowers{counts: map[int64]int64{}}
	ratings := &fakeRatings{stats: map[int64]httpseller.RatingStats{}}
	stats, err := httpseller.NewStatsSource(followers, ratings, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	homePublic, err := NewPublic(homeModule, homeModule, catalogPublic, &fakeCards{}, followers, stats, images, slog.New(slog.NewTextHandler(io.Discard, nil)))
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
	emptyID := uuid.MustParse("01a21100-0000-7000-8000-000000000001")
	missingID := uuid.MustParse("01a21100-0000-7000-8000-000000000002")
	blocks := []discoverymod.HomeBlockInput{
		{Kind: discoverymod.HomeBlockPosts, TitleZhTW: "動態", TitleEn: "Posts"},
		{Kind: discoverymod.HomeBlockCollection, CollectionID: &emptyID, TitleZhTW: "空集合", TitleEn: "Empty"},
		{Kind: discoverymod.HomeBlockCollection, CollectionID: &missingID, TitleZhTW: "已刪除", TitleEn: "Removed"},
		{Kind: discoverymod.HomeBlockRecommendedSellers, TitleZhTW: "推薦店家", TitleEn: "Sellers"},
	}
	if _, err := homeModule.ReplaceHomeLayout(ctx, adminaudit.Actor{AdminID: 7, Action: "replace"}, 1, blocks); err != nil {
		t.Fatal(err)
	}
	w.Exec(`DELETE FROM catalog.product_collections WHERE id = $1`, missingID)
	images, err := rpc.NewImages("https://media.example.test")
	if err != nil {
		t.Fatal(err)
	}
	followers := fakeFollowers{counts: map[int64]int64{}}
	ratings := &fakeRatings{stats: map[int64]httpseller.RatingStats{}}
	stats, err := httpseller.NewStatsSource(followers, ratings, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	homePublic, err := NewPublic(homeModule, homeModule, catalogPublic, &fakeCards{}, followers, stats, images, slog.New(slog.NewTextHandler(io.Discard, nil)))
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
