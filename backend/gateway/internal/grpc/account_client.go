package grpc

import (
	"fmt"

	"github.com/Will413028/hawkr/go-pkg/grpcclient"
	pb "github.com/Will413028/hawkr/go-pkg/proto/account"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

type AccountClient struct {
	conn   *grpc.ClientConn
	client pb.AccountServiceClient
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
		conn:   conn,
		client: pb.NewAccountServiceClient(conn),
	}, nil
}

func (c *AccountClient) Close() error {
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}
