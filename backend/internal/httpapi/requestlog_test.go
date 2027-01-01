package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/content/v1alpha1/contentv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/identity/v1alpha1/identityv1alpha1connect"
	httppayment "github.com/Will413028/hawkr/backend/internal/httpapi/payment"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/logging"
)

const (
	loggedProcedure = contentv1alpha1connect.ContentPublicServiceListLiveBannersProcedure
	loggedService   = "/hawkr.content.v1alpha1.ContentPublicService/"
	loggedUpload    = "PUT /api/files/secure_uploads/{token}/chunks/{index}"
)

type logLines struct{ bytes.Buffer }

func (l *logLines) requests(t *testing.T) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, raw := range strings.Split(strings.TrimSpace(l.String()), "\n") {
		if raw == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			t.Fatalf("%v: %s", err, raw)
		}
		if m["msg"] == "http.request" {
			out = append(out, m)
		}
	}
	return out
}

func loggedServices(t *testing.T, log *slog.Logger) []service {
	t.Helper()
	opts, err := observedHandlerOptions(log, nil)
	if err != nil {
		t.Fatal(err)
	}
	unary := connect.NewUnaryHandler(loggedProcedure, func(_ context.Context, req *connect.Request[emptypb.Empty]) (*connect.Response[emptypb.Empty], error) {
		switch req.Header().Get("X-Probe") {
		case "user":
			return nil, apperr.DeveloperOnly(apperr.KindNotFound, "nothing here")
		case "internal":
			return nil, errors.New("broken")
		case "db":
			return nil, &pgconn.PgError{Severity: "ERROR", Code: "57014", Message: "canceling statement"}
		case "restart":
			return nil, rpc.PlannedEnd(apperr.DeveloperOnly(apperr.KindUnavailable, "restarting"))
		case "panic":
			panic("boom")
		}
		return connect.NewResponse(&emptypb.Empty{}), nil
	}, opts...)
	mux := http.NewServeMux()
	mux.Handle(loggedProcedure, unary)
	return []service{{loggedService, mux}}
}

func loggedDeps(out *logLines, ready error) Deps {
	return Deps{
		Now: func() time.Time { return entryNow }, Origins: []string{testOrigin}, Logger: logging.New(out, "test"),
		Ready: func(context.Context) error { return ready },
	}
}

func loggedHandler(t *testing.T, deps Deps, services []service, files ...fileRoute) http.Handler {
	t.Helper()
	h, err := assemble(deps, services, files...)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func connectRequest(t *testing.T, procedure, probe string) *http.Request {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, procedure, strings.NewReader("{}"))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Probe", probe)
	return r
}

func expectOne(t *testing.T, out *logLines, want map[string]any) map[string]any {
	t.Helper()
	got := out.requests(t)
	if len(got) != 1 {
		t.Fatalf("%d http.request lines, want 1: %s", len(got), out.String())
	}
	for key, value := range want {
		if got[0][key] != value {
			t.Errorf("%s = %v, want %v in %v", key, got[0][key], value, got[0])
		}
	}
	return got[0]
}

