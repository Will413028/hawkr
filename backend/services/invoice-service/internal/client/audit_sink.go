package client

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"github.com/Will413028/hawkr/go-pkg/middleware/grpc/interceptor"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"

	"github.com/Will413028/hawkr/invoice-service/internal/client/amego"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

func correlationIDOf(ctx context.Context) string {
	if cid := interceptor.CorrelationIDFromContext(ctx); cid != "" {
		return cid
	}
	if sc := trace.SpanContextFromContext(ctx); sc.HasTraceID() {
		return sc.TraceID().String()
	}
	return ""
}

type repoAuditSink struct {
	repo domain.AuditRepository
	log  *zap.Logger
}

var _ amego.AuditSink = (*repoAuditSink)(nil)

func (s *repoAuditSink) Record(ctx context.Context, ex amego.Exchange) {
	if s == nil || s.repo == nil {
		return
	}
	reqJSON, err := json.Marshal(ex.RequestMasked)
	if err != nil {
		s.logFail(ex, "marshal request", err)
		return
	}
	respJSON, err := json.Marshal(ex.ResponseMasked)
	if err != nil {
		s.logFail(ex, "marshal response", err)
		return
	}
	sum := sha256.Sum256([]byte(ex.ResponseMasked))

	entry := domain.NewProviderAuditLogEntry{
		IssuerID:       ex.IssuerID,
		Provider:       "AMEGO",
		Endpoint:       ex.Endpoint,
		AttemptSeq:     int32(ex.AttemptSeq),
		RequestMasked:  reqJSON,
		ResponseMasked: respJSON,
		RawBodyHash:    hex.EncodeToString(sum[:]),
		Now:            ex.OccurredAt,
	}
	if ex.OperationID != 0 {
		id := ex.OperationID
		entry.OperationID = &id
	}
	if ex.HTTPStatus != 0 {
		st := int32(ex.HTTPStatus)
		entry.HTTPStatus = &st
	}
	if ex.ProviderCode != "" {
		c := ex.ProviderCode
		entry.ProviderCode = &c
	}
	if ex.ProviderMessage != "" {
		m := ex.ProviderMessage
		entry.ProviderMessage = &m
	}
	if ex.ErrorKind != "" {
		k := ex.ErrorKind
		entry.ErrorKind = &k
	}
	if cid := correlationIDOf(ctx); cid != "" {
		entry.CorrelationID = &cid
	}
	if ex.LatencyMS != 0 {
		ms := int32(ex.LatencyMS)
		entry.LatencyMs = &ms
	}
	if err := s.repo.AppendProviderAuditLog(ctx, entry); err != nil {
		s.logFail(ex, "append", err)
	}
}

func (s *repoAuditSink) logFail(ex amego.Exchange, stage string, err error) {
	amego.ObserveAuditWriteFailed()
	if s.log == nil {
		return
	}
	s.log.Error("invoice.provider_audit.write_failed",
		zap.String("stage", stage),
		zap.String("endpoint", ex.Endpoint),
		zap.Int64("operation_id", ex.OperationID),
		zap.Int("attempt_seq", ex.AttemptSeq),
		zap.Error(err))
}
