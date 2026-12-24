package social

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"uuid"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1alpha1/socialv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
)

func ownerClient(t *testing.T, idem rpc.IdempotencyStore, products Products) socialv1alpha1connect.SocialAppServiceClient {
	t.Helper()
	owner := &fakeOwner{post: ownPost(5, social.StatusDraft)}
	h, err := NewApp(&fakeWrites{}, &fakeWrites{}, owner, &fakeRunner{}, idem, fakeBuyers{id: 7}, &fakeStores{own: &seller.Store{StoreID: 5}}, products, mustImages(t), mustWeb(t), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	path, handler := socialv1alpha1connect.NewSocialAppServiceHandler(h, connect.WithInterceptors(rpc.NewInterceptor(slog.New(slog.DiscardHandler))))
	mux := http.NewServeMux()
	mux.Handle(path, http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(rw, r.WithContext(asBuyer(r.Context())))
	}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return socialv1alpha1connect.NewSocialAppServiceClient(srv.Client(), srv.URL)
}

func createReq(requestID string) *connect.Request[pb.CreatePostRequest] {
	pid := (uuid.UUID{15: 88}).String()
	return signedIn(&pb.CreatePostRequest{Body: "新品", ImageStagedToken: "tok", ProductId: &pid, Release: publishNow(), RequestId: requestID})
}

func TestOwnerWriteFailsWhenTheProductLookupFails(t *testing.T) {
	idem := &fakeIdem{}
	client := ownerClient(t, idem, &fakeProducts{err: errors.New("catalog down")})

	_, err := client.CreatePost(t.Context(), createReq(uuidV4()))

	if connect.CodeOf(err) != connect.CodeInternal {
		t.Fatalf("err = %v，寫入交易內的商品查詢失敗要讓整個寫入失敗", err)
	}
}

func TestOwnerReadKeepsDegradingWhenTheProductLookupFails(t *testing.T) {
	client := ownerClient(t, &fakeIdem{}, &fakeProducts{err: errors.New("catalog down")})

	resp, err := client.GetMyPost(t.Context(), signedIn(&pb.GetMyPostRequest{PostId: uuid.New().String()}))

	if err != nil || resp.Msg.GetPost().Product != nil {
		t.Fatalf("resp = %v, err = %v", resp, err)
	}
}
