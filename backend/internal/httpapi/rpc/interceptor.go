package rpc

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"connectrpc.com/connect"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

const (
	defaultTimeout = 15 * time.Second
	maxTimeout     = 60 * time.Second
)

const DelegationSessionHeader = "X-Delegation-Session"

type Delegable map[string]bool

func NewDelegable(procedures ...string) Delegable {
	set := make(Delegable, len(procedures))
	for _, p := range procedures {
		set[p] = true
	}
	return set
}

func NewInterceptor(log *slog.Logger, delegable ...string) connect.Interceptor {
	return &interceptor{log: log, delegable: NewDelegable(delegable...)}
}

type interceptor struct {
	log       *slog.Logger
	delegable Delegable
}

func (i *interceptor) authorize(ctx context.Context, procedure string, header http.Header) error {
	if header.Get(DelegationSessionHeader) != "" {
		if audience, _ := AudienceOf(procedure); audience == AudienceApp {
			return i.authorizeDelegated(ctx, procedure)
		}
	}
	return authorize(ctx, procedure)
}

func (i *interceptor) authorizeDelegated(ctx context.Context, procedure string) error {
	p, ok := PrincipalFrom(ctx)
	if !ok {
		return userError(connect.CodeUnauthenticated, CommonText(ctx, connect.CodeUnauthenticated))
	}
	if !i.delegable[procedure] || p.Kind != identity.PrincipalAdmin {
		return userError(connect.CodePermissionDenied, CommonText(ctx, connect.CodePermissionDenied))
	}
	return nil
}

func (i *interceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		procedure := req.Spec().Procedure
		ctx, varies := withRequestLocale(ctx, procedure, req.Header())
		ctx, cancel := bounded(ctx)
		defer cancel()
		err := i.authorize(ctx, procedure, req.Header())
		var resp connect.AnyResponse
		if err == nil {
			resp, err = next(ctx, req)
		}
		err = i.finish(ctx, procedure, withRequest(err, req.Any()))
		if varies {
			if err != nil {
				markErrVary(err)
			} else if resp != nil {
				markVary(resp.Header())
			}
		}
		return resp, err
	}
}

func (i *interceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

func (i *interceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		procedure := conn.Spec().Procedure
		ctx, varies := withRequestLocale(ctx, procedure, conn.RequestHeader())
		if varies {
			markVary(conn.ResponseHeader())
		}
		err := i.authorize(ctx, procedure, conn.RequestHeader())
		if err == nil {
			err = next(ctx, conn)
		}
		return i.finish(ctx, procedure, err)
	}
}

func (i *interceptor) finish(ctx context.Context, procedure string, err error) error {
	c := toConnect(ctx, err)
	rec := RecordFrom(ctx)
	rec.SetProcedure(procedure)
	if p, ok := PrincipalFrom(ctx); ok {
		rec.SetPrincipal(p)
	}
	rec.finish(c, err)
	if len(c.unmapped) > 0 {
		i.log.ErrorContext(ctx, "rpc.field_unmapped", "procedure", procedure, "fields", c.unmapped)
	}
	if c.unrendered != (apperr.Reason{}) {
		i.log.ErrorContext(ctx, "rpc.reason_unrendered", "procedure", procedure, "reason", c.unrendered.String())
	}
	if c.err == nil {
		return nil
	}
	return c.err
}

func bounded(ctx context.Context) (context.Context, context.CancelFunc) {
	limit := defaultTimeout
	if d, ok := ctx.Deadline(); ok {
		if time.Until(d) <= maxTimeout {
			return context.WithCancel(ctx)
		}
		limit = maxTimeout
	}
	return context.WithTimeout(ctx, limit)
}
