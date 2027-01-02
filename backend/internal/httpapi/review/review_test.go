package review

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	moneypb "google.golang.org/genproto/googleapis/type/money"
	"google.golang.org/protobuf/proto"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/review/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/review/v1/reviewv1connect"
	httptext "github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/money"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func usd(minor int64) *moneypb.Money {
	m, err := money.ToProto("USD", minor)
	if err != nil {
		panic(err)
	}
	return m
}

var (
	callerAccount = idfixture.Account(1)
	callerBuyer   = idfixture.Buyer(70)
	callerStoreID = idfixture.Store(11)
)

var at = time.Date(2026, 11, 2, 3, 4, 5, 0, time.UTC)

type fakeReads struct {
	page    review.Page
	one     review.Review
	stats   review.StoreStats
	pstats  review.ProductStats
	err     error
	calls   []string
	viewer  ids.BuyerID
	id      uuid.UUID
	filter  review.Filter
	item    *ids.OrderItemID
	after   *review.Cursor
	size    int32
	gotID   uuid.UUID
	hidden  bool
	product ids.ProductID
}

func pidU(n int) ids.ProductID {
	return ids.From[ids.ProductID](uuid.UUID{14: byte(n >> 8), 15: byte(n)})
}

func pid(n int) string { return pidU(n).String() }

func (f *fakeReads) rec(op string, id uuid.UUID, viewer ids.BuyerID, filter review.Filter, after *review.Cursor, size int32) (review.Page, error) {
	f.calls = append(f.calls, op)
	f.id, f.viewer, f.filter, f.after, f.size = id, viewer, filter, after, size
	return f.page, f.err
}

func (f *fakeReads) ListProductReviews(_ context.Context, productID ids.ProductID, viewer ids.BuyerID, flt review.Filter, after *review.Cursor, size int32) (review.Page, error) {
	f.product = productID
	return f.rec("ListProductReviews", uuid.Nil(), viewer, flt, after, size)
}

func (f *fakeReads) ListStoreReviews(_ context.Context, storeID ids.StoreID, viewer ids.BuyerID, flt review.Filter, after *review.Cursor, size int32) (review.Page, error) {
	return f.rec("ListStoreReviews", storeID.UUID(), viewer, flt, after, size)
}

func (f *fakeReads) ListOwnStoreReviews(_ context.Context, storeID ids.StoreID, flt review.Filter, after *review.Cursor, size int32) (review.Page, error) {
	return f.rec("ListOwnStoreReviews", storeID.UUID(), ids.BuyerID{}, flt, after, size)
}

func (f *fakeReads) ListMyReviews(_ context.Context, buyerID ids.BuyerID, orderItemID *ids.OrderItemID, after *review.Cursor, size int32) (review.Page, error) {
	f.item = orderItemID
	return f.rec("ListMyReviews", buyerID.UUID(), ids.BuyerID{}, review.Filter{}, after, size)
}

func (f *fakeReads) GetReview(_ context.Context, id uuid.UUID, viewer ids.BuyerID) (review.Review, error) {
	f.calls = append(f.calls, "GetReview")
	f.gotID, f.viewer = id, viewer
	return f.one, f.err
}

func (f *fakeReads) ReviewStore(_ context.Context, id uuid.UUID) (review.ReviewStore, error) {
	f.calls = append(f.calls, "ReviewStore")
	f.gotID = id
	if f.err != nil {
		return review.ReviewStore{}, f.err
	}
	return review.ReviewStore{StoreID: f.one.StoreID, Public: !f.hidden}, nil
}

func (f *fakeReads) StoreStats(_ context.Context, storeID ids.StoreID) (review.StoreStats, error) {
	f.calls = append(f.calls, "StoreStats")
	f.id = storeID.UUID()
	return f.stats, f.err
}

func (f *fakeReads) ProductStats(_ context.Context, productID ids.ProductID) (review.ProductStats, error) {
	f.calls = append(f.calls, "ProductStats")
	f.product = productID
	return f.pstats, f.err
}

type fakeWrites struct {
	review review.Review
	err    error
	submit review.SubmitInput
	reply  review.ReplyInput
	calls  []string
}

func (f *fakeWrites) Submit(_ context.Context, in review.SubmitInput) (review.Review, error) {
	f.calls = append(f.calls, "Submit")
	f.submit = in
	return f.review, f.err
}

func (f *fakeWrites) Reply(_ context.Context, in review.ReplyInput) (review.Review, error) {
	f.calls = append(f.calls, "Reply")
	f.reply = in
	return f.review, f.err
}

type fakeBuyers struct {
	displays []buyer.Display
	calls    int
	batches  [][]ids.BuyerID
}

func (f *fakeBuyers) CurrentBuyerID(_ context.Context, accountID ids.AccountID) (ids.BuyerID, error) {
	if accountID != callerAccount {
		return ids.BuyerID{}, apperr.DeveloperOnly(apperr.KindNotFound, "no buyer")
	}
	return callerBuyer, nil
}

func (f *fakeBuyers) BatchDisplay(_ context.Context, buyerIDs []ids.BuyerID) ([]buyer.Display, error) {
	f.calls++
	f.batches = append(f.batches, slices.Clone(buyerIDs))
	return f.displays, nil
}

type fakeProducts struct {
	covers   map[ids.ProductID]string
	err      error
	batches  [][]ids.ProductID
	inactive []bool
	hidden   map[ids.ProductID]bool
}

func (f *fakeProducts) ProductCards(_ context.Context, _ time.Time, idList []ids.ProductID, includeInactive bool) (map[ids.ProductID]catalog.ProductCard, error) {
	f.batches = append(f.batches, slices.Clone(idList))
	f.inactive = append(f.inactive, includeInactive)
	out := map[ids.ProductID]catalog.ProductCard{}
	for _, id := range idList {
		if cover, ok := f.covers[id]; ok {
			out[id] = catalog.ProductCard{ProductSummary: catalog.ProductSummary{ID: id, CoverKey: cover}, Visible: !f.hidden[id]}
		}
	}
	return out, f.err
}

var orderItem501 = ids.From[ids.OrderItemID](uuid.UUID{15: 0x51})

type fakeStores struct {
	own  *seller.Store
	byID map[ids.StoreID]seller.Store
}

func (f fakeStores) Store(_ context.Context, id ids.StoreID) (seller.Store, error) {
	if st, ok := f.byID[id]; ok {
		return st, nil
	}
	if f.own != nil && f.own.StoreID == id {
		return *f.own, nil
	}
	return seller.Store{}, apperr.DeveloperOnly(apperr.KindNotFound, "no store")
}

func (f fakeStores) CurrentStore(context.Context, ids.AccountID) (seller.Store, error) {
	if f.own == nil {
		return seller.Store{}, apperr.DeveloperOnly(apperr.KindNotFound, "no store")
	}
	return *f.own, nil
}

func (fakeStores) ActingStore(context.Context, ids.AccountID, seller.Capability) (seller.Store, error) {
	return seller.Store{}, errors.New("this package resolves the current store, not an acting one")
}

func images(t *testing.T) rpc.Images {
	t.Helper()
	im, err := rpc.NewImages("https://media.example.test")
	if err != nil {
		t.Fatal(err)
	}
	return im
}

func signedIn() context.Context {
	return rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: callerAccount})
}

func asAdmin() context.Context {
	return rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(9)})
}

func codeOf(err error) connect.Code {
	return connect.CodeOf(rpc.ConnectError(context.Background(), err))
}

