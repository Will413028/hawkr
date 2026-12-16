package grpc

import (
	"github.com/Will413028/hawkr/go-pkg/config"
	"github.com/Will413028/hawkr/go-pkg/middleware/grpc/interceptor"
	"google.golang.org/grpc"
)

func getEnvOrDefault(key, defaultVal string) string {
	return config.GetEnvOrDefault(key, defaultVal)
}

func DefaultDialOpts() []grpc.DialOption {
	return []grpc.DialOption{
		grpc.WithStatsHandler(interceptor.OTelClientStatsHandler()),
		grpc.WithChainUnaryInterceptor(
			AuthMetadataInterceptor(),
			EnvelopeGuardInterceptor(),
			CircuitBreakerInterceptor(),
		),
	}
}
