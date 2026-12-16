package grpc

import (
	"context"
	"fmt"
	"time"

	"github.com/Will413028/hawkr/go-pkg/grpcclient"
	pb "github.com/Will413028/hawkr/go-pkg/proto/aftersales"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

type AftersalesClient struct {
	conn   *grpc.ClientConn
	client pb.AfterSalesServiceClient
}

func NewAftersalesClient() (*AftersalesClient, error) {
	host := getEnvOrDefault("AFTERSALES_SERVICE_HOST", "127.0.0.1")
	port := getEnvOrDefault("AFTERSALES_SERVICE_GRPC_PORT", "9923")
	target := fmt.Sprintf("%s:%s", host, port)

	conn, err := grpcclient.Dial(target, DefaultDialOpts()...)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to aftersales service at %s: %w", target, err)
	}

	zap.S().Infof("Connected to aftersales gRPC service at %s", target)

	return &AftersalesClient{
		conn:   conn,
		client: pb.NewAfterSalesServiceClient(conn),
	}, nil
}

func (c *AftersalesClient) Close() error {
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}

func (c *AftersalesClient) CreateAfterSaleCase(ctx context.Context, req *pb.CreateAfterSaleCaseRequest) (*pb.CreateAfterSaleCaseResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.client.CreateAfterSaleCase(ctx, req)
}

func (c *AftersalesClient) GetMyAfterSaleCases(ctx context.Context, req *pb.GetMyAfterSaleCasesRequest) (*pb.GetMyAfterSaleCasesResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.client.GetMyAfterSaleCases(ctx, req)
}

func (c *AftersalesClient) GetAfterSaleCaseDetail(ctx context.Context, req *pb.GetAfterSaleCaseDetailRequest) (*pb.GetAfterSaleCaseDetailResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.client.GetAfterSaleCaseDetail(ctx, req)
}

func (c *AftersalesClient) SupplementEvidence(ctx context.Context, req *pb.SupplementEvidenceRequest) (*pb.SupplementEvidenceResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.client.SupplementEvidence(ctx, req)
}

func (c *AftersalesClient) CancelAfterSaleCase(ctx context.Context, req *pb.CancelAfterSaleCaseRequest) (*pb.CancelAfterSaleCaseResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.client.CancelAfterSaleCase(ctx, req)
}

func (c *AftersalesClient) GetSellerAfterSaleCases(ctx context.Context, req *pb.GetSellerAfterSaleCasesRequest) (*pb.GetSellerAfterSaleCasesResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.client.GetSellerAfterSaleCases(ctx, req)
}

func (c *AftersalesClient) GetSellerAfterSaleCaseDetail(ctx context.Context, req *pb.GetSellerAfterSaleCaseDetailRequest) (*pb.GetSellerAfterSaleCaseDetailResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.client.GetSellerAfterSaleCaseDetail(ctx, req)
}

func (c *AftersalesClient) ResolveAfterSaleCase(ctx context.Context, req *pb.ResolveAfterSaleCaseRequest) (*pb.ResolveAfterSaleCaseResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return c.client.ResolveAfterSaleCase(ctx, req)
}

func (c *AftersalesClient) ConfirmReturnReceipt(ctx context.Context, req *pb.ConfirmReturnReceiptRequest) (*pb.ConfirmReturnReceiptResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.client.ConfirmReturnReceipt(ctx, req)
}

func (c *AftersalesClient) CancelShipment(ctx context.Context, req *pb.CancelShipmentRequest) (*pb.CancelShipmentResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return c.client.CancelShipment(ctx, req)
}

func (c *AftersalesClient) SubmitAppeal(ctx context.Context, req *pb.SubmitAppealRequest) (*pb.SubmitAppealResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.client.SubmitAppeal(ctx, req)
}

func (c *AftersalesClient) GetArbitration(ctx context.Context, req *pb.GetArbitrationRequest) (*pb.GetArbitrationResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.client.GetArbitration(ctx, req)
}

func (c *AftersalesClient) GetSellerArbitration(ctx context.Context, req *pb.GetSellerArbitrationRequest) (*pb.GetArbitrationResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.client.GetSellerArbitration(ctx, req)
}

func (c *AftersalesClient) ListAppealsForAdmin(ctx context.Context, req *pb.ListAppealsForAdminRequest) (*pb.ListAppealsForAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.client.ListAppealsForAdmin(ctx, req)
}

func (c *AftersalesClient) DecideAppealForAdmin(ctx context.Context, req *pb.DecideAppealForAdminRequest) (*pb.DecideAppealForAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return c.client.DecideAppealForAdmin(ctx, req)
}

func (c *AftersalesClient) GetAppealDetailForAdmin(ctx context.Context, req *pb.GetAppealDetailForAdminRequest) (*pb.GetAppealDetailForAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.client.GetAppealDetailForAdmin(ctx, req)
}

func (c *AftersalesClient) ListAfterSaleCasesForAdmin(ctx context.Context, req *pb.ListAfterSaleCasesForAdminRequest) (*pb.ListAfterSaleCasesForAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return c.client.ListAfterSaleCasesForAdmin(ctx, req)
}

func (c *AftersalesClient) ForceConfirmReceiptForAdmin(ctx context.Context, req *pb.ForceConfirmReceiptForAdminRequest) (*pb.ForceConfirmReceiptForAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return c.client.ForceConfirmReceiptForAdmin(ctx, req)
}
