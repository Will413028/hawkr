package server

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"time"

	"github.com/Will413028/hawkr/go-pkg/config"
	"github.com/Will413028/hawkr/go-pkg/middleware/grpc/interceptor"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/reflection"
)

type ServerConfig struct {
	config.ServerConfig

	HealthServiceNames []string

	Env string

	EnableStreamInterceptors bool

	LoggingOptions []interceptor.LoggingOption

	MaxRecvMsgSize int
	MaxSendMsgSize int

	ExtraUnaryInterceptors  []grpc.UnaryServerInterceptor
	ExtraStreamInterceptors []grpc.StreamServerInterceptor
}

type GRPCServerParams struct {
	fx.In
	Lifecycle     fx.Lifecycle
	Config        ServerConfig
	Logger        *zap.Logger
	Health        *HealthController        `optional:"true"`
	MeterProvider *sdkmetric.MeterProvider `optional:"true"`
	Shutdowner    fx.Shutdowner            `optional:"true"`
	Serve         func(net.Listener) error `optional:"true"`
}

func BuildServerOptions(cfg ServerConfig, logger *zap.Logger) []grpc.ServerOption {
	var opts []grpc.ServerOption
	if cfg.MaxRecvMsgSize > 0 {
		opts = append(opts, grpc.MaxRecvMsgSize(cfg.MaxRecvMsgSize))
	}
	if cfg.MaxSendMsgSize > 0 {
		opts = append(opts, grpc.MaxSendMsgSize(cfg.MaxSendMsgSize))
	}

	unary := append([]grpc.UnaryServerInterceptor{
		interceptor.CorrelationInterceptor(),
		interceptor.LoggingInterceptor(logger, cfg.LoggingOptions...),
		interceptor.InternalAuthServerInterceptor(logger),
		interceptor.RecoveryInterceptor(logger),
		interceptor.ErrorInterceptor(),
	}, cfg.ExtraUnaryInterceptors...)

	opts = append(opts,
		grpc.StatsHandler(interceptor.OTelServerStatsHandler()),
		grpc.ChainUnaryInterceptor(unary...),
		grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{
			MinTime:             10 * time.Second,
			PermitWithoutStream: false,
		}),
		grpc.KeepaliveParams(keepalive.ServerParameters{
			Time:    20 * time.Second,
			Timeout: 10 * time.Second,
		}),
	)

	if cfg.EnableStreamInterceptors {
		stream := append([]grpc.StreamServerInterceptor{
			interceptor.StreamCorrelationInterceptor(),
			interceptor.StreamLoggingInterceptor(logger),
			interceptor.StreamRecoveryInterceptor(logger),
			interceptor.StreamErrorInterceptor(),
		}, cfg.ExtraStreamInterceptors...)
		opts = append(opts, grpc.ChainStreamInterceptor(stream...))
	}
	return opts
}

func NewGRPCServer(p GRPCServerParams) *grpc.Server {
	server := grpc.NewServer(BuildServerOptions(p.Config, p.Logger)...)
	lifecycleMetrics := newLifecycleMetrics(p.MeterProvider, p.Logger)
	var started atomic.Bool
	healthController := p.Health
	if healthController == nil {
		healthController = newLegacyHealthController(p.Config.HealthServiceNames)
	}
	healthController.Register(server)

	reflection.Register(server)
	serve := p.Serve
	if serve == nil {
		serve = server.Serve
	}
	serveDone := make(chan struct{})

	p.Lifecycle.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			lis, err := net.Listen("tcp", ":"+p.Config.GRPCPort)
			if err != nil {
				return err
			}
			started.Store(true)
			healthController.MarkBound()
			lifecycleMetrics.recordStart(ctx, "grpc")

			p.Logger.Info("Starting gRPC server",
				zap.String("port", p.Config.GRPCPort))

			go func() {
				defer close(serveDone)
				if err := serve(lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
					p.Logger.Error("gRPC server error", zap.Error(err))
					if p.Shutdowner != nil {
						if shutdownErr := p.Shutdowner.Shutdown(); shutdownErr != nil {
							p.Logger.Error("failed to request FX shutdown after gRPC server error", zap.Error(shutdownErr))
						}
					}
				}
			}()

			return nil
		},
		OnStop: func(ctx context.Context) error {
			p.Logger.Info("Stopping gRPC server")
			healthController.MarkNotReady()
			gracefulDone := make(chan struct{})
			go func() {
				server.GracefulStop()
				close(gracefulDone)
			}()
			select {
			case <-gracefulDone:
			case <-ctx.Done():
				server.Stop()
			}
			select {
			case <-serveDone:
			case <-ctx.Done():
				return ctx.Err()
			}
			if started.Swap(false) {
				lifecycleMetrics.recordShutdown(ctx, "grpc")
			}
			return nil
		},
	})

	return server
}

func setHealthStatus(healthServer *health.Server, serviceNames []string, status healthpb.HealthCheckResponse_ServingStatus) {
	healthServer.SetServingStatus("", status)
	for _, serviceName := range serviceNames {
		if serviceName == "" {
			continue
		}
		healthServer.SetServingStatus(serviceName, status)
	}
}
