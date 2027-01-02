package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"

	httpdiscovery "github.com/Will413028/hawkr/backend/internal/httpapi/discovery"
	catalogpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1"
	discoverypb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/discovery/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/discovery/v1/discoveryv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	modcatalog "github.com/Will413028/hawkr/backend/internal/modules/catalog"
	discoverymod "github.com/Will413028/hawkr/backend/internal/modules/discovery"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type mountedHomeLayout struct {
	layout discoverymod.HomeLayout
	err    error
}

func (m mountedHomeLayout) HomeLayout(context.Context) (discoverymod.HomeLayout, error) {
	return m.layout, m.err
}

type mountedCollectionProducts struct {
	read func(context.Context, ids.CollectionID, int32) ([]*catalogpb.ProductSummary, string, error)
}

func (m mountedCollectionProducts) CollectionFirstPage(ctx context.Context, id ids.CollectionID, size int32) ([]*catalogpb.ProductSummary, string, error) {
	return m.read(ctx, id, size)
}

type mountedStatusTransport struct {
	base http.RoundTripper
	mu   sync.Mutex
	code int
}

func (t *mountedStatusTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.base.RoundTrip(req)
	if resp != nil {
		t.mu.Lock()
		t.code = resp.StatusCode
		t.mu.Unlock()
	}
	return resp, err
}

func (t *mountedStatusTransport) status() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.code
}

