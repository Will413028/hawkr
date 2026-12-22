package orderservice

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"connectrpc.com/connect"

	"github.com/Will413028/hawkr/backend/internal/legacy/gen/order/orderconnect"
	"github.com/Will413028/hawkr/backend/internal/legacy/grpcclient"
)

const timeout = 5 * time.Second

type Client struct {
	rpc orderconnect.OrderServiceClient
}

func New(addr, secret string) (*Client, error) {
	if addr == "" {
		return nil, fmt.Errorf("orderservice：缺少位址")
	}
	return &Client{rpc: orderconnect.NewOrderServiceClient(grpcclient.HTTPClient(), "http://"+addr, connect.WithGRPC(), connect.WithInterceptors(grpcclient.Signer(secret, nil)))}, nil
}

var ErrOrderNotFound = errors.New("orderservice：訂單不存在")

const grpcNotFound = 404

func positiveID(raw string) (int64, error) {
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v <= 0 {
		return 0, fmt.Errorf("orderservice：店家 ID 不合法: %q", raw)
	}
	return v, nil
}
