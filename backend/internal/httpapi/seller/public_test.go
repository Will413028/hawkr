package seller

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/reflect/protoreflect"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1/sellerv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	modcatalog "github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func testStats(followers FollowerCounts, ratings Ratings) *StatsSource {
	s, err := NewStatsSource(followers, ratings, slog.New(slog.DiscardHandler))
	if err != nil {
		panic(err)
	}
	return s
}

type fakePublic struct {
	store    model.PublicStore
	list     model.PublicStorePage
	listErr  error
	listIn   model.ListPublicStoresInput
	storeErr error
	byCode   int64
	cards    []model.StoreCard
	cardIDs  []ids.StoreID
	viewed   []ids.ProductID
	viewers  []modcatalog.ProductViewer
	viewErr  error
	current  ids.StoreID
	ownerErr error
}

func (f *fakePublic) PublicStoreByCode(_ context.Context, code int64) (model.PublicStore, error) {
	f.byCode = code
	return f.store, f.storeErr
}

func (f *fakePublic) ListPublicStores(_ context.Context, in model.ListPublicStoresInput) (model.PublicStorePage, error) {
	f.listIn = in
	return f.list, f.listErr
}

func (f *fakePublic) StoreCards(_ context.Context, ids []ids.StoreID) ([]model.StoreCard, error) {
	f.cardIDs = ids
	return f.cards, nil
}

func (f *fakePublic) ActingStore(context.Context, ids.AccountID, model.Capability) (model.Store, error) {
	return model.Store{}, errors.New("瀏覽紀錄不能以能力取店家")
}

func (f *fakePublic) CurrentStore(context.Context, ids.AccountID) (model.Store, error) {
	if f.ownerErr != nil {
		return model.Store{}, f.ownerErr
	}
	if f.current.IsZero() {
		return model.Store{}, apperr.DeveloperOnly(apperr.KindNotFound, "no store")
	}
	return model.Store{StoreID: f.current}, nil
}

func (f *fakePublic) RecordProductView(_ context.Context, id ids.ProductID, v modcatalog.ProductViewer) error {
	f.viewed = append(f.viewed, id)
	f.viewers = append(f.viewers, v)
	return f.viewErr
}

type fakeFollowerCounts struct {
	counts map[ids.StoreID]int64
	err    error
}

func (f fakeFollowerCounts) SubscriberCounts(context.Context, []ids.StoreID) (map[ids.StoreID]int64, error) {
	return f.counts, f.err
}

type fakeRatings struct {
	stats map[ids.StoreID]RatingStats
	err   error
}

func (f fakeRatings) StoreRatingStats(context.Context, []ids.StoreID) (map[ids.StoreID]RatingStats, error) {
	return f.stats, f.err
}

var publicUpdateTime = time.Date(2026, 10, 1, 8, 30, 0, 0, time.UTC)

func publicStore() model.PublicStore {
	text := func(s string) *string { return &s }
	logo := "stores/logo"
	return model.PublicStore{Store: model.Store{
		Profile: model.Profile{
			StoreName: "範例小農", Description: text("介紹"), ContactPhone: text("0912345678"),
			Address: &postaladdr.Address{RegionCode: "TW", PostalCode: "100", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"測試路一號"}}, Prize: text("優良農民"), WebsiteURL: text("https://farm.example.invalid"),
		},
		StoreID: idfixture.Store(11), StoreCode: 2600000001, AccountID: idfixture.Account(7), Version: 3, Status: model.Active, LogoKey: &logo,
	}, UpdateTime: publicUpdateTime}
}

func newPublic(t *testing.T, m *fakePublic, followers fakeFollowerCounts, ratings fakeRatings) *Public {
	t.Helper()
	images, err := rpc.NewImages("https://media.example.test")
	if err != nil {
		t.Fatal(err)
	}
	return mustPublic(t, m, testStats(followers, ratings), images)
}