func reasonOf(err error) string {
	for _, d := range rpc.ConnectError(context.Background(), err).Details() {
		v, e := d.Value()
		if e != nil {
			continue
		}
		if info, ok := v.(*errdetails.ErrorInfo); ok {
			return info.GetReason()
		}
	}
	return ""
}

func ownStore() *seller.Store { return &seller.Store{StoreID: callerStoreID, AccountID: callerAccount} }

type env struct {
	reads  *fakeReads
	writes *fakeWrites
	buyers *fakeBuyers
	goods  *fakeProducts
	public *Public
	app    *App
}

type reasonedError struct {
	error
	reason review.Reason
}

func withReason(err error, r review.Reason) error { return reasonedError{err, r} }

func (e reasonedError) Unwrap() error { return e.error }

func testReasonOf(err error) review.Reason {
	var r reasonedError
	if errors.As(err, &r) {
		return r.reason
	}
	return ""
}

func newEnv(t *testing.T, store *seller.Store) *env {
	t.Helper()
	e := &env{reads: &fakeReads{}, writes: &fakeWrites{}, buyers: &fakeBuyers{}, goods: &fakeProducts{covers: map[ids.ProductID]string{pidU(31): "items/sku.jpg"}}}
	var err error
	if e.public, err = NewPublic(e.reads, rpc.NewCaller(e.buyers, nil), e.buyers, e.goods, images(t), slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	if e.app, err = NewApp(e.reads, e.writes, rpc.NewCaller(e.buyers, fakeStores{own: store}), e.buyers, fakeStores{own: store}, e.goods, images(t), slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	e.app.reasonOf = testReasonOf
	return e
}

func sampleReview(id byte) review.Review {
	return review.Review{
		ID: uuid.UUID{id}, OrderNo: "ORD-1", OrderItemID: orderItem501, BuyerID: idfixture.Buyer(80), StoreID: idfixture.Store(11), ProductID: pidU(31), Rating: 4, Content: "好吃",
		Images:  []review.Image{{AssetID: ids.From[ids.AssetID](uuid.UUID{0xa1}), ObjectKey: "reviews/a1.jpg"}, {AssetID: ids.From[ids.AssetID](uuid.UUID{0xa2}), ObjectKey: "reviews/a2.jpg"}},
		SkuName: "大份", Price: 250, Currency: "USD", CreatedAt: at,
		Reply: &review.Reply{Content: "謝謝", RepliedAt: at.Add(time.Hour)},
	}
}

func TestListProductReviewsMapsEveryFieldAndHidesOrderDetailsInThePublicView(t *testing.T) {
	e := newEnv(t, nil)
	name, avatar := "阿美", "avatars/80.jpg"
	e.buyers.displays = []buyer.Display{{BuyerID: idfixture.Buyer(80), DisplayName: &name, Avatar: &avatar}}
	e.reads.page = review.Page{Reviews: []review.Review{sampleReview(1)}}
	resp, err := e.public.ListProductReviews(accessCtx("ListProductReviews", context.Background()), connect.NewRequest(&pb.ListProductReviewsRequest{ProductId: pid(31)}))
	if err != nil {
		t.Fatal(err)
	}
	got := resp.Msg.GetReviews()
	if len(got) != 1 {
		t.Fatalf("reviews = %d", len(got))
	}
	r := got[0]
	if r.GetId() != (uuid.UUID{1}).String() || r.GetProductId() != pid(31) || r.GetStoreId() != idfixture.Store(11).String() || r.GetRating() != 4 || r.GetContent() != "好吃" ||
		r.GetSkuName() != "大份" || !proto.Equal(r.GetPrice(), usd(250)) || !r.GetCreateTime().AsTime().Equal(at) {
		t.Errorf("基本欄位：%v", r)
	}
	if len(r.GetImages()) != 2 || r.GetImages()[0].GetUriTemplate() != "https://media.example.test/i/{preset}/reviews/a1.jpg" ||
		r.GetItemImage().GetUriTemplate() != "https://media.example.test/i/{preset}/items/sku.jpg" {
		t.Errorf("圖片要組成 uri_template、不回 object key：%v %v", r.GetImages(), r.GetItemImage())
	}
	if r.GetReply().GetContent() != "謝謝" || !r.GetReply().GetReplyTime().AsTime().Equal(at.Add(time.Hour)) {
		t.Errorf("回覆：%v", r.GetReply())
	}
	if r.GetAuthor().GetName() != "阿美" || r.GetAuthor().GetAvatar().GetUriTemplate() != "https://media.example.test/i/{preset}/avatars/80.jpg" {
		t.Errorf("作者：%v", r.GetAuthor())
	}
	if r.OrderNo != nil || r.OrderItemId != nil {
		t.Errorf("公開讀取不帶訂單編號與訂單項目：%v %v", r.OrderNo, r.OrderItemId)
	}
	if resp.Msg.GetNextPageToken() != "" {
		t.Error("沒有下一頁不帶 token")
	}
}

func TestReviewWithoutReplyAnItemImageOrAuthorDisplayLeavesThoseFieldsUnset(t *testing.T) {
	e := newEnv(t, nil)
	r := sampleReview(1)
	r.Reply = nil
	delete(e.goods.covers, pidU(31))
	e.reads.page = review.Page{Reviews: []review.Review{r}}
	e.buyers.displays = []buyer.Display{{BuyerID: idfixture.Buyer(80), Deleted: true}}
	resp, err := e.public.ListStoreReviews(accessCtx("ListStoreReviews", context.Background()), connect.NewRequest(&pb.ListStoreReviewsRequest{StoreId: idfixture.Store(11).String()}))
	if err != nil {
		t.Fatal(err)
	}
	got := resp.Msg.GetReviews()[0]
	if got.Reply != nil || got.ItemImage != nil || got.GetAuthor().Name != nil || got.GetAuthor().GetAvatar() != nil {
		t.Errorf("沒有的欄位不設：%v", got)
	}
}

func TestReviewItemImagesAreTheCurrentCatalogCoversReadOncePerPage(t *testing.T) {
	e := newEnv(t, nil)
	first, second, third, fourth := sampleReview(1), sampleReview(2), sampleReview(3), sampleReview(4)
	second.ProductID, fourth.ProductID, third.ProductID = pidU(32), pidU(33), pidU(31)
	e.goods.covers = map[ids.ProductID]string{pidU(31): "covers/now-31.jpg", pidU(32): "covers/now-32.jpg", pidU(33): ""}
	e.reads.page = review.Page{Reviews: []review.Review{first, second, third, fourth}}
	resp, err := e.public.ListStoreReviews(accessCtx("ListStoreReviews", context.Background()), connect.NewRequest(&pb.ListStoreReviewsRequest{StoreId: idfixture.Store(11).String()}))
	if err != nil {
		t.Fatal(err)
	}
	got := resp.Msg.GetReviews()
	for i, want := range []string{"covers/now-31.jpg", "covers/now-32.jpg", "covers/now-31.jpg"} {
		if uri := got[i].GetItemImage().GetUriTemplate(); uri != "https://media.example.test/i/{preset}/"+want {
			t.Errorf("第 %d 則的商品圖 = %q，要是 %s", i, uri, want)
		}
	}
	if got[3].ItemImage != nil {
		t.Errorf("商品沒有圖時不帶欄位：%v", got[3].ItemImage)
	}
	if len(e.goods.batches) != 1 || !slices.Equal(e.goods.batches[0], []ids.ProductID{pidU(31), pidU(32), pidU(33)}) || !e.goods.inactive[0] {
		t.Errorf("同一頁一次查完、商品不重複、含已封存：%v %v", e.goods.batches, e.goods.inactive)
	}
}

func TestReviewItemImageIsLeftOutWhenBuyersCannotSeeTheProduct(t *testing.T) {
	e := newEnv(t, nil)
	e.goods.hidden = map[ids.ProductID]bool{pidU(31): true}
	e.reads.page = review.Page{Reviews: []review.Review{sampleReview(1)}}
	resp, err := e.public.ListStoreReviews(accessCtx("ListStoreReviews", context.Background()), connect.NewRequest(&pb.ListStoreReviewsRequest{StoreId: idfixture.Store(11).String()}))
	if err != nil {
		t.Fatal(err)
	}
	if got := resp.Msg.GetReviews()[0]; got.ItemImage != nil {
		t.Errorf("買家看不到的商品不帶圖：%v", got.ItemImage)
	}
}

func TestReviewReadsFailWhenTheCatalogReadFails(t *testing.T) {
	e := newEnv(t, nil)
	e.goods.err = errors.New("boom")
	e.reads.page = review.Page{Reviews: []review.Review{sampleReview(1)}}
	if _, err := e.public.ListStoreReviews(accessCtx("ListStoreReviews", context.Background()), connect.NewRequest(&pb.ListStoreReviewsRequest{StoreId: idfixture.Store(11).String()})); !errors.Is(err, e.goods.err) {
		t.Fatalf("catalog 讀取失敗要回錯誤：%v", err)
	}
}

func TestListProductReviewsReadsAsTheViewerAndPassesFilterAndPaging(t *testing.T) {
	e := newEnv(t, nil)
	rating := int32(5)
	req := &pb.ListProductReviewsRequest{ProductId: pid(31), PageSize: 7, Rating: &rating, WithImages: true}
	if _, err := e.public.ListProductReviews(accessCtx("ListProductReviews", context.Background()), connect.NewRequest(req)); err != nil {
		t.Fatal(err)
	}
	if !e.reads.viewer.IsZero() || e.reads.product != pidU(31) || e.reads.size != 7 || e.reads.filter != (review.Filter{Rating: 5, WithImages: true}) || e.reads.after != nil {
		t.Errorf("訪客：viewer=%s product=%v size=%d filter=%+v", e.reads.viewer, e.reads.product, e.reads.size, e.reads.filter)
	}
	if _, err := e.public.ListProductReviews(accessCtx("ListProductReviews", signedIn()), connect.NewRequest(req)); err != nil {
		t.Fatal(err)
	}
	if e.reads.viewer != callerBuyer {
		t.Errorf("登入的觀看者要以買家 ID 傳給模組（套用封鎖）：%s", e.reads.viewer)
	}
	if _, err := e.public.ListProductReviews(accessCtx("ListProductReviews", asAdmin()), connect.NewRequest(req)); err != nil || !e.reads.viewer.IsZero() {
		t.Errorf("管理員以訪客讀：%v viewer=%s", err, e.reads.viewer)
	}
}

func TestListStoreReviewsPassesTheViewerBuyerSoTheModuleAppliesBlocks(t *testing.T) {
	e := newEnv(t, nil)
	if _, err := e.public.ListStoreReviews(accessCtx("ListStoreReviews", signedIn()), connect.NewRequest(&pb.ListStoreReviewsRequest{StoreId: idfixture.Store(11).String()})); err != nil {
		t.Fatal(err)
	}
	if e.reads.calls[0] != "ListStoreReviews" || e.reads.id != idfixture.Store(11).UUID() || e.reads.viewer != callerBuyer {
		t.Fatalf("店家公開評價要帶觀看者的買家 ID：%v id=%s viewer=%s", e.reads.calls, e.reads.id, e.reads.viewer)
	}
	if _, err := e.public.ListStoreReviews(accessCtx("ListStoreReviews", context.Background()), connect.NewRequest(&pb.ListStoreReviewsRequest{StoreId: idfixture.Store(11).String()})); err != nil || !e.reads.viewer.IsZero() {
		t.Fatalf("訪客不套封鎖：%v viewer=%s", err, e.reads.viewer)
	}
}

func TestPublicListsRejectBadIDsAndAreNotCalledWithThem(t *testing.T) {
	e := newEnv(t, nil)
	for _, bad := range []string{"", "x", "0", "-3"} {
		if _, err := e.public.ListProductReviews(accessCtx("ListProductReviews", context.Background()), connect.NewRequest(&pb.ListProductReviewsRequest{ProductId: bad})); codeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("商品 %q：%v", bad, err)
		}
		if _, err := e.public.ListStoreReviews(accessCtx("ListStoreReviews", context.Background()), connect.NewRequest(&pb.ListStoreReviewsRequest{StoreId: bad})); codeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("店家 %q：%v", bad, err)
		}
		if _, err := e.public.GetStoreReviewStats(accessCtx("GetStoreReviewStats", context.Background()), connect.NewRequest(&pb.GetStoreReviewStatsRequest{StoreId: bad})); codeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("統計 %q：%v", bad, err)
		}
	}
	if len(e.reads.calls) != 0 {
		t.Errorf("格式錯誤的 ID 不能到模組：%v", e.reads.calls)
	}
}

