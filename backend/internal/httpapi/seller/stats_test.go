package seller

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"

	"connectrpc.com/connect"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type batchRatings struct {
	stats map[ids.StoreID]RatingStats
	err   error
	calls [][]ids.StoreID
}

func (f *batchRatings) StoreRatingStats(_ context.Context, idList []ids.StoreID) (map[ids.StoreID]RatingStats, error) {
	f.calls = append(f.calls, slices.Clone(idList))
	if f.err != nil {
		return nil, f.err
	}
	out := map[ids.StoreID]RatingStats{}
	for _, id := range idList {
		if s, ok := f.stats[id]; ok {
			out[id] = s
		}
	}
	return out, nil
}

func cardFixture() []model.StoreCard {
	return []model.StoreCard{
		{StoreID: idfixture.Store(5), StoreCode: 2600000005, Name: ptr("範例小農"), RegionCode: ptr("TW"), AdministrativeArea: ptr("63000"), Locality: ptr("63000050"), Status: model.CardOpen},
		{StoreID: idfixture.Store(6), StoreCode: 2600000006, Name: ptr("無評價"), RegionCode: ptr("TW"), AdministrativeArea: ptr("63000"), Locality: ptr("63000060"), Status: model.CardOpen},
		{StoreID: idfixture.Store(7), StoreCode: 2600000007, Status: model.CardClosed},
	}
}

