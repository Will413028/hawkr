package logging

import (
	"context"
	"log/slog"
)

const detailKey = "detail"

func Library(l *slog.Logger, event string, minimum slog.Level) *slog.Logger {
	return slog.New(&libraryHandler{next: l.Handler(), event: event, minimum: minimum})
}

type libraryHandler struct {
	next    slog.Handler
	event   string
	minimum slog.Level
}

func (h *libraryHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return level >= h.minimum && h.next.Enabled(ctx, level)
}

func (h *libraryHandler) Handle(ctx context.Context, r slog.Record) error {
	out := slog.NewRecord(r.Time, r.Level, h.event, r.PC)
	out.AddAttrs(slog.String(detailKey, scrub(r.Message)))
	r.Attrs(func(a slog.Attr) bool {
		out.AddAttrs(a)
		return true
	})
	return h.next.Handle(ctx, out)
}

func (h *libraryHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &libraryHandler{next: h.next.WithAttrs(attrs), event: h.event, minimum: h.minimum}
}

func (h *libraryHandler) WithGroup(name string) slog.Handler {
	return &libraryHandler{next: h.next.WithGroup(name), event: h.event, minimum: h.minimum}
}