func TestEveryRequestWritesOneSummaryLine(t *testing.T) {
	upload := fileRoute{pattern: loggedUpload, customer: customerFileRoute(loggedUpload), handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})}
	download := fileRoute{pattern: "GET /api/files/app/test/{id}", customer: testFileDeclaration("id"), handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("12345"))
	})}
	cases := []struct {
		name    string
		request func(t *testing.T) *http.Request
		ready   error
		want    map[string]any
		absent  []string
	}{
		{"success", func(t *testing.T) *http.Request { return connectRequest(t, loggedProcedure, "") }, nil,
			map[string]any{"level": "INFO", "method": "POST", "route": loggedProcedure, "http_status": 200.0, "code": "ok", "client_ip": "192.0.2.1", "response_bytes": 2.0}, []string{"error", "principal", "reason"}},
		{"user error", func(t *testing.T) *http.Request { return connectRequest(t, loggedProcedure, "user") }, nil,
			map[string]any{"level": "INFO", "route": loggedProcedure, "http_status": 404.0, "code": "not_found", "error": "not_found: nothing here"}, nil},
		{"internal error", func(t *testing.T) *http.Request { return connectRequest(t, loggedProcedure, "internal") }, nil,
			map[string]any{"level": "ERROR", "http_status": 500.0, "code": "internal", "error": "broken"}, nil},
		{"database time limit", func(t *testing.T) *http.Request { return connectRequest(t, loggedProcedure, "db") }, nil,
			map[string]any{"level": "WARN", "http_status": 503.0, "code": "unavailable"}, nil},
		{"planned restart", func(t *testing.T) *http.Request { return connectRequest(t, loggedProcedure, "restart") }, nil,
			map[string]any{"level": "INFO", "http_status": 503.0, "code": "unavailable"}, nil},
		{"panic", func(t *testing.T) *http.Request { return connectRequest(t, loggedProcedure, "panic") }, nil,
			map[string]any{"level": "ERROR", "route": loggedProcedure, "http_status": 500.0, "code": "internal", "panic": "boom"}, nil},
		{"undecodable request", func(t *testing.T) *http.Request {
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, loggedProcedure, strings.NewReader(`{"x`))
			r.Header.Set("Content-Type", "application/json")
			return r
		}, nil, map[string]any{"level": "INFO", "route": loggedProcedure, "http_status": 400.0}, nil},
		{"csrf", func(t *testing.T) *http.Request {
			r := connectRequest(t, loggedProcedure, "")
			r.AddCookie(&http.Cookie{Name: rpc.SessionCookie, Value: "cookie-value-leak"})
			r.Header.Set("Sec-Fetch-Site", "cross-site")
			return r
		}, nil, map[string]any{"level": "INFO", "route": loggedProcedure, "http_status": 403.0}, []string{"code"}},
		{"unknown path", func(t *testing.T) *http.Request {
			return httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/nowhere/path-leak?code=query-leak", nil)
		}, nil, map[string]any{"level": "INFO", "route": "unmatched", "http_status": 404.0}, nil},
		{"unknown method of a known service", func(t *testing.T) *http.Request { return connectRequest(t, loggedService+"path-leak", "") }, nil,
			map[string]any{"route": "unmatched"}, nil},
		{"file download", func(t *testing.T) *http.Request {
			return httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/files/app/test/9", nil)
		}, nil, map[string]any{"level": "INFO", "route": "GET /api/files/app/test/{id}", "http_status": 200.0, "response_bytes": 5.0}, []string{"code"}},
		{"secure upload", func(t *testing.T) *http.Request {
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/api/files/secure_uploads/upload-token-leak/chunks/0?sig=query-leak", strings.NewReader("body-leak"))
			r.Header.Set("Authorization", "Bearer bearer-leak")
			return r
		}, nil, map[string]any{"route": loggedUpload}, nil},
		{"readiness failure", func(t *testing.T) *http.Request {
			return httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/readyz", nil)
		}, errors.New("database down"), map[string]any{"level": "ERROR", "route": "GET /readyz", "http_status": 503.0, "error": "database down"}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := &logLines{}
			deps := loggedDeps(out, c.ready)
			files := []fileRoute{download, upload}
			request := c.request(t)
			if c.name == "secure upload" {
				request.Header.Del("Authorization")
				request.Header.Set("Cookie", "other=cookie-value-leak")
				request.Header.Set("Proxy-Authorization", "Bearer bearer-leak")
			}
			loggedHandler(t, deps, loggedServices(t, deps.Logger), files...).ServeHTTP(httptest.NewRecorder(), request)
			line := expectOne(t, out, c.want)
			for _, key := range c.absent {
				if v, ok := line[key]; ok {
					t.Errorf("%s = %v, want absent", key, v)
				}
			}
			for _, leak := range []string{"path-leak", "query-leak", "upload-token-leak", "body-leak", "bearer-leak", "cookie-value-leak"} {
				if strings.Contains(out.String(), leak) {
					t.Errorf("%s reached the output: %s", leak, out.String())
				}
			}
		})
	}
}