func TestPageTokenRoundTripsAndIsBoundToTheSameQuery(t *testing.T) {
	e := newEnv(t, nil)
	next := review.Cursor{CreatedAt: at, ID: uuid.UUID{9}}
	e.reads.page = review.Page{Reviews: []review.Review{sampleReview(1)}, Next: &next}
	resp, err := e.public.ListProductReviews(accessCtx("ListProductReviews", context.Background()), connect.NewRequest(&pb.ListProductReviewsRequest{ProductId: pid(31)}))
	if err != nil || resp.Msg.GetNextPageToken() == "" {
		t.Fatalf("有下一頁要帶 token：%v %v", resp, err)
	}
	token := resp.Msg.GetNextPageToken()
	if _, err := e.public.ListProductReviews(accessCtx("ListProductReviews", context.Background()), connect.NewRequest(&pb.ListProductReviewsRequest{ProductId: pid(31), PageToken: token})); err != nil {
		t.Fatal(err)
	}
	if e.reads.after == nil || !e.reads.after.CreatedAt.Equal(at) || e.reads.after.ID != next.ID {
		t.Errorf("游標要傳進模組：%+v", e.reads.after)
	}
	rating := int32(3)
	for name, req := range map[string]*pb.ListProductReviewsRequest{
		"換商品":     {ProductId: pid(32), PageToken: token},
		"換篩選":     {ProductId: pid(31), PageToken: token, Rating: &rating},
		"換附圖":     {ProductId: pid(31), PageToken: token, WithImages: true},
		"壞 token": {ProductId: pid(31), PageToken: "garbage"},
	} {
		if _, err := e.public.ListProductReviews(accessCtx("ListProductReviews", context.Background()), connect.NewRequest(req)); codeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s 不能沿用 token：%v", name, err)
		}
	}
}

