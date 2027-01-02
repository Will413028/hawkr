package buyer

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/buyer/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	model "github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type noFollowers struct{}

func (noFollowers) SubscriberCounts(context.Context, []ids.StoreID) (map[ids.StoreID]int64, error) {
	return map[ids.StoreID]int64{}, nil
}

func testStats(ratings httpseller.Ratings) *httpseller.StatsSource {
	s, err := httpseller.NewStatsSource(noFollowers{}, ratings, slog.New(slog.DiscardHandler))
	if err != nil {
		panic(err)
	}
	return s
}

type countedRatings struct {
	stats map[ids.StoreID]httpseller.RatingStats
	err   error
	calls [][]ids.StoreID
}

func (f *countedRatings) StoreRatingStats(_ context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]httpseller.RatingStats, error) {
	f.calls = append(f.calls, slices.Clone(storeIDs))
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

type followModule struct {
	fakeModule
	items []model.Item
}

func (f followModule) ListFollows(context.Context, model.ListInput) (model.Page, error) {
	return model.Page{Items: f.items}, nil
}
func (f followModule) FollowCount(context.Context, ids.BuyerID) (int64, error) {
	return int64(len(f.items)), nil
}

func followsFixture(t *testing.T, ratings *countedRatings) (*App, context.Context) {
	region, area, town := "TW", "63000", "63000050"
	cards := []seller.StoreCard{openStoreCard(idfixture.Store(1), "a", "stores/a"), openStoreCard(idfixture.Store(2), "b", "stores/b")}
	cards[0].RegionCode, cards[0].AdministrativeArea, cards[0].Locality = &region, &area, &town
	m := followModule{fakeModule: fakeModule{profile: model.Profile{BuyerID: idfixture.Buyer(7), AccountID: idfixture.Account(1)}}, items: []model.Item{{ID: idfixture.Store(1), Time: time.Unix(1, 0)}, {ID: idfixture.Store(2), Time: time.Unix(2, 0)}}}
	ctx := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(1)})
	stats := testStats(ratings)
	return mustApp(t, m, rpc.Images{}, Ports{Stores: fakeStores{cards: cards}}, stats), ctx
}

func TestFollowCardsCarryTownAndRatingsFromOneRead(t *testing.T) {
	ratings := &countedRatings{stats: map[ids.StoreID]httpseller.RatingStats{idfixture.Store(1): {Count: 8, Average: 4.25}}}
	h, ctx := followsFixture(t, ratings)
	resp, err := h.ListFollows(declared(ctx, "ListFollows"), connect.NewRequest(&pb.ListFollowsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if len(ratings.calls) != 1 || len(ratings.calls[0]) != 2 {
		t.Fatalf("評價讀了 %v，預期一次批次讀取兩家", ratings.calls)
	}
	a, b := resp.Msg.GetFollows()[0].GetStore(), resp.Msg.GetFollows()[1].GetStore()
	if a.GetRegionCode() != "TW" || a.GetAdministrativeArea() != "63000" || a.GetLocality() != "63000050" || a.GetReviewCount() != 8 || a.RatingAverage == nil || *a.RatingAverage != 4.25 {
		t.Fatalf("a=%v", a)
	}
	if b.GetRegionCode() != "" || b.GetAdministrativeArea() != "" || b.GetLocality() != "" || b.ReviewCount == nil || *b.ReviewCount != 0 || b.RatingAverage != nil {
		t.Fatalf("b=%v", b)
	}
}

func TestAFailedRatingReadDoesNotFailTheList(t *testing.T) {
	ratings := &countedRatings{err: errors.New("review unavailable")}
	h, ctx := followsFixture(t, ratings)
	resp, err := h.ListFollows(declared(ctx, "ListFollows"), connect.NewRequest(&pb.ListFollowsRequest{}))
	if err != nil {
		t.Fatalf("評價讀取失敗不該讓清單失敗：%v", err)
	}
	for _, f := range resp.Msg.GetFollows() {
		if f.GetStore().GetName() == "" || f.GetStore().ReviewCount != nil || f.GetStore().RatingAverage != nil {
			t.Fatalf("卡片照常、評分不設：%v", f)
		}
	}
	if len(ratings.calls) != 1 {
		t.Fatalf("評價讀了 %d 次，預期一次", len(ratings.calls))
	}
}
