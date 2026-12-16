package grpc

import (
	"context"
	"fmt"
	"time"

	"github.com/Will413028/hawkr/go-pkg/grpcclient"
	pb "github.com/Will413028/hawkr/go-pkg/proto/buyer"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

type BuyerClient struct {
	conn   *grpc.ClientConn
	client pb.BuyerServiceClient
}

func NewBuyerClient() (*BuyerClient, error) {
	host := getEnvOrDefault("LEGACY_BUYER_GRPC_HOST", "127.0.0.1")
	port := getEnvOrDefault("LEGACY_BUYER_GRPC_PORT", "9941")
	target := fmt.Sprintf("%s:%s", host, port)

	conn, err := grpcclient.Dial(target, DefaultDialOpts()...)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to buyer service at %s: %w", target, err)
	}

	zap.S().Infof("Connected to buyer gRPC service at %s", target)

	return &BuyerClient{
		conn:   conn,
		client: pb.NewBuyerServiceClient(conn),
	}, nil
}

func (c *BuyerClient) Close() error {
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}

func (c *BuyerClient) GetProfile(ctx context.Context, accountID int64) (*pb.BuyerInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	resp, err := c.client.GetBuyerProfile(ctx, &pb.GetBuyerProfileRequest{AccountId: accountID})
	if err != nil {
		return nil, err
	}
	if resp.Code != 0 {
		return nil, fmt.Errorf("buyer service error: code=%d msg=%s", resp.Code, resp.Message)
	}
	return resp.Data, nil
}

func (c *BuyerClient) CheckFavorite(ctx context.Context, buyerID int64, productID string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	resp, err := c.client.CheckFavorite(ctx, &pb.CheckFavoriteRequest{
		BuyerId:   buyerID,
		ProductId: productID,
	})
	if err != nil {
		return false, err
	}
	if resp.Code != 0 {
		return false, fmt.Errorf("buyer service error: code=%d msg=%s", resp.Code, resp.Message)
	}
	return resp.Favorited, nil
}

func (c *BuyerClient) BatchCheckFavorites(ctx context.Context, buyerID int64, productIDs []string) ([]string, error) {
	if len(productIDs) == 0 {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	resp, err := c.client.BatchCheckFavorites(ctx, &pb.BatchCheckFavoritesRequest{
		BuyerId:    buyerID,
		ProductIds: productIDs,
	})
	if err != nil {
		return nil, err
	}
	if resp.Code != 0 {
		return nil, fmt.Errorf("buyer service error: code=%d msg=%s", resp.Code, resp.Message)
	}
	return resp.FavoritedProductIds, nil
}

func (c *BuyerClient) BatchCheckRestockSubscriptions(ctx context.Context, buyerID int64, productIDs []string) (map[string]bool, error) {
	if len(productIDs) == 0 {
		return map[string]bool{}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	resp, err := c.client.BatchCheckRestockSubscriptions(ctx, &pb.BatchCheckRestockSubscriptionsRequest{
		BuyerId:    buyerID,
		ProductIds: productIDs,
	})
	if err != nil {
		return nil, err
	}
	if resp.Code != 0 {
		return nil, fmt.Errorf("buyer service error: code=%d msg=%s", resp.Code, resp.Message)
	}
	return resp.Subscribed, nil
}
