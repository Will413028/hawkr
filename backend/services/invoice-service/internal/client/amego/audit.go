package amego

import (
	"context"
	"time"

	"github.com/Will413028/hawkr/go-pkg/middleware/grpc/interceptor"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/trace"
)

type Exchange struct {
	Endpoint string

	IssuerID int64

	OperationID int64
	AttemptSeq  int

	RequestMasked map[string]string

	ResponseMasked string

	HTTPStatus int

	ProviderCode string

	ProviderMessage string

	ErrorKind  string
	LatencyMS  int64
	OccurredAt time.Time
}

type AuditSink interface {
	Record(ctx context.Context, ex Exchange)
}

type NoopAuditSink struct{}

func (NoopAuditSink) Record(context.Context, Exchange) {}

type auditCtxKey struct{}

type auditCtxValue struct {
	operationID int64
	attemptSeq  int
}

func WithAuditContext(ctx context.Context, operationID int64, attemptSeq int) context.Context {
	return context.WithValue(ctx, auditCtxKey{}, auditCtxValue{operationID: operationID, attemptSeq: attemptSeq})
}

const auditFirstAttempt = 1

func auditFromContext(ctx context.Context) (int64, int) {
	v, ok := ctx.Value(auditCtxKey{}).(auditCtxValue)
	if !ok {
		return 0, auditFirstAttempt
	}
	if v.attemptSeq < auditFirstAttempt {
		return v.operationID, auditFirstAttempt
	}
	return v.operationID, v.attemptSeq
}

func safeRecord(ctx context.Context, sink AuditSink, ex Exchange) {
	if sink == nil {
		return
	}
	defer func() {
		_ = recover()
	}()
	sink.Record(context.WithoutCancel(ctx), ex)
}

func ensureCorrelationID(ctx context.Context) context.Context {
	if interceptor.CorrelationIDFromContext(ctx) != "" {
		return ctx
	}
	if sc := trace.SpanContextFromContext(ctx); sc.HasTraceID() {
		return interceptor.WithCorrelationID(ctx, sc.TraceID().String())
	}
	return interceptor.WithCorrelationID(ctx, uuid.NewString())
}
