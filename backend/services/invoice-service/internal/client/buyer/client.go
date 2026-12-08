package buyer

import (
	"context"
	"fmt"
	"time"

	"github.com/Will413028/hawkr/go-pkg/grpcclient"
	"github.com/Will413028/hawkr/go-pkg/middleware/grpc/interceptor"
	pb "github.com/Will413028/hawkr/go-pkg/proto/buyer"
	"go.uber.org/fx"
	"google.golang.org/grpc"
)

const DefaultDeadline = 2 * time.Second

const MaxBatch = 100

type Display struct {
	DisplayName string
	Deleted     bool
}

type Client struct {
	stub     pb.BuyerServiceClient
	deadline time.Duration
}

func NewClient(lc fx.Lifecycle, addr string) (*Client, error) {
	if addr == "" {
		return nil, fmt.Errorf("invoice: buyer peer addr is empty (BUYER_SERVICE_ADDR)")
	}
	conn, err := grpcclient.Dial(addr,
		grpc.WithUnaryInterceptor(interceptor.InternalAuthClientInterceptor("invoice-service", false)),
		grpc.WithStatsHandler(interceptor.OTelClientStatsHandler()),
	)
	if err != nil {
		return nil, fmt.Errorf("invoice: dial buyer-service %s: %w", addr, err)
	}
	lc.Append(fx.Hook{OnStop: func(context.Context) error { return conn.Close() }})
	return NewClientWithStub(pb.NewBuyerServiceClient(conn), DefaultDeadline), nil
}

func NewClientWithStub(stub pb.BuyerServiceClient, deadline time.Duration) *Client {
	if deadline <= 0 {
		deadline = DefaultDeadline
	}
	return &Client{stub: stub, deadline: deadline}
}

func (c *Client) BatchGetBuyerDisplay(ctx context.Context, buyerIDs []int64) (map[int64]Display, error) {
	if len(buyerIDs) == 0 {
		return map[int64]Display{}, nil
	}
	if len(buyerIDs) > MaxBatch {
		return nil, fmt.Errorf("invoice: batch get buyer display: %d buyer_ids exceeds max %d", len(buyerIDs), MaxBatch)
	}

	ctx, cancel := context.WithTimeout(ctx, c.deadline)
	defer cancel()

	resp, err := c.stub.BatchGetBuyerDisplayByBuyerIDs(ctx,
		&pb.BatchGetBuyerDisplayByBuyerIDsRequest{BuyerIds: buyerIDs})
	if err != nil {
		return nil, fmt.Errorf("invoice: batch get buyer display (%d ids): %w", len(buyerIDs), err)
	}
	if code := resp.GetCode(); code != 0 {
		return nil, fmt.Errorf("invoice: batch get buyer display: downstream code=%d message=%q", code, resp.GetMessage())
	}

	out := make(map[int64]Display, len(resp.GetBuyers()))
	for id, v := range resp.GetBuyers() {
		name := v.GetDisplayName()
		if name == "" {
			continue
		}
		out[id] = Display{DisplayName: name, Deleted: v.GetDeleted()}
	}
	return out, nil
}