func mountedDiscoveryClient(t *testing.T, home mountedHomeLayout, products mountedCollectionProducts) (discoveryv1connect.DiscoveryPublicServiceClient, *mountedStatusTransport) {
	t.Helper()
	stats, err := httpseller.NewStatsSource(publicFollowers{}, publicRatings{}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	handler, err := httpdiscovery.NewPublic(publicRanking{}, home, products, publicModule{}, publicFollowers{}, stats, rpc.Images{}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	options := connect.WithInterceptors(rpc.NewInterceptor(slog.New(slog.DiscardHandler)))
	path, serviceHandler := discoveryv1connect.NewDiscoveryPublicServiceHandler(handler, options)
	server := httptest.NewServer(entry(t, nil, service{path, serviceHandler}))
	t.Cleanup(server.Close)
	transport := &mountedStatusTransport{base: http.DefaultTransport}
	client := discoveryv1connect.NewDiscoveryPublicServiceClient(&http.Client{Transport: transport}, server.URL)
	return client, transport
}

func TestMountedListHomeBlocksReturnsSuccessfulBlocksAlongsideFailure(t *testing.T) {
	home := mountedHomeLayout{layout: discoverymod.HomeLayout{Blocks: []discoverymod.HomeBlock{
		{Position: 1, Kind: discoverymod.HomeBlockCollection, CollectionID: collectionIDPtr("01a21100-0000-7000-8000-000000000911"), TitleZhTW: "第一", TitleEn: "First"},
		{Position: 2, Kind: discoverymod.HomeBlockCollection, CollectionID: collectionIDPtr("01a21100-0000-7000-8000-000000000912"), TitleZhTW: "失敗", TitleEn: "Failed"},
		{Position: 3, Kind: discoverymod.HomeBlockPosts, TitleZhTW: "動態", TitleEn: "Posts"},
	}}}
	products := mountedCollectionProducts{read: func(_ context.Context, id ids.CollectionID, _ int32) ([]*catalogpb.ProductSummary, string, error) {
		if id.String() == "01a21100-0000-7000-8000-000000000912" {
			return nil, "", errors.New("collection read failed")
		}
		return []*catalogpb.ProductSummary{{Title: "商品"}}, "next", nil
	}}
	client, transport := mountedDiscoveryClient(t, home, products)
	resp, err := client.ListHomeBlocks(context.Background(), connect.NewRequest(&discoverypb.ListHomeBlocksRequest{}))
	if err != nil {
		t.Fatalf("ListHomeBlocks = %v", err)
	}
	if transport.status() != http.StatusOK {
		t.Fatalf("HTTP status = %d", transport.status())
	}
	if !resp.Msg.GetPartial() {
		t.Fatal("partial = false, want true when a collection read fails")
	}
	blocks := resp.Msg.GetBlocks()
	if len(blocks) != 2 || blocks[0].GetPosition() != 1 || blocks[1].GetPosition() != 3 {
		t.Fatalf("blocks = %v, want successful positions [1 3]", blocks)
	}
}

func TestMountedListHomeBlocksReturnsUnavailableWhenAllCollectionReadsFail(t *testing.T) {
	home := mountedHomeLayout{layout: discoverymod.HomeLayout{Blocks: []discoverymod.HomeBlock{
		{Position: 1, Kind: discoverymod.HomeBlockCollection, CollectionID: collectionIDPtr("01a21100-0000-7000-8000-000000000913")},
		{Position: 2, Kind: discoverymod.HomeBlockCollection, CollectionID: collectionIDPtr("01a21100-0000-7000-8000-000000000914")},
	}}}
	products := mountedCollectionProducts{read: func(context.Context, ids.CollectionID, int32) ([]*catalogpb.ProductSummary, string, error) {
		return nil, "", errors.New("collection read failed")
	}}
	client, _ := mountedDiscoveryClient(t, home, products)
	_, err := client.ListHomeBlocks(context.Background(), connect.NewRequest(&discoverypb.ListHomeBlocksRequest{}))
	if connect.CodeOf(err) != connect.CodeUnavailable {
		t.Fatalf("error code = %v, err=%v; want Unavailable", connect.CodeOf(err), err)
	}
}

func TestMountedListHomeBlocksOmitsMissingCollectionWithoutPartial(t *testing.T) {
	home := mountedHomeLayout{layout: discoverymod.HomeLayout{Blocks: []discoverymod.HomeBlock{
		{Position: 1, Kind: discoverymod.HomeBlockCollection, CollectionID: collectionIDPtr("01a21100-0000-7000-8000-000000000915")},
	}}}
	products := mountedCollectionProducts{read: func(context.Context, ids.CollectionID, int32) ([]*catalogpb.ProductSummary, string, error) {
		return nil, "", modcatalog.ErrCollectionNotFound
	}}
	client, _ := mountedDiscoveryClient(t, home, products)
	resp, err := client.ListHomeBlocks(context.Background(), connect.NewRequest(&discoverypb.ListHomeBlocksRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Msg.GetBlocks()) != 0 || resp.Msg.GetPartial() {
		t.Fatalf("blocks=%v partial=%v", resp.Msg.GetBlocks(), resp.Msg.GetPartial())
	}
}

func TestMountedListHomeBlocksMapsCanceledAndDeadlineContexts(t *testing.T) {
	for _, test := range []struct {
		name string
		ctx  func() (context.Context, context.CancelFunc, connect.Code)
	}{
		{"canceled", func() (context.Context, context.CancelFunc, connect.Code) {
			ctx, cancel := context.WithCancel(context.Background())
			return ctx, cancel, connect.CodeCanceled
		}},
		{"deadline", func() (context.Context, context.CancelFunc, connect.Code) {
			ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(time.Second))
			return ctx, cancel, connect.CodeDeadlineExceeded
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			started := make(chan struct{})
			products := mountedCollectionProducts{read: func(ctx context.Context, _ ids.CollectionID, _ int32) ([]*catalogpb.ProductSummary, string, error) {
				close(started)
				<-ctx.Done()
				return nil, "", ctx.Err()
			}}
			home := mountedHomeLayout{layout: discoverymod.HomeLayout{Blocks: []discoverymod.HomeBlock{{
				Position: 1, Kind: discoverymod.HomeBlockCollection, CollectionID: collectionIDPtr("01a21100-0000-7000-8000-000000000916"),
			}}}}
			client, _ := mountedDiscoveryClient(t, home, products)
			ctx, cancel, want := test.ctx()
			defer cancel()
			done := make(chan error, 1)
			go func() {
				_, err := client.ListHomeBlocks(ctx, connect.NewRequest(&discoverypb.ListHomeBlocksRequest{}))
				done <- err
			}()
			select {
			case <-started:
			case <-time.After(time.Second):
				t.Fatal("collection read did not start")
			}
			if test.name == "canceled" {
				cancel()
			}
			select {
			case err := <-done:
				if got := connect.CodeOf(err); got != want {
					t.Fatalf("error code = %v, err=%v; want %v", got, err, want)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("ListHomeBlocks did not return after context ended")
			}
		})
	}
}

func collectionIDPtr(value string) *ids.CollectionID {
	id := ids.MustParse[ids.CollectionID](value)
	return &id
}