func batchGet(t *testing.T, h *Public, idList ...string) (*pb.BatchGetStoresResponse, error) {
	t.Helper()
	resp, err := h.BatchGetStores(context.Background(), connect.NewRequest(&pb.BatchGetStoresRequest{Ids: idList}))
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func TestGetMyStoreCarriesStatsEvenWhenTheStoreIsNotPublic(t *testing.T) {
	notExposable := &fakeModule{}
	followers := fakeFollowerCounts{counts: map[ids.StoreID]int64{idfixture.Store(11): 5}}
	get := func(ratings Ratings) *pb.StoreStats {
		t.Helper()
		h := mustApp(t, notExposable, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(followers, ratings))
		resp, err := h.GetMyStore(ctxWithStore(currentStore()), connect.NewRequest(&pb.GetMyStoreRequest{}))
		if err != nil {
			t.Fatal(err)
		}
		if listing := CapabilityStatusOf(t, resp.Msg.GetCapabilities(), pb.SellerCapability_SELLER_CAPABILITY_PUBLIC_LISTING); listing.GetActive() {
			t.Fatal("這個測試的店要是未公開的")
		}
		return resp.Msg.GetStats()
	}
	st := get(fakeRatings{stats: map[ids.StoreID]RatingStats{idfixture.Store(11): {Count: 3, Average: 4.5}}})
	if st == nil || st.FollowerCount == nil || *st.FollowerCount != 5 || st.ReviewCount == nil || *st.ReviewCount != 3 || st.RatingAverage == nil || *st.RatingAverage != 4.5 {
		t.Fatalf("stats=%v", st)
	}
	st = get(fakeRatings{err: errors.New("review unavailable")})
	if st == nil || st.FollowerCount == nil || *st.FollowerCount != 5 || st.ReviewCount != nil || st.RatingAverage != nil {
		t.Fatalf("評價失敗時只有評價欄位不設：%v", st)
	}
}

func TestBatchGetStoresCardsCarryTownAndRatingsFromOneRead(t *testing.T) {
	ratings := &batchRatings{stats: map[ids.StoreID]RatingStats{idfixture.Store(5): {Count: 12, Average: 4.5}}}
	images, err := rpc.NewImages("https://media.example.test")
	if err != nil {
		t.Fatal(err)
	}
	h := mustPublic(t, &fakePublic{cards: cardFixture()}, testStats(fakeFollowerCounts{}, ratings), images)
	got, err := batchGet(t, h, idfixture.Store(5).String(), idfixture.Store(6).String(), idfixture.Store(7).String())
	if err != nil {
		t.Fatal(err)
	}
	if len(ratings.calls) != 1 || !slices.Equal(ratings.calls[0], []ids.StoreID{idfixture.Store(5), idfixture.Store(6), idfixture.Store(7)}) {
		t.Fatalf("評價讀了 %v，預期一次批次讀取三家", ratings.calls)
	}
	a, b, c := got.GetStores()[0], got.GetStores()[1], got.GetStores()[2]
	if a.GetRegionCode() != "TW" || a.GetAdministrativeArea() != "63000" || a.GetLocality() != "63000050" || a.GetReviewCount() != 12 || a.RatingAverage == nil || *a.RatingAverage != 4.5 {
		t.Fatalf("a=%v", a)
	}
	if b.GetLocality() != "63000060" || b.ReviewCount == nil || *b.ReviewCount != 0 || b.RatingAverage != nil {
		t.Fatalf("b=%v", b)
	}
	if c.GetRegionCode() != "" || c.GetAdministrativeArea() != "" || c.GetLocality() != "" || c.Name != nil {
		t.Fatalf("c=%v", c)
	}
}

func TestBatchGetStoresSurvivesAFailedRatingRead(t *testing.T) {
	ratings := &batchRatings{err: errors.New("review unavailable")}
	images, err := rpc.NewImages("https://media.example.test")
	if err != nil {
		t.Fatal(err)
	}
	h := mustPublic(t, &fakePublic{cards: cardFixture()}, testStats(fakeFollowerCounts{}, ratings), images)
	got, err := batchGet(t, h, idfixture.Store(5).String(), idfixture.Store(6).String(), idfixture.Store(7).String())
	if err != nil || len(got.GetStores()) != 3 {
		t.Fatalf("stores=%v err=%v", got.GetStores(), err)
	}
	for _, s := range got.GetStores() {
		if s.ReviewCount != nil || s.RatingAverage != nil {
			t.Fatalf("評價讀取失敗時評分兩欄都不設：%v", s)
		}
	}
	if got.GetStores()[0].GetName() != "範例小農" {
		t.Fatalf("卡片照常：%v", got.GetStores()[0])
	}
}

func TestRateCardsSplitsLargeBatches(t *testing.T) {
	const n = 250
	idList := make([]ids.StoreID, n)
	cards := make([]*commonpb.StoreCard, n)
	stats := map[ids.StoreID]RatingStats{}
	for i := range idList {
		idList[i] = idfixture.Store(int64(i + 1))
		cards[i] = &commonpb.StoreCard{}
		stats[idList[i]] = RatingStats{Count: int64(i + 1), Average: 4}
	}
	ratings := &batchRatings{stats: stats}
	testStats(fakeFollowerCounts{}, ratings).RateCards(context.Background(), idList, cards)
	if len(ratings.calls) != 3 || len(ratings.calls[0]) != 100 || len(ratings.calls[1]) != 100 || len(ratings.calls[2]) != 50 {
		t.Fatalf("批次=%d", len(ratings.calls))
	}
	for i, c := range cards {
		if c.GetReviewCount() != int32(i+1) {
			t.Fatalf("card %d review_count=%d", i, c.GetReviewCount())
		}
	}
}

func TestNewStatsSourceRequiresEveryDependency(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	for name, c := range map[string]struct {
		followers FollowerCounts
		ratings   Ratings
		log       *slog.Logger
	}{
		"no followers": {nil, fakeRatings{}, log},
		"no ratings":   {fakeFollowerCounts{}, nil, log},
		"no logger":    {fakeFollowerCounts{}, fakeRatings{}, nil},
	} {
		if _, err := NewStatsSource(c.followers, c.ratings, c.log); err == nil {
			t.Errorf("%s：應該回錯誤", name)
		}
	}
}

func TestRateCardsWithAnEmptyBatchDoesNotRead(t *testing.T) {
	ratings := &batchRatings{}
	testStats(fakeFollowerCounts{}, ratings).RateCards(context.Background(), nil, nil)
	if len(ratings.calls) != 0 {
		t.Fatalf("空批次不該讀取：%v", ratings.calls)
	}
}