func TestListReviewsMapsModuleRatingErrorToTheRequestField(t *testing.T) {
	e := newEnv(t, nil)
	e.reads.err = apperr.DeveloperOnly(apperr.KindInvalidInput, "invalid rating").On("Filter.Rating")
	_, err := e.public.ListStoreReviews(accessCtx("ListStoreReviews", context.Background()), connect.NewRequest(&pb.ListStoreReviewsRequest{StoreId: idfixture.Store(11).String()}))
	ce := rpc.ConnectError(context.Background(), err)
	if ce.Code() != connect.CodeInvalidArgument {
		t.Fatalf("%v", err)
	}
	found := false
	for _, d := range ce.Details() {
		if v, e := d.Value(); e == nil {
			if br, ok := v.(*errdetails.BadRequest); ok && len(br.GetFieldViolations()) == 1 && br.GetFieldViolations()[0].GetField() == "rating" {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("星等錯誤要指向 rating 欄位：%v", ce.Details())
	}
}

func TestGetStoreReviewStatsReturnsAllFiveStarBucketsAndDoesNotReadTheViewer(t *testing.T) {
	e := newEnv(t, nil)
	e.reads.stats = review.StoreStats{Count: 9, Average: 4.33, Distribution: [5]int64{1, 0, 2, 3, 3}}
	resp, err := e.public.GetStoreReviewStats(accessCtx("GetStoreReviewStats", signedIn()), connect.NewRequest(&pb.GetStoreReviewStatsRequest{StoreId: idfixture.Store(11).String()}))
	if err != nil {
		t.Fatal(err)
	}
	m := resp.Msg
	if m.GetCount() != 9 || m.GetAverage() != 4.33 || len(m.GetDistribution()) != 5 || e.reads.id != idfixture.Store(11).UUID() {
		t.Fatalf("統計：%v id=%s", m, e.reads.id)
	}
	for i, b := range m.GetDistribution() {
		if b.GetRating() != int32(i+1) || int64(b.GetCount()) != e.reads.stats.Distribution[i] {
			t.Errorf("第 %d 項：%v", i, b)
		}
	}
	if e.buyers.calls != 0 {
		t.Error("統計不依觀看者，不查作者顯示資料")
	}
}

func TestGetProductReviewStatsReturnsCountAndAverageWithoutReadingTheViewer(t *testing.T) {
	e := newEnv(t, nil)
	e.reads.pstats = review.ProductStats{Count: 7, WithImagesCount: 3, Average: 4.14, Distribution: [5]int64{1, 0, 2, 1, 3}}
	resp, err := e.public.GetProductReviewStats(accessCtx("GetProductReviewStats", signedIn()), connect.NewRequest(&pb.GetProductReviewStatsRequest{ProductId: pid(21)}))
	if err != nil {
		t.Fatal(err)
	}
	if resp.Msg.GetCount() != 7 || resp.Msg.GetWithImagesCount() != 3 || resp.Msg.GetAverage() != 4.14 || e.reads.product != pidU(21) {
		t.Fatalf("統計：%v product=%v", resp.Msg, e.reads.product)
	}
	if d := resp.Msg.GetDistribution(); len(d) != 5 {
		t.Fatalf("要有 1 到 5 星各一項：%v", d)
	} else {
		for i, b := range d {
			if b.GetRating() != int32(i+1) || int64(b.GetCount()) != e.reads.pstats.Distribution[i] {
				t.Errorf("第 %d 項：%v", i, b)
			}
		}
	}
	if e.buyers.calls != 0 || !e.reads.viewer.IsZero() {
		t.Error("統計不依觀看者")
	}
}

func TestGetProductReviewStatsWithNoReviewsIsZeroNotAnError(t *testing.T) {
	e := newEnv(t, nil)
	resp, err := e.public.GetProductReviewStats(accessCtx("GetProductReviewStats", context.Background()), connect.NewRequest(&pb.GetProductReviewStatsRequest{ProductId: pid(999)}))
	if err != nil || resp.Msg.GetCount() != 0 || resp.Msg.GetAverage() != 0 {
		t.Fatalf("%v %v", resp, err)
	}
}

func TestGetProductReviewStatsRejectsBadIDAndMapsModuleFailure(t *testing.T) {
	e := newEnv(t, nil)
	for _, bad := range []string{"", "x", "0", "-3"} {
		if _, err := e.public.GetProductReviewStats(accessCtx("GetProductReviewStats", context.Background()), connect.NewRequest(&pb.GetProductReviewStatsRequest{ProductId: bad})); codeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("商品 %q：%v", bad, err)
		}
	}
	if len(e.reads.calls) != 0 {
		t.Errorf("格式錯誤的 ID 不能到模組：%v", e.reads.calls)
	}
	e.reads.err = errors.New("db down")
	if _, err := e.public.GetProductReviewStats(accessCtx("GetProductReviewStats", context.Background()), connect.NewRequest(&pb.GetProductReviewStatsRequest{ProductId: pid(5)})); err == nil {
		t.Fatal("模組失敗要回錯誤，不能回 0")
	}
}

func TestAuthorDisplayIsLookedUpOncePerUniqueBuyer(t *testing.T) {
	e := newEnv(t, nil)
	a, b, c := sampleReview(1), sampleReview(2), sampleReview(3)
	b.BuyerID, c.BuyerID = idfixture.Buyer(81), idfixture.Buyer(80)
	e.reads.page = review.Page{Reviews: []review.Review{a, b, c}}
	if _, err := e.public.ListProductReviews(accessCtx("ListProductReviews", context.Background()), connect.NewRequest(&pb.ListProductReviewsRequest{ProductId: pid(31)})); err != nil {
		t.Fatal(err)
	}
	if e.buyers.calls != 1 || !slices.Equal(e.buyers.batches[0], []ids.BuyerID{idfixture.Buyer(80), idfixture.Buyer(81)}) {
		t.Errorf("一次批次、去重：%d %v", e.buyers.calls, e.buyers.batches)
	}
}

func TestGetReviewReadsAsTheCallersBuyerAndMapsNotFound(t *testing.T) {
	e := newEnv(t, nil)
	e.reads.one = sampleReview(1)
	resp, err := e.app.GetReview(accessCtx("GetReview", signedIn()), connect.NewRequest(&pb.GetReviewRequest{ReviewId: (uuid.UUID{1}).String()}))
	if err != nil || resp.Msg.GetReview().GetId() != (uuid.UUID{1}).String() {
		t.Fatalf("%v %v", resp, err)
	}
	if e.reads.viewer != callerBuyer || e.reads.gotID != (uuid.UUID{1}) {
		t.Errorf("觀看者是呼叫者的買家：%s %v", e.reads.viewer, e.reads.gotID)
	}
	if resp.Msg.GetReview().OrderNo != nil {
		t.Error("GetReview 是公開可讀的視圖，不帶訂單編號")
	}
	e.reads.err = apperr.DeveloperOnly(apperr.KindNotFound, "not visible")
	if _, err := e.app.GetReview(accessCtx("GetReview", signedIn()), connect.NewRequest(&pb.GetReviewRequest{ReviewId: (uuid.UUID{1}).String()})); codeOf(err) != connect.CodeNotFound || reasonOf(err) != "" {
		t.Errorf("看不到的評價 not_found 且不帶 reason：%v", err)
	}
	if _, err := e.app.GetReview(accessCtx("GetReview", signedIn()), connect.NewRequest(&pb.GetReviewRequest{ReviewId: "x"})); codeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("ID 格式：%v", err)
	}
	if _, err := e.app.GetReview(accessCtx("GetReview", asAdmin()), connect.NewRequest(&pb.GetReviewRequest{ReviewId: (uuid.UUID{1}).String()})); codeOf(err) != connect.CodePermissionDenied {
		t.Errorf("管理員：%v", err)
	}
}

