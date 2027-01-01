package telemetry

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"sync"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"go.opentelemetry.io/otel/semconv/v1.45.0/processconv"
	"go.opentelemetry.io/otel/trace"

	"github.com/Will413028/hawkr/backend/internal/platform/config"
)

const (
	EndpointVar = "OTEL_EXPORTER_OTLP_ENDPOINT"

	serviceNamespace = "hawkr"
	shutdownTimeout  = 10 * time.Second
)

type Role string

const (
	RoleServe  Role = "serve"
	RoleWorker Role = "worker"
)

type Config struct {
	endpoint *url.URL
}

func ReadConfig(e *config.Env, dev bool) Config {
	raw := e.StringOr(EndpointVar, "")
	if raw == "" {
		if !dev {
			e.Fail("缺少必填的環境變數 %s（只有 HAWKR_DEV=1 可以省略）", EndpointVar)
		}
		return Config{}
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.RawQuery != "" || u.Fragment != "" {
		e.Fail("環境變數 %s 必須是 http 或 https 的 base URL（不帶 query 與 fragment）", EndpointVar)
		return Config{}
	}
	return Config{endpoint: u}
}

type Providers struct {
	Tracer trace.TracerProvider
	Meter  metric.MeterProvider

	log       *slog.Logger
	shutdowns []func(context.Context) error
}

func Open(ctx context.Context, cfg Config, role Role, log *slog.Logger) (*Providers, error) {
	res := resource.NewWithAttributes(semconv.SchemaURL,
		semconv.ServiceNamespace(serviceNamespace),
		semconv.ServiceName(serviceNamespace+"-"+string(role)),
		semconv.ServiceInstanceID(rand.Text()),
	)
	if cfg.endpoint == nil {
		tp := sdktrace.NewTracerProvider(sdktrace.WithResource(res))
		return &Providers{Tracer: tp, Meter: noop.NewMeterProvider(), log: log, shutdowns: []func(context.Context) error{tp.Shutdown}}, nil
	}
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		log.WarnContext(ctx, "telemetry.error", "error", err)
	}))
	spans, err := otlptracehttp.New(ctx, otlptracehttp.WithEndpointURL(cfg.endpoint.JoinPath("v1", "traces").String()))
	if err != nil {
		return nil, fmt.Errorf("telemetry：建立 trace exporter：%w", err)
	}
	metrics, err := otlpmetrichttp.New(ctx, otlpmetrichttp.WithEndpointURL(cfg.endpoint.JoinPath("v1", "metrics").String()))
	if err != nil {
		return nil, errors.Join(fmt.Errorf("telemetry：建立指標 exporter：%w", err), spans.Shutdown(ctx))
	}
	tp := sdktrace.NewTracerProvider(sdktrace.WithResource(res), sdktrace.WithBatcher(spans))
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithResource(res), sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metrics)))
	p := &Providers{Tracer: tp, Meter: mp, log: log, shutdowns: []func(context.Context) error{tp.Shutdown, mp.Shutdown}}
	if err := registerUptime(mp, time.Now()); err != nil {
		p.Shutdown(ctx)
		return nil, err
	}
	return p, nil
}

func registerUptime(mp metric.MeterProvider, started time.Time) error {
	_, err := processconv.NewUptimeObservable(
		mp.Meter("github.com/Will413028/hawkr/backend/internal/platform/telemetry"),
		metric.WithFloat64Callback(func(_ context.Context, o metric.Float64Observer) error {
			o.Observe(time.Since(started).Seconds())
			return nil
		}),
	)
	if err != nil {
		return fmt.Errorf("telemetry：建立指標 %s：%w", ProcessUptime.Name, err)
	}
	return nil
}

func (p *Providers) Shutdown(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, shutdownTimeout)
	defer cancel()
	var wg sync.WaitGroup
	for _, shutdown := range p.shutdowns {
		wg.Go(func() {
			if err := shutdown(ctx); err != nil {
				p.log.WarnContext(ctx, "telemetry.shutdown_failed", "error", err)
			}
		})
	}
	wg.Wait()
}
