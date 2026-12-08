package interceptor

import (
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	"google.golang.org/grpc/stats"
)

func OTelServerStatsHandler() stats.Handler {
	return newOTelServerStatsHandler(metricnoop.NewMeterProvider())
}

func OTelServerStatsHandlerWithMetrics() stats.Handler {
	return newOTelServerStatsHandler(otel.GetMeterProvider())
}

func newOTelServerStatsHandler(meterProvider metric.MeterProvider) stats.Handler {
	return otelgrpc.NewServerHandler(
		otelgrpc.WithTracerProvider(otel.GetTracerProvider()),
		otelgrpc.WithPropagators(otel.GetTextMapPropagator()),
		otelgrpc.WithMeterProvider(meterProvider),
	)
}

func OTelClientStatsHandler() stats.Handler {
	return newOTelClientStatsHandler(metricnoop.NewMeterProvider())
}

func OTelClientStatsHandlerWithMetrics() stats.Handler {
	return newOTelClientStatsHandler(otel.GetMeterProvider())
}

func newOTelClientStatsHandler(meterProvider metric.MeterProvider) stats.Handler {
	return otelgrpc.NewClientHandler(
		otelgrpc.WithTracerProvider(otel.GetTracerProvider()),
		otelgrpc.WithPropagators(otel.GetTextMapPropagator()),
		otelgrpc.WithMeterProvider(meterProvider),
	)
}

func SetupOTelPropagator() {
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))
}