func TestReplyReviewActsAsTheCallersCurrentStoreAndReturnsTheStoreView(t *testing.T) {
	e := newEnv(t, ownStore())
	e.reads.one = sampleReview(1)
	e.writes.review = sampleReview(1)
	resp, err := e.app.ReplyReview(accessCtx("ReplyReview", signedIn()), connect.NewRequest(&pb.ReplyReviewRequest{ReviewId: (uuid.UUID{1}).String(), Content: "謝謝"}))
	if err != nil {
		t.Fatal(err)
	}
	if e.writes.reply.Store.StoreID != callerStoreID || e.writes.reply.ReviewID != (uuid.UUID{1}) || e.writes.reply.Content != "謝謝" {
		t.Errorf("店家身分取自呼叫者此刻的店：%+v", e.writes.reply)
	}
	if resp.Msg.GetReview().GetOrderNo() != "ORD-1" || resp.Msg.GetReview().GetOrderItemId() != orderItem501.String() {
		t.Errorf("店家視圖帶訂單資訊：%v", resp.Msg.GetReview())
	}
}

func TestReplyReviewByAnAccountWithoutAStoreIsPermissionDeniedBecauseTheReviewIsPublic(t *testing.T) {
	e := newEnv(t, nil)
	e.reads.one = sampleReview(1)
	e.app.stores = fakeStores{byID: map[ids.StoreID]seller.Store{callerStoreID: {StoreID: callerStoreID, AccountID: idfixture.Account(99)}}}
	_, err := e.app.ReplyReview(accessCtx("ReplyReview", signedIn()), connect.NewRequest(&pb.ReplyReviewRequest{ReviewId: (uuid.UUID{1}).String(), Content: "x"}))
	if codeOf(err) != connect.CodePermissionDenied || len(e.writes.calls) != 0 {
		t.Fatalf("沒有店的帳號回覆別人的評價：%v calls=%v", err, e.writes.calls)
	}
}

func TestReplyReviewOfAnotherStoresReviewIsPermissionDeniedBeforeTheModule(t *testing.T) {
	e := newEnv(t, &seller.Store{StoreID: idfixture.Store(12), AccountID: callerAccount})
	e.reads.one = sampleReview(1)
	e.app.stores = fakeStores{own: e.app.stores.(fakeStores).own, byID: map[ids.StoreID]seller.Store{callerStoreID: {StoreID: callerStoreID, AccountID: idfixture.Account(99)}}}
	_, err := e.app.ReplyReview(accessCtx("ReplyReview", signedIn()), connect.NewRequest(&pb.ReplyReviewRequest{ReviewId: (uuid.UUID{1}).String(), Content: "x"}))
	if codeOf(err) != connect.CodePermissionDenied || len(e.writes.calls) != 0 {
		t.Fatalf("評價不屬於呼叫者的店：%v calls=%v", err, e.writes.calls)
	}
}

func TestReplyReviewOfAMissingOrUnreadableReviewIsNotFoundAndNeverReachesTheModule(t *testing.T) {
	e := newEnv(t, ownStore())
	e.reads.err = apperr.DeveloperOnly(apperr.KindNotFound, "not visible")
	_, err := e.app.ReplyReview(accessCtx("ReplyReview", signedIn()), connect.NewRequest(&pb.ReplyReviewRequest{ReviewId: (uuid.UUID{1}).String(), Content: "x"}))
	if codeOf(err) != connect.CodeNotFound || len(e.writes.calls) != 0 {
		t.Fatalf("評價不存在：%v calls=%v", err, e.writes.calls)
	}
}

func TestReplyReviewReadsTheReviewStoreWithoutThePublicPredicateSoTheStoreIsDerivedFromIt(t *testing.T) {
	e := newEnv(t, nil)
	r := sampleReview(1)
	r.StoreID = idfixture.Store(55)
	e.reads.one, e.writes.review = r, r
	e.app.stores = fakeStores{byID: map[ids.StoreID]seller.Store{idfixture.Store(55): {StoreID: idfixture.Store(55), AccountID: callerAccount}}}
	if _, err := e.app.ReplyReview(accessCtx("ReplyReview", signedIn()), connect.NewRequest(&pb.ReplyReviewRequest{ReviewId: (uuid.UUID{1}).String(), Content: "x"})); err != nil {
		t.Fatal(err)
	}
	if e.writes.reply.Store.StoreID != idfixture.Store(55) || slices.Contains(e.reads.calls, "GetReview") {
		t.Fatalf("店家取自評價所屬店，不經公開讀取：%+v calls=%v", e.writes.reply, e.reads.calls)
	}
}

