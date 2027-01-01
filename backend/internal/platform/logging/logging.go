package logging

import (
	"context"
	"io"
	"log/slog"
	"runtime/debug"
	"slices"

	"go.opentelemetry.io/otel/trace"
)

const Redacted = "***"

var forbiddenKeys = []string{
	"access_token", "account_number", "address", "api_key", "authorization", "bank_account", "body", "client_secret",
	"cookie", "email", "full_name", "headers", "id_number", "id_token", "mobile", "name", "national_id", "password", "payload", "phone",
	"private_key", "query", "refresh_token", "request_body", "response_body", "secret", "signature", "token", "tokens",
}

func ForbiddenKeys() []string { return slices.Clone(forbiddenKeys) }

func New(w io.Writer, service string) *slog.Logger {
	h := &contextHandler{slog.NewJSONHandler(w, &slog.HandlerOptions{ReplaceAttr: replaceAttr})}
	return slog.New(h).With("service", service, "version", version())
}

func version() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" && s.Value != "" {
				return s.Value
			}
		}
	}
	return "dev"
}

func forbidden(key string) bool { return slices.Contains(forbiddenKeys, key) }

func replaceAttr(groups []string, a slog.Attr) slog.Attr {
	if forbidden(a.Key) || slices.ContainsFunc(groups, forbidden) {
		return slog.String(a.Key, Redacted)
	}
	return slog.Attr{Key: a.Key, Value: safeValue(a.Value)}
}

type Job struct {
	ID      int64
	Kind    string
	Attempt int
}

type jobKey struct{}

func WithJob(ctx context.Context, job Job) context.Context {
	return context.WithValue(ctx, jobKey{}, job)
}

type contextHandler struct{ next slog.Handler }

func (h *contextHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *contextHandler) Handle(ctx context.Context, r slog.Record) error {
	var attrs []slog.Attr
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		attrs = append(attrs, slog.String("trace_id", sc.TraceID().String()), slog.String("span_id", sc.SpanID().String()))
	}
	if job, ok := ctx.Value(jobKey{}).(Job); ok {
		attrs = append(attrs, slog.Int64("job_id", job.ID), slog.String("job_kind", job.Kind), slog.Int("job_attempt", job.Attempt))
	}
	if len(attrs) > 0 {
		r = r.Clone()
		r.AddAttrs(attrs...)
	}
	return h.next.Handle(ctx, r)
}

func (h *contextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &contextHandler{h.next.WithAttrs(attrs)}
}

func (h *contextHandler) WithGroup(name string) slog.Handler {
	return &contextHandler{h.next.WithGroup(name)}
}