func getStore(t *testing.T, h *Public, code string) (*pb.GetStoreResponse, error) {
	t.Helper()
	resp, err := h.GetStore(context.Background(), connect.NewRequest(&pb.GetStoreRequest{StoreCode: code}))
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func TestGetStoreReadsByStoreCodeAndExposesOnlyThePublicFields(t *testing.T) {
	m := &fakePublic{store: publicStore()}
	h := newPublic(t, m, fakeFollowerCounts{counts: map[ids.StoreID]int64{idfixture.Store(11): 5}}, fakeRatings{stats: map[ids.StoreID]RatingStats{idfixture.Store(11): {Count: 3, Average: 4.5}}})
	got, err := getStore(t, h, "2600000001")
	if err != nil {
		t.Fatal(err)
	}
	if m.byCode != 2600000001 {
		t.Fatalf("模組收到的 code=%d", m.byCode)
	}
	s := got.GetStore()
	if s.GetId() != idfixture.Store(11).String() || s.GetStoreCode() != "2600000001" || s.GetStoreName() != "範例小農" || s.GetRegionCode() != "TW" || s.GetAdministrativeArea() != "63000" || s.GetLocality() != "63000050" ||
		s.GetLogo().GetUriTemplate() != "https://media.example.test/i/{preset}/stores/logo" || s.GetCoverImage() != nil {
		t.Fatalf("store=%v", s)
	}
	if !s.GetUpdateTime().AsTime().Equal(publicUpdateTime) {
		t.Fatalf("update_time=%v", s.GetUpdateTime())
	}
	fields := s.ProtoReflect().Descriptor().Fields()
	for _, private := range []string{"contact_phone", "address_detail", "food_business_reg_no", "food_business_registration_number", "is_processed_food", "processed", "etag", "account_id"} {
		if fields.ByName(protoName(private)) != nil {
			t.Errorf("PublicStore 不該有 %s", private)
		}
	}
	if st := got.GetStats(); st.FollowerCount == nil || *st.FollowerCount != 5 || st.ReviewCount == nil || *st.ReviewCount != 3 || st.RatingAverage == nil || *st.RatingAverage != 4.5 {
		t.Fatalf("stats=%v", st)
	}
}

func TestGetStoreStatsDistinguishAFailedReadFromZero(t *testing.T) {
	unavailable := errors.New("upstream unavailable")
	cases := map[string]struct {
		followers                    fakeFollowerCounts
		ratings                      fakeRatings
		wantFollowers, wantReviews   *int32
		wantAverageSet               bool
		wantFollowersSet, wantReview bool
	}{
		"both read, none yet": {
			followers: fakeFollowerCounts{counts: map[ids.StoreID]int64{idfixture.Store(11): 0}}, ratings: fakeRatings{stats: map[ids.StoreID]RatingStats{}},
			wantFollowersSet: true, wantReview: true,
		},
		"followers failed": {
			followers: fakeFollowerCounts{err: unavailable}, ratings: fakeRatings{stats: map[ids.StoreID]RatingStats{idfixture.Store(11): {Count: 2, Average: 5}}},
			wantReview: true, wantAverageSet: true,
		},
		"ratings failed": {
			followers: fakeFollowerCounts{counts: map[ids.StoreID]int64{idfixture.Store(11): 9}}, ratings: fakeRatings{err: unavailable}, wantFollowersSet: true,
		},
		"both failed": {followers: fakeFollowerCounts{err: unavailable}, ratings: fakeRatings{err: unavailable}},
		"followers answer without this store": {
			followers: fakeFollowerCounts{counts: map[ids.StoreID]int64{}}, ratings: fakeRatings{stats: map[ids.StoreID]RatingStats{}}, wantReview: true,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			h := newPublic(t, &fakePublic{store: publicStore()}, c.followers, c.ratings)
			got, err := getStore(t, h, "2600000001")
			if err != nil {
				t.Fatalf("統計讀不到不該讓店面失敗：%v", err)
			}
			st := got.GetStats()
			if (st.FollowerCount != nil) != c.wantFollowersSet || (st.ReviewCount != nil) != c.wantReview || (st.RatingAverage != nil) != c.wantAverageSet {
				t.Fatalf("stats=%v, want followers set=%v reviews set=%v average set=%v", st, c.wantFollowersSet, c.wantReview, c.wantAverageSet)
			}
			if st.ReviewCount != nil && c.wantReview && !c.wantAverageSet && *st.ReviewCount != 0 {
				t.Fatalf("沒有評價時 review_count 是 0：%v", st)
			}
		})
	}
}