func TestReplyReviewOfAHiddenReviewByTheOwnerReachesTheModuleAndGetsReviewHidden(t *testing.T) {
	e := newEnv(t, ownStore())
	e.reads.one = sampleReview(1)
	e.reads.hidden = true
	e.writes.err = withReason(apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the review is hidden"), review.ReasonHidden)
	_, err := e.app.ReplyReview(accessCtx("ReplyReview", signedIn()), connect.NewRequest(&pb.ReplyReviewRequest{ReviewId: (uuid.UUID{1}).String(), Content: "x"}))
	if codeOf(err) != connect.CodeFailedPrecondition || reasonOf(err) != "REVIEW_HIDDEN" || len(e.writes.calls) != 1 {
		t.Fatalf("店主回覆被隱藏的評價：%v %q calls=%v", codeOf(err), reasonOf(err), e.writes.calls)
	}
}

func TestReplyReviewOfAHiddenReviewByANonOwnerIsNotFoundAndNeverReachesTheModule(t *testing.T) {
	e := newEnv(t, &seller.Store{StoreID: idfixture.Store(12), AccountID: callerAccount})
	e.reads.one = sampleReview(1)
	e.reads.hidden = true
	e.app.stores = fakeStores{own: e.app.stores.(fakeStores).own, byID: map[ids.StoreID]seller.Store{callerStoreID: {StoreID: callerStoreID, AccountID: idfixture.Account(99)}}}
	_, err := e.app.ReplyReview(accessCtx("ReplyReview", signedIn()), connect.NewRequest(&pb.ReplyReviewRequest{ReviewId: (uuid.UUID{1}).String(), Content: "x"}))
	if codeOf(err) != connect.CodeNotFound || len(e.writes.calls) != 0 {
		t.Fatalf("非店主回覆不公開的評價不洩漏存在性：%v calls=%v", err, e.writes.calls)
	}
}

func TestReplyReviewIsCheckedAgainstTheModulesMarketingCapability(t *testing.T) {
	declared := declarations[reviewv1connect.ReviewAppServiceReplyReviewProcedure]
	if declared.Capability != seller.CapMarketing {
		t.Fatalf("宣告的能力 = %q", declared.Capability)
	}
	suspended := ownStore()
	suspended.Status = seller.Active
	suspended.Sanctions = seller.SanctionedBy(seller.EffectiveRestriction{SourceID: ids.New[ids.MeasureID](uuid.NewV7)})
	suspended.Conditions = seller.Conditions{Derived: true, Active: true, NotClosing: true, KYCApproved: true, TransfersActive: true, StoreName: true, Logo: true, Address: true}
	wantBlocked := seller.Authorize(uitext.ZhTW, *suspended, declared.Capability) != nil
	h, err := NewApp(&fakeReads{one: sampleReview(1)}, moduleWrites{&review.Module{}}, rpc.NewCaller(&fakeBuyers{}, fakeStores{own: suspended}), &fakeBuyers{}, fakeStores{own: suspended}, &fakeProducts{}, images(t), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	_, err = h.ReplyReview(accessCtx("ReplyReview", signedIn()), connect.NewRequest(&pb.ReplyReviewRequest{ReviewId: (uuid.UUID{1}).String(), Content: "x"}))
	if !wantBlocked || codeOf(err) != connect.CodePermissionDenied || reasonOf(err) != "SELLER_SUSPENDED" {
		t.Fatalf("停權的店家要被 CapMarketing 擋下（permission_denied＋SELLER_SUSPENDED）：wantBlocked=%v %v", wantBlocked, err)
	}
}

type moduleWrites struct{ m *review.Module }

var errReached = errors.New("通過了能力檢查")

func (w moduleWrites) Reply(ctx context.Context, in review.ReplyInput) (r review.Review, err error) {
	defer func() {
		if recover() != nil {
			err = errReached
		}
	}()
	return w.m.Reply(ctx, in)
}

func (w moduleWrites) Submit(ctx context.Context, in review.SubmitInput) (review.Review, error) {
	return w.m.Submit(ctx, in)
}

func TestReplyReviewOfAnActiveStorePassesTheModulesCapabilityCheck(t *testing.T) {
	st := ownStore()
	st.Status = seller.Active
	st.Sanctions = seller.NoSanctions()
	st.Conditions = seller.Conditions{Derived: true, Active: true, NotClosing: true, KYCApproved: true, TransfersActive: true, StoreName: true, Logo: true, Address: true}
	h, err := NewApp(&fakeReads{one: sampleReview(1)}, moduleWrites{&review.Module{}}, rpc.NewCaller(&fakeBuyers{}, fakeStores{own: st}), &fakeBuyers{}, fakeStores{own: st}, &fakeProducts{}, images(t), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.ReplyReview(accessCtx("ReplyReview", signedIn()), connect.NewRequest(&pb.ReplyReviewRequest{ReviewId: (uuid.UUID{1}).String(), Content: "x"})); !errors.Is(err, errReached) {
		t.Fatalf("正常的店家要通過能力檢查：%v", err)
	}
}

func TestSavedReviewsAreReturnedWithoutAnImageWhenTheCatalogReadFails(t *testing.T) {
	e := newEnv(t, &seller.Store{StoreID: callerStoreID, AccountID: callerAccount})
	e.goods.err = errors.New("boom")
	e.reads.one, e.writes.review = sampleReview(1), sampleReview(1)
	created, err := e.app.CreateReview(accessCtx("CreateReview", signedIn()), connect.NewRequest(&pb.CreateReviewRequest{OrderNo: "ORD-1", OrderItemId: orderItem501.String(), Rating: 4}))
	if err != nil {
		t.Fatalf("評價已存下，讀不到商品圖不能回失敗：%v", err)
	}
	if created.Msg.GetReview().GetId() != sampleReview(1).ID.String() || created.Msg.GetReview().ItemImage != nil {
		t.Errorf("回應 = %v", created.Msg.GetReview())
	}
	replied, err := e.app.ReplyReview(accessCtx("ReplyReview", signedIn()), connect.NewRequest(&pb.ReplyReviewRequest{ReviewId: (uuid.UUID{1}).String(), Content: "謝謝"}))
	if err != nil || replied.Msg.GetReview().ItemImage != nil {
		t.Fatalf("回覆已存下，讀不到商品圖不能回失敗：%v %v", replied, err)
	}
}

func TestCreateReviewActsAsTheCallersBuyerAndReturnsTheAuthorView(t *testing.T) {
	e := newEnv(t, nil)
	e.writes.review = sampleReview(1)
	req := &pb.CreateReviewRequest{OrderNo: "ORD-1", OrderItemId: orderItem501.String(), Rating: 4, Content: "好吃", ImageStagedTokens: []string{"t1", "t2"}}
	resp, err := e.app.CreateReview(accessCtx("CreateReview", signedIn()), connect.NewRequest(req))
	if err != nil {
		t.Fatal(err)
	}
	want := review.SubmitInput{BuyerID: callerBuyer, OrderNo: "ORD-1", OrderItemID: orderItem501, Rating: 4, Content: "好吃", StagedTokens: []string{"t1", "t2"}}
	if !slices.Equal(e.writes.submit.StagedTokens, want.StagedTokens) {
		t.Errorf("staged tokens：%v", e.writes.submit.StagedTokens)
	}
	e.writes.submit.StagedTokens = nil
	want.StagedTokens = nil
	if e.writes.submit.BuyerID != want.BuyerID || e.writes.submit.OrderNo != want.OrderNo || e.writes.submit.OrderItemID != want.OrderItemID || e.writes.submit.Rating != want.Rating || e.writes.submit.Content != want.Content {
		t.Errorf("輸入：%+v", e.writes.submit)
	}
	if resp.Msg.GetReview().GetOrderNo() != "ORD-1" || resp.Msg.GetReview().GetOrderItemId() != orderItem501.String() {
		t.Errorf("作者的視圖帶訂單資訊：%v", resp.Msg.GetReview())
	}
	if _, err := e.app.CreateReview(accessCtx("CreateReview", signedIn()), connect.NewRequest(&pb.CreateReviewRequest{OrderNo: "ORD-1", OrderItemId: "x", Rating: 4})); codeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("訂單項目 ID 格式：%v", err)
	}
}

func TestCreateReviewMapsModuleReasonsToTheContractReasons(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		code   connect.Code
		reason string
	}{
		{"已評價", withReason(apperr.DeveloperOnly(apperr.KindAlreadyExists, "developer message"), review.ReasonAlreadyExists), connect.CodeAlreadyExists, "REVIEW_ALREADY_EXISTS"},
		{"訂單不能評價", withReason(apperr.DeveloperOnly(apperr.KindFailedPrecondition, "developer message"), review.ReasonOrderNotReviewable), connect.CodeFailedPrecondition, "ORDER_NOT_REVIEWABLE"},
		{"超過期限", withReason(apperr.DeveloperOnly(apperr.KindFailedPrecondition, "developer message"), review.ReasonWindowExpired), connect.CodeFailedPrecondition, "REVIEW_WINDOW_EXPIRED"},
		{"訂單不存在不帶 reason", withReason(apperr.DeveloperOnly(apperr.KindNotFound, "developer message"), review.ReasonOrderNotFound), connect.CodeNotFound, ""},
		{"內容被擋不帶 reason", withReason(apperr.DeveloperOnly(apperr.KindInvalidInput, "content rejected").On("Content"), review.ReasonModerationRejected), connect.CodeInvalidArgument, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t, nil)
			e.writes.err = c.err
			_, err := e.app.CreateReview(accessCtx("CreateReview", signedIn()), connect.NewRequest(&pb.CreateReviewRequest{OrderNo: "ORD-1", OrderItemId: orderItem501.String(), Rating: 4}))
			if codeOf(err) != c.code || reasonOf(err) != c.reason {
				t.Errorf("code=%v reason=%q，預期 %v %q", codeOf(err), reasonOf(err), c.code, c.reason)
			}
		})
	}
}

func TestReplyReviewMapsTheRefusalReasonsToTheContractReasons(t *testing.T) {
	for r, want := range map[review.Reason]string{review.ReasonHidden: "REVIEW_HIDDEN", review.ReasonReplyTakenDown: "REVIEW_REPLY_TAKEN_DOWN"} {
		e := newEnv(t, ownStore())
		e.reads.one = sampleReview(1)
		e.writes.err = withReason(apperr.DeveloperOnly(apperr.KindFailedPrecondition, "cannot reply"), r)
		_, err := e.app.ReplyReview(accessCtx("ReplyReview", signedIn()), connect.NewRequest(&pb.ReplyReviewRequest{ReviewId: (uuid.UUID{1}).String(), Content: "x"}))
		if codeOf(err) != connect.CodeFailedPrecondition || reasonOf(err) != want {
			t.Fatalf("%s：%v %q", r, codeOf(err), reasonOf(err))
		}
	}
}

