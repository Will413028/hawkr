package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"

	"github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"

	"github.com/Will413028/hawkr/backend/internal/httpapi/discovery"
	catalogpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/discovery/v1/discoveryv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1/sellerv1connect"
	socialconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1/socialv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	modcatalog "github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	discoverymod "github.com/Will413028/hawkr/backend/internal/modules/discovery"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/reviewqueue"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type publicModule struct{}

func (publicModule) PublicStoreByCode(context.Context, int64) (seller.PublicStore, error) {
	return seller.PublicStore{Store: seller.Store{Profile: seller.Profile{StoreName: "範例小農"}, StoreID: idfixture.Store(11), StoreCode: 2600000001}}, nil
}

func (publicModule) ListPublicStores(context.Context, seller.ListPublicStoresInput) (seller.PublicStorePage, error) {
	return seller.PublicStorePage{Items: []seller.PublicStore{{Store: seller.Store{Profile: seller.Profile{StoreName: "範例小農"}, StoreID: idfixture.Store(11), StoreCode: 2600000001}}}}, nil
}

func (publicModule) StoreCards(_ context.Context, storeIDs []ids.StoreID) ([]seller.StoreCard, error) {
	name := "範例小農"
	out := make([]seller.StoreCard, len(storeIDs))
	for i, id := range storeIDs {
		out[i] = seller.StoreCard{StoreID: id, StoreCode: idfixture.Number(id.UUID()) + 2600000000, Name: &name, Status: seller.CardOpen}
	}
	return out, nil
}

func (publicModule) CurrentStore(context.Context, ids.AccountID) (seller.Store, error) {
	return seller.Store{}, nil
}

func (publicModule) RecordProductView(context.Context, ids.ProductID, modcatalog.ProductViewer) error {
	return nil
}

func (publicModule) HomeLayout(context.Context) (discoverymod.HomeLayout, error) {
	return discoverymod.HomeLayout{}, nil
}

type emptyCatalogProducts struct{}

func (emptyCatalogProducts) CollectionFirstPage(context.Context, ids.CollectionID, int32) ([]*catalogpb.ProductSummary, string, error) {
	return nil, "", nil
}

type publicFollowers struct{}

func (publicFollowers) SubscriberCounts(_ context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]int64, error) {
	out := make(map[ids.StoreID]int64, len(storeIDs))
	for _, id := range storeIDs {
		out[id] = 1
	}
	return out, nil
}

type publicRatings struct{}

func (publicRatings) StoreRatingStats(context.Context, []ids.StoreID) (map[ids.StoreID]httpseller.RatingStats, error) {
	return map[ids.StoreID]httpseller.RatingStats{}, nil
}

type publicRanking struct{}

func (publicRanking) RecommendedSellers(_ context.Context, limit int) (discoverymod.Recommendation, error) {
	return discoverymod.Recommendation{Sellers: []discoverymod.RankedSeller{{StoreID: idfixture.Store(int64(limit))}}}, nil
}

