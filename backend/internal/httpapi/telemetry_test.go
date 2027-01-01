package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/config"
	"github.com/Will413028/hawkr/backend/internal/platform/telemetry"
)

const (
	probePublic = "/hawkr.probe.v1alpha1.ProbePublicService/"
	probeApp    = "/hawkr.probe.v1alpha1.ProbeAppService/"
)

func probeServices(t *testing.T, opts []connect.HandlerOption) []service {
	t.Helper()
	unary := func(procedure string, fail error) service {
		return service{procedure, connect.NewUnaryHandler(procedure, func(context.Context, *connect.Request[emptypb.Empty]) (*connect.Response[emptypb.Empty], error) {
			if fail != nil {
				return nil, fail
			}
			return connect.NewResponse(&emptypb.Empty{}), nil
		}, opts...)}
	}
	stream := probePublic + "Watch"
	return []service{
		unary(probePublic+"Get", nil),
		unary(probePublic+"Missing", apperr.DeveloperOnly(apperr.KindNotFound, "private-detail")),
		unary(probePublic+"Broken", errors.New("private-detail")),
		unary(probeApp+"Mine", nil),
		{stream, connect.NewServerStreamHandler(stream, func(context.Context, *connect.Request[emptypb.Empty], *connect.ServerStream[emptypb.Empty]) error {
			return apperr.DeveloperOnly(apperr.KindUnavailable, "down")
		}, opts...)},
	}
}

func probeHandler(t *testing.T, deps Deps) http.Handler {
	t.Helper()
	opts, err := observedHandlerOptions(slog.New(slog.DiscardHandler), deps.Meter)
	if err != nil {
		t.Fatal(err)
	}
	deps.Logger = slog.New(slog.DiscardHandler)
	h, err := assemble(deps, probeServices(t, opts))
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func call(t *testing.T, h http.Handler, procedure string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, procedure, strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func durationPoints(t *testing.T, reader *sdkmetric.ManualReader) map[string]metricdata.HistogramDataPoint[float64] {
	t.Helper()
	var rm metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &rm); err != nil {
		t.Fatal(err)
	}
	out := map[string]metricdata.HistogramDataPoint[float64]{}
	for _, scope := range rm.ScopeMetrics {
		for _, m := range scope.Metrics {
			if m.Name == telemetry.RPCUnaryRequests.Name {
				continue
			}
			if m.Name != telemetry.RPCServerCallDuration.Name {
				t.Errorf("多出指標 %s（%s）", m.Name, scope.Scope.Name)
				continue
			}
			if m.Unit != "s" {
				t.Errorf("unit = %q", m.Unit)
			}
			for _, p := range m.Data.(metricdata.Histogram[float64]).DataPoints {
				method, _ := p.Attributes.Value("rpc.method")
				out[method.AsString()] = p
			}
		}
	}
	return out
}

func unaryRequests(t *testing.T, reader *sdkmetric.ManualReader) map[string]int64 {
	t.Helper()
	var rm metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &rm); err != nil {
		t.Fatal(err)
	}
	out := map[string]int64{}
	for _, scope := range rm.ScopeMetrics {
		for _, m := range scope.Metrics {
			if m.Name != telemetry.RPCUnaryRequests.Name {
				continue
			}
			for _, p := range m.Data.(metricdata.Sum[int64]).DataPoints {
				outcome, _ := p.Attributes.Value(telemetry.AttrRPCOutcome)
				out[outcome.AsString()] += p.Value
			}
		}
	}
	return out
}

func TestUnaryRequestsStartAtZeroAndLeaveStreamsOut(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	h := probeHandler(t, Deps{Logger: slog.New(slog.DiscardHandler), Meter: sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))})
	if got, want := unaryRequests(t, reader), map[string]int64{"ok": 0, "error": 0}; !maps.Equal(got, want) {
		t.Errorf("還沒有請求時 = %v，預期 %v", got, want)
	}
	for _, p := range []string{probePublic + "Get", probePublic + "Missing", probePublic + "Broken", probeApp + "Mine"} {
		call(t, h, p)
	}
	stream := httptest.NewRequestWithContext(t.Context(), http.MethodPost, probePublic+"Watch", strings.NewReader("\x00\x00\x00\x00\x02{}"))
	stream.Header.Set("Content-Type", "application/connect+json")
	h.ServeHTTP(httptest.NewRecorder(), stream)
	if got, want := unaryRequests(t, reader), map[string]int64{"ok": 3, "error": 1}; !maps.Equal(got, want) {
		t.Errorf("請求數 = %v，預期 %v", got, want)
	}
}

