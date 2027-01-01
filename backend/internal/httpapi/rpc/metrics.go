package rpc

import (
	"context"
	"fmt"
	"strings"
	"time"

	"connectrpc.com/connect"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"go.opentelemetry.io/otel/semconv/v1.45.0/rpcconv"

	"github.com/Will413028/hawkr/backend/internal/platform/telemetry"
)

const codeOK = "ok"

func NewMetricsInterceptor(mp metric.MeterProvider) (connect.Interceptor, error) {
	meter := mp.Meter("github.com/Will413028/hawkr/backend/internal/httpapi/rpc")
	duration, err := rpcconv.NewServerCallDuration(meter)
	if err != nil {
		return nil, fmt.Errorf("rpc：建立指標 %s：%w", telemetry.RPCServerCallDuration.Name, err)
	}
	requests, err := meter.Int64Counter(telemetry.RPCUnaryRequests.Name, metric.WithUnit(telemetry.RPCUnaryRequests.Unit))
	if err != nil {
		return nil, fmt.Errorf("rpc：建立指標 %s：%w", telemetry.RPCUnaryRequests.Name, err)
	}
	i := &metricsInterceptor{duration: duration, requests: requests}
	for _, client := range clientLabels() {
		for _, failed := range []bool{false, true} {
			i.countUnary(context.Background(), client, failed, 0)
		}
	}
	return i, nil
}

type metricsInterceptor struct {
	duration rpcconv.ServerCallDuration
	requests metric.Int64Counter
}

func (i *metricsInterceptor) countUnary(ctx context.Context, client string, failed bool, n int64) {
	outcome := telemetry.OutcomeOK
	if failed {
		outcome = telemetry.OutcomeError
	}
	i.requests.Add(ctx, n, metric.WithAttributes(attribute.String(telemetry.AttrRPCOutcome, outcome), attribute.String(telemetry.AttrClient, client)))
}

func (i *metricsInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (resp connect.AnyResponse, err error) {
		start := time.Now()
		returned := false
		defer func() {
			client := clientLabel(req.Header())
			failed := i.record(ctx, req.Spec().Procedure, client, start, err, returned)
			i.countUnary(ctx, client, failed, 1)
		}()
		resp, err = next(ctx, req)
		returned = true
		return resp, err
	}
}

func (i *metricsInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

func (i *metricsInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) (err error) {
		start := time.Now()
		returned := false
		defer func() {
			i.record(ctx, conn.Spec().Procedure, clientLabel(conn.RequestHeader()), start, err, returned, attribute.Bool(telemetry.AttrRPCStreaming, true))
		}()
		err = next(ctx, conn)
		returned = true
		return err
	}
}

func (i *metricsInterceptor) record(ctx context.Context, procedure, client string, start time.Time, err error, returned bool, extra ...attribute.KeyValue) bool {
	code, failed := codeOK, false
	switch {
	case !returned:
		code, failed = connect.CodeInternal.String(), true
	case err != nil:
		c := connect.CodeOf(err)
		code, failed = c.String(), IsServerError(c)
	}
	attrs := append([]attribute.KeyValue{
		semconv.RPCMethod(strings.TrimPrefix(procedure, "/")),
		semconv.RPCStatusCode(code),
		attribute.String(telemetry.AttrClient, client),
	}, extra...)
	if failed {
		attrs = append(attrs, semconv.ErrorTypeKey.String(code))
	}
	i.duration.Record(ctx, time.Since(start).Seconds(), rpcconv.SystemNameConnectrpc, attrs...)
	return failed
}

var serverErrorCodes = []connect.Code{
	connect.CodeUnknown, connect.CodeDeadlineExceeded, connect.CodeUnimplemented,
	connect.CodeInternal, connect.CodeUnavailable, connect.CodeDataLoss,
}