func publicEntry(t *testing.T) http.Handler {
	t.Helper()
	stats, err := httpseller.NewStatsSource(publicFollowers{}, publicRatings{}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	sellerPublic, err := httpseller.NewPublic(publicModule{}, rpc.Caller{}, publicModule{}, stats, rpc.Images{}, characterize.WebOrigin(t))
	if err != nil {
		t.Fatal(err)
	}
	discoveryPublic, err := discovery.NewPublic(publicRanking{}, publicModule{}, emptyCatalogProducts{}, publicModule{}, publicFollowers{}, stats, rpc.Images{}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	sellerPath, sellerHandler := sellerv1connect.NewSellerPublicServiceHandler(sellerPublic, connect.WithInterceptors(rpc.NewAccessInterceptor(accessTable(customerProcedures, sellerDeclarations()))))
	discoveryPath, discoveryHandler := discoveryv1connect.NewDiscoveryPublicServiceHandler(discoveryPublic)
	return entry(t, nil, service{sellerPath, sellerHandler}, service{discoveryPath, discoveryHandler})
}

func connectGET(t *testing.T, procedure, message string) *http.Request {
	t.Helper()
	q := url.Values{"connect": {"v1"}, "encoding": {"json"}, "message": {message}}
	return httptest.NewRequestWithContext(t.Context(), http.MethodGet, procedure+"?"+q.Encode(), nil)
}

func TestPublicReadsAreServedAsCacheableGETs(t *testing.T) {
	h := publicEntry(t)
	for name, c := range map[string]struct{ procedure, message string }{
		"GetStore":                  {sellerv1connect.SellerPublicServiceGetStoreProcedure, `{"storeCode":"2600000001"}`},
		"ListStores":                {sellerv1connect.SellerPublicServiceListStoresProcedure, `{}`},
		"BatchGetStores":            {sellerv1connect.SellerPublicServiceBatchGetStoresProcedure, `{"ids":["00000000-0000-7000-800c-000000000001","00000000-0000-7000-800c-000000000002"]}`},
		"GetSellerAgreements":       {sellerv1connect.SellerPublicServiceGetSellerAgreementsProcedure, `{}`},
		"SuggestRecommendedSellers": {discoveryv1connect.DiscoveryPublicServiceSuggestRecommendedSellersProcedure, `{}`},
		"ListHomeBlocks":            {discoveryv1connect.DiscoveryPublicServiceListHomeBlocksProcedure, `{}`},
	} {
		t.Run(name, func(t *testing.T) {
			rec := do(h, connectGET(t, c.procedure, c.message))
			if rec.Code != http.StatusOK {
				t.Fatalf("GET = %d %s", rec.Code, rec.Body)
			}
			if got := rec.Header().Get("Cache-Control"); got != "public, no-cache" {
				t.Fatalf("Cache-Control = %q", got)
			}
			tag := rec.Header().Get("ETag")
			if tag == "" {
				t.Fatal("沒有 ETag")
			}
			again := connectGET(t, c.procedure, c.message)
			again.Header.Set("If-None-Match", tag)
			if rec := do(h, again); rec.Code != http.StatusNotModified {
				t.Fatalf("帶 If-None-Match 的 GET = %d，預期 304", rec.Code)
			}
		})
	}
}

func TestRecordProductViewIsAnUncachedPOST(t *testing.T) {
	h := publicEntry(t)
	procedure := sellerv1connect.SellerPublicServiceRecordProductViewProcedure
	if rec := do(h, connectGET(t, procedure, `{"productId":"0190a000-0000-7000-8000-000000000001"}`)); rec.Code == http.StatusOK {
		t.Fatalf("GET 呼叫了寫入的方法：%d", rec.Code)
	}
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, procedure, strings.NewReader(`{"productId":"0190a000-0000-7000-8000-000000000001"}`))
	r.Header.Set("Content-Type", "application/json")
	rec := do(h, r)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("POST = %d Cache-Control=%q %s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body)
	}
}

func TestRecordProductViewIsLimitedPerSourceIP(t *testing.T) {
	h := publicEntry(t)
	procedure := sellerv1connect.SellerPublicServiceRecordProductViewProcedure
	post := func(ip string) *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, procedure, strings.NewReader(`{"productId":"0190a000-0000-7000-8000-000000000001"}`))
		r.Header.Set("Content-Type", "application/json")
		r.RemoteAddr = ip + ":4000"
		return do(h, r)
	}
	for i := range tierProductView.visitor {
		if rec := post("192.0.2.1"); rec.Code != http.StatusOK {
			t.Fatalf("第 %d 次 = %d", i+1, rec.Code)
		}
	}
	rec := post("192.0.2.1")
	if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), `"code":"resource_exhausted"`) ||
		!strings.Contains(rec.Body.String(), `"type":"google.rpc.RetryInfo"`) {
		t.Fatalf("超過額度 = %d %q", rec.Code, rec.Body)
	}
	if rec := post("192.0.2.2"); rec.Code != http.StatusOK {
		t.Fatalf("另一個 IP 不該被擋：%d", rec.Code)
	}
	if rec := do(h, connectGET(t, sellerv1connect.SellerPublicServiceGetStoreProcedure, `{"storeCode":"2600000001"}`)); rec.Code != http.StatusOK {
		t.Fatalf("同一個 IP 的店面讀取不該被打點的額度擋住：%d", rec.Code)
	}
	if tierProductView.visitor >= tierPublic.visitor {
		t.Fatalf("打點的額度 %d 應低於一般公開讀取 %d", tierProductView.visitor, tierPublic.visitor)
	}
}