func unaryRequestSeries(t *testing.T, reader *sdkmetric.ManualReader) map[string]int64 {
	t.Helper()
	var rm metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &rm); err != nil {
		t.Fatal(err)
	}
	out := map[string]int64{}
	for _, scope := range rm.ScopeMetrics {
		for _, m := range scope.Metrics {
			if m.Name != telemetry.RPCUnaryRequests.Name {
				continue
			}
			for _, p := range m.Data.(metricdata.Sum[int64]).DataPoints {
				got := attributes(p.Attributes)
				if len(got) != 2 {
					t.Errorf("屬性 = %v", got)
				}
				out[got["client"]+" "+got["outcome"]] = p.Value
			}
		}
	}
	return out
}

func TestRequestMetricsAreLabeledByClientButNotByVersion(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	h := probeHandler(t, Deps{Logger: slog.New(slog.DiscardHandler), Meter: sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))})
	want := map[string]int64{}
	for _, client := range []string{"web", "web-server", "admin", "ios", "invalid", "none"} {
		want[client+" ok"], want[client+" error"] = 0, 0
	}
	if got := unaryRequestSeries(t, reader); !maps.Equal(got, want) {
		t.Errorf("還沒有請求時 = %v，預期 %v", got, want)
	}

	for procedure, header := range map[string]string{"Get": "web/0a1b2c3d4", "Missing": "nobody/1", "Broken": ""} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, probePublic+procedure, strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		if header != "" {
			req.Header.Set("X-Hawkr-Client", header)
		}
		h.ServeHTTP(httptest.NewRecorder(), req)
	}
	stream := httptest.NewRequestWithContext(t.Context(), http.MethodPost, probePublic+"Watch", strings.NewReader("\x00\x00\x00\x00\x02{}"))
	stream.Header.Set("Content-Type", "application/connect+json")
	stream.Header.Set("X-Hawkr-Client", "ios/1.2.0")
	h.ServeHTTP(httptest.NewRecorder(), stream)

	want["web ok"], want["invalid ok"], want["none error"] = 1, 1, 1
	if got := unaryRequestSeries(t, reader); !maps.Equal(got, want) {
		t.Errorf("請求數 = %v，預期 %v", got, want)
	}
	points := durationPoints(t, reader)
	for method, client := range map[string]string{"Get": "web", "Missing": "invalid", "Broken": "none", "Watch": "ios"} {
		got := attributes(points[strings.TrimPrefix(probePublic, "/")+method].Attributes)
		if got["client"] != client {
			t.Errorf("%s 的 client = %q，預期 %q（%v）", method, got["client"], client, got)
		}
		for key, value := range got {
			if strings.Contains(value, "0a1b2c3d4") || strings.Contains(value, "1.2.0") {
				t.Errorf("%s 的 %s 帶了版本：%q", method, key, value)
			}
		}
	}
}

func attributes(set attribute.Set) map[string]string {
	out := map[string]string{}
	for _, kv := range set.ToSlice() {
		out[string(kv.Key)] = kv.Value.String()
	}
	return out
}

