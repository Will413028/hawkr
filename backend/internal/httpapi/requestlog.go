package httpapi

import (
	"errors"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
)

const (
	maxUserAgentRunes = 256
	unmatchedRoute    = "unmatched"
	requestEvent      = "http.request"
)

var healthRoutes = map[string]bool{"GET /healthz": true, "GET /readyz": true}

type routeTable struct {
	procedures map[string]bool
	hooks      *http.ServeMux
	mux        *http.ServeMux
}

func newRouteTable(mux *http.ServeMux, services []service, hooks ...string) routeTable {
	t := routeTable{procedures: map[string]bool{}, hooks: http.NewServeMux(), mux: mux}
	for _, pattern := range hooks {
		t.hooks.Handle(pattern, http.NotFoundHandler())
	}
	for _, s := range services {
		d, err := protoregistry.GlobalFiles.FindDescriptorByName(protoreflect.FullName(strings.Trim(s.path, "/")))
		if err != nil {
			continue
		}
		sd, ok := d.(protoreflect.ServiceDescriptor)
		if !ok {
			continue
		}
		methods := sd.Methods()
		for i := range methods.Len() {
			t.procedures["/"+string(sd.FullName())+"/"+string(methods.Get(i).Name())] = true
		}
	}
	return t
}

func (t routeTable) match(r *http.Request) string {
	if t.procedures[r.URL.Path] {
		return r.URL.Path
	}
	if _, pattern := t.hooks.Handler(r); pattern != "" {
		return pattern
	}
	_, pattern := t.mux.Handler(r)
	if pattern == "" || strings.HasPrefix(pattern, "/") && strings.HasSuffix(pattern, "/") {
		return unmatchedRoute
	}
	return pattern
}

type responseRecorder struct {
	http.ResponseWriter
	status int
	bytes  int64
}

func (w *responseRecorder) WriteHeader(status int) {
	if w.status == 0 && status >= http.StatusOK {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *responseRecorder) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(b)
	w.bytes += int64(n)
	return n, err
}

func (w *responseRecorder) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		if w.status == 0 {
			w.status = http.StatusOK
		}
		f.Flush()
	}
}

func (w *responseRecorder) Unwrap() http.ResponseWriter { return w.ResponseWriter }

type requestLogger struct {
	log      *slog.Logger
	routes   routeTable
	keys     OriginAuth
	clientIP ClientIP
	now      func() time.Time
}

func (l requestLogger) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &rpc.RequestRecord{}
		sw := &responseRecorder{ResponseWriter: w}
		r = r.WithContext(rpc.WithRequestRecord(r.Context(), rec))
		route := l.routes.match(r)
		_, clientIP, _ := resolveVisitor(l.keys, l.clientIP, r, l.now())
		finished := false
		defer func() {
			if finished {
				l.write(r, rec.Outcome(), route, clientIP, start, sw, nil, nil)
				return
			}
			cause := recover()
			if abort, ok := cause.(error); ok && errors.Is(abort, http.ErrAbortHandler) {
				l.write(r, rec.Outcome(), route, clientIP, start, sw, nil, nil)
				panic(http.ErrAbortHandler)
			}
			stack := debug.Stack()
			sent := sw.status != 0
			if !sent {
				sw.WriteHeader(http.StatusInternalServerError)
			}
			l.write(r, rec.Outcome(), route, clientIP, start, sw, cause, stack)
			if sent {
				panic(http.ErrAbortHandler)
			}
		}()
		next.ServeHTTP(sw, r)
		finished = true
	})
}

func (l requestLogger) write(r *http.Request, o rpc.Outcome, route, clientIP string, start time.Time, sw *responseRecorder, panicked any, stack []byte) {
	status := sw.status
	if status == 0 && panicked == nil {
		status = http.StatusOK
	}
	if o.Procedure != "" {
		route = o.Procedure
	}
	code := o.Code
	if panicked != nil {
		code = connect.CodeInternal.String()
	}
	if healthRoutes[route] && status < http.StatusBadRequest && panicked == nil {
		return
	}
	level := slog.LevelInfo
	switch {
	case panicked != nil:
		level = slog.LevelError
	case o.Planned:
	case o.DBTimeLimit:
		level = slog.LevelWarn
	case o.Fault, status >= http.StatusInternalServerError, rpc.IsServerErrorName(code):
		level = slog.LevelError
	}
	attrs := []slog.Attr{
		slog.String("method", r.Method),
		slog.String("route", route),
		slog.Int("http_status", status),
		slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		slog.Int64("response_bytes", sw.bytes),
		slog.String("client_ip", clientIP),
		slog.String("user_agent", truncateRunes(r.UserAgent(), maxUserAgentRunes)),
	}
	if client := rpc.ParseClient(r.Header); client.Name != "" {
		attrs = append(attrs, slog.String("client", client.Name))
		if client.Version != "" {
			attrs = append(attrs, slog.String("client_version", client.Version))
		}
	}
	if code != "" {
		attrs = append(attrs, slog.String("code", code))
	}
	if p := o.Principal; p != nil {
		attrs = append(attrs, slog.String("principal", principalLabel(*p)))
		if p.Kind == identity.PrincipalAdmin {
			if session, err := uuid.Parse(r.Header.Get(rpc.DelegationSessionHeader)); err == nil {
				attrs = append(attrs, slog.String("delegation_session_id", session.String()))
			}
		}
	}
	if o.Reason != "" {
		attrs = append(attrs, slog.String("reason", o.Reason))
	}
	if o.Err != nil {
		attrs = append(attrs, slog.Any("error", o.Err))
	}
	if panicked != nil {
		attrs = append(attrs, slog.Any("panic", panicked), slog.String("stack", string(stack)))
	}
	l.log.LogAttrs(r.Context(), level, requestEvent, attrs...)
}

func principalLabel(p identity.Principal) string {
	if p.Kind == identity.PrincipalAdmin {
		return "admin:" + p.AdminID.String()
	}
	return "account:" + rpc.FormatID(p.AccountID)
}

func truncateRunes(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return string(runes[:limit])
}