func TestGetStoreRejectsAMalformedCodeAndPassesNotFoundThrough(t *testing.T) {
	m := &fakePublic{store: publicStore(), storeErr: apperr.DeveloperOnly(apperr.KindNotFound, "store not found")}
	h := newPublic(t, m, fakeFollowerCounts{}, fakeRatings{})
	for _, bad := range []string{"", "abc", "-5", "0", "12.5", "99999999999999999999"} {
		if _, err := getStore(t, h, bad); apperr.KindOf(err) != apperr.KindInvalidInput && !isInvalidArgument(err) {
			t.Errorf("store_code %q err=%v, want invalid argument", bad, err)
		}
	}
	if m.byCode != 0 {
		t.Fatalf("格式不對的 code 不該送到模組：%d", m.byCode)
	}
	if _, err := getStore(t, h, "2600000001"); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("err=%v, want NotFound", err)
	}
}

func isInvalidArgument(err error) bool {
	var ce *connect.Error
	return errors.As(err, &ce) && ce.Code() == connect.CodeInvalidArgument
}

func TestBatchGetStoresMapsCardsAndLeavesAPurgedNameUnset(t *testing.T) {
	name, logo, cover := "範例小農", "stores/logo", "stores/cover"
	region, area, locality := "TW", "63000", "63000050"
	m := &fakePublic{cards: []model.StoreCard{
		{StoreID: idfixture.Store(3), StoreCode: 2600000003, Name: &name, LogoKey: &logo, CoverKey: &cover, RegionCode: &region, AdministrativeArea: &area, Locality: &locality, Status: model.CardOpen},
		{StoreID: idfixture.Store(1), StoreCode: 2600000001, Status: model.CardClosed},
		{StoreID: idfixture.Store(2), StoreCode: 2600000002, Name: &name, Status: model.CardPaused},
	}}
	h := newPublic(t, m, fakeFollowerCounts{}, fakeRatings{})
	resp, err := h.BatchGetStores(context.Background(), connect.NewRequest(&pb.BatchGetStoresRequest{Ids: []string{idfixture.Store(3).String(), idfixture.Store(1).String(), idfixture.Store(2).String()}}))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.cardIDs) != 3 || m.cardIDs[0] != idfixture.Store(3) || m.cardIDs[1] != idfixture.Store(1) || m.cardIDs[2] != idfixture.Store(2) {
		t.Fatalf("模組收到的 ids=%v", m.cardIDs)
	}
	got := resp.Msg.GetStores()
	if len(got) != 3 || got[0].GetId() != idfixture.Store(3).String() || got[0].GetName() != "範例小農" || got[0].GetStatus() != commonpb.StoreCardStatus_STORE_CARD_STATUS_OPEN ||
		got[0].GetRegionCode() != "TW" || got[0].GetAdministrativeArea() != "63000" || got[0].GetLocality() != "63000050" ||
		got[0].GetLogo().GetUriTemplate() != "https://media.example.test/i/{preset}/stores/logo" ||
		got[0].GetCoverImage().GetUriTemplate() != "https://media.example.test/i/{preset}/stores/cover" {
		t.Fatalf("cards=%v", got)
	}
	if got[1].Name != nil || got[1].GetStatus() != commonpb.StoreCardStatus_STORE_CARD_STATUS_CLOSED || got[1].GetLogo() != nil {
		t.Fatalf("個資清除的卡片不該有店名：%v", got[1])
	}
	if got[2].GetStatus() != commonpb.StoreCardStatus_STORE_CARD_STATUS_PAUSED {
		t.Fatalf("paused=%v", got[2])
	}
}

