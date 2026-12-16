package interceptor

import (
	"context"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

type correlationIDKey struct{}

const metadataKeyRequestID = "x-request-id"

func CorrelationIDFromContext(ctx context.Context) string {
	if id, ok := ctx.Value(correlationIDKey{}).(string); ok {
		return id
	}
	return ""
}

func RequestIDFromContext(ctx context.Context) string {
	return CorrelationIDFromContext(ctx)
}

func WithCorrelationID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, correlationIDKey{}, id)
}

func WithRequestID(ctx context.Context, id string) context.Context {
	return WithCorrelationID(ctx, id)
}

func CorrelationInterceptor() grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req interface{},
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (interface{}, error) {
		ctx = WithCorrelationID(ctx, resolveCorrelationID(ctx))
		return handler(ctx, req)
	}
}

func StreamCorrelationInterceptor() grpc.StreamServerInterceptor {
	return func(
		srv interface{},
		ss grpc.ServerStream,
		info *grpc.StreamServerInfo,
		handler grpc.StreamHandler,
	) error {
		ctx := ss.Context()
		ctx = WithCorrelationID(ctx, resolveCorrelationID(ctx))
		return handler(srv, &wrappedStream{ServerStream: ss, ctx: ctx})
	}
}

func resolveCorrelationID(ctx context.Context) string {
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if ids := md.Get(metadataKeyRequestID); len(ids) > 0 && ids[0] != "" {
			return ids[0]
		}
	}

	spanCtx := trace.SpanContextFromContext(ctx)
	if spanCtx.HasTraceID() {
		return spanCtx.TraceID().String()
	}

	return uuid.New().String()
}

type wrappedStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (w *wrappedStream) Context() context.Context {
	return w.ctx
}