func TestHealthChecksAreSilentWhileTheySucceed(t *testing.T) {
	out := &logLines{}
	h := loggedHandler(t, loggedDeps(out, nil), nil)
	for _, path := range []string{"/healthz", "/readyz"} {
		do(h, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
	}
	if out.Len() != 0 {
		t.Fatalf("output: %s", out.String())
	}
}

func TestTheRateLimitRejectionIsLogged(t *testing.T) {
	out := &logLines{}
	procedure := identityv1alpha1connect.IdentityPublicServiceIssueAppLoginNonceProcedure
	h := loggedHandler(t, loggedDeps(out, nil), []service{{"/hawkr.identity.v1alpha1.IdentityPublicService/", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})}})
	for range tierAppLogin.visitor {
		do(h, connectRequest(t, procedure, ""))
	}
	out.Reset()
	do(h, connectRequest(t, procedure, ""))
	expectOne(t, out, map[string]any{"level": "INFO", "route": procedure, "http_status": 429.0, "code": "resource_exhausted"})
}

func TestARejectedWebhookIsLoggedWithItsReason(t *testing.T) {
	out := &logLines{}
	events := &recordingEvents{err: apperr.DeveloperOnly(apperr.KindInvalidInput, "bad signature")}
	logged := requestLogger{log: logging.New(out, "test"), routes: newRouteTable(http.NewServeMux(), nil, httppayment.WebhookRoute), now: time.Now}
	h := logged.wrap(withPaymentWebhook(events, http.NotFoundHandler()))
	do(h, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/webhooks/stripe", strings.NewReader("body-leak")))
	expectOne(t, out, map[string]any{"level": "INFO", "route": httppayment.WebhookRoute, "http_status": 400.0, "error": "invalid_input: bad signature", "client_ip": "192.0.2.1"})
	if strings.Contains(out.String(), "body-leak") {
		t.Errorf("output: %s", out.String())
	}
}

func TestTheSummaryNamesWhoCalledAndFromWhere(t *testing.T) {
	session := "0191f1a0-0000-7000-8000-000000000001"
	for _, c := range []struct {
		name, token, header string
		want                map[string]any
		delegated           bool
	}{
		{"account", "good", session, map[string]any{"principal": "account:" + idfixture.Account(7).String(), "client_ip": "203.0.113.9"}, false},
		{"admin delegating", "admin", session, map[string]any{"principal": "admin:" + idfixture.Admin(3).String(), "delegation_session_id": session}, true},
		{"admin with a header that is not an id", "admin", "secret-leak", map[string]any{"principal": "admin:" + idfixture.Admin(3).String()}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			out := &logLines{}
			logged := requestLogger{log: logging.New(out, "test"), routes: newRouteTable(http.NewServeMux(), nil), clientIP: ClientIP{Header: "X-Client-IP"}, now: time.Now}
			h := logged.wrap(withSession(fakeAuth{}, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})))
			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/x", nil)
			r.Header.Set("Authorization", "Bearer "+c.token)
			r.Header.Set("X-Client-IP", "203.0.113.9")
			r.Header.Set(rpc.DelegationSessionHeader, c.header)
			r.Header.Set("User-Agent", strings.Repeat("界", 300))
			do(h, r)
			line := expectOne(t, out, c.want)
			if line["user_agent"] != strings.Repeat("界", 256) {
				t.Errorf("user_agent = %v", line["user_agent"])
			}
			if _, ok := line["delegation_session_id"]; ok != c.delegated {
				t.Errorf("delegation_session_id present = %v", ok)
			}
			if strings.Contains(out.String(), "secret-leak") {
				t.Errorf("output: %s", out.String())
			}
		})
	}
}

