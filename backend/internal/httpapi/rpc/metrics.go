package rpc

import (
	"context"
	"fmt"
	"slices"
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
	duration, err := rpcconv.NewServerCallDuration(mp.Meter("github.com/Will413028/hawkr/backend/internal/httpapi/rpc"))
	if err != nil {
		return nil, fmt.Errorf("rpc：建立指標 %s：%w", telemetry.RPCServerCallDuration.Name, err)
	}
	return &metricsInterceptor{duration: duration}, nil
}

type metricsInterceptor struct {
	duration rpcconv.ServerCallDuration
}

func (i *metricsInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (resp connect.AnyResponse, err error) {
		start := time.Now()
		returned := false
		defer func() {
			i.record(ctx, req.Spec().Procedure, start, err, returned)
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
			i.record(ctx, conn.Spec().Procedure, start, err, returned, attribute.Bool(telemetry.AttrRPCStreaming, true))
		}()
		err = next(ctx, conn)
		returned = true
		return err
	}
}

func (i *metricsInterceptor) record(ctx context.Context, procedure string, start time.Time, err error, returned bool, extra ...attribute.KeyValue) {
	code, failed := codeOK, false
	switch {
	case !returned:
		code, failed = connect.CodeInternal.String(), true
	case err != nil:
		c := connect.CodeOf(err)
		code, failed = c.String(), slices.Contains(serverErrorCodes, c)
	}
	attrs := append([]attribute.KeyValue{
		semconv.RPCMethod(strings.TrimPrefix(procedure, "/")),
		semconv.RPCStatusCode(code),
	}, extra...)
	if failed {
		attrs = append(attrs, semconv.ErrorTypeKey.String(code))
	}
	i.duration.Record(ctx, time.Since(start).Seconds(), rpcconv.SystemNameConnectrpc, attrs...)
}

var serverErrorCodes = []connect.Code{
	connect.CodeUnknown, connect.CodeDeadlineExceeded, connect.CodeUnimplemented,
	connect.CodeInternal, connect.CodeUnavailable, connect.CodeDataLoss,
}