func TestRecordPostViewHasItsOwnLowerQuota(t *testing.T) {
	tier := tierOf(socialconnect.SocialPublicServiceRecordPostViewProcedure)
	if tier != tierPostView {
		t.Fatalf("級別 = %+v，預期 %s", tier, tierPostView.name)
	}
	if tierPostView.name == tierProductView.name || tierPostView.visitor >= tierPublic.visitor {
		t.Fatalf("tierPostView = %+v 應獨立計數而且低於 tierPublic（%d）", tierPostView, tierPublic.visitor)
	}
	if got := tierOf(socialconnect.SocialPublicServiceGetPostProcedure); got != tierPublic {
		t.Fatalf("讀取貼文不該有打點的額度：%+v", got)
	}
}

func TestNewHandlerRequiresDiscoveryAndStats(t *testing.T) {
	deps := Deps{Logger: slog.New(slog.DiscardHandler), Delegation: delegation.New(delegation.Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, DB: &db.DB{}, Identity: &identity.Module{}, Jobs: jobs.NewDiscard(), Now: time.Now, Events: events.NewBus(), NewID: uuid.NewV7, Seller: &seller.Reader{}, Social: &social.Module{}}), Idempotency: &idempotency.Store{}, Deletion: &offboarding.Module{}, Seller: &seller.Module{}, Shipping: &shipping.Module{}}
	withRatings := deps
	withRatings.Stats = characterize.Stats(t)
	if _, err := NewHandler(withRatings); err == nil || !strings.Contains(err.Error(), "Discovery") {
		t.Fatalf("沒有 Discovery：err=%v", err)
	}
	withDiscovery := deps
	withDiscovery.Discovery = &discoverymod.Module{}
	if _, err := NewHandler(withDiscovery); err == nil || !strings.Contains(err.Error(), "Stats") {
		t.Fatalf("沒有 Stats：err=%v", err)
	}
}

func TestNewHandlerRequiresReviewQueue(t *testing.T) {
	deps := Deps{
		Logger:     slog.New(slog.DiscardHandler),
		Delegation: delegation.New(delegation.Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, DB: &db.DB{}, Identity: &identity.Module{}, Jobs: jobs.NewDiscard(), Now: time.Now, Events: events.NewBus(), NewID: uuid.NewV7, Seller: &seller.Reader{}, Social: &social.Module{}}), Idempotency: &idempotency.Store{}, Deletion: &offboarding.Module{}, Seller: &seller.Module{}, Shipping: &shipping.Module{},
		Stats: characterize.Stats(t), WebOrigin: characterize.WebOrigin(t), Images: characterize.Images(t), ClosingOrders: struct{ httpseller.ClosingOrders }{}, DashboardOrders: struct{ httpseller.DashboardOrders }{}, Discovery: &discoverymod.Module{},
	}
	if _, err := NewHandler(deps); err == nil || !strings.Contains(err.Error(), "ReviewQueue") {
		t.Fatalf("沒有 ReviewQueue：err=%v", err)
	}
}

func TestNewHandlerRequiresBuyer(t *testing.T) {
	deps := Deps{
		Logger:     slog.New(slog.DiscardHandler),
		Delegation: delegation.New(delegation.Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, DB: &db.DB{}, Identity: &identity.Module{}, Jobs: jobs.NewDiscard(), Now: time.Now, Events: events.NewBus(), NewID: uuid.NewV7, Seller: &seller.Reader{}, Social: &social.Module{}}), Idempotency: &idempotency.Store{}, Deletion: &offboarding.Module{}, Seller: &seller.Module{}, Shipping: &shipping.Module{},
		Stats: characterize.Stats(t), WebOrigin: characterize.WebOrigin(t), Images: characterize.Images(t), ClosingOrders: struct{ httpseller.ClosingOrders }{}, DashboardOrders: struct{ httpseller.DashboardOrders }{}, Discovery: &discoverymod.Module{},
		ReviewQueue: &reviewqueue.Module{}, BizCalendar: &bizcalendar.Store{}, Payment: &payment.Module{}, Social: &social.Module{},
	}
	if _, err := NewHandler(deps); err == nil || !strings.Contains(err.Error(), "Buyer") {
		t.Fatalf("沒有 Buyer：err=%v", err)
	}
}
