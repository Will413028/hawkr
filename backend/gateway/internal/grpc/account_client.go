package grpc

import (
	"context"
	"fmt"
	"time"

	"github.com/Will413028/hawkr/go-pkg/grpcclient"
	pb "github.com/Will413028/hawkr/go-pkg/proto/account"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

type AccountClient struct {
	conn       *grpc.ClientConn
	client     pb.AccountServiceClient
	delegation pb.DelegationServiceClient
}

func NewAccountClient() (*AccountClient, error) {
	host := getEnvOrDefault("ACCOUNT_SERVICE_HOST", "127.0.0.1")
	port := getEnvOrDefault("ACCOUNT_SERVICE_GRPC_PORT", "9941")
	target := fmt.Sprintf("%s:%s", host, port)

	conn, err := grpcclient.Dial(target, DefaultDialOpts()...)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to account service at %s: %w", target, err)
	}

	zap.S().Infof("Connected to account gRPC service at %s", target)

	return &AccountClient{
		conn:       conn,
		client:     pb.NewAccountServiceClient(conn),
		delegation: pb.NewDelegationServiceClient(conn),
	}, nil
}

func (c *AccountClient) Close() error {
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}

func (c *AccountClient) GetCurrentDelegationSession(ctx context.Context, credential string, countsAsActivity bool, deadlineMs int) (*pb.GetCurrentSessionResponse, error) {
	if deadlineMs > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(deadlineMs)*time.Millisecond)
		defer cancel()
	}
	return c.delegation.GetCurrentSession(ctx, &pb.GetCurrentSessionRequest{
		OperationCredential: credential,
		CountsAsActivity:    countsAsActivity,
	})
}

func withDelegationDeadline(ctx context.Context, deadlineMs int) (context.Context, context.CancelFunc) {
	if deadlineMs <= 0 {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, time.Duration(deadlineMs)*time.Millisecond)
}

func (c *AccountClient) DelegationPreflight(ctx context.Context, req *pb.PreflightRequest, deadlineMs int) (*pb.PreflightResponse, error) {
	ctx, cancel := withDelegationDeadline(ctx, deadlineMs)
	defer cancel()

	return c.delegation.Preflight(ctx, req)
}

func (c *AccountClient) CreateDelegationSession(ctx context.Context, req *pb.CreateSessionRequest, deadlineMs int) (*pb.CreateSessionResponse, error) {
	ctx, cancel := withDelegationDeadline(ctx, deadlineMs)
	defer cancel()

	return c.delegation.CreateSession(ctx, req)
}

func (c *AccountClient) EndDelegationSession(ctx context.Context, credential, requestID string, deadlineMs int) (*pb.EndSessionResponse, error) {
	ctx, cancel := withDelegationDeadline(ctx, deadlineMs)
	defer cancel()

	return c.delegation.EndSession(ctx, &pb.EndSessionRequest{
		OperationCredential: credential,
		RequestId:           requestID,
	})
}

func (c *AccountClient) RevokeDelegationSession(ctx context.Context, req *pb.RevokeSessionRequest, deadlineMs int) (*pb.RevokeSessionResponse, error) {
	ctx, cancel := withDelegationDeadline(ctx, deadlineMs)
	defer cancel()

	return c.delegation.RevokeSession(ctx, req)
}

func (c *AccountClient) RedeemDelegationHandoff(ctx context.Context, handoffCode, requestID string, deadlineMs int) (*pb.RedeemHandoffResponse, error) {
	ctx, cancel := withDelegationDeadline(ctx, deadlineMs)
	defer cancel()

	return c.delegation.RedeemHandoff(ctx, &pb.RedeemHandoffRequest{
		HandoffCode: handoffCode,
		RequestId:   requestID,
	})
}