func TestBatchGetStoresValidatesIDs(t *testing.T) {
	h := newPublic(t, &fakePublic{}, fakeFollowerCounts{}, fakeRatings{})
	tooMany := make([]string, model.MaxBatchSize+1)
	for i := range tooMany {
		tooMany[i] = "1"
	}
	for name, ids := range map[string][]string{"empty": nil, "too many": tooMany, "not a number": {"1", "x"}, "non-positive": {"0"}} {
		_, err := h.BatchGetStores(context.Background(), connect.NewRequest(&pb.BatchGetStoresRequest{Ids: ids}))
		if !isInvalidArgument(err) && apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s: err=%v, want invalid argument", name, err)
		}
	}
}

func TestStoreCardStatusValuesMatchTheContract(t *testing.T) {
	if got := rpc.EnumMismatches[commonpb.StoreCardStatus](model.CardStatusValues()); len(got) != 0 {
		t.Fatal(strings.Join(got, "\n"))
	}
}

func viewCtx(signedIn bool) context.Context {
	if !signedIn {
		return context.Background()
	}
	return rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(1)})
}

func TestRecordProductViewPassesTheViewerAndSkipsBackOfficeIdentities(t *testing.T) {
	const product = "0190a000-0000-7000-8000-00000000002a"
	admin := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(1)})
	for name, c := range map[string]struct {
		ctx     context.Context
		current ids.StoreID
		want    []modcatalog.ProductViewer
	}{
		"guest":                   {viewCtx(false), ids.StoreID{}, []modcatalog.ProductViewer{{UserAgent: "agent/1"}}},
		"signed-in buyer":         {viewCtx(true), ids.StoreID{}, []modcatalog.ProductViewer{{AccountID: idfixture.Account(1), UserAgent: "agent/1"}}},
		"signed-in store owner":   {viewCtx(true), idfixture.Store(12), []modcatalog.ProductViewer{{AccountID: idfixture.Account(1), UserAgent: "agent/1", OwnStoreID: idfixture.Store(12)}}},
		"back office is not sent": {admin, ids.StoreID{}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			m := &fakePublic{current: c.current}
			h := newPublic(t, m, fakeFollowerCounts{}, fakeRatings{})
			req := connect.NewRequest(&pb.RecordProductViewRequest{ProductId: product})
			req.Header().Set("User-Agent", "agent/1")
			if _, err := h.RecordProductView(declaredView(c.ctx), req); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(m.viewers, c.want) || (len(c.want) == 1 && m.viewed[0] != ids.MustParse[ids.ProductID](product)) {
				t.Fatalf("viewers=%+v viewed=%v, want %+v", m.viewers, m.viewed, c.want)
			}
		})
	}
}

func TestRecordProductViewReportsAFailedOwnerLookupWithoutCounting(t *testing.T) {
	m := &fakePublic{ownerErr: errors.New("db down")}
	h := newPublic(t, m, fakeFollowerCounts{}, fakeRatings{})
	if _, err := h.RecordProductView(declaredView(viewCtx(true)), connect.NewRequest(&pb.RecordProductViewRequest{ProductId: "0190a000-0000-7000-8000-00000000002a"})); err == nil {
		t.Fatal("owner lookup failure must be reported")
	}
	if len(m.viewed) != 0 {
		t.Fatalf("viewed=%v: an unknown owner must not be counted", m.viewed)
	}
}

func TestRecordProductViewRejectsABadIDAndReportsWriteFailures(t *testing.T) {
	m := &fakePublic{viewErr: errors.New("db down")}
	h := newPublic(t, m, fakeFollowerCounts{}, fakeRatings{})
	for _, bad := range []string{"", "x", "0", "-1", "42", "00000000000000000000000000000001"} {
		if _, err := h.RecordProductView(declaredView(viewCtx(false)), connect.NewRequest(&pb.RecordProductViewRequest{ProductId: bad})); !isInvalidArgument(err) && apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("product_id %q err=%v", bad, err)
		}
	}
	if len(m.viewed) != 0 {
		t.Fatalf("不合法的 id 不該寫入：%v", m.viewed)
	}
	if _, err := h.RecordProductView(declaredView(viewCtx(false)), connect.NewRequest(&pb.RecordProductViewRequest{ProductId: "0190a000-0000-7000-8000-000000000005"})); err == nil {
		t.Fatal("寫入失敗要回錯誤")
	}
}

