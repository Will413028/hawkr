package grpc

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

type contextKey string

const (
	CtxKeyAccountID contextKey = "auth-account-id"

	CtxKeyAccountType contextKey = "auth-account-type"

	CtxKeyTraceID contextKey = "auth-trace-id"

	CtxKeyRequestID contextKey = "auth-request-id"
)

func WithAuthContext(ctx context.Context, accountID int64, accountType string) context.Context {
	if accountID > 0 {
		ctx = context.WithValue(ctx, CtxKeyAccountID, accountID)
	}
	if accountType != "" {
		ctx = context.WithValue(ctx, CtxKeyAccountType, accountType)
	}
	return ctx
}

func WithTraceContext(ctx context.Context, traceID, requestID string) context.Context {
	if traceID != "" {
		ctx = context.WithValue(ctx, CtxKeyTraceID, traceID)
	}
	if requestID != "" {
		ctx = context.WithValue(ctx, CtxKeyRequestID, requestID)
	}
	return ctx
}

func GenerateRequestID() string {
	return uuid.New().String()
}

func AuthMetadataInterceptor() grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply interface{},
		cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {

		pairs := make([]string, 0, 8)

		if accountID, ok := ctx.Value(CtxKeyAccountID).(int64); ok && accountID > 0 {
			pairs = append(pairs, "x-account-id", fmt.Sprintf("%d", accountID))
		}
		if accountType, ok := ctx.Value(CtxKeyAccountType).(string); ok && accountType != "" {
			pairs = append(pairs, "x-account-type", accountType)
		}

		if traceID, ok := ctx.Value(CtxKeyTraceID).(string); ok && traceID != "" {
			pairs = append(pairs, "x-trace-id", traceID)
		}
		if requestID, ok := ctx.Value(CtxKeyRequestID).(string); ok && requestID != "" {
			pairs = append(pairs, "x-request-id", requestID)
		}

		if len(pairs) > 0 {
			md := metadata.Pairs(pairs...)
			if existingMD, ok := metadata.FromOutgoingContext(ctx); ok {
				md = metadata.Join(existingMD, md)
			}
			ctx = metadata.NewOutgoingContext(ctx, md)
		}

		return invoker(ctx, method, req, reply, cc, opts...)
	}
}
