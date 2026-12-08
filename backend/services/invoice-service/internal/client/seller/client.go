package seller

import (
	"context"
	stderrors "errors"
	"fmt"
	"time"

	"github.com/Will413028/hawkr/go-pkg/grpcclient"
	"github.com/Will413028/hawkr/go-pkg/middleware/grpc/interceptor"
	pb "github.com/Will413028/hawkr/go-pkg/proto/seller"
	"go.uber.org/fx"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var ErrSellerNotFound = stderrors.New("invoice: seller not found for store_id")

const DefaultDeadline = 3 * time.Second

type Client struct {
	stub     pb.SellerServiceClient
	deadline time.Duration
}

func NewClient(lc fx.Lifecycle, addr string) (*Client, error) {
	if addr == "" {
		return nil, fmt.Errorf("invoice: seller peer addr is empty (LEGACY_SELLER_GRPC_ADDR)")
	}
	conn, err := grpcclient.Dial(addr,
		grpc.WithUnaryInterceptor(interceptor.InternalAuthClientInterceptor("invoice-service", false)),
		grpc.WithStatsHandler(interceptor.OTelClientStatsHandler()),
	)
	if err != nil {
		return nil, fmt.Errorf("invoice: dial legacy seller listener %s: %w", addr, err)
	}
	lc.Append(fx.Hook{OnStop: func(context.Context) error { return conn.Close() }})
	return NewClientWithStub(pb.NewSellerServiceClient(conn), DefaultDeadline), nil
}

func NewClientWithStub(stub pb.SellerServiceClient, deadline time.Duration) *Client {
	if deadline <= 0 {
		deadline = DefaultDeadline
	}
	return &Client{stub: stub, deadline: deadline}
}

func (c *Client) ResolveSellerAccountID(ctx context.Context, storeID int64) (int64, error) {
	if storeID <= 0 {
		return 0, fmt.Errorf("invoice: resolve seller account: invalid store_id %d", storeID)
	}

	ctx, cancel := context.WithTimeout(ctx, c.deadline)
	defer cancel()

	resp, err := c.stub.ResolveSellerAccountID(ctx, &pb.ResolveSellerAccountIDRequest{StoreId: storeID})
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return 0, fmt.Errorf("%w (store_id=%d)", ErrSellerNotFound, storeID)
		}
		return 0, fmt.Errorf("invoice: resolve seller account (store_id=%d): %w", storeID, err)
	}

	accountID := resp.GetAccountId()
	if accountID <= 0 {
		return 0, fmt.Errorf("invoice: legacy seller listener returned non-positive account_id %d for store_id %d",
			accountID, storeID)
	}
	return accountID, nil
}

func (c *Client) BatchGetSellerMeta(ctx context.Context, storeIDs []int64) (map[int64]string, error) {
	if len(storeIDs) == 0 {
		return map[int64]string{}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, c.deadline)
	defer cancel()

	resp, err := c.stub.BatchGetSellerMeta(ctx, &pb.BatchGetSellerMetaRequest{StoreIds: storeIDs})
	if err != nil {
		return nil, fmt.Errorf("invoice: batch get seller meta: %w", err)
	}
	if resp.GetCode() != 0 {
		return nil, fmt.Errorf("invoice: batch get seller meta code=%d msg=%s", resp.GetCode(), resp.GetMessage())
	}
	out := make(map[int64]string, len(resp.GetSellers()))
	for storeID, meta := range resp.GetSellers() {
		out[storeID] = meta.GetSellerName()
	}
	return out, nil
}
