package grpc

import (
	"context"
	"fmt"
	"time"

	"github.com/Will413028/hawkr/go-pkg/grpcclient"
	pb "github.com/Will413028/hawkr/go-pkg/proto/seller"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

type SellerClient struct {
	conn   *grpc.ClientConn
	client pb.SellerServiceClient
}

func NewSellerClient() (*SellerClient, error) {
	host := getEnvOrDefault("LEGACY_SELLER_GRPC_HOST", "127.0.0.1")
	port := getEnvOrDefault("LEGACY_SELLER_GRPC_PORT", "9941")
	target := fmt.Sprintf("%s:%s", host, port)

	conn, err := grpcclient.Dial(target, DefaultDialOpts()...)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to seller service at %s: %w", target, err)
	}

	zap.S().Infof("Connected to seller gRPC service at %s", target)

	return &SellerClient{
		conn:   conn,
		client: pb.NewSellerServiceClient(conn),
	}, nil
}

func (c *SellerClient) Close() error {
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}

func (c *SellerClient) GetSellerByAccountID(ctx context.Context, accountID int64) (*pb.SellerResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	return c.client.GetSeller(ctx, &pb.GetSellerRequest{
		AccountId: accountID,
	})
}

func (c *SellerClient) CurrentStoreID(ctx context.Context, accountID int64) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	resp, err := c.client.GetCurrentStoreID(ctx, &pb.GetCurrentStoreIDRequest{AccountId: accountID})
	if err != nil {
		return 0, err
	}
	return resp.StoreId, nil
}

func (c *SellerClient) GetSellerByStoreID(ctx context.Context, storeID int64) (*pb.SellerResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.client.GetSeller(ctx, &pb.GetSellerRequest{StoreId: storeID})
}

func (c *SellerClient) GetSellerBatch(ctx context.Context, storeIDs []int64) (*pb.SellerBatchResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	return c.client.GetSellerBatch(ctx, &pb.GetSellerBatchRequest{
		StoreIds: storeIDs,
	})
}

func (c *SellerClient) BatchGetSellerMeta(ctx context.Context, storeIDs []int64) (*pb.BatchGetSellerMetaResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.client.BatchGetSellerMeta(ctx, &pb.BatchGetSellerMetaRequest{StoreIds: storeIDs})
}
