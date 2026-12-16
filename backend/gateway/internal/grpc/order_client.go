package grpc

import (
	"context"
	"fmt"
	"time"

	"github.com/Will413028/hawkr/go-pkg/grpcclient"
	pb "github.com/Will413028/hawkr/go-pkg/proto/order"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

type OrderClient struct {
	conn        *grpc.ClientConn
	orderClient pb.OrderServiceClient
}

func NewOrderClient() (*OrderClient, error) {
	host := getEnvOrDefault("ORDER_SERVICE_HOST", "127.0.0.1")
	port := getEnvOrDefault("ORDER_SERVICE_GRPC_PORT", "9915")
	target := fmt.Sprintf("%s:%s", host, port)

	conn, err := grpcclient.Dial(target, DefaultDialOpts()...)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to order service at %s: %w", target, err)
	}

	zap.S().Infof("Connected to order gRPC service at %s", target)

	return &OrderClient{
		conn:        conn,
		orderClient: pb.NewOrderServiceClient(conn),
	}, nil
}

func (c *OrderClient) Close() error {
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}

func (c *OrderClient) CreateOrder(ctx context.Context, req *pb.CreateOrderRequest) (*pb.CreateOrderResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return c.orderClient.CreateOrder(ctx, req)
}

func (c *OrderClient) CancelOrder(ctx context.Context, req *pb.CancelOrderRequest) (*pb.CancelOrderResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.orderClient.CancelOrder(ctx, req)
}

func (c *OrderClient) GetMyOrders(ctx context.Context, req *pb.GetMyOrdersRequest) (*pb.GetMyOrdersResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.orderClient.GetMyOrders(ctx, req)
}

func (c *OrderClient) GetMyOrderStatusCounts(ctx context.Context, req *pb.GetMyOrderStatusCountsRequest) (*pb.GetMyOrderStatusCountsResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.orderClient.GetMyOrderStatusCounts(ctx, req)
}

func (c *OrderClient) GetOrder(ctx context.Context, req *pb.GetOrderRequest) (*pb.GetOrderResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.orderClient.GetOrder(ctx, req)
}

func (c *OrderClient) ConfirmReceipt(ctx context.Context, req *pb.ConfirmReceiptRequest) (*pb.ConfirmReceiptResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.orderClient.ConfirmReceipt(ctx, req)
}

func (c *OrderClient) GetSellerOrders(ctx context.Context, req *pb.GetSellerOrdersRequest) (*pb.GetSellerOrdersResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.orderClient.GetSellerOrders(ctx, req)
}

func (c *OrderClient) GetSellerOrderDetail(ctx context.Context, req *pb.GetSellerOrderDetailRequest) (*pb.GetSellerOrderDetailResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.orderClient.GetSellerOrderDetail(ctx, req)
}

func (c *OrderClient) GetBuyerOrdersForSeller(ctx context.Context, req *pb.GetBuyerOrdersForSellerRequest) (*pb.GetBuyerOrdersForSellerResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.orderClient.GetBuyerOrdersForSeller(ctx, req)
}

func (c *OrderClient) SearchOrders(ctx context.Context, req *pb.SearchOrdersRequest) (*pb.SearchOrdersResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.orderClient.SearchOrders(ctx, req)
}

func (c *OrderClient) GetAdminOrderDetail(ctx context.Context, req *pb.GetAdminOrderDetailRequest) (*pb.GetAdminOrderDetailResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.orderClient.GetAdminOrderDetail(ctx, req)
}

func (c *OrderClient) CheckoutValidate(ctx context.Context, req *pb.CheckoutValidateRequest) (*pb.CheckoutValidateResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.orderClient.CheckoutValidate(ctx, req)
}

func (c *OrderClient) CheckoutPreview(ctx context.Context, req *pb.CheckoutPreviewRequest) (*pb.CheckoutPreviewResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return c.orderClient.CheckoutPreview(ctx, req)
}

func (c *OrderClient) CheckoutConfirm(ctx context.Context, req *pb.CheckoutConfirmRequest) (*pb.CheckoutConfirmResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return c.orderClient.CheckoutConfirm(ctx, req)
}

func (c *OrderClient) GetTopSellersByRevenue(ctx context.Context, days, limit int32) (*pb.GetTopSellersByRevenueResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.orderClient.GetTopSellersByRevenue(ctx, &pb.GetTopSellersByRevenueRequest{
		Days:  days,
		Limit: limit,
	})
}

func (c *OrderClient) RetryGrant(ctx context.Context, req *pb.RetryGrantRequest) (*pb.RetryGrantResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return c.orderClient.RetryGrant(ctx, req)
}

func (c *OrderClient) ListAbnormalOrdersForAdmin(ctx context.Context, req *pb.ListAbnormalOrdersForAdminRequest) (*pb.ListAbnormalOrdersForAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return c.orderClient.ListAbnormalOrdersForAdmin(ctx, req)
}
