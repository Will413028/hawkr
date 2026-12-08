package grpcclient

import (
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
)

func Dial(target string, opts ...grpc.DialOption) (*grpc.ClientConn, error) {
	allOpts := make([]grpc.DialOption, 0, len(opts)+2)
	allOpts = append(allOpts, grpc.WithTransportCredentials(insecure.NewCredentials()))
	allOpts = append(allOpts, grpc.WithKeepaliveParams(keepalive.ClientParameters{
		Time:                20 * time.Second,
		Timeout:             10 * time.Second,
		PermitWithoutStream: false,
	}))
	allOpts = append(allOpts, opts...)
	return grpc.NewClient(target, allOpts...)
}