func TestEveryModuleReasonTheClientBranchesOnIsMappedToAContractReason(t *testing.T) {
	want := map[review.Reason]string{
		review.ReasonAlreadyExists: "REVIEW_ALREADY_EXISTS", review.ReasonOrderNotReviewable: "ORDER_NOT_REVIEWABLE",
		review.ReasonItemHasNoProduct: "REVIEW_ITEM_HAS_NO_PRODUCT",
		review.ReasonWindowExpired:    "REVIEW_WINDOW_EXPIRED", review.ReasonHidden: "REVIEW_HIDDEN", review.ReasonReplyTakenDown: "REVIEW_REPLY_TAKEN_DOWN",
	}
	if len(reasons) != len(want) {
		t.Fatalf("對照表 %d 項，預期 %d", len(reasons), len(want))
	}
	for r, name := range want {
		if got := reasons[r].String(); got != name {
			t.Errorf("%s 對到 %q，預期 %q", r, got, name)
		}
	}
}

func TestListMyReviewsFiltersByOrderItemAndScopesTheToken(t *testing.T) {
	e := newEnv(t, nil)
	next := review.Cursor{CreatedAt: at, ID: uuid.UUID{9}}
	e.reads.page = review.Page{Reviews: []review.Review{sampleReview(1)}, Next: &next}
	item := orderItem501.String()
	resp, err := e.app.ListMyReviews(accessCtx("ListMyReviews", signedIn()), connect.NewRequest(&pb.ListMyReviewsRequest{OrderItemId: &item, PageSize: 5}))
	if err != nil {
		t.Fatal(err)
	}
	if e.reads.id != callerBuyer.UUID() || e.reads.item == nil || *e.reads.item != orderItem501 || e.reads.size != 5 {
		t.Errorf("買家 %s 訂單項目 %v size %d", e.reads.id, e.reads.item, e.reads.size)
	}
	if resp.Msg.GetReviews()[0].GetOrderNo() != "ORD-1" {
		t.Error("作者的視圖帶訂單資訊")
	}
	token := resp.Msg.GetNextPageToken()
	if token == "" {
		t.Fatal("有下一頁要帶 token")
	}
	other := (uuid.UUID{15: 0x52}).String()
	if _, err := e.app.ListMyReviews(accessCtx("ListMyReviews", signedIn()), connect.NewRequest(&pb.ListMyReviewsRequest{OrderItemId: &other, PageToken: token})); codeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("換了 order_item_id 不能沿用 token：%v", err)
	}
	if _, err := e.app.ListMyReviews(accessCtx("ListMyReviews", signedIn()), connect.NewRequest(&pb.ListMyReviewsRequest{})); err != nil || e.reads.item != nil {
		t.Errorf("不帶篩選是全部：%v item=%v", err, e.reads.item)
	}
	bad := "x"
	if _, err := e.app.ListMyReviews(accessCtx("ListMyReviews", signedIn()), connect.NewRequest(&pb.ListMyReviewsRequest{OrderItemId: &bad})); codeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("order_item_id 格式：%v", err)
	}
}

func TestListOwnStoreReviewsDerivesTheStoreFromTheCallerAndDoesNotApplyAViewer(t *testing.T) {
	e := newEnv(t, ownStore())
	e.reads.page = review.Page{Reviews: []review.Review{sampleReview(1)}}
	rating := int32(2)
	resp, err := e.app.ListOwnStoreReviews(accessCtx("ListOwnStoreReviews", signedIn()), connect.NewRequest(&pb.ListOwnStoreReviewsRequest{Rating: &rating, WithImages: true, PageSize: 3}))
	if err != nil {
		t.Fatal(err)
	}
	if e.reads.calls[0] != "ListOwnStoreReviews" || e.reads.id != callerStoreID.UUID() || e.reads.filter != (review.Filter{Rating: 2, WithImages: true}) || e.reads.size != 3 {
		t.Errorf("店家取自呼叫者此刻的店：%v id=%s filter=%+v", e.reads.calls, e.reads.id, e.reads.filter)
	}
	if resp.Msg.GetReviews()[0].GetOrderNo() != "ORD-1" {
		t.Error("店家自己的視圖帶訂單資訊")
	}
	m := pb.File_hawkr_review_v1_review_proto.Messages().ByName("ListOwnStoreReviewsRequest")
	if m.Fields().ByName("store_id") != nil {
		t.Error("ListOwnStoreReviews 不帶 store_id")
	}
}

func TestListOwnStoreReviewsWithoutAStoreIsNotFound(t *testing.T) {
	e := newEnv(t, nil)
	if _, err := e.app.ListOwnStoreReviews(accessCtx("ListOwnStoreReviews", signedIn()), connect.NewRequest(&pb.ListOwnStoreReviewsRequest{})); codeOf(err) != connect.CodeNotFound || len(e.reads.calls) != 0 {
		t.Fatalf("沒有店：%v calls=%v", err, e.reads.calls)
	}
	if _, err := e.app.ListOwnStoreReviews(accessCtx("ListOwnStoreReviews", asAdmin()), connect.NewRequest(&pb.ListOwnStoreReviewsRequest{})); codeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("管理員：%v", err)
	}
}

func TestDeclarationsMatchTheServiceMethods(t *testing.T) {
	svc := serviceDescriptor()
	if err := rpc.CheckSellerDeclarations("httpapi/review", declarations, svc); err != nil {
		t.Fatal(err)
	}
	for procedure := range declarations {
		short := make(map[string]rpc.SellerAccess, len(declarations))
		for k, v := range declarations {
			if k != procedure {
				short[k] = v
			}
		}
		if err := rpc.CheckSellerDeclarations("httpapi/review", short, svc); err == nil {
			t.Errorf("缺 %s 的宣告卻通過了檢查", procedure)
		}
		if _, err := newApp(short, &fakeReads{}, &fakeWrites{}, rpc.NewCaller(&fakeBuyers{}, fakeStores{}), &fakeBuyers{}, fakeStores{}, &fakeProducts{}, images(t), slog.New(slog.DiscardHandler)); err == nil {
			t.Errorf("缺 %s 的宣告表要不能啟動", procedure)
		}
	}
	extra := map[string]rpc.SellerAccess{"/hawkr.review.v1.ReviewAppService/Nope": rpc.Exempt("x")}
	for k, v := range declarations {
		extra[k] = v
	}
	if err := rpc.CheckSellerDeclarations("httpapi/review", extra, svc); err == nil {
		t.Error("多一個指向不存在方法的宣告卻通過了檢查")
	}
	for name, d := range map[string]rpc.SellerAccess{
		"兩者皆無":   {},
		"兩者皆有":   {Capability: seller.CapMarketing, Exemption: "x"},
		"不存在的能力": rpc.InModule("CAP_NOPE"),
	} {
		bad := map[string]rpc.SellerAccess{}
		for k, v := range declarations {
			bad[k] = v
		}
		bad[reviewv1connect.ReviewAppServiceReplyReviewProcedure] = d
		if err := rpc.CheckSellerDeclarations("httpapi/review", bad, svc); err == nil {
			t.Errorf("%s 的宣告通過了檢查", name)
		}
	}
}

