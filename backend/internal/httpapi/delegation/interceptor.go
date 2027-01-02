package delegation

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const DelegationSessionHeader = rpc.DelegationSessionHeader

type Sessions interface {
	OwnDelegationSession(ctx context.Context, sessionID ids.DelegationSessionID, adminID ids.AdminID) (moddelegation.DelegationSession, error)
	TouchDelegation(ctx context.Context, sessionID ids.DelegationSessionID) error
	AuthorizeDelegated(ctx context.Context, c moddelegation.DelegatedCaller) error
}

type Declaration struct {
	Service      protoreflect.ServiceDescriptor
	Methods      map[string]moddelegation.DelegatedMethod
	NotDelegable map[string]string
}

type declared struct {
	method moddelegation.DelegatedMethod
	reason string
}

func (d Declaration) check() error {
	table := make(map[string]declared, len(d.Methods)+len(d.NotDelegable))
	for p, m := range d.Methods {
		table[p] = declared{method: m}
	}
	for p, reason := range d.NotDelegable {
		if _, both := table[p]; both {
			return fmt.Errorf("httpapi/delegation：%s 同時宣告了代行能力與不可代行", p)
		}
		table[p] = declared{reason: reason}
	}
	return rpc.CheckDeclarations("httpapi/delegation", table, []protoreflect.ServiceDescriptor{d.Service}, func(e declared) string {
		if e.reason != "" {
			return ""
		}
		m := e.method
		switch {
		case !m.Capability.Valid():
			return "宣告了不存在的能力 " + string(m.Capability)
		case m.Action == "" || m.Resource == "":
			return "必須宣告稽核的動作與資源種類"
		case !m.Action.Known():
			return "declares an unknown audit action " + string(m.Action)
		}
		return ""
	})
}

type Caller = moddelegation.DelegatedCaller

type callerKey struct{}

var errNoCaller = errors.New("httpapi/delegation：ctx 裡沒有代行 session，代行的 handler 沒有掛 interceptor")

func CallerFrom(ctx context.Context) (Caller, error) {
	c, ok := ctx.Value(callerKey{}).(Caller)
	if !ok {
		return Caller{}, errNoCaller
	}
	return c, nil
}

func NewInterceptor(sessions Sessions, logger *slog.Logger, decl Declaration) (connect.Interceptor, error) {
	if sessions == nil {
		return nil, errors.New("httpapi/delegation：NewInterceptor 需要 Sessions")
	}
	if logger == nil {
		return nil, errors.New("httpapi/delegation：NewInterceptor 需要 Logger")
	}
	if err := decl.check(); err != nil {
		return nil, err
	}
	return &interceptor{table: decl.Methods, sessions: sessions, logger: logger}, nil
}

type interceptor struct {
	table    map[string]moddelegation.DelegatedMethod
	sessions Sessions
	logger   *slog.Logger
}

func (d Declaration) Procedures() []string {
	out := make([]string, 0, len(d.Methods))
	for p := range d.Methods {
		out = append(out, p)
	}
	slices.Sort(out)
	return out
}

func (i *interceptor) enter(ctx context.Context, procedure string, header http.Header) (context.Context, error) {
	if header.Get(DelegationSessionHeader) == "" {
		if audience, _ := rpc.AudienceOf(procedure); audience == rpc.AudienceApp {
			return ctx, nil
		}
	}
	method, ok := i.table[procedure]
	if !ok {
		return ctx, fmt.Errorf("httpapi/delegation：%s 沒有能力宣告", procedure)
	}
	caller, err := Authorize(ctx, i.sessions, method, header)
	if err != nil {
		return ctx, err
	}
	return context.WithValue(ctx, callerKey{}, caller), nil
}

func Authorize(ctx context.Context, sessions Sessions, method moddelegation.DelegatedMethod, header http.Header) (Caller, error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return Caller{}, err
	}
	sessionID, err := rpc.ParseEntityUUID[ids.DelegationSessionID](DelegationSessionHeader, header.Get(DelegationSessionHeader))
	if err != nil {
		return Caller{}, moddelegation.DenySessionNotFound(ctx)
	}
	s, err := sessions.OwnDelegationSession(ctx, sessionID, adminID)
	if err != nil {
		return Caller{}, err
	}
	caller := Caller{Session: s, Method: method, CorrelationID: rpc.TraceID(ctx), UserAgent: header.Get("User-Agent")}
	if err := sessions.AuthorizeDelegated(ctx, caller); err != nil {
		return Caller{}, err
	}
	return caller, nil
}

func Touch(ctx context.Context, sessions Sessions, logger *slog.Logger, sessionID ids.DelegationSessionID) {
	if err := sessions.TouchDelegation(ctx, sessionID); err != nil {
		logger.WarnContext(ctx, "delegation.touch_failed", "delegation_session_id", sessionID, "error", err)
	}
}

func (i *interceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		ctx, err := i.enter(ctx, req.Spec().Procedure, req.Header())
		if err != nil {
			return nil, err
		}
		resp, err := next(ctx, req)
		if err != nil {
			return nil, err
		}
		if c, cerr := CallerFrom(ctx); cerr == nil {
			Touch(ctx, i.sessions, i.logger, c.Session.ID)
		}
		return resp, nil
	}
}

func (i *interceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

func (i *interceptor) WrapStreamingHandler(connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(_ context.Context, conn connect.StreamingHandlerConn) error {
		return fmt.Errorf("httpapi/delegation：%s 不支援串流", conn.Spec().Procedure)
	}
}