func protoName(s string) protoreflect.Name { return protoreflect.Name(s) }

type ratingsThatHang struct {
	started  chan struct{}
	deadline chan time.Duration
}

func (r ratingsThatHang) StoreRatingStats(ctx context.Context, _ []ids.StoreID) (map[ids.StoreID]RatingStats, error) {
	if d, ok := ctx.Deadline(); ok {
		r.deadline <- time.Until(d)
	}
	close(r.started)
	<-ctx.Done()
	return nil, ctx.Err()
}

type followersAfter struct{ started chan struct{} }

func (f followersAfter) SubscriberCounts(ctx context.Context, _ []ids.StoreID) (map[ids.StoreID]int64, error) {
	select {
	case <-f.started:
		return map[ids.StoreID]int64{idfixture.Store(11): 4}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestGetStoreStatsAreReadInParallelEachUnderItsOwnBudget(t *testing.T) {
	started := make(chan struct{})
	ratings := ratingsThatHang{started: started, deadline: make(chan time.Duration, 1)}
	h := mustPublic(t, &fakePublic{store: publicStore()}, testStats(followersAfter{started}, ratings), rpc.Images{})
	got, err := getStore(t, h, "2600000001")
	if err != nil {
		t.Fatal(err)
	}
	if budget := <-ratings.deadline; budget <= 0 || budget > statsBudget {
		t.Fatalf("評價讀取收到的時間上限=%s，預期不超過 %s", budget, statsBudget)
	}
	st := got.GetStats()
	if st.FollowerCount == nil || *st.FollowerCount != 4 || st.ReviewCount != nil || st.RatingAverage != nil {
		t.Fatalf("stats=%v, want followers set and the hung ratings unset", st)
	}
	if got.GetStore().GetId() != idfixture.Store(11).String() {
		t.Fatalf("店面照樣回傳：%v", got.GetStore())
	}
}

func TestGetSellerAgreementsReturnsTheCurrentVersionsInProtoOrder(t *testing.T) {
	h, err := NewPublic(&fakePublic{}, rpc.Caller{}, &fakePublic{}, testStats(fakeFollowerCounts{}, fakeRatings{}), rpc.Images{}, mustWebOrigin(t))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := h.GetSellerAgreements(context.Background(), connect.NewRequest(&pb.GetSellerAgreementsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	got := resp.Msg.GetAgreements()
	wantKinds := []pb.AgreementKind{
		pb.AgreementKind_AGREEMENT_KIND_SELLER_TERMS,
		pb.AgreementKind_AGREEMENT_KIND_KYC_PRIVACY_NOTICE,
	}
	if len(got) != len(wantKinds) {
		t.Fatalf("agreements=%v", got)
	}
	for i, a := range got {
		if a.GetKind() != wantKinds[i] {
			t.Errorf("[%d] kind=%s，預期 %s", i, a.GetKind(), wantKinds[i])
		}
		cur, ok := model.CurrentAgreement(rpc.EnumFromProto[model.AgreementKind](a.GetKind()))
		if !ok || a.GetVersion() != cur.Version || a.GetUrl() != mustAgreementURL(t, cur.URL) || a.GetVersion() == "" {
			t.Errorf("[%d] %v 與常數表 %+v 不一致", i, a, cur)
		}
		if !strings.HasPrefix(a.GetUrl(), "https://") {
			t.Errorf("[%d] url=%q 不是絕對網址", i, a.GetUrl())
		}
	}
	want := map[pb.AgreementKind]string{
		pb.AgreementKind_AGREEMENT_KIND_SELLER_TERMS:       testWebOrigin + "/seller-terms",
		pb.AgreementKind_AGREEMENT_KIND_KYC_PRIVACY_NOTICE: testWebOrigin + "/privacy#seller-kyc-notice",
	}
	for _, a := range got {
		if w, ok := want[a.GetKind()]; ok && a.GetUrl() != w {
			t.Errorf("%s url=%q，預期 %q", a.GetKind(), a.GetUrl(), w)
		}
	}
}

func TestListStoresMapsThePublicFieldsAndPassesPagingToTheModule(t *testing.T) {
	second := publicStore()
	second.StoreID, second.StoreCode = idfixture.Store(12), 2600000002
	m := &fakePublic{list: model.PublicStorePage{Items: []model.PublicStore{publicStore(), second}, Next: &model.PublicStoreCursor{CreatedAt: publicUpdateTime, StoreID: idfixture.Store(12)}}}
	h := newPublic(t, m, fakeFollowerCounts{}, fakeRatings{})
	resp, err := h.ListStores(context.Background(), connect.NewRequest(&pb.ListStoresRequest{PageSize: 2}))
	if err != nil {
		t.Fatal(err)
	}
	if m.listIn.PageSize != 2 || m.listIn.After != nil {
		t.Fatalf("模組收到 %+v", m.listIn)
	}
	got := resp.Msg.GetStores()
	if len(got) != 2 || got[0].GetId() != idfixture.Store(11).String() || got[1].GetId() != idfixture.Store(12).String() ||
		!got[0].GetUpdateTime().AsTime().Equal(publicUpdateTime) {
		t.Fatalf("stores=%v", got)
	}
	if resp.Msg.GetNextPageToken() == "" {
		t.Fatal("還有下一頁時要有 next_page_token")
	}
	for _, store := range got {
		fields := store.ProtoReflect().Descriptor().Fields()
		for _, private := range []string{"contact_phone", "address_detail", "is_processed_food", "processed", "etag"} {
			if fields.ByName(protoName(private)) != nil {
				t.Errorf("PublicStore 不該有 %s", private)
			}
		}
	}

	next := &fakePublic{list: model.PublicStorePage{}}
	h = newPublic(t, next, fakeFollowerCounts{}, fakeRatings{})
	resp2, err := h.ListStores(context.Background(), connect.NewRequest(&pb.ListStoresRequest{PageToken: resp.Msg.GetNextPageToken()}))
	if err != nil {
		t.Fatal(err)
	}
	if next.listIn.After == nil || next.listIn.After.StoreID != idfixture.Store(12) || resp2.Msg.GetNextPageToken() != "" || len(resp2.Msg.GetStores()) != 0 {
		t.Fatalf("after=%+v response=%v", next.listIn.After, resp2.Msg)
	}
}

func TestListStoresRejectsAnUnusablePageTokenWithoutCallingTheModule(t *testing.T) {
	for name, token := range map[string]string{"not a token": "garbage", "token of another query": rpc.TokenFor("another", model.PublicStoreCursor{CreatedAt: publicUpdateTime, StoreID: idfixture.Store(5)}), "zero cursor": rpc.TokenFor(rpc.FilterScope(sellerv1connect.SellerPublicServiceListStoresProcedure), model.PublicStoreCursor{})} {
		t.Run(name, func(t *testing.T) {
			m := &fakePublic{}
			h := newPublic(t, m, fakeFollowerCounts{}, fakeRatings{})
			_, err := h.ListStores(context.Background(), connect.NewRequest(&pb.ListStoresRequest{PageToken: token}))
			if err == nil || !strings.HasPrefix(err.Error(), connect.CodeInvalidArgument.String()) {
				t.Fatalf("err=%v", err)
			}
			if m.listIn != (model.ListPublicStoresInput{}) {
				t.Fatalf("不該呼叫模組：%+v", m.listIn)
			}
		})
	}
}

func TestListStoresPassesModuleFailuresThrough(t *testing.T) {
	h := newPublic(t, &fakePublic{listErr: apperr.DeveloperOnly(apperr.KindInvalidInput, "page size must not be negative")}, fakeFollowerCounts{}, fakeRatings{})
	_, err := h.ListStores(context.Background(), connect.NewRequest(&pb.ListStoresRequest{PageSize: -1}))
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("err=%v", err)
	}
}