func TestConstructorsRequireTheirDependencies(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	if _, err := NewPublic(&fakeReads{}, rpc.NewCaller(&fakeBuyers{}, nil), &fakeBuyers{}, &fakeProducts{}, images(t), nil); err == nil {
		t.Error("Public 需要 logger")
	}
	if _, err := NewPublic(&fakeReads{}, rpc.NewCaller(nil, nil), nil, &fakeProducts{}, images(t), log); err == nil {
		t.Error("Public 需要 Buyers")
	}
	if _, err := NewPublic(&fakeReads{}, rpc.NewCaller(&fakeBuyers{}, nil), &fakeBuyers{}, nil, images(t), log); err == nil {
		t.Error("Public 需要 Products")
	}
	if _, err := NewApp(&fakeReads{}, &fakeWrites{}, rpc.NewCaller(&fakeBuyers{}, nil), &fakeBuyers{}, nil, &fakeProducts{}, images(t), log); err == nil {
		t.Error("App 需要 Stores")
	}
}

func TestPageTokenScopeUsesTheParsedIDSoEquivalentSpellingsShareIt(t *testing.T) {
	e := newEnv(t, nil)
	next := review.Cursor{CreatedAt: at, ID: uuid.UUID{9}}
	e.reads.page = review.Page{Reviews: []review.Review{sampleReview(1)}, Next: &next}
	resp, err := e.public.ListProductReviews(accessCtx("ListProductReviews", context.Background()), connect.NewRequest(&pb.ListProductReviewsRequest{ProductId: pid(7)}))
	if err != nil || resp.Msg.GetNextPageToken() == "" {
		t.Fatalf("%v %v", resp, err)
	}
	if _, err := e.public.ListProductReviews(accessCtx("ListProductReviews", context.Background()), connect.NewRequest(&pb.ListProductReviewsRequest{ProductId: strings.ToUpper(pid(7)), PageToken: resp.Msg.GetNextPageToken()})); err != nil {
		t.Fatalf("商品 UUID 的 token 用大寫寫法續頁：%v", err)
	}
	sresp, err := e.public.ListStoreReviews(accessCtx("ListStoreReviews", context.Background()), connect.NewRequest(&pb.ListStoreReviewsRequest{StoreId: idfixture.Store(7).String()}))
	if err != nil || sresp.Msg.GetNextPageToken() == "" {
		t.Fatalf("%v %v", sresp, err)
	}
	if _, err := e.public.ListStoreReviews(accessCtx("ListStoreReviews", context.Background()), connect.NewRequest(&pb.ListStoreReviewsRequest{StoreId: idfixture.Store(007).String(), PageToken: sresp.Msg.GetNextPageToken()})); err != nil {
		t.Fatalf("店家 '7' 的 token 用 '007' 續頁：%v", err)
	}
}

func TestExplicitRatingOutsideOneToFiveIsInvalidArgumentOnTheRatingField(t *testing.T) {
	e := newEnv(t, ownStore())
	for _, bad := range []int32{0, -1, 6} {
		rating := bad
		calls := map[string]func() error{
			"product": func() error {
				_, err := e.public.ListProductReviews(accessCtx("ListProductReviews", context.Background()), connect.NewRequest(&pb.ListProductReviewsRequest{ProductId: pid(31), Rating: &rating}))
				return err
			},
			"store": func() error {
				_, err := e.public.ListStoreReviews(accessCtx("ListStoreReviews", context.Background()), connect.NewRequest(&pb.ListStoreReviewsRequest{StoreId: idfixture.Store(11).String(), Rating: &rating}))
				return err
			},
			"own": func() error {
				_, err := e.app.ListOwnStoreReviews(accessCtx("ListOwnStoreReviews", signedIn()), connect.NewRequest(&pb.ListOwnStoreReviewsRequest{Rating: &rating}))
				return err
			},
		}
		for name, call := range calls {
			ce := rpc.ConnectError(context.Background(), call())
			found := false
			for _, d := range ce.Details() {
				if v, err := d.Value(); err == nil {
					if br, ok := v.(*errdetails.BadRequest); ok && len(br.GetFieldViolations()) == 1 && br.GetFieldViolations()[0].GetField() == "rating" {
						found = true
					}
				}
			}
			if ce.Code() != connect.CodeInvalidArgument || !found {
				t.Errorf("%s rating=%d：%v %v", name, bad, ce.Code(), ce.Details())
			}
		}
	}
	if len(e.reads.calls) != 0 {
		t.Errorf("不合法的星等不能到模組：%v", e.reads.calls)
	}
}

func TestPublicReviewListsMarkOnlyTheSignedInAuthorsOwnReviewsAsMine(t *testing.T) {
	e := newEnv(t, nil)
	mine, other := sampleReview(1), sampleReview(2)
	mine.BuyerID, other.BuyerID = callerBuyer, ids.From[ids.BuyerID](idfixture.Offset(callerBuyer.UUID(), int64(1)))
	e.reads.page = review.Page{Reviews: []review.Review{mine, other}}
	flags := func(ctx context.Context) []bool {
		p, err := e.public.ListProductReviews(accessCtx("ListProductReviews", ctx), connect.NewRequest(&pb.ListProductReviewsRequest{ProductId: pid(31)}))
		if err != nil {
			t.Fatal(err)
		}
		s, err := e.public.ListStoreReviews(accessCtx("ListStoreReviews", ctx), connect.NewRequest(&pb.ListStoreReviewsRequest{StoreId: idfixture.Store(11).String()}))
		if err != nil {
			t.Fatal(err)
		}
		return []bool{p.Msg.Reviews[0].IsMine, p.Msg.Reviews[1].IsMine, s.Msg.Reviews[0].IsMine, s.Msg.Reviews[1].IsMine}
	}
	if got := flags(signedIn()); !slices.Equal(got, []bool{true, false, true, false}) {
		t.Errorf("登入的作者：%v", got)
	}
	if got := flags(context.Background()); !slices.Equal(got, []bool{false, false, false, false}) {
		t.Errorf("訪客：%v", got)
	}
}

func TestRatingFilterRefusalAnswersInEnglish(t *testing.T) {
	e := newEnv(t, nil)
	path, h := reviewv1connect.NewReviewPublicServiceHandler(e.public, connect.WithInterceptors(rpc.NewAccessInterceptor(testAccess), rpc.NewInterceptor(slog.New(slog.DiscardHandler))))
	mux := http.NewServeMux()
	mux.Handle(path, h)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	rating := int32(6)
	req := connect.NewRequest(&pb.ListProductReviewsRequest{ProductId: pid(31), Rating: &rating})
	req.Header().Set("Accept-Language", "en")
	_, err := reviewv1connect.NewReviewPublicServiceClient(srv.Client(), srv.URL).ListProductReviews(context.Background(), req)
	var ce *connect.Error
	if !errors.As(err, &ce) || ce.Code() != connect.CodeInvalidArgument {
		t.Fatalf("err = %v", err)
	}
	var got []string
	for _, d := range ce.Details() {
		v, e := d.Value()
		if e != nil {
			t.Fatal(e)
		}
		if m, ok := v.(*errdetails.LocalizedMessage); ok {
			got = append(got, m.GetLocale()+"|"+m.GetMessage())
		}
	}
	want := "en|" + httptext.ReviewRatingRange(uitext.EN).String()
	if len(got) != 1 || got[0] != want || strings.ContainsFunc(got[0], func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
		t.Fatalf("localized = %q，預期 %q", got, want)
	}
}
