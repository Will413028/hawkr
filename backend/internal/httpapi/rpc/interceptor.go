package rpc

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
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
		start := time.Now()
		procedure := req.Spec().Procedure
		ctx, varies := withRequestLocale(ctx, procedure, req.Header())
		ctx, cancel := bounded(ctx)
		defer cancel()
		err := i.authorize(ctx, procedure, req.Header())
		var resp connect.AnyResponse
		if err == nil {
			resp, err = next(ctx, req)
		}
		err = i.finish(ctx, procedure, start, withRequest(err, req.Any()))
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
		start := time.Now()
		procedure := conn.Spec().Procedure
		ctx, varies := withRequestLocale(ctx, procedure, conn.RequestHeader())
		if varies {
			markVary(conn.ResponseHeader())
		}
		err := i.authorize(ctx, procedure, conn.RequestHeader())
		if err == nil {
			err = next(ctx, conn)
		}
		return i.finish(ctx, procedure, start, err)
	}
}

func (i *interceptor) finish(ctx context.Context, procedure string, start time.Time, err error) error {
	markLogged(ctx)
	c := toConnect(ctx, err)
	ce := c.err
	attrs := []any{
		"procedure", procedure,
		"duration_ms", time.Since(start).Milliseconds(),
		"trace_id", TraceID(ctx),
	}
	if p, ok := PrincipalFrom(ctx); ok {
		attrs = append(attrs, "principal", principalLabel(p))
	}
	if len(c.unmapped) > 0 {
		i.log.ErrorContext(ctx, "rpc：欄位沒有附給 client：欄位沒有對應到請求的路徑（handler 要以 rpc.WithFieldPaths 補上）", append(attrs, "fields", c.unmapped)...)
	}
	if c.unrendered != (apperr.Reason{}) {
		i.log.ErrorContext(ctx, "rpc：reason 產不出句子（缺句子或缺佔位符需要的 metadata），回通用句", append(attrs, "reason", c.unrendered.String())...)
	}
	switch {
	case ce == nil:
		i.log.InfoContext(ctx, "rpc", append(attrs, "code", "ok")...)
		return nil
	case c.internal:
		i.log.ErrorContext(ctx, "rpc", append(attrs, "code", ce.Code().String(), "error", err)...)
	case c.lockTimeout:
		i.log.WarnContext(ctx, "rpc：等資料庫鎖逾時", append(attrs, "code", ce.Code().String(), "error", err)...)
	default:
		i.log.InfoContext(ctx, "rpc", append(attrs, "code", ce.Code().String(), "error", err)...)
	}
	return ce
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

func principalLabel(p identity.Principal) string {
	if p.Kind == identity.PrincipalAdmin {
		return "admin:" + strconv.FormatInt(p.ID, 10)
	}
	return "account:" + strconv.FormatInt(p.ID, 10)
}
