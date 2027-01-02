package social

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"uuid"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1/socialv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func ownerClient(t *testing.T, idem rpc.IdempotencyStore, products Products) socialv1connect.SocialAppServiceClient {
	t.Helper()
	owner := &fakeOwner{post: ownPost(idfixture.Store(5), social.StatusDraft)}
	h, err := NewApp(&fakeWrites{}, owner, &fakeRunner{}, idem, rpc.NewCaller(fakeBuyers{id: idfixture.Buyer(7).UUID()}, &fakeStores{own: &seller.Store{StoreID: idfixture.Store(5)}}), fakeBuyers{id: idfixture.Buyer(7).UUID()}, &fakeStores{own: &seller.Store{StoreID: idfixture.Store(5)}}, products, mustImages(t), mustWeb(t), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	path, handler := socialv1connect.NewSocialAppServiceHandler(h, connect.WithInterceptors(rpc.NewAccessInterceptor(testAccess), rpc.NewInterceptor(slog.New(slog.DiscardHandler))))
	mux := http.NewServeMux()
	mux.Handle(path, http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(rw, r.WithContext(asBuyer(r.Context())))
	}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return socialv1connect.NewSocialAppServiceClient(srv.Client(), srv.URL)
}

func createReq(requestID string) *connect.Request[pb.CreatePostRequest] {
	pid := (uuid.UUID{15: 88}).String()
	return signedIn(&pb.CreatePostRequest{Body: "新品", ImageStagedToken: "tok", ProductId: &pid, Release: publishNow(), RequestId: requestID})
}

type productsOutsideIdempotency struct {
	fakeIdem
	products *fakeProducts
	inside   int
}

func (p *productsOutsideIdempotency) Run(ctx context.Context, key idempotency.Key, hash []byte, codec idempotency.ErrorCodec, do func(context.Context) ([]byte, error)) (idempotency.Result, error) {
	before := len(p.products.asked)
	res, err := p.fakeIdem.Run(ctx, key, hash, codec, do)
	p.inside += len(p.products.asked) - before
	return res, err
}

func TestOwnerWriteReadsTheProductAfterTheTransaction(t *testing.T) {
	pid := ids.From[ids.ProductID](uuid.UUID{15: 88})
	products := &fakeProducts{cards: map[ids.ProductID]ProductInfo{pid: {ID: pid, Currency: "TWD", Name: "茶"}}}
	idem := &productsOutsideIdempotency{products: products}

	resp, err := ownerClient(t, idem, products).CreatePost(t.Context(), createReq(uuidV4()))

	if err != nil || resp.Msg.GetPost().GetProduct().GetName() != "茶" {
		t.Fatalf("resp = %v, err = %v", resp, err)
	}
	if idem.inside != 0 {
		t.Fatalf("交易內查了 %d 次商品，預期 0", idem.inside)
	}
}

func TestOwnerWriteSucceedsWithoutAProductWhenTheLookupFails(t *testing.T) {
	resp, err := ownerClient(t, &fakeIdem{}, &fakeProducts{err: errors.New("catalog down")}).CreatePost(t.Context(), createReq(uuidV4()))

	if err != nil || resp.Msg.GetPost().ProductId == nil || resp.Msg.GetPost().Product != nil {
		t.Fatalf("resp = %v, err = %v，商品查詢失敗時貼文要照樣存好、product 不設", resp, err)
	}
}

func TestOwnerReadKeepsDegradingWhenTheProductLookupFails(t *testing.T) {
	client := ownerClient(t, &fakeIdem{}, &fakeProducts{err: errors.New("catalog down")})

	resp, err := client.GetMyPost(t.Context(), signedIn(&pb.GetMyPostRequest{PostId: uuid.New().String()}))

	if err != nil || resp.Msg.GetPost().Product != nil {
		t.Fatalf("resp = %v, err = %v", resp, err)
	}
}