func TestRPCsProduceSpansAndOneDurationHistogram(t *testing.T) {
	spans := tracetest.NewSpanRecorder()
	reader := sdkmetric.NewManualReader()
	h := probeHandler(t, Deps{
		Logger: slog.New(slog.DiscardHandler),
		Tracer: sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)),
		Meter:  sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)),
	})
	for _, p := range []string{probePublic + "Get", probePublic + "Missing", probePublic + "Broken", probeApp + "Mine"} {
		if rec := call(t, h, p); rec.Header().Get("X-Trace-Id") == "" {
			t.Errorf("%s 沒有 X-Trace-Id", p)
		}
	}
	stream := httptest.NewRequestWithContext(t.Context(), http.MethodPost, probePublic+"Watch", strings.NewReader("\x00\x00\x00\x00\x02{}"))
	stream.Header.Set("Content-Type", "application/connect+json")
	h.ServeHTTP(httptest.NewRecorder(), stream)

	if got := len(spans.Ended()); got != 5 {
		t.Errorf("span = %d，預期 5", got)
	}
	points := durationPoints(t, reader)
	for method, want := range map[string]map[string]string{
		"Get":     {"rpc.status_code": "ok"},
		"Missing": {"rpc.status_code": "not_found"},
		"Broken":  {"rpc.status_code": "internal", "error.type": "internal"},
		"Watch":   {"rpc.status_code": "unavailable", "error.type": "unavailable", telemetry.AttrRPCStreaming: "true"},
	} {
		full := strings.TrimPrefix(probePublic, "/") + method
		p, ok := points[full]
		if !ok {
			t.Errorf("沒有 %s 的資料點：%v", full, points)
			continue
		}
		want["rpc.method"], want["rpc.system.name"], want["client"] = full, "connectrpc", "none"
		got := attributes(p.Attributes)
		if len(got) != len(want) {
			t.Errorf("%s 屬性 = %v，預期 %v", method, got, want)
		}
		for k, v := range want {
			if got[k] != v {
				t.Errorf("%s 的 %s = %q，預期 %q", method, k, got[k], v)
			}
		}
		if p.Count != 1 {
			t.Errorf("%s count = %d", method, p.Count)
		}
	}
	refused, ok := points[strings.TrimPrefix(probeApp, "/")+"Mine"]
	if !ok {
		t.Fatalf("被內層 interceptor 拒絕的請求沒算到：%v", points)
	}
	if got := attributes(refused.Attributes); got["rpc.status_code"] != "unauthenticated" || got["error.type"] != "" {
		t.Errorf("拒絕的屬性 = %v", got)
	}
}

func TestOnlySemconvServerCodesAreErrors(t *testing.T) {
	serverErrors := map[connect.Code]bool{
		connect.CodeUnknown: true, connect.CodeDeadlineExceeded: true, connect.CodeUnimplemented: true,
		connect.CodeInternal: true, connect.CodeUnavailable: true, connect.CodeDataLoss: true,
	}
	reader := sdkmetric.NewManualReader()
	measured, err := rpc.NewMetricsInterceptor(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))
	if err != nil {
		t.Fatal(err)
	}
	for code := connect.CodeCanceled; code <= connect.CodeUnauthenticated; code++ {
		procedure := probePublic + code.String()
		h := connect.NewUnaryHandler(procedure, func(context.Context, *connect.Request[emptypb.Empty]) (*connect.Response[emptypb.Empty], error) {
			return nil, connect.NewError(code, errors.New("x"))
		}, connect.WithInterceptors(measured))
		call(t, h, procedure)
	}
	points := durationPoints(t, reader)
	for code := connect.CodeCanceled; code <= connect.CodeUnauthenticated; code++ {
		got := attributes(points[strings.TrimPrefix(probePublic, "/")+code.String()].Attributes)
		want := ""
		if serverErrors[connect.Code(code)] {
			want = got["rpc.status_code"]
		}
		if got["rpc.status_code"] == "" || got["error.type"] != want {
			t.Errorf("%s：屬性 = %v", code, got)
		}
	}
}

func TestRequestsSucceedWhileTheCollectorIsDown(t *testing.T) {
	down := httptest.NewServer(http.NotFoundHandler())
	down.Close()
	e := config.FromMap(map[string]string{telemetry.EndpointVar: down.URL})
	cfg := telemetry.ReadConfig(e, false)
	if err := e.Err(); err != nil {
		t.Fatal(err)
	}
	tel, err := telemetry.Open(t.Context(), cfg, telemetry.RoleServe, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()
		tel.Shutdown(ctx)
	}()
	h := probeHandler(t, Deps{Logger: slog.New(slog.DiscardHandler), Tracer: tel.Tracer, Meter: tel.Meter})
	if rec := call(t, h, probePublic+"Get"); rec.Code != http.StatusOK {
		t.Fatalf("status = %d：%s", rec.Code, rec.Body)
	}
}