func TestTheSummaryNamesTheClientAndItsVersion(t *testing.T) {
	longest := strings.Repeat("a", 64)
	for _, c := range []struct {
		name    string
		values  []string
		client  any
		version any
	}{
		{"web", []string{"web/0a1b2c3d4"}, "web", "0a1b2c3d4"},
		{"web server", []string{"web-server/dev"}, "web-server", "dev"},
		{"admin", []string{"admin/0a1b2c3d4"}, "admin", "0a1b2c3d4"},
		{"ios", []string{"ios/1.2.0"}, "ios", "1.2.0"},
		{"every allowed version character", []string{"ios/Az09.+-"}, "ios", "Az09.+-"},
		{"longest version", []string{"web/" + longest}, "web", longest},
		{"absent", nil, nil, nil},
		{"empty", []string{""}, "invalid", nil},
		{"too long", []string{"web/" + longest + "a"}, "invalid", nil},
		{"unknown name", []string{"secret-leak/1.0.0"}, "invalid", nil},
		{"name in another case", []string{"Web/secret-leak"}, "invalid", nil},
		{"no version", []string{"web/"}, "invalid", nil},
		{"no separator", []string{"web"}, "invalid", nil},
		{"illegal character", []string{"web/secret-leak_1"}, "invalid", nil},
		{"space", []string{"web/secret-leak 1"}, "invalid", nil},
		{"second separator", []string{"web/secret-leak/1"}, "invalid", nil},
		{"trailing newline", []string{"web/secret-leak\n"}, "invalid", nil},
		{"sent twice", []string{"web/secret-leak", "web/secret-leak"}, "invalid", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			out := &logLines{}
			logged := requestLogger{log: logging.New(out, "test"), routes: newRouteTable(http.NewServeMux(), nil), now: time.Now}
			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/x", nil)
			for _, v := range c.values {
				r.Header.Add("X-Hawkr-Client", v)
			}
			do(logged.wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})), r)
			line := expectOne(t, out, nil)
			for key, want := range map[string]any{"client": c.client, "client_version": c.version} {
				got, present := line[key]
				if got != want || present != (want != nil) {
					t.Errorf("%s = %v (present %v), want %v", key, got, present, want)
				}
			}
			if strings.Contains(out.String(), "secret-leak") {
				t.Errorf("output: %s", out.String())
			}
		})
	}
}

func TestStreamsAreLoggedWhenTheyEnd(t *testing.T) {
	for _, c := range []struct {
		name string
		end  error
		want map[string]any
	}{
		{"completed", nil, map[string]any{"level": "INFO", "code": "ok", "http_status": 200.0}},
		{"client left", context.Canceled, map[string]any{"level": "INFO", "code": "canceled"}},
		{"server failed", errors.New("broken"), map[string]any{"level": "ERROR", "code": "internal"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			out := &logLines{}
			deps := loggedDeps(out, nil)
			opts, err := observedHandlerOptions(deps.Logger, nil)
			if err != nil {
				t.Fatal(err)
			}
			stream := connect.NewServerStreamHandler(loggedProcedure, func(_ context.Context, _ *connect.Request[emptypb.Empty], s *connect.ServerStream[emptypb.Empty]) error {
				if err := s.Send(&emptypb.Empty{}); err != nil {
					return err
				}
				if len(out.requests(t)) != 0 {
					t.Error("logged before the stream ended")
				}
				return c.end
			}, opts...)
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, loggedProcedure, strings.NewReader("\x00\x00\x00\x00\x02{}"))
			r.Header.Set("Content-Type", "application/connect+json")
			do(loggedHandler(t, deps, []service{{loggedService, stream}}), r)
			expectOne(t, out, c.want)
		})
	}
}

func TestAPanicAfterTheHeaderAbortsTheConnectionWithoutASecondReport(t *testing.T) {
	for _, c := range []struct {
		name   string
		handle http.HandlerFunc
		panics bool
	}{
		{"header sent", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK); panic("boom") }, true},
		{"abort handler", func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			out := &logLines{}
			logged := requestLogger{log: logging.New(out, "test"), routes: newRouteTable(http.NewServeMux(), nil), now: time.Now}
			var recovered any
			func() {
				defer func() { recovered = recover() }()
				do(logged.wrap(c.handle), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/x", nil))
			}()
			if abort, ok := recovered.(error); !ok || !errors.Is(abort, http.ErrAbortHandler) {
				t.Fatalf("recovered = %v", recovered)
			}
			line := expectOne(t, out, nil)
			if _, ok := line["stack"]; ok != c.panics {
				t.Errorf("stack present = %v: %v", ok, line)
			}
		})
	}
}
